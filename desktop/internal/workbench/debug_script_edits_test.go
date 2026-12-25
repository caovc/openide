package workbench

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

func TestDebugRScriptOpenedAfterLaunchDropsBindingsOnFirstEdit(t *testing.T) {
	h, p := pausedDebugSession(t)
	defer releaseLaunchedDebug(h, p)
	a, d := h.app, &p.debug
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	doc := openAgentContextFile(t, h, "late.R", "x <- 1\ny <- 2\n")
	path, line := doc.path, int64(1)
	d.breakpoints = map[string][]debugBreakpoint{path: {{line: line}}}
	a.sendDebugBreakpoints(p, path)
	h.settle()
	report := core.DebugBreakpoint{SourcePath: path, RequestedLine: &line, Verified: true}
	s.reportBreakpoint(p, &report)
	if s.sourceEdited(doc) || !s.bindings.reports[path][line].Verified {
		t.Fatal("a newly opened helper should show current bindings")
	}
	gate := &captureBreakpointCalls{Kernel: a.kernel, calls: make(chan debugCall, 4)}
	a.kernel = gate
	// Edit below the point so relocation has nothing to move.
	if !doc.view.ApplyEdit(editorview.Edit{StartLine: 1, EndLine: 1, Text: "# "}, true) {
		t.Fatal("edit refused")
	}
	if !s.sourceEdited(doc) || !s.sourcePathEdited(p, path) {
		t.Fatal("the helper still showed the original source location")
	}
	cleared := awaitValueWithin(t, h, 10*time.Second, gate.calls, "the first edit to clear stale bindings")
	if request := cleared.request("setBreakpoints"); request == nil || len(sentLines(request)) != 0 {
		t.Fatalf("old breakpoints survived the edit: %+v", cleared)
	}
	if !doc.view.ApplyEdit(editorview.Edit{Text: "# new line\n"}, true) {
		t.Fatal("second edit refused")
	}
	h.settle()
	if len(gate.calls) != 0 || len(d.breakpoints[path]) != 1 || d.breakpoints[path][0].line != 2 {
		t.Fatalf("the new line should be saved only for rerun: %+v", d.breakpoints[path])
	}
	line = 2
	s.reportBreakpoint(p, &report)
	if len(s.bindings.reports[path]) > 0 {
		t.Fatal("a late report restored a stale binding")
	}
	a.saveDocument(p, doc.id)
	h.settleUntil("save the edited helper", func() bool { return !doc.dirty() && !doc.saving })
	a.closeDocument(p, doc.id)
	h.settleUntil("close the helper", func() bool { return p.docs.byPath(path) == nil })
	if !s.sourcePathEdited(p, path) {
		t.Fatal("closing a saved tab revalidated old code")
	}
	a.openFile(p, path)
	h.settleUntil("reopen the helper", func() bool { return p.docs.byPath(path) != nil })
	reopened := p.docs.byPath(path)
	if reopened == nil || !s.sourceEdited(reopened) {
		t.Fatal("reopening an edited helper lost its stale location")
	}
	fresh := &debugSession{adapterID: integrations.R.DebugAdapterID}
	fresh.captureDebugScripts(p)
	if fresh.sourceEdited(reopened) {
		t.Fatal("a new launch inherited another session's source status")
	}
}

type recordedSourceBreakpoints struct {
	Kernel
	mu    sync.Mutex
	calls []sourceBreakpointCall
}

type sourceBreakpointCall struct {
	session, path string
	points        []core.DebugSourceBreakpoint
}

func (k *recordedSourceBreakpoints) SetDebugBreakpoints(_ context.Context, session, path string, points []core.DebugSourceBreakpoint) (core.DebugUpdate, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls = append(k.calls, sourceBreakpointCall{session, path, points})
	return core.DebugUpdate{State: "paused"}, nil
}

func TestDebugQueuedSourceBreakpointsKeepLatestSetPerSessionAndFile(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	file := openAgentContextFile(t, h, "late.R", "x <- 1\ny <- 2\n")
	other := filepath.Join(p.root, "caller.R")
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	s.created, s.startupDone = true, make(chan struct{})
	close(s.startupDone)
	child := &debugSession{id: "child", parent: s, ctx: p.ctx, generation: s.generation, created: true, startupDone: s.startupDone}
	d.addSession(child)
	defer d.removeSession(child)
	k := &recordedSourceBreakpoints{Kernel: a.kernel}
	a.kernel = k
	// Neither worker can reach Core until the entire sequence is queued.
	// The edit clears only the R session. Its earlier set must never run,
	// regardless of the order in which the workers acquire operationMu.
	s.operationMu.Lock()
	child.operationMu.Lock()
	a.toggleBreakpointAt(p, file.path, 1)
	a.toggleBreakpointAt(p, other, 2)
	edited := file.view.ApplyEdit(editorview.Edit{StartLine: 1, EndLine: 1, Text: "# "}, true)
	child.operationMu.Unlock()
	s.operationMu.Unlock()
	h.settle()
	if !edited || !s.sourceEdited(file) {
		t.Fatal("the edit did not invalidate the running script")
	}
	want := map[[2]string]int64{
		{s.id, file.path}: 0, {child.id, file.path}: 1,
		{s.id, other}: 2, {child.id, other}: 2,
	}
	for _, sent := range k.calls {
		key := [2]string{sent.session, sent.path}
		line, ok := want[key]
		if !ok || line == 0 && len(sent.points) != 0 || line != 0 && (len(sent.points) != 1 || sent.points[0].Line != line || !sent.points[0].Enabled) {
			t.Fatalf("stale or duplicate breakpoint update: %+v (all calls %+v)", sent, k.calls)
		}
		delete(want, key)
	}
	if len(want) > 0 {
		t.Fatalf("an unrelated breakpoint update was dropped: %v", want)
	}
}
