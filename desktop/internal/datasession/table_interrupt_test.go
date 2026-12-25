package datasession

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/integrations"
)

func TestTableInterruptScope(t *testing.T) {
	manual := Request{Op: "table", Name: "scores", Refresh: true}
	auto := Request{Op: "refreshTable", Name: "scores", StableOnly: true, Refresh: true, Silent: true}
	sas := interruptClient(t, &integrations.SAS)
	for _, req := range []Request{manual, auto} {
		if !req.interruptible() || sas.PrepareInterrupt(&req) != nil {
			t.Fatalf("wrong provider scope for %s", req.Op)
		}
		for _, change := range []func(*Request){
			func(r *Request) { r.Name = "" },
			func(r *Request) { r.PreviewID = "pinned" },
			func(r *Request) { r.AgentCall = "agent" },
			func(r *Request) { r.Environment = "package:datasets" },
			func(r *Request) { r.ObjectPath = []int{1} },
			func(r *Request) { r.ExportWindow = true },
			func(r *Request) { r.ExportStart = true },
			func(r *Request) { r.ScrollRows = true },
		} {
			other := req
			change(&other)
			if other.interruptible() {
				t.Fatalf("background or indirect read took an interrupt handle: %+v", other)
			}
		}
	}
	manual.Silent, auto.StableOnly = true, false
	if manual.interruptible() || auto.interruptible() {
		t.Fatal("only foreground reads and guarded refreshes may interrupt a table request")
	}
}

func TestSessionRTableInterrupt(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("OPENIDE_TEST_R=1 exercises a real local R process on Linux and macOS")
	}
	testTableInterrupt(t, interruptClient(t, &integrations.R))
}

func TestArkTableInterrupt(t *testing.T) {
	testTableInterrupt(t, interruptArkClient(t))
}

func interruptArkClient(t *testing.T) *Client {
	t.Helper()
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("OPENIDE_TEST_ARK_ADAPTER exercises interruptible R reads")
	}
	c := NewWithArk(t.Context(), t.TempDir(), "", func(ctx context.Context) (string, error) {
		return adapter, ctx.Err()
	})
	t.Cleanup(func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.Wait(shutdown); err != nil {
			t.Errorf("Ark shutdown: %v", err)
		}
	})
	return c
}

func testTableInterrupt(t *testing.T, c *Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	setup := Request{Op: "execute", Code: `original.pid <- Sys.getpid()
scores <- data.frame(id=seq_len(250000L), value=seq_len(250000L)/3, weight=seq_len(250000L)/7)`}
	if reply, err := c.Do(ctx, setup); err != nil || !reply.OK {
		t.Fatalf("setup failed: %v %s", err, reply.Error)
	}
	for _, op := range []string{"table", "refreshTable"} {
		observe := c.ark != nil && op == "table"
		if observe {
			setup := Request{Op: "execute", Code: `hits <- 0L; invisible(addTaskCallback(function(...) {hits <<- hits + 1L; TRUE}, name="table-check"))`}
			if reply, err := c.Do(ctx, setup); err != nil || !reply.OK {
				t.Fatalf("callback setup: %v %s", err, reply.Error)
			}
		}
		req := Request{Op: op, Name: "scores", Refresh: true, StableOnly: op == "refreshTable",
			Query: "no match", Limit: 20, ColumnLimit: 3}
		handle := c.PrepareInterrupt(&req)
		if handle == nil {
			t.Fatalf("%s did not arm an interrupt", op)
		}
		// Queue the click before submission. Send waits for the matching
		// readiness frame, independently of startup time or scheduler speed.
		sent := make(chan error, 1)
		go func() { sent <- handle.Send(ctx) }()
		reply, err := c.Do(ctx, req)
		if sendErr := <-sent; sendErr != nil || err != nil || reply.OK || !reply.Interrupted || reply.Table != nil {
			t.Fatalf("%s interruption: armed=%v sent=%v id=%d send=%v read=%v ok=%v interrupted=%v error=%s", op, handle.armed, handle.sent, handle.requestID, sendErr, err, reply.OK, reply.Interrupted, reply.Error)
		}
		if err := handle.Send(ctx); err != nil {
			t.Fatal(err)
		}
		if observe {
			// Only the registration and the table evaluation should run the callback.
			probe := Request{Op: "execute", Code: `invisible(removeTaskCallback("table-check")); cat(hits)`}
			if next, err := c.Do(ctx, probe); err != nil || !next.OK || strings.TrimSpace(next.Output) != "2" {
				t.Fatalf("confirmed read fired extra callbacks: %v %q %s", err, next.Output, next.Error)
			}
		}
		check := Request{Op: "execute", Code: `stopifnot(original.pid == Sys.getpid(), nrow(scores) == 250000L); cat("ready")`}
		if next, err := c.Do(ctx, check); err != nil || !next.OK || !strings.Contains(next.Output, "ready") {
			t.Fatalf("%s interruption reached the next command: %v %s", op, err, next.Error)
		}
		req.Query = ""
		c.PrepareInterrupt(&req)
		if next, err := c.Do(ctx, req); err != nil || !next.OK || next.Table == nil || next.Table.Total != 250000 || len(next.Table.Rows) != 20 {
			t.Fatalf("%s retry did not read the full table: %v %s", op, err, next.Error)
		}
		files, err := os.ReadDir(c.dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasPrefix(file.Name(), "reading-") && strings.HasSuffix(file.Name(), ".ready") {
				t.Fatalf("completed read left a stale interrupt marker %q", file.Name())
			}
		}
	}
}
