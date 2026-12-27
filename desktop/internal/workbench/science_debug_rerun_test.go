package workbench

import (
	"context"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestDebugRRerunReservation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := &p.debug
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.rStarted = client, true
	launches := 0
	d.rerun = func() {
		if d.preparing || s.debugRerun != nil || s.busy {
			t.Fatal("the old reservation was not consumed first")
		}
		launches++
	}
	reserve := func() *debugSession {
		d.generation++
		owner := &debugSession{generation: d.generation, rerunConsole: true, console: &scienceDebugConsole{
			client: client, generation: s.rGeneration, trust: p.trust.revision,
		}}
		d.preparing, s.debugRerun = true, owner
		return owner
	}
	req := datasession.Request{Op: "objects", Silent: true, AfterDebug: true}
	ok := datasession.Response{OK: true}
	stale := reserve()
	owner := reserve()
	a.rerunDebug(p)
	a.finishDebugRerun(p, stale, req, ok, nil)
	if launches != 0 || s.debugRerun != owner || !d.preparing {
		t.Fatal("a repeated press or delayed reply consumed the next launch")
	}
	s.panels.objects.environment = "package:stats"
	s.busy = true
	a.finishDebugRerun(p, owner, req, ok, nil)
	if launches != 0 || s.debugRerun != owner || !d.preparing {
		t.Fatal("Rerun did not wait for the selected package")
	}
	s.busy = false
	tree := datasession.Request{Op: "environment", Silent: true, Environment: "package:stats"}
	reply := datasession.Response{OK: true, Environment: "package:stats", EnvironmentObjects: []datasession.Object{}}
	a.finishDebugRerun(p, owner, tree, reply, nil)
	a.finishDebugRerun(p, owner, tree, reply, nil)
	if launches != 1 || d.preparing || s.debugRerun != nil {
		t.Fatal("the selected package reply must release only one restart")
	}
	s.panels.objects.environment = ""
	for _, reason := range []string{"trust", "debug generation", "console generation", "failure", "cancelled", "interrupt", "ordinary read", "environment mismatch", "session switch"} {
		owner = reserve()
		request, result := req, ok
		var err error
		switch reason {
		case "trust":
			p.trust.revision++
		case "debug generation":
			d.generation++
		case "console generation":
			s.rGeneration++
		case "failure":
			result.OK = false
		case "cancelled":
			err = context.Canceled
		case "interrupt":
			result.Interrupted = true
		case "ordinary read":
			request.AfterDebug = false
		case "environment mismatch":
			request = tree
		case "session switch":
			s.busy = true
			if !a.addScienceRSession(p, "") || d.preparing || s.debugRerun != nil {
				t.Fatal("a parked catalog retained its launch reservation")
			}
		}
		a.finishDebugRerun(p, owner, request, result, err)
		if launches != 1 || d.preparing || s.debugRerun != nil {
			t.Fatalf("%s did not cancel the pending restart", reason)
		}
	}
}
