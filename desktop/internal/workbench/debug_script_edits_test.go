package workbench

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

func TestDebugRCleanScriptReopenRechecksContentsBeforeBinding(t *testing.T) {
	t.Run("tab", func(t *testing.T) { checkDebugRCleanScriptReopen(t, false) })
	t.Run("editable preview", func(t *testing.T) { checkDebugRCleanScriptReopen(t, true) })
}

func checkDebugRCleanScriptReopen(t *testing.T, preview bool) {
	t.Helper()
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	const source = "# résumé\nvalue <- 23\n"
	doc := openAgentContextFile(t, h, "main.R", source)
	path, line := doc.path, int64(2)
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	s.created, s.startupDone = true, make(chan struct{})
	close(s.startupDone)
	d.breakpoints = map[string][]debugBreakpoint{path: {{line: line}}}
	d.frames = []core.DebugStackFrame{{ID: 3, SourcePath: path, Line: line}}
	s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: path, RequestedLine: &line, Verified: true})
	k := &recordedSourceBreakpoints{Kernel: a.kernel}
	a.kernel = k
	reopen := func(text string) *document {
		t.Helper()
		a.removeDocument(p, doc)
		if p.docs.byPath(path) != nil {
			t.Fatal("the source did not close")
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if preview {
			// A writable diff or Problems view can reopen the document
			// before the editor asks for a tab.
			a.openTablessDocument(p, path)
			h.settleChain()
			tabless := p.docs.byPath(path)
			if tabless == nil || !tabless.tabless || s.bindings.scripts[path].closed != nil {
				t.Fatal("the editable preview skipped source verification")
			}
		}
		a.openFile(p, path)
		h.settleChain()
		next := p.docs.byPath(path)
		if next == nil || next.id == doc.id || next.tabless {
			t.Fatal("the file did not reopen in a new tab")
		}
		a.applyDebugGutter(p, next)
		return next
	}
	doc = reopen(source)
	if s.sourceEdited(doc) || !s.bindings.reports[path][line].Verified || doc.debugGutter.execution != 1 || len(k.calls) > 0 {
		t.Fatal("reopening identical text lost the paused line or reset the breakpoint")
	}
	doc = reopen("# résumé\nvalue <- 42\n") // same byte and line counts
	if !s.sourceEdited(doc) || doc.debugGutter.execution != -1 || len(s.bindings.reports[path]) > 0 {
		t.Fatal("the debugger rebound externally changed text")
	}
	if len(k.calls) != 1 || k.calls[0].path != path || len(k.calls[0].points) != 0 {
		t.Fatalf("expected one clear for externally changed text, got %+v", k.calls)
	}
	doc = reopen(source)
	if !s.sourceEdited(doc) || len(k.calls) != 1 {
		t.Fatal("replacing the original bytes re-enabled stale breakpoints without a rerun")
	}
}

func TestDebugRSourceRechecksClosedHelperBeforeRevealingIt(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	projectFile := setRprojFixture(t, p.root, "UseSpacesForTab: Yes\nNumSpacesForTab: 2\n")
	a.refreshIndexingForChangedFiles(p, []string{projectFile})
	main := openAgentContextFile(t, h, "main.R", "run()\n")
	waitScriptIndent(h, main, 2, true)
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	s.captureDebugScripts(p)
	helper := openAgentContextFile(t, h, "late.R", "run <- function() {\n  7\n}\n")
	path := helper.path
	d.frames = []core.DebugStackFrame{{ID: 4, SourcePath: path, Line: 2, Column: 3}}
	a.removeDocument(p, helper)
	a.captureScienceDebugSource(p).open(a, p)
	h.settleChain()
	helper = p.docs.byPath(path)
	if helper == nil || a.selectedEditorDocument() != helper || s.sourceEdited(helper) {
		t.Fatal("the unchanged helper was not revealed")
	}
	waitScriptIndent(h, helper, 2, true)
	if row, col := helper.view.Caret(); row != 1 || col != 2 {
		t.Fatalf("source caret %d:%d", row, col)
	}
	a.removeDocument(p, helper)
	if err := os.WriteFile(path, []byte("run <- function() {\n  8\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.captureScienceDebugSource(p).open(a, p)
	h.settleChain()
	if a.selectedEditorDocument() != main || p.docs.byPath(path) != nil || !s.sourcePathEdited(p, path) {
		t.Fatal("the automatic reveal followed a changed dependency")
	}
}

func TestDebugRReopenChecksPendingBreakpointAndEdit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		edit      bool
		fromFrame bool
	}{{name: "same"}, {name: "edited", edit: true}, {name: "reopenedByFrame", fromFrame: true}} {
		t.Run(tc.name, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, s := h.app, p.debug.activeSession()
			a.settings.DisableAutoSave = true
			s.adapterID = integrations.R.DebugAdapterID
			s.created, s.startupDone = true, make(chan struct{})
			close(s.startupDone)
			s.captureDebugScripts(p)
			k := &recordedSourceBreakpoints{Kernel: a.kernel}
			a.kernel = k
			path := filepath.Join(p.root, "source.R")
			text := []byte("run()\n")
			if err := os.WriteFile(path, text, 0600); err != nil {
				t.Fatal(err)
			}
			content := editorview.Prepare(text)
			// Hold the previous tab's digest until the new one has been
			// shown, the point toggled, and possibly the text changed.
			digest := &debugScriptDigest{ready: make(chan struct{})}
			release := sync.OnceFunc(func() { close(digest.ready) })
			defer release()
			s.bindings.scripts[path] = debugScriptVersion{closed: digest}
			a.placeDocument(p, path, "source.R", content, nil, "r")
			doc := p.docs.byPath(path)
			a.toggleBreakpointAt(p, path, 1)
			if !s.bindings.scripts[path].resend {
				t.Fatal("the pending toggle was not retained for verification")
			}
			if tc.fromFrame {
				// Prove the adapter already received the empty set. Close the
				// pending tab and let a stack reveal replace its verification.
				awaitStateWithin(t, h, 10*time.Second, "the unverified point to be cleared", func() bool {
					k.mu.Lock()
					defer k.mu.Unlock()
					return len(k.calls) == 1 && len(k.calls[0].points) == 0
				})
				a.removeDocument(p, doc)
				p.debug.frames = []core.DebugStackFrame{{ID: 4, SourcePath: path, Line: 1}}
				a.captureScienceDebugSource(p).open(a, p)
			}
			if tc.edit && !doc.view.ApplyEdit(editorview.Edit{StartLine: 1, EndLine: 1, Text: "#"}, true) {
				t.Fatal("edit refused")
			}
			digest.sum, digest.err = debugScriptHash(content.Snapshot())
			release()
			h.settleChain()
			if tc.fromFrame {
				reopened := p.docs.byPath(path)
				if reopened == nil || reopened.id == doc.id || len(k.calls) != 2 {
					t.Fatalf("frame reveal lost the pending breakpoint or sent it twice: %+v", k.calls)
				}
				doc = reopened
			}
			if s.sourceEdited(doc) != tc.edit || len(k.calls) == 0 {
				t.Fatalf("incorrect binding after comparison: %+v", k.calls)
			}
			for i, call := range k.calls {
				wantPoint := !tc.edit && i == len(k.calls)-1
				if (len(call.points) > 0) != wantPoint {
					t.Fatalf("installed a point before confirmation or lost the latest toggle: %+v", k.calls)
				}
			}
		})
	}
}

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
