package datasession

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func interruptClient(t *testing.T, provider *integrations.Provider) *Client {
	t.Helper()
	c := New(t.Context(), provider, t.TempDir())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.Wait(ctx); err != nil {
			t.Errorf("session shutdown: %v", err)
		}
	})
	return c
}

func TestInterruptScope(t *testing.T) {
	c := interruptClient(t, &integrations.R)
	sas := interruptClient(t, &integrations.SAS)
	if c.PrepareInterrupt(&Request{Op: "loadAll", Load: true}) != nil || (Request{Op: "loadAll"}).interruptible() {
		t.Fatal("package discovery or legacy launcher offered package interrupts")
	}
	if c.PrepareInterrupt(&Request{Op: "start"}) != nil || sas.PrepareInterrupt(&Request{Op: "execute"}) != nil {
		t.Fatal("only R code execution may be interrupted")
	}
	req := Request{Op: "execute"}
	pending := c.PrepareInterrupt(&req)
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		if pending != nil {
			t.Fatal("unsupported platform offered SIGINT")
		}
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if pending == nil {
		t.Fatal("missing interrupt handle")
	}
	pending.arm(os.Getpid())
	if err := pending.Send(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unexpected process accepted: %v", err)
	}
	pending.finish()
	if err := pending.Send(ctx); err != nil {
		t.Fatalf("a completed handle should be inert: %v", err)
	}
	early := c.PrepareInterrupt(&req)
	c.Close()
	if err := early.Send(ctx); err != nil || c.PrepareInterrupt(&req) != nil {
		t.Fatalf("closed session retained its pending interrupt: %v", err)
	}
}

// Wait for an observable side effect of the command, so the signal exercises
// execution and its output sinks, independent of R's startup time.
func TestSessionRInterrupt(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("OPENIDE_TEST_R=1 exercises a real local R process on Linux and macOS")
	}
	c := interruptClient(t, &integrations.R)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	first := Request{Op: "execute", Code: "demo <- iris; original.pid <- Sys.getpid()"}
	stale := c.PrepareInterrupt(&first)
	if reply, err := c.Do(ctx, first); err != nil || !reply.OK {
		t.Fatalf("initial evaluation failed: %v %s", err, reply.Error)
	}
	req := Request{Op: "execute", Code: `cat("before"); message("diagnostic"); invisible(file.create("sleeping")); Sys.sleep(15); demo <- NULL`}
	current := c.PrepareInterrupt(&req)
	type result struct {
		reply Response
		err   error
	}
	completed := make(chan result, 1)
	go func() {
		reply, err := c.Do(ctx, req)
		completed <- result{reply, err}
	}()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(filepath.Join(c.root, "sleeping")); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		select {
		case <-ticker.C:
		case got := <-completed:
			t.Fatalf("R exited before entering the command: %v %s", got.err, got.reply.Error)
		case <-ctx.Done():
			t.Fatal("R never reached Sys.sleep")
		}
	}
	for _, handle := range []*Interrupt{stale, current, current} {
		if err := handle.Send(ctx); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case got := <-completed:
		r := got.reply
		if got.err != nil || r.OK || !r.Interrupted || !strings.Contains(r.Output, "before") || !strings.Contains(r.Log, "diagnostic") || len(r.Objects) < 2 {
			t.Fatalf("interrupted response: %v %+v", got.err, r)
		}
	case <-ctx.Done():
		t.Fatal("SIGINT did not return control")
	}
	// Simulate SIGINT racing a completed response, even later than the
	// host allows. It must not tear the frame or cancel the next command.
	if err := c.process.Interrupt(); err != nil {
		t.Fatal(err)
	}
	check := Request{Op: "execute", Code: `stopifnot(original.pid == Sys.getpid(), sink.number() == 1L); message("next"); print(nrow(demo))`}
	c.PrepareInterrupt(&check)
	if r, err := c.Do(ctx, check); err != nil || !r.OK || r.Interrupted || !strings.Contains(r.Output, "[1] 150") || !strings.Contains(r.Log, "next") {
		t.Fatalf("lost R state after interrupt: %v %+v", err, r)
	}
}

func TestSessionRInterruptOnStartup(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("OPENIDE_TEST_R=1 exercises the startup handshake on Linux and macOS")
	}
	c := interruptClient(t, &integrations.R)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req := Request{Op: "execute", Code: "Sys.sleep(15)"}
	handle := c.PrepareInterrupt(&req)
	sent := make(chan error, 1)
	go func() { sent <- handle.Send(ctx) }()
	reply, err := c.Do(ctx, req)
	select {
	case signalErr := <-sent:
		if signalErr != nil || err != nil || !reply.Interrupted {
			t.Fatalf("early interrupt signaled the wrong phase: %v %v %+v", signalErr, err, reply)
		}
	case <-ctx.Done():
		t.Fatal("interrupt was lost during startup")
	}
	if reply, err := c.Do(ctx, Request{Op: "execute", Code: "print(1+1)"}); err != nil || !reply.OK || !strings.Contains(reply.Output, "[1] 2") {
		t.Fatalf("session unusable after early interrupt: %v %+v", err, reply)
	}
}
