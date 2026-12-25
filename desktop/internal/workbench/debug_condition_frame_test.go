package workbench

import (
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestDebugExceptionSelectsProjectRFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	thread := d.selectedThread
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", ThreadID: &thread, Description: "bad score"}
	ref := int64(3)
	frames := []core.DebugStackFrame{
		{ID: 1, Name: "stop()"},
		{ID: 2, Name: "helper()", SourcePath: p.root + "-other/library.R", Line: 7},
		{ID: 3, Name: "generated()", SourcePath: filepath.Join(p.root, "gen.R"), SourceReference: &ref, Line: 1},
		{ID: 4, Name: "score()", SourcePath: filepath.Join(p.root, "models", "fit.R"), Line: 12},
		{ID: 5, Name: "caller()", SourcePath: filepath.Join(p.root, "main.R"), Line: 3},
	}
	inspect := func(frames []core.DebugStackFrame, want int) {
		t.Helper()
		h.app.inspectDebugStack(p, thread)
		stack := k.request(t, h, "stackTrace")
		deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
		scopes := k.request(t, h, "scopes")
		if d.vars.frame != want || len(d.frames) != len(frames) || scopes.FrameID == nil || *scopes.FrameID != frames[want].ID {
			t.Fatalf("selected frame %d, requested %+v, want frame %d", d.vars.frame, scopes, want)
		}
	}
	inspect(frames, 3)
	h.app.selectDebugFrame(p, 1)
	if req := k.request(t, h, "scopes"); req.FrameID == nil || *req.FrameID != 2 {
		t.Fatal("the external helper was not available for manual inspection")
	}
	inspect(frames[:3], 1)
	inspect(frames[:1], 0)
	d.activeSession().adapterID = "other"
	inspect(frames, 1)
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.exceptionStop = nil
	inspect(frames, 0)
}

func TestDebugPauseSelectsRScriptOnlyOnStoppedThread(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	thread := d.selectedThread
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	d.pauseStop = &core.DebugEvent{Type: "stopped", Reason: "pause", ThreadID: &thread}
	frames := []core.DebugStackFrame{
		{ID: 1, Name: "proc.time()"},
		{ID: 2, Name: "library()", SourcePath: filepath.Join(t.TempDir(), "external.R"), Line: 2},
		{ID: 3, Name: "internal()", SourcePath: filepath.Join(p.root, "internal.R"), Line: 3, IsFiltered: true},
		{ID: 4, Name: "wrapper()", SourcePath: filepath.Join(p.root, "library", "DESCRIPTION"), Line: 3},
		{ID: 5, Name: "bounded()", SourcePath: filepath.Join(p.root, "run.R"), Line: 7},
	}
	inspect := func(frames []core.DebugStackFrame, want int) {
		t.Helper()
		h.app.inspectDebugStack(p, d.selectedThread)
		stack := k.request(t, h, "stackTrace")
		deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
		scopes := k.request(t, h, "scopes")
		if d.vars.frame != want || scopes.FrameID == nil || *scopes.FrameID != frames[want].ID || d.showingException() {
			t.Fatalf("selected frame %d, scopes %+v, want frame %d", d.vars.frame, scopes, want)
		}
	}
	inspect(frames, 4)
	inspect(frames[:4], 0)
	s.adapterID = "other"
	inspect(frames, 0)
	s.adapterID = integrations.R.DebugAdapterID
	d.selectedThread = 8
	inspect(frames, 0)
	h.app.debugThreadResumed(p, 8)
	d.selectedThread = thread
	inspect(frames, 4)
	h.app.debugThreadResumed(p, thread)
	if d.pauseStop != nil {
		t.Fatal("resuming a paused thread left its preferred frame active")
	}
}
