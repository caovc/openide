package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDAPFraming(t *testing.T) {
	frame := func(body string) string {
		return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	request := frame(`{"type":"request","seq":2,"command":"evaluate","arguments":{"expression":"数据"}}`)
	stream := bufio.NewReader(strings.NewReader(request + request))
	for range 2 {
		msg, err := readDAP(stream)
		if err != nil || msg["command"] != "evaluate" || msg["arguments"].(dapMessage)["expression"] != "数据" {
			t.Fatalf("request = %#v, error = %v", msg, err)
		}
	}
	for _, invalid := range []string{
		"Content-Length: 100\r\n\r\n{}",
		"Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}",
		fmt.Sprintf("Content-Length: %d\r\n\r\n", maxDAPFrame+1),
		"\r\n",
		frame(`{"type":"response","seq":2,"command":"threads"}`),
		frame(`{"type":"request","seq":-1,"command":"threads"}`),
		frame(`{"type":"request","seq":1.2,"command":"threads"}`),
		frame(`{"type":"request","seq":2}`),
	} {
		if _, err := readDAP(bufio.NewReader(strings.NewReader(invalid))); err == nil {
			t.Errorf("accepted invalid frame %q", invalid)
		}
	}
}

func TestDAPLaunchBoundary(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := debugger{root: root}
	outside := t.TempDir()
	valid := filepath.Join(root, "分析 ' file.Rscript")
	other := filepath.Join(root, "analysis.txt")
	external := filepath.Join(outside, "external.R")
	for _, path := range []string{valid, other, external} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := d.resolve(valid, false); !ok {
		t.Fatal("rejected a valid Rscript file")
	}
	for _, bad := range []any{nil, "relative.R", root, other, external, filepath.Join(root, "missing.R")} {
		if _, ok := d.resolve(bad, false); ok {
			t.Errorf("accepted invalid program %v", bad)
		}
	}
	for _, bad := range []any{outside, valid, "."} {
		if _, ok := d.resolve(bad, true); ok {
			t.Errorf("accepted invalid cwd %v", bad)
		}
	}
	t.Run("symlinks", func(t *testing.T) {
		alias := filepath.Join(outside, "project")
		escape := filepath.Join(root, "escape.R")
		disguised := filepath.Join(root, "disguised.R")
		wrongExt := filepath.Join(root, "alias.txt")
		for link, target := range map[string]string{alias: root, escape: external, disguised: other, wrongExt: valid} {
			if err := os.Symlink(target, link); err != nil {
				if runtime.GOOS == "windows" {
					t.Skipf("symlinks unavailable: %v", err)
				}
				t.Fatal(err)
			}
		}
		for _, bad := range []string{escape, disguised, wrongExt} {
			if _, ok := d.resolve(bad, false); ok {
				t.Errorf("accepted invalid link %s", bad)
			}
		}
		if resolved, ok := d.resolve(filepath.Join(alias, filepath.Base(valid)), false); !ok || resolved != valid {
			t.Fatalf("symlinked workspace resolved to %q (%t)", resolved, ok)
		}
	})
}

func TestDAPStackFramePaths(t *testing.T) {
	d := debugger{program: filepath.Join(t.TempDir(), "分析 #1.R"), original: filepath.Join(t.TempDir(), "alias.R")}
	path := filepath.ToSlash(d.program)
	if runtime.GOOS == "windows" {
		path = "/" + path
	}
	file := url.URL{Scheme: "file", Path: path}
	for _, raw := range []string{d.program, file.String(), "file://localhost" + file.EscapedPath()} {
		frame := dapMessage{"source": dapMessage{"path": raw}}
		d.frameSource(frame)
		src, ok := frame["source"].(dapMessage)
		if !ok || src["path"] != d.original || src["name"] != "alias.R" {
			t.Errorf("local path %q mapped to %v", raw, frame)
		}
	}
	for _, raw := range []string{
		"ark:ark-1/debug/session5/hash/print().R", "file://remote.example/study.R",
		"file:////server/share/remote.R", "file:///tmp/%00.R", "file:%xx.R",
		"https://example.com/remote.R", "relative.R",
	} {
		frame := dapMessage{"source": dapMessage{"path": raw}, "id": 2, "name": "print()"}
		d.frameSource(frame)
		if frame["source"] != nil || frame["name"] != "print()" || frame["id"] != 2 {
			t.Errorf("nonlocal frame %q mapped to %v", raw, frame)
		}
	}
}

func TestDAPExecutionAndOutputOrdering(t *testing.T) {
	idle := message{Kind: "status", parent: []byte(`{"msg_type":"execute_request"}`), content: []byte(`{"execution_state":"idle"}`)}
	other := message{Kind: "status", parent: []byte(`{"msg_type":"debug_request"}`), content: idle.content}
	reply := message{Kind: "execute_reply", content: []byte(`{"status":"error"}`)}
	output := message{Kind: "stream", content: []byte(`{"name":"stderr","text":"bad data\n"}`)}
	for _, messages := range [][]message{{reply, other, output, idle}, {other, output, idle, reply}} {
		var out bytes.Buffer
		d := debugger{out: &out, running: true}
		for i, m := range messages {
			err := d.fromKernel(m)
			if (i+1 != len(messages) && err != nil) || (i+1 == len(messages) && err != errDAPDone) {
				t.Fatalf("unexpected result after %s: %v", m.Kind, err)
			}
		}
		if strings.Count(out.String(), "Content-Length:") != 3 {
			t.Fatalf("wrong event count: %s", out.String())
		}
		for i, name := range []string{"output", "exited", "terminated"} {
			start := bytes.Index(out.Bytes(), []byte("\r\n\r\n"))
			if start < 0 {
				t.Fatal("missing DAP header")
			}
			var size int
			if _, err := fmt.Sscanf(string(out.Next(start+4)), "Content-Length: %d", &size); err != nil {
				t.Fatal(err)
			}
			var msg dapMessage
			if err := json.Unmarshal(out.Next(size), &msg); err != nil || msg["seq"] != float64(i+1) || msg["event"] != name {
				t.Fatalf("expected %s, got %v (error %v)", name, msg, err)
			}
			body := msg["body"].(dapMessage)
			if name == "output" && (body["category"] != "stderr" || body["output"] != "bad data\n") ||
				name == "exited" && body["exitCode"] != float64(1) {
				t.Fatalf("unexpected %s body %v", name, body)
			}
		}
	}
}

func TestDAPConditionSourceRequiresAnExactArkHeader(t *testing.T) {
	const warning = "<simpleWarning>\n"
	const text = "<simpleError>\n同一条消息\n"
	valid := dapMessage{"reason": "exception", "description": text, "text": warning + text, "threadId": 1}
	if c := conditionAtStop(valid); c == nil || c.class != "simpleWarning" || c.description != text {
		t.Fatal("the message was mistaken for the condition class")
	}
	for _, value := range []any{nil, 12, text, warning + "changed", warning + text + " ", "<>\n" + text, "<a>\nfake>\n" + text,
		"<class\tname>\n" + text, "<bad\u202eclass>\n" + text, "<" + strings.Repeat("x", 129) + ">\n" + text} {
		valid["text"] = value
		if conditionAtStop(valid) != nil {
			t.Errorf("accepted an unverified condition header %q", value)
		}
	}
	valid["text"] = "<pkg_警告-1.2>\n" + text
	if c := conditionAtStop(valid); c == nil || c.class != "pkg_警告-1.2" {
		t.Fatal("a custom R condition class was lost")
	}
	valid["reason"] = "breakpoint"
	if conditionAtStop(valid) != nil {
		t.Fatal("a line breakpoint acquired a condition")
	}
	valid["reason"] = "exception"
	delete(valid, "threadId")
	if conditionAtStop(valid) != nil {
		t.Fatal("a stop without a thread acquired a condition")
	}
}

func TestDAPConditionCacheBelongsToOneStop(t *testing.T) {
	var out bytes.Buffer
	d := debugger{out: &out, executionReplies: make(map[float64]string), running: true}
	kernel := func(kind string, body dapMessage) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		if err = d.fromKernel(message{Kind: kind, content: raw}); err != nil {
			t.Fatal(err)
		}
	}
	stop := func(class string) {
		t.Helper()
		kernel("debug_event", dapMessage{"type": "event", "event": "stopped", "body": dapMessage{
			"threadId": -1, "reason": "exception", "description": "same", "text": "<" + class + ">\nsame",
		}})
	}
	info := func(thread int, want string) {
		t.Helper()
		out.Reset()
		err := d.request(dapMessage{"type": "request", "command": "exceptionInfo", "seq": float64(999), "arguments": dapMessage{"threadId": float64(thread)}})
		if err != nil {
			t.Fatal(err)
		}
		_, payload, ok := bytes.Cut(out.Bytes(), []byte("\r\n\r\n"))
		var result dapMessage
		if !ok || json.Unmarshal(payload, &result) != nil || result["command"] != "exceptionInfo" || result["request_seq"] != float64(999) || result["success"] != (want != "") {
			t.Fatalf("thread %d, wanted %q: %s", thread, want, out.String())
		}
		body, _ := result["body"].(dapMessage)
		if want == "" && body != nil || want != "" && (body["exceptionId"] != want || body["description"] != "same" || body["breakMode"] != "always") {
			t.Fatalf("wrong cached condition for thread %d: %+v", thread, body)
		}
	}
	control := func(seq float64, success bool) {
		t.Helper()
		kernel("debug_reply", dapMessage{"type": "response", "command": "continue", "request_seq": seq, "success": success})
	}
	stop("unnegotiated")
	info(1, "")
	d.conditionInfo = true
	info(1, "")
	stop("old")
	info(1, "old")
	info(2, "")
	info(1, "old")
	d.executionReplies[2], d.condition.resuming[2] = "continue", true
	info(1, "")
	control(2, false)
	info(1, "old")
	d.executionReplies[3], d.condition.resuming[3] = "continue", true
	stop("replacement")
	control(3, true)
	info(1, "replacement")
	d.executionReplies[4], d.condition.resuming[4] = "continue", true
	control(4, true)
	info(1, "")
	stop("again")
	kernel("debug_event", dapMessage{"type": "event", "event": "continued", "body": dapMessage{"threadId": -1}})
	info(1, "")
	stop("beforeStep")
	kernel("debug_event", dapMessage{"type": "event", "event": "stopped", "body": dapMessage{"threadId": -1, "reason": "step"}})
	info(1, "")
	stop("beforeExit")
	kernel("execute_reply", dapMessage{"status": "ok"})
	info(1, "")
}
func TestSharedDAPQueue(t *testing.T) {
	var out bytes.Buffer
	d := debugger{out: &out, running: true, evaluating: map[float64]bool{1: true}, shared: &consoleDebug{}}
	queued := func(i int) dapMessage {
		return dapMessage{"type": "request", "seq": float64(i), "command": "evaluate", "arguments": dapMessage{"expression": "a <- 0L"}}
	}
	for seq := 2; seq <= 513; seq++ {
		if err := d.request(queued(seq)); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.request(queued(514)); err != nil || len(d.shared.pending) != 512 || !strings.Contains(out.String(), "Too many pending") {
		t.Fatal("unbounded request queue", err)
	}
	if err := d.request(dapMessage{"command": "terminate", "seq": float64(515)}); err != errDAPDone || d.shared.stopRequest == nil {
		t.Fatal("stop blocked by queued watches", err)
	}
	if strings.Contains(out.String(), "terminate") {
		t.Fatal("stop acknowledged before cleanup")
	}
	if err := d.acknowledgeStop(fmt.Errorf("failed")); err != nil || !strings.Contains(out.String(), `"success":false`) || !strings.Contains(out.String(), `"exitCode":1`) {
		t.Fatal("failed cleanup reported success", err)
	}
	// R can request input during an evaluation. Once denied, do not
	// execute any queued watches, even if the first expression caught it.
	d.shared.stopRequest = nil
	d.evaluating = nil
	d.inputDenied = true
	out.Reset()
	if err := d.resumeRequests(); err != nil || len(d.shared.pending) != 0 || d.shared.pendingBytes != 0 || strings.Count(out.String(), `"success":false`) != 512 {
		t.Fatal("queue not released after denial", err)
	}
	if d.shared.enqueue(dapMessage{"seq": 1, "command": "evaluate", "arguments": strings.Repeat("x", maxDAPFrame)}) {
		t.Fatal("retained an oversized frame")
	}
}

func TestConsoleEvaluationFraming(t *testing.T) {
	for _, expression := range []string{
		"gift", "diff", "session$format", "1+2", "/print 矩阵",
		"1 + 2 # for later", "'if'", "/print '{'", "function(x) { if (x) x }",
		"base::evalq(function(n) { n }, NULL, NULL)(42)",
	} {
		if consoleEvaluation(expression) != expression {
			t.Fatalf("modified simple expression %q", expression)
		}
	}
	expression := "{x <- \"中文 # }\\n\"; x}"
	if got := consoleEvaluation("/print " + expression); !strings.HasPrefix(got, "/print base::evalq") || !strings.HasSuffix(got, fmt.Sprintf("(%q)", expression)) {
		t.Fatal("print modifier or expression lost")
	}
}
