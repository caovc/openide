package workbench

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

type pauseKernel struct {
	Kernel
	ids []string
	err error
}

func (k *pauseKernel) ExecuteDebug(_ context.Context, _, id, command string, thread *int64, granularity string) (core.DebugUpdate, error) {
	if command != "pause" || thread != nil || granularity != "" {
		return core.DebugUpdate{}, errors.New("unexpected execution request")
	}
	k.ids = append(k.ids, id)
	return core.DebugUpdate{State: "running"}, k.err
}

func runningPauseFixture(t *testing.T) (*harness, *project, *debugSession, *pauseKernel) {
	t.Helper()
	h, p, kernel := deferredDebugInspections(t)
	d, a := &p.debug, h.app
	d.clearStop()
	s := d.activeSession()
	s.startupDone = make(chan struct{})
	close(s.startupDone)
	s.ctx, s.cancel = context.WithCancel(p.ctx)
	t.Cleanup(s.cancel)
	k := &pauseKernel{Kernel: kernel}
	a.kernel = k
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{
		{Type: "initialized"}, {Type: "stateChanged", State: "running"},
	}})
	if d.status != a.text.Debug.Running {
		t.Fatal("the fresh session did not show that its program was running")
	}
	h.redraw()
	return h, p, s, k
}

func TestDebugPauseRefusalKeepsStopAvailable(t *testing.T) {
	h, p, s, k := runningPauseFixture(t)
	a, d := h.app, &p.debug
	k.err = errors.New("pause unavailable")
	a.pauseDebug(p)
	h.settle()
	if d.activeSession() != s || d.state != "running" || s.pause.id != "" || !h.shows("pause unavailable") {
		t.Fatal("a refused pause must keep the running debugger open")
	}
	k.err = nil
	a.pauseDebug(p)
	h.settle()
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{
		Type: "operationFailed", Command: "pause", OperationID: s.pause.id, Message: "refused by adapter",
	}}})
	h.redraw()
	if !h.shows("refused by adapter") || h.pageHit(a.text.Debug.Stop).Disabled || d.failure != "" || d.status != a.text.Debug.Running {
		t.Fatal("the adapter's refusal was treated as a session failure")
	}
	h.click(center(h.pageHit(a.text.Debug.Stop).Bounds))
	h.settle()
	if d.activeSession() != nil {
		t.Fatal("Stop did not release the running session")
	}
}

func TestDebugPauseWaitsForStoppedAndIgnoresLateRefusal(t *testing.T) {
	h, p, s, k := runningPauseFixture(t)
	a, d := h.app, &p.debug
	for _, acknowledged := range []bool{false, true} {
		a.pauseDebug(p)
		a.pauseDebug(p)
		h.settle()
		if len(k.ids) != 1 || k.ids[0] != s.pause.id || s.pause.timer == nil {
			t.Fatal("repeated Pause queued more than one command or lost its deadline")
		}
		if !h.shows(h.shared("desktop.debug.pause.pending")) || !h.pageHit(a.text.Debug.Pause).Disabled ||
			h.pageHit(a.text.Debug.Stop).Disabled || d.status != a.text.Debug.Running {
			t.Fatal("a pending pause should leave Stop active without reporting a suspended program")
		}
		k.ids = nil
		if acknowledged {
			a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{
				Type: "operationCompleted", OperationID: s.pause.id, Result: &core.DebugOperationResult{Kind: "acknowledged"},
			}}})
		}
		if s.pause.timer == nil || !s.pause.timer.Reset(0) {
			t.Fatal("an acknowledgement without stopped ended the wait")
		}
		awaitStateWithin(t, h, 5*time.Second, "pause deadline", func() bool { return s.pause.id == "" })
		if !h.showsWrapped(h.shared("desktop.debug.pause.timeout")) || d.state != "running" || d.activeSession() != s ||
			h.pageHit(a.text.Debug.Stop).Disabled || h.pageHit(a.text.Debug.Pause).Disabled || !h.pageHit(a.text.Debug.Continue).Disabled {
			t.Fatal("a pause timeout must allow another pause or stop without enabling continue")
		}
	}
	a.pauseDebug(p)
	h.settle()
	id, timer, thread := s.pause.id, s.pause.timer, int64(7)
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{
		{Type: "stopped", Reason: "step", ThreadID: &thread},
		{Type: "operationFailed", Command: "pause", OperationID: id, Message: "late refusal"},
	}})
	h.settle()
	if timer == nil || timer.Stop() || s.pause.failure != "" || d.failure != "" || d.status != a.text.Debug.Paused {
		t.Fatal("a late pause reply replaced the real stop")
	}
}

func TestDebugPauseRetryStopsBeforeItsQueuedRequestRuns(t *testing.T) {
	h, p, s, k := runningPauseFixture(t)
	a := h.app
	s.adapterID = integrations.R.DebugAdapterID
	a.pauseDebug(p)
	h.settle()
	if !s.pause.sent {
		t.Fatal("the first Pause did not reach the kernel")
	}
	stale := s.pause.id
	s.pause.fail(a, stale, context.DeadlineExceeded)
	// A step can complete while the retry is behind another operation.
	// Keep the step's top frame and do not send Pause to a stopped program.
	s.operationMu.Lock()
	a.pauseDebug(p)
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{
		Type: "operationFailed", Command: "pause", OperationID: stale, Message: "late refusal",
	}}})
	retry := s.pause.id
	thread := int64(7)
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "stopped", Reason: "step", ThreadID: &thread,
	}}})
	s.operationMu.Unlock()
	h.settle()
	if p.debug.pauseStop != nil || s.pause.sent {
		t.Fatal("a queued Pause reclassified the ordinary R step")
	}
	if retry == "" || retry == stale || len(k.ids) != 1 || s.pause.id != "" || s.pause.failure != "" || p.debug.failure != "" {
		t.Fatal("an old failure interfered with the retry or the queued retry reached an already stopped program")
	}
}
