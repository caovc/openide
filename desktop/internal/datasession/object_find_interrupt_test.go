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

func TestObjectFindInterruptScope(t *testing.T) {
	req := Request{Op: "objectFind", Name: "cache", Query: "needle", Silent: true, FindToken: 42, ObjectPath: []int{1}, ObjectMembers: []string{"$items"}}
	sas := interruptClient(t, &integrations.SAS)
	if !req.interruptible() || sas.PrepareInterrupt(&req) != nil {
		t.Fatal("only an R tree search should own this interrupt")
	}
	for _, change := range []func(*Request){
		func(r *Request) { r.Op = "children" },
		func(r *Request) { r.Name = "" },
		func(r *Request) { r.Query = "" },
		func(r *Request) { r.FindToken = 0 },
		func(r *Request) { r.Silent = false },
		func(r *Request) { r.Code = "42" },
		func(r *Request) { r.AgentCall = "agent" },
		func(r *Request) { r.FlowStep = "step" },
		func(r *Request) { r.PreviewID = "result" },
	} {
		other := req
		change(&other)
		if other.interruptible() {
			t.Fatalf("unrelated request claimed the search handle: %+v", other)
		}
	}
}

func TestArkObjectFindInterrupt(t *testing.T) {
	testObjectFindInterrupt(t, interruptArkClient(t))
}

func TestSessionRObjectFindInterrupt(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("OPENIDE_TEST_R=1 exercises local Rscript on Linux and macOS")
	}
	testObjectFindInterrupt(t, interruptClient(t, &integrations.R))
}

func testObjectFindInterrupt(t *testing.T, c *Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	setup := Request{Op: "execute", Code: `original.pid <- Sys.getpid()
cache <- list(values = rep(list(101L), 100000L), sample = list(needle = 42L))`}
	if out, err := c.Do(ctx, setup); err != nil || !out.OK {
		t.Fatalf("setup: %v %s", err, out.Error)
	}
	for _, recursive := range []bool{false, true} {
		req := Request{Op: "objectFind", Name: "cache", Query: "absent", ObjectPath: []int{1},
			FindToken: 42, Silent: true, Recursive: recursive}
		handle := c.PrepareInterrupt(&req)
		if handle == nil {
			t.Fatal("search has no handle")
		}
		// Request before R is ready. The desktop must wait for this scan's marker.
		sent := make(chan error, 1)
		go func() { sent <- handle.Send(ctx) }()
		reply, err := c.Do(ctx, req)
		if sendErr := <-sent; sendErr != nil || err != nil || reply.OK || !reply.Interrupted || reply.ObjectFind != nil {
			t.Fatalf("recursive=%v send=%v read=%v ok=%v interrupted=%v error=%s", recursive, sendErr, err, reply.OK, reply.Interrupted, reply.Error)
		}
		if req.TakeInterrupt() != handle || handle.Send(ctx) != nil {
			t.Fatal("completed read retained its handle")
		}
		req.Query, req.ObjectPath, req.FindToken = "needle", []int{2}, 43
		c.PrepareInterrupt(&req)
		if retry, err := c.Do(ctx, req); err != nil || !retry.OK || retry.ObjectFind == nil || retry.ObjectFind.Matched != 1 {
			t.Fatalf("replacement search: %v %s", err, retry.Error)
		}
		check := Request{Op: "execute", Code: `stopifnot(original.pid == Sys.getpid(), cache$sample$needle == 42L); cat("ready")`}
		if result, err := c.Do(ctx, check); err != nil || !result.OK || strings.TrimSpace(result.Output) != "ready" {
			t.Fatalf("session after interrupt: %v %s", err, result.Error)
		}
	}
}
