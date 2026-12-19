package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugWatchRepliesFollowTheEntry(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 41, Name: "caller"}}
	add := func(expression string) core.DebugInspectRequest {
		t.Helper()
		d.watch.input = expression
		a.addDebugWatch(p)
		return k.request(t, h, "evaluate")
	}
	answer := func(r core.DebugInspectRequest, value string) {
		deliverInspection(h, p, r, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: value}})
	}
	// A repeated expression can produce a different result on each evaluation.
	first := add("value()")
	second := add("value()")
	a.removeDebugWatch(p, 0)
	answer(first, "removed")
	if len(d.watch.entries) != 1 || d.watch.entries[0].value != "" {
		t.Fatal("deleting a watch assigned its result to the next identical expression")
	}
	answer(second, "retained")
	if d.watch.entries[0].value != "retained" {
		t.Fatal("the remaining watch lost its reply when it moved")
	}
	a.refreshDebugWatches(p)
	old := k.request(t, h, "evaluate")
	a.refreshDebugWatches(p)
	latest := k.request(t, h, "evaluate")
	answer(latest, "new")
	answer(old, "stale")
	if d.watch.entries[0].value != "new" || len(d.vars.pending) != 0 {
		t.Fatal("a late refresh replaced a newer result")
	}
}

func TestDebugWatchEditsCancelQueuedEvaluations(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 41, Name: "caller"}}
	s := d.activeSession()
	s.operationMu.Lock()
	d.watch.input = "removed()"
	a.addDebugWatch(p)
	d.watch.input = "old()"
	a.addDebugWatch(p)
	d.watch.beginEdit(1)
	a.removeDebugWatch(p, 0)
	d.watch.edit.SetText("kept()")
	a.commitDebugWatchEdit(p)
	s.operationMu.Unlock()
	request := k.request(t, h, "evaluate")
	if request.Expression != "kept()" || request.Context != "watch" || len(d.vars.pending) != 1 {
		t.Fatalf("obsolete watch work survived: %+v", request)
	}
	a.removeDebugWatch(p, 0)
	d.watch.input = "kept()"
	a.addDebugWatch(p)
	newRequest := k.request(t, h, "evaluate")
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: request.OperationID, Message: "obsolete failure",
	}}})
	if d.watch.entries[0].failure != "" || d.failure != "" {
		t.Fatal("a removed watch's failure reached its replacement")
	}
	deliverInspection(h, p, newRequest, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "42"}})
	if d.watch.entries[0].value != "42" || len(d.vars.pending) != 0 {
		t.Fatal("the replacement watch did not receive its own result")
	}
}
