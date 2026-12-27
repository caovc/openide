package datasession

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestArkDebugFrames(t *testing.T) {
	const tag = "OpenIDE-tag:"
	sample := bytes.Repeat([]byte("窗口\n"), 50000)
	var buf bytes.Buffer
	c := Client{prefix: tag}
	c.out = bufio.NewScanner(&buf)
	c.out.Buffer(nil, maxFrame)
	enc := json.NewEncoder(&buf)
	ok := true
	buf.WriteString("unrelated output\n")
	for part := sample; len(part) > 0; {
		n := min(64<<10, len(part))
		buf.WriteString(tag)
		if err := enc.Encode(arkDebugFrame{ID: 7, Debug: part[:n]}); err != nil {
			t.Fatal(err)
		}
		part = part[n:]
	}
	buf.WriteString(tag)
	if err := enc.Encode(arkDebugFrame{ID: 7, OK: &ok}); err != nil {
		t.Fatal(err)
	}
	var received bytes.Buffer
	ack, err := c.readArkDebug(7, func(b []byte) { received.Write(b) })
	if err != nil || !ack || !bytes.Equal(received.Bytes(), sample) {
		t.Fatalf("roundtrip: %v %v %d", ack, err, received.Len())
	}
	for _, line := range []string{`{"id":8,"ok":true}`, `{"id":7,"debug":"MQ==","ok":true}`, `{"id":7,"op":"arkDebugInput","debug":"eA=="}`, `{"id":7}`, `{"id":7,"debug":"."}`, strings.Repeat("x", 97<<10)} {
		c.out = bufio.NewScanner(strings.NewReader(tag + line + "\n"))
		c.out.Buffer(nil, maxFrame)
		if _, err := c.readArkDebug(7, func([]byte) { t.Fatal("unexpected debug output") }); err == nil {
			t.Fatal("accepted invalid message")
		}
	}
}

