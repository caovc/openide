package datasession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
)

func TestArkDebugInputQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newArkDebug(t.Context())
		var out bytes.Buffer
		done := make(chan struct{})
		go func() {
			defer close(done)
			var dst [1024]byte
			for {
				n := s.readInput(dst[:])
				if n == 0 {
					return
				}
				out.Write(dst[:n])
			}
		}()
		synctest.Wait() // empty queue
		const group = "内容\n"
		page := bytes.Repeat([]byte(group), 15000)
		for range 4 {
			p := bytes.Clone(page)
			if n, err := s.Write(p); err != nil || n != len(p) {
				t.Fatalf("enqueue: %d, %v", n, err)
			}
			clear(p)
		}
		_ = s.Close()
		_ = s.Close()
		<-done
		if !bytes.Equal(out.Bytes(), bytes.Repeat(page, 4)) {
			t.Fatal("closing the queue lost pending data or retained the caller's buffer")
		}
		if _, err := s.Write(page); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal("late write", err)
		}
	})
}

func TestArkDebugCanceledInput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := newArkDebug(ctx)
	defer s.Close()
	first := bytes.Repeat([]byte("x"), 192<<10)
	if _, err := s.Write(first); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Write([]byte("pending evaluation")); err != nil {
		t.Fatal(err)
	}
	var chunk [64 << 10]byte
	if n := s.readInput(chunk[:]); n != len(chunk) {
		t.Fatal("expected a partial first write")
	}
	// No AfterFunc is installed in this unit test. This also covers the
	// interval before its callback has had a chance to acquire the lock.
	cancel()
	if _, err := s.Write([]byte("late")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("accepted input after cancellation", err)
	}
	_ = s.Close()
	if n := s.readInput(chunk[:]); n != 0 || s.input.Len() != 0 {
		t.Fatal("Stop released a pending evaluation")
	}
}

func TestArkDebugInputLimit(t *testing.T) {
	s := newArkDebug(t.Context())
	defer s.Close()
	// No reader. Even the write that exceeds the budget must return.
	data := make([]byte, maxFrame)
	if n, err := s.Write(data); err != nil || n != len(data) {
		t.Fatal("at limit", n, err)
	}
	if n, err := s.Write([]byte("x")); !errors.Is(err, ErrArkDebugQueueFull) || n != 0 {
		t.Fatal("accepted a partial message", n, err)
	}
	s.closeInput(true)
	if n := s.readInput(data); n != 0 {
		t.Fatal("sent stale input after receipt")
	}
}

// An initialized event can make Core write every saved breakpoint before
// returning to read the first reply. Simulate that callback on real pipes.
func testArkDebugBreakpointBurst(t *testing.T, ctx context.Context, c *Client, adapter, file string) {
	t.Helper()
	const files = 120
	const lines = 80
	points := make([]map[string]int, lines)
	for i := range points {
		points[i] = map[string]int{"line": i + 1}
	}
	var initial, burst, output bytes.Buffer
	seq := 0
	request := func(dst *bytes.Buffer, command string, args map[string]any) {
		t.Helper()
		seq++
		msg, err := json.Marshal(map[string]any{"seq": seq, "type": "request", "command": command, "arguments": args})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(dst, "Content-Length: %d\r\n\r\n%s", len(msg), msg)
	}
	request(&initial, "initialize", map[string]any{"adapterID": "r", "pathFormat": "path"})
	request(&initial, "launch", map[string]any{"program": file})
	for i := range files {
		path := filepath.Join(filepath.Dir(file), fmt.Sprintf("breakpoints-%03d.R", i))
		if err := os.WriteFile(path, bytes.Repeat([]byte("item <- 1L\n"), lines), 0600); err != nil {
			t.Fatal(err)
		}
		request(&burst, "setBreakpoints", map[string]any{"source": map[string]string{"path": path}, "breakpoints": points})
	}
	request(&burst, "configurationDone", map[string]any{})
	if err := os.WriteFile(file, []byte("burst_result <- secret_1 + 12L\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ready := make(chan *ArkDebug, 1)
	var sendErr error
	sent := false
	stream, err := c.OpenArkDebug(ctx, adapter, func(b []byte) {
		output.Write(b)
		if !sent && bytes.Contains(output.Bytes(), []byte(`"event":"initialized"`)) {
			sent = true
			_, sendErr = (<-ready).Write(burst.Bytes())
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	ready <- stream
	if _, err := stream.Write(initial.Bytes()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stream.done:
		if err := stream.Wait(); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if count := bytes.Count(output.Bytes(), []byte(`"command":"setBreakpoints"`)); sendErr != nil || count != files {
		t.Fatalf("sent=%v, send error=%v, received %d of %d breakpoint replies", sent, sendErr, count, files)
	}
}
