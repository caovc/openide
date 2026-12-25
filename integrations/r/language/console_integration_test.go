package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

// Exercise the packaged stdio executable and a real Ark installation. The
// document contains only a prefix: a separate kernel cannot know this name.
func TestConsoleArkReattachIntegration(t *testing.T) {
	exe := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if exe == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to the built openide-ark-lsp")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	dir, work := t.TempDir(), t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join("..", "session", "session.R"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.R"), script, 0600); err != nil {
		t.Fatal(err)
	}
	start := func(attach string, args ...string) (io.Writer, *bufio.Reader, func()) {
		t.Helper()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(), "OPENIDE_ARK_ATTACH="+attach, "OPENIDE_REPLY_PREFIX=tag:")
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		cmd.Cancel = in.Close
		cmd.WaitDelay = 5 * time.Second
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return in, bufio.NewReader(out), sync.OnceFunc(func() {
			_ = in.Close()
			if err := cmd.Wait(); err != nil {
				t.Errorf("adapter %q exit: %v", args, err)
			}
		})
	}
	in, out, stop := start("", "--session", dir)
	defer stop()
	send := func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(in, line); err != nil {
			t.Fatal(err)
		}
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(nil, maxConsoleFrame+16)
	receive := func(id int, ok bool) map[string]any {
		t.Helper()
		for scanner.Scan() {
			if len(scanner.Bytes()) == 0 {
				continue
			}
			var m map[string]any
			data, tagged := strings.CutPrefix(scanner.Text(), "tag:")
			if !tagged || json.Unmarshal([]byte(data), &m) != nil || m["id"] != float64(id) || (m["ok"] == true) != ok {
				t.Fatalf("unexpected frame for request %d", id)
			}
			return m
		}
		t.Fatalf("no response for %d: %v, context: %v", id, scanner.Err(), ctx.Err())
		return nil
	}
	send(`{"id":1,"op":"start"}`)
	receive(1, true)
	send(`{"id":2,"op":"execute","code":"stopifnot(interactive(), !nzchar(Sys.getenv('OPENIDE_REPLY_PREFIX'))); ark_reattach_7159 <- 41L; ark_data <- list(grossAmount = 17L, 9L); grossFunction <- function() 5L; score <- as.function(c(list(数据 = 1), setNames(as.list(rep(0, 60)), paste0('amount_', 1:60)), list(净额 = FALSE, quote(NULL)))); cat(Sys.getpid())"}`)
	pid := receive(2, true)["output"]
	if pid == nil || pid == "" {
		t.Fatal("missing kernel PID")
	}
	check := func() {
		t.Helper()
		writer, reader, closeLSP := start(dir, filepath.Join(work, "state"))
		defer closeLSP()
		consoleLSPCompletion(t, writer, reader)
	}
	check()
	send(`{"id":3,"op":"execute","interruptible":true,"code":"Sys.sleep(25)"}`)
	if receive(3, false)["executingPID"] == nil {
		t.Fatal("expected interrupt handshake")
	}
	send(`{"id":3,"op":"arkInterrupt"}`)
	if receive(3, false)["interrupted"] != true {
		t.Fatal("did not interrupt execution")
	}
	send(`{"id":3,"op":"arkInterrupt"}`)
	send(`{"id":4,"op":"execute","code":"stopifnot(ark_reattach_7159 + 1L == 42L); cat(Sys.getpid())"}`)
	if receive(4, true)["output"] != pid {
		t.Fatal("interruption replaced the kernel")
	}
	check()
	checkConsoleInput(t, send, receive, pid)
	send(`{"id":10,"op":"stop"}`)
	receive(10, true)
	stop()
	for _, name := range []string{consoleConnection, "request.json", "response.json"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("left %s after shutdown", name)
		}
	}
}