func TestArkDebugConsole(t *testing.T) {
	path := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if path == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER to an Ark adapter with console debugging")
	}
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 80*time.Second)
	defer cancel()
	c := NewWithArk(ctx, root, "", func(context.Context) (string, error) { return path, nil })
	t.Cleanup(func() {
		closed, stop := context.WithTimeout(context.Background(), 8*time.Second)
		defer stop()
		if err := c.Wait(closed); err != nil {
			t.Errorf("closing Ark: %v", err)
		}
	})
	if _, err := c.OpenArkDebug(ctx, path, func([]byte) {}); !errors.Is(err, ErrUnavailable) {
		t.Fatal("debug implicitly started a session")
	}
	execute := func(code string) string {
		t.Helper()
		response, err := c.Do(ctx, Request{Op: "execute", Code: code})
		if err != nil || !response.OK {
			t.Fatalf("execute: %v %s", err, response.Error)
		}
		return strings.TrimSpace(response.Output)
	}
	execute("secret_1 <- 41L")
	pid := execute("cat(Sys.getpid())")
	if pid == "" {
		t.Fatal("missing PID")
	}
	if _, err := c.OpenArkDebug(ctx, filepath.Join(root, "other"), func([]byte) {}); !errors.Is(err, ErrUnavailable) {
		t.Fatal("unrelated executable was accepted")
	}
	for _, op := range []string{"arkDebug", "arkDebugInput", "arkDebugEnd"} {
		if _, err := c.Do(ctx, Request{Op: op}); !errors.Is(err, ErrUnavailable) {
			t.Fatal("unreserved command accepted", op)
		}
	}
	file := filepath.Join(root, "分析 file.R")
	for _, action := range []string{"continue", "cancel", "close", "terminate", "complete"} {
		t.Run(action, func(t *testing.T) {
			debugCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			script := "answer <- 0L\nfun <- function(){\n x <- secret_1+1L\n answer <<- x\n}\nfun()\n"
			if err := os.WriteFile(file, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			stopped := make(chan bool, 1)
			var output bytes.Buffer
			stream, err := c.OpenArkDebug(debugCtx, path, func(b []byte) {
				output.Write(b)
				if bytes.Contains(output.Bytes(), []byte(`"event":"stopped"`)) {
					select {
					case stopped <- true:
					default:
					}
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			if _, err := c.OpenArkDebug(debugCtx, path, func([]byte) {}); !errors.Is(err, ErrArkDebugBusy) {
				t.Fatal("the debugger must be exclusive")
			}
			if _, err := c.Do(ctx, Request{Op: "execute", Code: "secret_1 <- 0", AgentCall: "execute"}); !errors.Is(err, ErrArkDebugBusy) {
				t.Fatal("a second sender entered the kernel")
			}
			seq := 0
			request := func(command string, args map[string]any) {
				t.Helper()
				seq++
				msg, err := json.Marshal(map[string]any{"seq": seq, "type": "request", "command": command, "arguments": args})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fmt.Fprintf(stream, "Content-Length: %d\r\n\r\n%s", len(msg), msg); err != nil {
					t.Fatal(err)
				}
			}
			request("initialize", map[string]any{"adapterID": "r", "pathFormat": "path", "extra": strings.Repeat("长", 64000)})
			request("launch", map[string]any{"program": file})
			if action != "complete" {
				request("setBreakpoints", map[string]any{"source": map[string]string{"path": file}, "breakpoints": []map[string]int{{"line": 4}}})
			}
			request("configurationDone", map[string]any{})
			if action != "complete" {
				select {
				case <-stopped:
				case <-stream.done:
					t.Fatalf("stopped too early: %v %.1000s", stream.Wait(), output.String())
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			switch action {
			case "continue", "terminate":
				request(action, map[string]any{"threadId": 1})
			case "cancel":
				cancel()
			case "close":
				_ = stream.Close()
			}
			select {
			case <-stream.done:
				if err := stream.Wait(); err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if _, err := stream.Write([]byte("late")); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal("late write was accepted", err)
			}
			want := 0
			if action == "complete" || action == "continue" {
				want = 42
			}
			if got := execute("cat(Sys.getpid(),secret_1,answer)"); got != fmt.Sprintf("%s 41 %d", pid, want) {
				t.Fatalf("console after %s: %q", action, got)
			}
		})
	}
	t.Run("breakpoint burst", func(t *testing.T) {
		testArkDebugBreakpointBurst(t, ctx, c, path, file)
	})
	if !t.Failed() {
		if got := execute("cat(Sys.getpid(),burst_result)"); got != pid+" 53" {
			t.Fatalf("wrong console after breakpoint batch: %q", got)
		}
	}
}

func TestArkDebugBrokenReceipt(t *testing.T) {
	for _, scenario := range []string{"negative", "missing", "cancel"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "adapter")
			if err := os.WriteFile(path, []byte("adapter"), 0600); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			commands, err := os.CreateTemp(root, "commands")
			if err != nil {
				t.Fatal(err)
			}
			defer commands.Close()
			synctest.Test(t, func(t *testing.T) {
				c := NewWithArk(t.Context(), root, "", nil)
				defer c.Close()
				reader, writer := io.Pipe()
				defer writer.Close()
				c.in, c.reader, c.out = commands, reader, bufio.NewScanner(reader)
				c.prefix, c.dir, c.ark.adapter = "TAG:", root, info
				c.ark.ready.Store(true)
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				stream, err := c.OpenArkDebug(ctx, path, func([]byte) {})
				if err != nil {
					t.Fatal(err)
				}
				defer stream.Close()
				// An idle breakpoint itself has no timeout. Only a request to
				// release the debugger starts the receipt deadline.
				<-time.After(2 * time.Minute)
				req := Request{Op: "execute", Code: "1"}
				handle := c.PrepareInterrupt(&req)
				if _, err = c.Do(ctx, req); !errors.Is(err, ErrArkDebugBusy) || handle == nil || !handle.finished {
					t.Fatal("busy request still armed", err)
				}
				switch scenario {
				case "missing":
					_ = stream.Close()
				case "cancel":
					stop()
				case "negative":
					if _, err := io.WriteString(writer, "TAG:{\"id\":1,\"ok\":false}\n"); err != nil {
						t.Fatal(err)
					}
				}
				select {
				case <-stream.done:
				case <-time.After(40 * time.Second):
					t.Fatal("lost cleanup receipt blocked debugger release")
				}
				if !errors.Is(stream.Wait(), ErrArkDebugFailed) || !c.ArkDebugFailed() {
					t.Fatal("no recovery state", stream.Wait())
				}
				if scenario == "negative" {
					if c.ctx.Err() != nil {
						t.Fatal("failed detach should leave restart under user control")
					}
					if _, err := c.Do(t.Context(), Request{Op: "objects"}); !errors.Is(err, ErrArkDebugFailed) {
						t.Fatal(err)
					}
					if _, err := c.OpenArkDebug(t.Context(), path, func([]byte) {}); !errors.Is(err, ErrArkDebugFailed) {
						t.Fatal(err)
					}
				} else if c.ctx.Err() == nil {
					t.Fatal("lost transport still accepts commands")
				}
			})
		})
	}
}

func TestArkDebugAdapterIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "adapter")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !sameArkAdapter(info, path) {
		t.Fatal("original not recognized")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	if sameArkAdapter(info, path) {
		t.Fatal("a newly installed adapter authorized an old process")
	}
}
