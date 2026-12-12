package datasession

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func TestSessionValidation(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "plot.png")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, reply := range []Response{
		{Widget: outside}, {Plots: []string{outside}},
		{Table: &Table{Total: 1, Rows: [][]*string{{nil}}}},
		{Table: &Table{Offset: -1}},
		{Table: &Table{Total: 4, SourceTotal: new(3)}},
		{Table: &Table{TotalColumns: 1, Columns: []Column{{}, {}}}},
	} {
		if validate(dir, &reply) == nil {
			t.Fatal("invalid response accepted")
		}
	}
	path := filepath.Join(dir, "plot.png")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := validate(dir, &Response{Plots: []string{path}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.png")); err == nil {
		if validate(dir, &Response{Plots: []string{filepath.Join(dir, "link.png")}}) == nil {
			t.Fatal("followed symlink outside session")
		}
	}
}

func TestSessionTransport(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the bundled service with a local R installation")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	c := New(ctx, &integrations.R, t.TempDir())
	defer c.Close()
	do := func(req Request) Response {
		t.Helper()
		reply, err := c.Do(ctx, req)
		if err != nil || !reply.OK {
			t.Fatalf("%s: %v %+v", req.Op, err, reply)
		}
		return reply
	}
	r := do(Request{Op: "execute", Code: "d <- data.frame(x=c(3, NA, 2)); print(nrow(d)); plot(1:3)"})
	if len(r.Objects) != 1 || len(r.Plots) != 1 || !strings.Contains(r.Output, "[1] 3") {
		t.Fatalf("%+v", r)
	}
	page := do(Request{Op: "table", Name: "d", SortColumn: 1}).Table
	if page == nil || len(page.Rows) != 3 || page.Rows[0][0] == nil || *page.Rows[0][0] != "2" || page.Rows[2][0] != nil {
		t.Fatalf("%+v", page)
	}
	if reply, err := c.Do(ctx, Request{Op: "execute", Code: "stop('sample')"}); err != nil || reply.OK || !strings.Contains(reply.Error, "sample") {
		t.Fatalf("%+v %v", reply, err)
	}
	raw := do(Request{Op: "execute", Code: `sink(); cat('{"id":99,"progress":10}\n'); cat("partial")`})
	if !strings.Contains(raw.Log, "progress") || !strings.Contains(raw.Log, "partial") {
		t.Fatalf("lost raw output: %+v", raw)
	}
	agent := do(Request{Op: "execute", AgentCall: "approved", Code: `message("owned"); sink(); cat("unframed output")`})
	if strings.Contains(agent.Log, "unframed") || !strings.Contains(agent.Log, "owned") || !strings.Contains(agent.Diagnostics, "unframed output") {
		t.Fatalf("mixed asynchronous output with the approved response: %+v", agent)
	}
	if len(do(Request{Op: "objects"}).Objects) == 0 {
		t.Fatal("lost workspace after unsolicited JSON")
	}
	c.Close()
	select {
	case <-c.done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := os.Stat(c.dir); !os.IsNotExist(err) {
		t.Fatalf("session storage leaked: %v", err)
	}
	if _, err := c.Do(ctx, Request{Op: "objects"}); err == nil {
		t.Fatal("closed session respawned")
	}
}

func TestSessionWaitBeforeStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for _, started := range []bool{false, true} {
		c := New(ctx, &integrations.Provider{Executable: "openide-absent-runtime-for-test"}, t.TempDir())
		if started {
			if _, err := c.Do(ctx, Request{Op: "start"}); err == nil {
				t.Fatal("unexpected successful launch")
			}
		}
		if err := c.Wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionWaitInterruptedProcess(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the bundled service with a local R installation")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	c := New(ctx, &integrations.R, t.TempDir())
	defer c.Close()
	if _, err := c.Do(ctx, Request{Op: "start"}); err != nil {
		t.Fatal(err)
	}
	interrupted, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stop()
	if _, err := c.Do(interrupted, Request{Op: "execute", Code: "Sys.sleep(60)"}); err == nil {
		t.Fatal("expected cancellation")
	}
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.dir); !os.IsNotExist(err) {
		t.Fatal("session files survived shutdown")
	}
}

// A clean interpreter exit between UI requests is still the end of its
// artifact lifetime. No further Do call should be needed to revoke access.
func TestSessionArtifactsExpireWithR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the R process")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	c := New(ctx, &integrations.R, t.TempDir())
	defer c.Close()
	artifacts := c.ArtifactContext()
	reply, err := c.Do(ctx, Request{Op: "stop"})
	if err != nil || !reply.OK {
		t.Fatalf("stop interpreter through its protocol: %v %s", err, reply.Error)
	}
	select {
	case <-artifacts.Done():
		if ctx.Err() != nil {
			t.Fatal("preview lasted until project shutdown")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("interpreter exited but browser previews remain active")
	}
	if err := c.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

// Release the child only after Do has returned. Its final diagnostic must
// arrive on an idle pipe, never in the scanner buffer with the start frame.
func TestSessionIdleExitWithTrailingOutput(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the R process")
	}
	provider := integrations.R
	provider.Script = `
input <- file("stdin", "r")
invisible(readLines(input, n = 1L))
cat(Sys.getenv("OPENIDE_REPLY_PREFIX"), '{"id":1,"ok":true}\n', sep = "")
flush(stdout())
invisible(readLines(input, n = 1L))
cat("idle diagnostic without a newline")
flush(stdout())
quit(save = "no", status = 7L)
`
	c := interruptClient(t, &provider)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if r, err := c.Do(ctx, Request{Op: "start"}); err != nil || !r.OK {
		t.Fatalf("starting idle interpreter: %v %+v", err, r)
	}
	artifacts := c.ArtifactContext()
	if _, err := c.in.WriteString("exit\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-artifacts.Done():
	case <-time.After(4 * time.Second):
		t.Fatal("unread idle output kept the preview active after R exited")
	}
	select {
	case <-c.done:
	case <-ctx.Done():
		t.Fatal("session never finished draining idle output")
	}
	if _, err := os.Stat(c.dir); !os.IsNotExist(err) {
		t.Fatalf("idle session directory survived cleanup: %v", err)
	}
}