func consoleLSPCompletion(t *testing.T, in io.Writer, out *bufio.Reader) {
	t.Helper()
	send := func(body string) {
		t.Helper()
		if _, err := fmt.Fprintf(in, "Content-Length: %d\r\n\r\n%s", len(body), body); err != nil {
			t.Fatal(err)
		}
	}
	response := func(id int) json.RawMessage {
		t.Helper()
		for {
			n := 0
			for {
				line, err := out.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				if line == "\r\n" {
					break
				}
				if length, ok := strings.CutPrefix(line, "Content-Length:"); ok {
					n, _ = strconv.Atoi(strings.TrimSpace(length))
				}
			}
			if n <= 0 || n > maxConsoleFrame {
				t.Fatalf("invalid LSP length %d", n)
			}
			data := make([]byte, n)
			if _, err := io.ReadFull(out, data); err != nil {
				t.Fatal(err)
			}
			var m struct {
				ID     json.RawMessage
				Method string
				Result json.RawMessage
			}
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			if m.Method != "" && len(m.ID) > 0 {
				send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":null}`, m.ID))
			} else if m.Method == "" && string(m.ID) == strconv.Itoa(id) {
				return m.Result
			}
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"processId":null,"rootUri":null,"capabilities":{}}}`)
	if len(response(1)) == 0 {
		t.Fatal("Ark failed to initialize")
	}
	send(`{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	send(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"untitled:ark-session.R","languageId":"r","version":1,"text":"ark_reatt"}}}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"textDocument/completion","params":{"textDocument":{"uri":"untitled:ark-session.R"},"position":{"line":0,"character":9}}}`)
	result := response(2)
	type item struct{ Label, SortText string }
	var list struct{ Items []item }
	if json.Unmarshal(result, &list) != nil && json.Unmarshal(result, &list.Items) != nil {
		t.Fatal("malformed completion response")
	}
	found := false
	for _, i := range list.Items {
		found = found || i.Label == "ark_reattach_7159"
	}
	if !found {
		t.Fatal("Ark did not complete the live console variable")
	}
	// The named argument follows >800 characters of formals. Its original
	// byte offsets exceed the full UTF-16 label, even before Core bounds it.
	send(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"untitled:ark-session.R","version":2},"contentChanges":[{"text":"score(数据 = 1, 净额 = TRUE)"}]}}`)
	send(`{"jsonrpc":"2.0","id":3,"method":"textDocument/signatureHelp","params":{"textDocument":{"uri":"untitled:ark-session.R"},"position":{"line":0,"character":19}}}`)
	var help struct {
		ActiveParameter int
		Signatures      []struct {
			Label           string
			Parameters      []struct{ Label [2]int }
			ActiveParameter *int
		}
	}
	if err := json.Unmarshal(response(3), &help); err != nil || len(help.Signatures) != 1 {
		t.Fatalf("missing long signature: %v", err)
	}
	sig := help.Signatures[0]
	index := help.ActiveParameter
	if sig.ActiveParameter != nil {
		index = *sig.ActiveParameter
	}
	if index < 0 || index >= len(sig.Parameters) || !strings.HasPrefix(sig.Label, "score(") || !strings.Contains(sig.Label, "…") || len([]rune(sig.Label)) > signatureLabelLimit {
		t.Fatalf("unexpected bounded signature: %s (active %d)", sig.Label, index)
	}
	pair, units := sig.Parameters[index].Label, utf16.Encode([]rune(sig.Label))
	if pair[0] < 0 || pair[0] >= pair[1] || pair[1] > len(units) || string(utf16.Decode(units[pair[0]:pair[1]])) != "净额 = FALSE" {
		t.Fatalf("wrong UTF-16 argument at %v: %s", pair, sig.Label)
	}
	// The multiline index offers both fields and expressions. Ark assigns
	// the higher rank to the field even when its raw response starts with
	// a function. Check the actual attached adapter, including large lists.
	send(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"untitled:ark-session.R","version":3},"contentChanges":[{"text":"ark_data[[ # value\ngro"}]}}`)
	send(`{"jsonrpc":"2.0","id":5,"method":"textDocument/completion","params":{"textDocument":{"uri":"untitled:ark-session.R"},"position":{"line":1,"character":3}}}`)
	list.Items = nil
	result = response(5)
	if json.Unmarshal(result, &list) != nil && json.Unmarshal(result, &list.Items) != nil {
		t.Fatal("malformed index completions")
	}
	field, function, anonymous := -1, -1, false
	for at, it := range list.Items {
		switch it.Label {
		case "":
			anonymous = true
		case "grossAmount":
			field = at
		case "grossFunction":
			function = at
		}
	}
	if !anonymous || field < 0 || function <= field || list.Items[field].SortText == "" || list.Items[field].SortText >= list.Items[function].SortText {
		t.Fatalf("expected Ark field before expression, got field %d, function %d out of %d", field, function, len(list.Items))
	}
	send(`{"jsonrpc":"2.0","id":4,"method":"shutdown"}`)
	response(4)
	send(`{"jsonrpc":"2.0","method":"exit"}`)
}
