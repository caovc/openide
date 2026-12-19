package workbench

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugFrameSwitchRefreshesWatchesAndDropsPreviousResult(t *testing.T) {
	h, p := pausedDebugSession(t)
	defer releaseLaunchedDebug(h, p)
	a, d := h.app, &p.debug
	w := &d.watch
	w.input = "frameNumber"
	a.addDebugWatch(p)
	w.input = "frameNumber"
	a.evaluateDebugInput(p)
	awaitStateWithin(t, h, 10*time.Second, "evaluation and watch in the top frame", func() bool {
		return w.evaluated != nil && w.evaluated.value == "1" && w.entries[0].value == "1"
	})
	a.selectDebugFrame(p, 1)
	if w.evaluated != nil || w.entries[0].value != "" || w.entries[0].typeName != "" || w.input != "frameNumber" {
		t.Fatal("switching frames must clear the previous values and keep the user's expressions")
	}
	awaitStateWithin(t, h, 10*time.Second, "watch in the caller", func() bool {
		return w.entries[0].value == "2" && len(d.vars.scopes) != 0
	})
	a.evaluateDebugInput(p)
	awaitStateWithin(t, h, 10*time.Second, "evaluation in the caller", func() bool {
		return w.evaluated != nil && w.evaluated.value == "2"
	})
	a.selectDebugFrame(p, 0)
	awaitStateWithin(t, h, 10*time.Second, "the original frame's watch", func() bool {
		return w.evaluated == nil && w.entries[0].value == "1"
	})
	a.stopDebugByUser(p)
	if len(d.vars.scopes) != 0 || w.evaluated != nil || w.entries[0].value != "" {
		t.Fatal("stopping the session left frame data on screen")
	}
}

func TestDebugFrameSwitchDiscardsPreviousInspectionFailures(t *testing.T) {
	h, p := pausedDebugSession(t)
	defer releaseLaunchedDebug(h, p)
	a, d := h.app, &p.debug
	awaitStateWithin(t, h, 10*time.Second, "the thread list for this stop", func() bool {
		return len(d.threads) > 0
	})
	// Queue two selections without pumping the UI. Even a reply from the
	// same stop must not complete a request belonging to a different frame.
	a.selectDebugFrame(p, 1)
	previous := slices.Collect(maps.Keys(d.vars.pending))
	if len(previous) != 1 {
		t.Fatalf("expected one scope request, got %v", previous)
	}
	a.selectDebugFrame(p, 0)
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: previous[0], Command: "scopes", Code: "adapterRejected", Message: "old frame",
	}}})
	if d.failure != "" || d.vars.failure != "" || !d.vars.loading {
		t.Fatalf("late refusal changed the selected frame: session %q, variables %q, loading %v", d.failure, d.vars.failure, d.vars.loading)
	}
	awaitStateWithin(t, h, 10*time.Second, "current scope reply", func() bool { return len(d.vars.scopes) == 2 })
}

func TestDebugExceptionRerunSelectsSourceFrameAndShowsCondition(t *testing.T) {
	h, p := pausedDebugSession(t)
	defer releaseLaunchedDebug(h, p)
	a, d := h.app, &p.debug
	first := d.activeSession()
	a.setDebugException(p, "caught", true)
	a.rerunDebug(p)
	awaitStateWithin(t, h, 30*time.Second, "new session capabilities and first stack", func() bool {
		return d.activeSession() != nil && d.activeSession() != first && d.state == "paused" && len(d.frames) == 2
	})
	if !d.exceptions.exceptionEnabled(d.capabilities.ExceptionBreakpointFilters[1]) {
		t.Fatal("rerunning forgot the selected exception filter")
	}
	a.continueDebug(p)
	awaitStateWithin(t, h, 10*time.Second, "resume before the exception", func() bool {
		return d.state == "running" && len(d.frames) == 0
	})
	// This fixture only raises a condition if the saved filter was sent
	// before configurationDone. It has no exceptionInfo capability.
	a.pauseDebug(p)
	awaitStateWithin(t, h, 10*time.Second, "condition stack", func() bool {
		return d.state == "paused" && len(d.frames) == 2
	})
	if d.frames[0].Name != "raise" || d.vars.frame != 1 || d.frames[1].Name != "caller" {
		t.Fatalf("expected a condition in the first frame with source, selected %d of %+v", d.vars.frame, d.frames)
	}
	h.settle()
	if !h.shows("fixture condition") {
		t.Fatal("the adapter's stop description is missing")
	}
	a.continueDebug(p)
	awaitStateWithin(t, h, 10*time.Second, "resume after the exception", func() bool {
		return d.state == "running" && len(d.frames) == 0 && !h.shows("fixture condition")
	})
}
