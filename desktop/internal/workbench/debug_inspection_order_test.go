package workbench

import (
	"context"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

// Record accepted requests without replying. The tests deliver the Core
// events explicitly, including replies that arrive after a selection changed.
type deferredInspectionKernel struct {
	Kernel
	inspections []core.DebugInspectRequest
	writes      int
	filters     [][]core.DebugExceptionBreakpoint
}

func (k *deferredInspectionKernel) InspectDebug(_ context.Context, request core.DebugInspectRequest) (core.DebugUpdate, error) {
	k.inspections = append(k.inspections, request)
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *deferredInspectionKernel) SetDebugVariable(context.Context, string, string, int64, string, string) (core.DebugUpdate, error) {
	k.writes++
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *deferredInspectionKernel) SetDebugExceptionBreakpoints(_ context.Context, _ string, filters []core.DebugExceptionBreakpoint) (core.DebugUpdate, error) {
	k.filters = append(k.filters, filters)
	return core.DebugUpdate{State: "paused"}, nil
}

func deferredDebugInspections(t *testing.T) (*harness, *project, *deferredInspectionKernel) {
	t.Helper()
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	k := &deferredInspectionKernel{Kernel: h.app.kernel}
	h.app.kernel = k
	s := &debugSession{id: "manual", generation: p.debug.generation, ctx: p.ctx}
	d := &p.debug
	d.addSession(s)
	d.state = "paused"
	d.threads = []core.DebugThread{{ID: 7, Name: "main"}, {ID: 8, Name: "worker"}}
	thread := int64(7)
	d.pausedThread, d.selectedThread = &thread, thread
	t.Cleanup(func() {
		h.settle()
		d.clearStop()
		d.removeSession(s)
	})
	return h, p, k
}

func TestDebugDelayedEditsStayOnTheDisplayedView(t *testing.T) {
	for _, change := range []string{"new session", "session round trip", "frame", "resumed", "replaced row", "closing"} {
		t.Run(change, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			v, w := &d.vars, &d.watch
			s := d.activeSession()
			assignRows := func() {
				d.state, d.selectedThread = "paused", 7
				d.capabilities = &core.DebugCapabilities{SupportsSetVariable: true}
				d.frames = []core.DebugStackFrame{{ID: 12, Name: "caller"}}
				v.selected = &debugVarNode{name: "x", parentRef: 31}
				v.edit.node = v.selected
				v.edit.field.SetText("42")
				w.entries = []*debugWatchEntry{{expression: "x"}}
				w.beginEdit(0)
				w.edit.SetText("x + 1")
			}
			assignRows()
			start := a.startDebugVariableEdit(p, &debugVarNode{name: "y", parentRef: 31})
			submit := a.submitDebugVariableEdit(p)
			edit := a.debugWatchAction(p, 0, func() { w.beginEdit(0) })
			remove := a.debugWatchAction(p, 0, func() { a.removeDebugWatch(p, 0) })
			commit := a.submitDebugWatchEdit(p)
			switch change {
			case "new session", "session round trip":
				other := &debugSession{id: "child", generation: d.generation, ctx: p.ctx}
				d.addSession(other)
				assignRows()
				if change == "session round trip" {
					d.selectSession(0)
				}
				defer d.removeSession(other)
			case "frame":
				v.reset()
				assignRows()
			case "resumed":
				d.state = "running"
			case "replaced row":
				// Same names, expressions, parent reference and list index.
				assignRows()
			case "closing":
				a.closingProject = true
			}
			selected, entry := v.selected, w.entries[0]
			submit()
			start()
			commit()
			edit()
			remove()
			a.closingProject = false
			if v.selected != selected || len(w.entries) != 1 || w.entries[0] != entry ||
				!w.editOpen || w.edit.Text() != "x + 1" || len(v.pending) != 0 {
				t.Fatal("a delayed callback changed the displayed variable, watch or draft")
			}
			w.endEdit()
			d.selectSession(0)
			d.watch.endEdit()
			h.settle()
			if d.activeSession() != s || k.writes != 0 || len(k.inspections) != 0 {
				t.Fatal("a discarded action still reached the debugger")
			}
		})
	}
}

func TestDebugWatchActionsWhileRunningNeedNoPausedFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.state = "running"
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "x"}}
	a.debugWatchAction(p, 0, func() { w.beginEdit(0) })()
	w.edit.SetText("nextValue()")
	old := a.submitDebugWatchEdit(p)
	w.edit.SetText("nextValue(2)")
	old()
	if !w.editOpen || w.entries[0].expression != "x" {
		t.Fatal("the older edit committed the newer draft")
	}
	a.submitDebugWatchEdit(p)()
	if w.editOpen || w.entries[0].expression != "nextValue(2)" {
		t.Fatal("a running session lost a deliberate watch edit")
	}
	a.debugWatchAction(p, 0, func() { a.removeDebugWatch(p, 0) })()
	h.settle()
	if len(w.entries) != 0 || len(k.inspections) != 0 {
		t.Fatal("a running session retained the watch or evaluated it")
	}
}

func TestDebugWatchDraftWaitsForFocusAfterViewChanges(t *testing.T) {
	for _, change := range []string{"stop", "frame", "session"} {
		t.Run(change, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			d.section = debugSectionThreads
			w := &d.watch
			w.entries = []*debugWatchEntry{{expression: "x"}}
			w.beginEdit(0)
			w.edit.SetText("x + 1")
			w.editFocus, w.editFocused = false, true
			switch change {
			case "stop":
				d.clearStop()
			case "frame":
				d.vars.reset()
				w.valuesCleared()
			case "session":
				other := &debugSession{id: "child", generation: d.generation, ctx: p.ctx}
				d.addSession(other)
				d.selectSession(0)
				d.removeSession(other)
			}
			d.frames = []core.DebugStackFrame{{ID: 32, Name: "selected"}}
			a.invalidator.Invalidate()
			h.settle()
			if !w.editOpen || w.edit.Text() != "x + 1" || w.entries[0].expression != "x" || len(k.inspections) != 0 {
				t.Fatal("returning to an unfocused watch editor submitted or discarded its draft")
			}
			h.clickNamed(h.shared("native.editWatch"))
			h.key(gfx.KeyEnter)
			req := k.request(t, h, "evaluate")
			if w.editOpen || req.Context != "watch" || req.Expression != "x + 1" || req.FrameID == nil || *req.FrameID != 32 {
				t.Fatalf("the preserved edit did not commit on the chosen frame: %+v", req)
			}
		})
	}
}

// Session operations are serialized. Drain the worker before reading its
// recorded requests, without relying on the scheduler's choice of order.
func (k *deferredInspectionKernel) request(t *testing.T, h *harness, kind string) core.DebugInspectRequest {
	t.Helper()
	h.settle()
	if len(k.inspections) != 1 || k.inspections[0].Kind != kind {
		t.Fatalf("wanted a single %s request, got %+v", kind, k.inspections)
	}
	r := k.inspections[0]
	k.inspections = nil
	return r
}

func deliverInspection(h *harness, p *project, request core.DebugInspectRequest, result core.DebugOperationResult) {
	h.app.applyDebugUpdate(p, p.debug.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationCompleted", OperationID: request.OperationID, Result: &result,
	}}})
}

func TestDebugThreadResumeClearsOnlyItsOwnException(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	thread := int64(7)
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", ThreadID: &thread, Description: "fixture condition"}
	a.selectDebugThread(p, 8)
	k.request(t, h, "stackTrace")
	a.debugThreadResumed(p, 8)
	a.selectDebugThread(p, 7)
	stack := k.request(t, h, "stackTrace")
	deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: []core.DebugStackFrame{
		{ID: 1, Name: "raise"}, {ID: 2, Name: "caller", SourcePath: "fixture.go", Line: 4},
	}})
	h.settle()
	if !d.showingException() || d.vars.frame != 1 || !h.shows("fixture condition") {
		t.Fatal("continuing the worker lost the main thread's exception or its source frame")
	}
	a.selectDebugThread(p, 8)
	a.debugThreadResumed(p, 7)
	if d.exceptionStop != nil {
		t.Fatal("continuing the thread with the exception left its description on another thread")
	}
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception"}
	a.debugThreadResumed(p, 8)
	if d.exceptionStop != nil {
		t.Fatal("a condition without a thread ID survived resuming the selected thread")
	}
}

func TestDebugStackAcceptsOnlyLatestThreadRequest(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	a.selectDebugThread(p, 8)
	oldWorker := k.request(t, h, "stackTrace")
	a.selectDebugThread(p, 7)
	main := k.request(t, h, "stackTrace")
	a.selectDebugThread(p, 8)
	worker := k.request(t, h, "stackTrace")
	deliverInspection(h, p, oldWorker, core.DebugOperationResult{Kind: "stackTrace", StackFrames: []core.DebugStackFrame{{ID: 1, Name: "old"}}})
	if len(d.frames) != 0 {
		t.Fatal("an earlier request for the same worker filled the current stack")
	}
	deliverInspection(h, p, worker, core.DebugOperationResult{Kind: "stackTrace", StackFrames: []core.DebugStackFrame{{ID: 2, Name: "current"}}})
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: main.OperationID, Command: "stackTrace", Message: "old main error",
	}}})
	if d.failure != "" || d.vars.failure != "" || len(d.frames) != 1 || d.frames[0].Name != "current" {
		t.Fatalf("an outdated main thread reply changed the worker stack: %+v %q %q", d.frames, d.failure, d.vars.failure)
	}
	if r := k.request(t, h, "scopes"); r.FrameID == nil || *r.FrameID != 2 {
		t.Fatalf("scopes for wrong frame: %+v", r)
	}
}

func TestDebugExceptionChangesUseLatestQueuedSelection(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	d.capabilities = &core.DebugCapabilities{ExceptionBreakpointFilters: []core.DebugExceptionFilter{{Filter: "warning", Label: "Warnings"}}}
	s := d.activeSession()
	s.operationMu.Lock()
	h.app.setDebugException(p, "warning", true)
	h.app.setDebugException(p, "warning", false)
	s.operationMu.Unlock()
	h.settle()
	if len(k.filters) == 0 {
		t.Fatal("no filter selection reached the adapter")
	}
	for _, sent := range k.filters {
		if len(sent) != 1 || sent[0].Filter != "warning" || sent[0].Enabled {
			t.Fatalf("an older queued selection could overwrite the last click: %+v", k.filters)
		}
	}
}

func TestDebugScopeFailureClearsLoading(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 1, Name: "main"}}
	a.selectDebugFrame(p, 0)
	r := k.request(t, h, "scopes")
	a.finishDebugOperationError(p, d.activeSession(), r.OperationID, context.DeadlineExceeded)
	if d.vars.loading || d.vars.failure == "" || len(d.vars.pending) != 0 || d.failure != "" {
		t.Fatal("a failed scope request left the frame loading or failed the session")
	}
}

func TestDebugInspectionFailureAffectsOnlyItsRequest(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 1, Name: "main"}}
	a.selectDebugFrame(p, 0)
	scopes := k.request(t, h, "scopes")
	a.requestExceptionInfo(p)
	exception := k.request(t, h, "exceptionInfo")
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: exception.OperationID, Message: "not available",
	}}})
	if !d.vars.loading || len(d.vars.pending) != 1 {
		t.Fatal("refusing exception details interrupted the scope request")
	}
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationCompleted", OperationID: scopes.OperationID,
	}}})
	if d.vars.loading || d.vars.failure != a.text.Debug.Failed || len(d.vars.pending) != 0 {
		t.Fatal("an empty response left the scope request loading")
	}
}

func TestDebugDiscardedFrameCancelsQueuedEvaluationAndEdit(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.capabilities = &core.DebugCapabilities{SupportsSetVariable: true}
	d.frames = []core.DebugStackFrame{{ID: 1}, {ID: 2}}
	s := d.activeSession()
	node := &debugVarNode{parentRef: 7, name: "n"}
	queue := func() {
		a.setDebugVariable(p, node, "42")
		d.watch.input = "n <- 13"
		a.evaluateDebugInput(p)
	}
	// The adapter can reuse both a frame ID and a variable reference. An
	// edit that hasn't reached Core must not run against the new stop.
	s.operationMu.Lock()
	queue()
	pending := len(d.vars.pending)
	d.clearStop()
	d.frames = []core.DebugStackFrame{{ID: 1}, {ID: 2}}
	s.operationMu.Unlock()
	h.settle()
	if pending != 2 || k.writes != 0 || len(k.inspections) != 0 {
		t.Fatalf("discarded stop sent outstanding operations: %d queued, %d writes, %+v", pending, k.writes, k.inspections)
	}
	s.operationMu.Lock()
	queue()
	a.selectDebugFrame(p, 1)
	s.operationMu.Unlock()
	if current := k.request(t, h, "scopes"); current.FrameID == nil || *current.FrameID != 2 || k.writes != 0 {
		t.Fatal("switching frames must send only the current scope request")
	}
}

// Operations of this fixture's single session run under its operationMu.
type breakpointOrderKernel struct {
	Kernel
	source, filters, mute int
	executions            []debugResume
	operationID           string
}

func (k *breakpointOrderKernel) SetDebugBreakpoints(context.Context, string, string, []core.DebugSourceBreakpoint) (core.DebugUpdate, error) {
	k.source++
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *breakpointOrderKernel) SetDebugExceptionBreakpoints(context.Context, string, []core.DebugExceptionBreakpoint) (core.DebugUpdate, error) {
	k.filters++
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *breakpointOrderKernel) SetDebugBreakpointsMuted(context.Context, string, bool) (core.DebugUpdate, error) {
	k.mute++
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *breakpointOrderKernel) ExecuteDebug(_ context.Context, _, operationID, command string, thread *int64, granularity string) (core.DebugUpdate, error) {
	k.operationID = operationID
	if k.source != 1 || k.filters != 1 || k.mute != 1 {
		command = "executed before the breakpoint changes"
	}
	k.executions = append(k.executions, debugResume{command: command, granularity: granularity, thread: thread})
	return core.DebugUpdate{State: "paused"}, nil
}

func TestDebugResumeWaitsForPendingBreakpointChanges(t *testing.T) {
	for _, tc := range []string{"continue", "remaining threads", "step", "another session", "another thread", "next stop", "resumed", "stop", "canceled change"} {
		t.Run(tc, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			s := d.activeSession()
			s.ctx, s.cancel = context.WithCancel(p.ctx)
			defer s.cancel()
			s.created, s.coreGone, s.startupDone = true, true, make(chan struct{})
			close(s.startupDone)
			d.capabilities = &core.DebugCapabilities{ExceptionBreakpointFilters: []core.DebugExceptionFilter{{Filter: "warning", Label: "Warnings"}}}
			k := &breakpointOrderKernel{Kernel: a.kernel}
			a.kernel = k
			if tc == "remaining threads" {
				a.selectDebugThread(p, 8)
				h.settle()
				a.debugThreadResumed(p, 8)
			}
			want := debugResume{command: "continue", thread: d.pausedThread}
			if tc == "step" {
				want.command, want.granularity = "next", "instruction"
			}

			// Start the three updates and request execution while none of
			// the writes can get through. Repeated clicks should resume once.
			s.operationMu.Lock()
			a.toggleBreakpointAt(p, "test.R", 3)
			a.setDebugException(p, "warning", true)
			a.toggleMuteBreakpoints(p)
			a.executeDebugWithGranularity(p, want.command, want.granularity)
			a.continueDebug(p)
			pending := want
			pending.remainingThreads = tc == "remaining threads"
			queued := s.breakpointWrites == 3 && d.queuedResume != nil && *d.queuedResume == pending
			switch tc {
			case "another session":
				other := &debugSession{id: "other", generation: s.generation, ctx: p.ctx}
				d.addSession(other)
				d.selectSession(0)
				d.removeSession(other)
			case "another thread":
				a.selectDebugThread(p, 8)
				a.selectDebugThread(p, 7)
			case "next stop":
				d.clearStop()
				d.pausedThread, d.selectedThread = want.thread, *want.thread
			case "resumed":
				a.debugThreadResumed(p, *want.thread)
			case "remaining threads":
				// A duplicate event for the selected worker must not lose a
				// global resume of the main thread that is still stopped.
				a.debugThreadResumed(p, 8)
			case "stop":
				a.stopDebugByUser(p)
			case "canceled change":
				a.writeDebugBreakpoints(p, s, func(context.Context) error { return context.Canceled })
			}
			s.operationMu.Unlock()
			h.settleChain()
			if !queued || s.breakpointWrites != 0 || d.queuedResume != nil {
				t.Fatal("the pending command was not queued and released exactly once")
			}
			if tc == "continue" || tc == "step" || tc == "remaining threads" {
				if len(k.executions) != 1 || k.executions[0] != want {
					t.Fatalf("expected the original request after all three changes, got %+v", k.executions)
				}
			} else if len(k.executions) != 0 {
				t.Fatalf("resumed a stale stop: %+v", k.executions)
			}
		})
	}
}

// These adapter capabilities are independent. A newer change supersedes
// only requests of its own kind that have not yet reached Core.
type replacementOrderKernel struct {
	Kernel
	function, instruction, data []int
	executions                  []string
	thread                      int64
}

func (k *replacementOrderKernel) SetDebugFunctionBreakpoints(_ context.Context, _ string, points []core.DebugFunctionBreakpoint) (core.DebugUpdate, error) {
	k.function = append(k.function, len(points))
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *replacementOrderKernel) SetDebugInstructionBreakpoints(_ context.Context, _ string, points []core.DebugInstructionBreakpoint) (core.DebugUpdate, error) {
	k.instruction = append(k.instruction, len(points))
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *replacementOrderKernel) SetDebugDataBreakpoints(_ context.Context, _ string, points []core.DebugDataBreakpoint) (core.DebugUpdate, error) {
	k.data = append(k.data, len(points))
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *replacementOrderKernel) record(command string, thread int64) (core.DebugUpdate, error) {
	if len(k.function) != 1 || len(k.instruction) != 1 || len(k.data) != 1 {
		command = "resumed before all changes were sent"
	}
	k.executions = append(k.executions, command)
	k.thread = thread
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *replacementOrderKernel) ExecuteDebug(_ context.Context, _, _, command string, thread *int64, _ string) (core.DebugUpdate, error) {
	return k.record(command, *thread)
}

func (k *replacementOrderKernel) ExecuteDebugThread(_ context.Context, _, _, command string, thread int64) (core.DebugUpdate, error) {
	return k.record(command+" thread", thread)
}

func TestDebugThreadResumeWaitsForBreakpointReplacements(t *testing.T) {
	for _, tc := range []string{"all", "single", "target resumed", "target gone", "capability lost", "other resumed", "new stop"} {
		t.Run(tc, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			s := d.activeSession()
			k := &replacementOrderKernel{Kernel: a.kernel}
			a.kernel = k
			d.capabilities = &core.DebugCapabilities{SupportsSingleThreadExecutionRequests: true}
			replace := func() {
				a.sendFunctionBreakpoints(p)
				a.sendInstructionBreakpoints(p)
				a.sendDataBreakpoints(p)
			}
			s.operationMu.Lock()
			d.functionBreakpoints = []core.DebugFunctionBreakpoint{{Name: "work", Enabled: true}}
			d.instructionBreakpoints = []core.DebugInstructionBreakpoint{{InstructionReference: "0x40", Enabled: true}}
			d.dataBreakpoints = []debugDataBreakpoint{{DebugDataBreakpoint: core.DebugDataBreakpoint{DataID: "flag", Enabled: true}}}
			replace()
			d.functionBreakpoints, d.instructionBreakpoints, d.dataBreakpoints = nil, nil, nil
			replace()
			if tc == "all" {
				a.continueDebug(p)
			} else {
				a.executeDebugThread(p, 8)
			}
			// A second, different button cannot replace the first command.
			a.continueDebug(p)
			queued := s.breakpointWrites == 6 && d.queuedResume != nil
			switch tc {
			case "target resumed":
				a.debugThreadResumed(p, 8)
			case "other resumed":
				a.debugThreadResumed(p, 7)
			case "target gone":
				a.applyDebugThreads(p, d.threads[:1])
			case "capability lost":
				d.capabilities.SupportsSingleThreadExecutionRequests = false
			case "new stop":
				d.clearStop()
			}
			s.operationMu.Unlock()
			h.settleChain()
			if !queued || s.breakpointWrites != 0 || d.queuedResume != nil {
				t.Fatal("pending replacements did not hold and release the command")
			}
			for _, calls := range [][]int{k.function, k.instruction, k.data} {
				if len(calls) != 1 || calls[0] != 0 {
					t.Fatalf("expected only the latest empty set, got function=%v instruction=%v data=%v", k.function, k.instruction, k.data)
				}
			}
			switch tc {
			case "all":
				if len(k.executions) != 1 || k.executions[0] != "continue" || k.thread != 7 {
					t.Fatalf("wrong global request: %v on %d", k.executions, k.thread)
				}
			case "single", "other resumed":
				if len(k.executions) != 1 || k.executions[0] != "continue thread" || k.thread != 8 {
					t.Fatalf("lost single-thread target: %v on %d", k.executions, k.thread)
				}
			default:
				if len(k.executions) != 0 {
					t.Fatalf("stale command reached Core: %v", k.executions)
				}
			}
		})
	}
}

type dataBreakpointOrderKernel struct {
	Kernel
	requests map[string]string
	sentIDs  [][]string
	sent     []int
	resumed  []int
}

func (k *dataBreakpointOrderKernel) DebugDataBreakpointInfo(_ context.Context, _, id, name string, _ int64) (core.DebugUpdate, error) {
	k.requests[name] = id
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *dataBreakpointOrderKernel) SetDebugDataBreakpoints(_ context.Context, session string, points []core.DebugDataBreakpoint) (core.DebugUpdate, error) {
	ids := []string{session}
	for _, bp := range points {
		ids = append(ids, bp.DataID)
	}
	k.sentIDs = append(k.sentIDs, ids)
	k.sent = append(k.sent, len(points))
	return core.DebugUpdate{State: "paused"}, nil
}

func (k *dataBreakpointOrderKernel) ExecuteDebug(_ context.Context, _, _, _ string, _ *int64, _ string) (core.DebugUpdate, error) {
	k.resumed = append(k.resumed, len(k.sent))
	return core.DebugUpdate{State: "paused"}, nil
}

func TestDebugResumeWaitsForDataBreakpointIdentity(t *testing.T) {
	for _, scenario := range []string{"one", "multiple", "duplicate", "empty", "rejected", "timeout", "frame", "session", "stop", "capability lost", "one failed"} {
		t.Run(scenario, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			s := d.activeSession()
			k := &dataBreakpointOrderKernel{Kernel: a.kernel, requests: map[string]string{}}
			a.kernel = k
			d.capabilities = &core.DebugCapabilities{}
			a.requestDataBreakpoint(p, "unsupported", 3)
			if s.breakpointWrites != 0 || len(d.vars.pending) != 0 {
				t.Fatal("an adapter without data breakpoints started an identity request")
			}
			d.capabilities.SupportsDataBreakpoints = true
			two := scenario == "multiple" || scenario == "duplicate" || scenario == "one failed"
			s.operationMu.Lock()
			a.requestDataBreakpoint(p, "first", 3)
			if two {
				a.requestDataBreakpoint(p, "second", 3)
			}
			a.continueDebug(p)
			a.continueDebug(p)
			s.operationMu.Unlock()
			h.settle()
			if d.queuedResume == nil || len(k.resumed) != 0 || len(k.sent) != 0 || k.requests["first"] == "" || two && k.requests["second"] == "" {
				t.Fatalf("continue overtook dataBreakpointInfo: requests=%v sent=%v resumed=%v", k.requests, k.sent, k.resumed)
			}
			reply := func(name, id string) {
				t.Helper()
				deliverInspection(h, p, core.DebugInspectRequest{OperationID: k.requests[name]}, core.DebugOperationResult{Kind: "dataBreakpointInfo", DataID: id, AccessTypes: []string{"write"}})
			}
			if two {
				reply("second", "B")
				h.settleChain()
				if len(k.resumed) != 0 || s.breakpointWrites != 1 || d.queuedResume == nil {
					t.Fatal("one lookup released another pending identity")
				}
			}
			switch scenario {
			case "one", "multiple":
				reply("first", "A")
			case "duplicate":
				reply("first", "B")
			case "empty", "one failed":
				reply("first", "")
			case "rejected":
				a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "operationFailed", OperationID: k.requests["first"], Message: "no access"}}})
			case "timeout":
				expireDebugInspection(t, h, p, core.DebugInspectRequest{Kind: "dataBreakpointInfo", OperationID: k.requests["first"]})
			case "frame":
				d.frames = []core.DebugStackFrame{{ID: 1}, {ID: 2}}
				a.selectDebugFrame(p, 1)
			case "session":
				other := &debugSession{id: "other", generation: s.generation, ctx: p.ctx}
				d.addSession(other)
				d.selectSession(0)
				d.removeSession(other)
			case "stop":
				d.clearStop()
			case "capability lost":
				d.capabilities.SupportsDataBreakpoints = false
			}
			// Neither duplicates nor replies for retired requests may re-arm a
			// canceled command or install another identity.
			reply("first", "late")
			h.settleChain()
			if s.breakpointWrites != 0 || d.queuedResume != nil {
				t.Fatalf("leaked waits: writes=%d queued=%+v", s.breakpointWrites, d.queuedResume)
			}
			writes := 0
			if two || scenario == "one" {
				writes++
			}
			if scenario == "multiple" {
				writes++
			}
			if len(k.sent) != writes || len(d.dataBreakpoints) != writes || writes > 0 && k.sent[writes-1] != writes {
				t.Fatalf("wrong data breakpoint set: sent=%v stored=%+v", k.sent, d.dataBreakpoints)
			}
			if scenario == "one" || scenario == "multiple" || scenario == "duplicate" {
				if len(k.resumed) != 1 || k.resumed[0] != writes {
					t.Fatalf("wrong resume order: %v", k.resumed)
				}
			} else if len(k.resumed) != 0 {
				t.Fatalf("resumed after an invalid lookup: %v", k.resumed)
			}
		})
	}
}

func TestDebugRemovingDataBreakpointSupersedesEarlierLookups(t *testing.T) {
	for _, scenario := range []string{"same", "other", "request again"} {
		t.Run(scenario, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			s := d.activeSession()
			k := &dataBreakpointOrderKernel{Kernel: a.kernel, requests: map[string]string{}}
			a.kernel = k
			d.capabilities = &core.DebugCapabilities{SupportsDataBreakpoints: true}
			a.requestDataBreakpoint(p, "first", 3)
			a.requestDataBreakpoint(p, "second", 3)
			a.continueDebug(p)
			h.settle()
			reply := func(name, id string) {
				t.Helper()
				deliverInspection(h, p, core.DebugInspectRequest{OperationID: k.requests[name]}, core.DebugOperationResult{
					Kind: "dataBreakpointInfo", DataID: id, Description: name, CanPersist: true,
				})
				h.settleChain()
			}
			reply("second", "B")
			a.removeDataBreakpoint(p, 0)
			h.settleChain()
			if len(k.sentIDs) != 2 || !slices.Equal(k.sentIDs[0], []string{s.id, "B"}) || !slices.Equal(k.sentIDs[1], []string{s.id}) ||
				len(k.resumed) != 0 || d.queuedResume == nil || s.breakpointWrites != 1 {
				t.Fatalf("removal lost the remaining lookup: sent=%v resumed=%v", k.sentIDs, k.resumed)
			}
			wantID, wantLabel := "", ""
			switch scenario {
			case "other":
				reply("first", "A")
				wantID, wantLabel = "A", "first"
			case "request again":
				a.requestDataBreakpoint(p, "new", 3)
				h.settle()
				reply("first", "B")
				if len(d.dataBreakpoints) != 0 || len(k.resumed) != 0 {
					t.Fatal("an old lookup superseded a more recent request")
				}
				reply("new", "B")
				wantID, wantLabel = "B", "new"
			default:
				reply("first", "B")
			}
			wantSet := []string{s.id}
			if wantID != "" {
				wantSet = append(wantSet, wantID)
			}
			writes := 1 + len(wantSet)
			if len(k.sentIDs) != writes || !slices.Equal(k.sentIDs[writes-1], wantSet) || !slices.Equal(k.resumed, []int{writes}) ||
				s.breakpointWrites != 0 || d.queuedResume != nil || len(s.removedDataIDs) != 0 {
				t.Fatalf("wrong replacement order: sent=%v resumed=%v", k.sentIDs, k.resumed)
			}
			for _, points := range [][]debugDataBreakpoint{d.dataBreakpoints, d.savedDataBreakpoints[s.dataOwner()]} {
				if len(points) != len(wantSet)-1 || len(points) > 0 && (points[0].DataID != wantID || points[0].Label != wantLabel) {
					t.Fatalf("unexpected live or saved points: %+v", points)
				}
			}
		})
	}
}

func TestDebugDataBreakpointsStayWithTheirResolvingSession(t *testing.T) {
	for _, id := range []string{"same", "other"} {
		t.Run(id, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			first := d.activeSession()
			k := &dataBreakpointOrderKernel{Kernel: a.kernel, requests: map[string]string{}}
			a.kernel = k
			d.capabilities = &core.DebugCapabilities{SupportsDataBreakpoints: true}
			a.addDataBreakpoint(p, core.DebugOperationResult{DataID: "same", Description: "first x"})
			h.settleChain()
			second := &debugSession{id: "child", parent: first, generation: first.generation, ctx: p.ctx}
			d.addSession(second)
			t.Cleanup(func() { d.removeSession(second) })
			d.state, d.capabilities = "paused", &core.DebugCapabilities{SupportsDataBreakpoints: true}
			thread := int64(9)
			d.selectedThread, d.pausedThread = thread, &thread
			if len(d.dataBreakpoints) != 0 {
				t.Fatal("a new child inherited a temporary breakpoint")
			}
			a.requestDataBreakpoint(p, "x", 11)
			a.continueDebug(p)
			h.settle()
			if k.requests["x"] == "" || len(k.resumed) != 0 {
				t.Fatal("child continued before its lookup finished")
			}
			deliverInspection(h, p, core.DebugInspectRequest{OperationID: k.requests["x"]}, core.DebugOperationResult{
				Kind: "dataBreakpointInfo", DataID: id, Description: "second x",
			})
			h.settleChain()
			if len(k.sentIDs) != 2 || !slices.Equal(k.sentIDs[1], []string{"child", id}) || !slices.Equal(k.resumed, []int{2}) {
				t.Fatalf("wrong child replacement or order: sets=%v resume=%v", k.sentIDs, k.resumed)
			}
			check := func(label string) {
				t.Helper()
				if len(d.dataBreakpoints) != 1 || d.dataBreakpoints[0].Label != label {
					t.Fatalf("wrong data breakpoint shown for %s: %+v", d.activeSession().id, d.dataBreakpoints)
				}
			}
			check("second x")
			d.selectSession(0)
			check("first x")
			a.removeDataBreakpoint(p, 0)
			h.settleChain()
			if len(k.sentIDs) != 3 || !slices.Equal(k.sentIDs[2], []string{first.id}) {
				t.Fatalf("clearing the parent affected its child: %v", k.sentIDs)
			}
			d.selectSession(1)
			check("second x")
			d.removeSession(second)
			d.removeSession(first)
			rerun := &debugSession{id: "rerun", generation: first.generation, ctx: p.ctx}
			d.addSession(rerun)
			defer d.removeSession(rerun)
			if len(d.dataBreakpointSet()) != 0 {
				t.Fatal("a rerun replayed a temporary breakpoint")
			}
		})
	}
}

func TestDebugPersistentDataBreakpointsBelongToOneAdapter(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	k := &dataBreakpointOrderKernel{Kernel: a.kernel}
	a.kernel = k
	first := d.activeSession()
	first.adapter.PluginID, first.adapter.Version = "debug.example", "1"
	first.adapter.Declaration.ID, first.adapterID = "native", "cpp"
	a.addDataBreakpoint(p, core.DebugOperationResult{DataID: "persist", CanPersist: true})
	h.settleChain()
	a.addDataBreakpoint(p, core.DebugOperationResult{DataID: "transient"})
	h.settleChain()
	for _, change := range []string{"plugin", "version", "declaration", "adapter", "same", "removed"} {
		s := &debugSession{id: change, generation: first.generation, ctx: p.ctx, adapter: first.adapter, adapterID: first.adapterID}
		switch change {
		case "plugin":
			s.adapter.PluginID = "other"
		case "version":
			s.adapter.Version = "2"
		case "declaration":
			s.adapter.Declaration.ID = "other"
		case "adapter":
			s.adapterID = "other"
		}
		d.addSession(s)
		points := d.dataBreakpointSet()
		if change == "same" {
			if len(points) != 1 || points[0].DataID != "persist" {
				t.Fatalf("bad replay: %+v", points)
			}
			a.removeDataBreakpoint(p, 0)
			h.settleChain()
		} else if len(points) > 0 {
			t.Fatalf("%s replayed %+v", change, points)
		}
		d.removeSession(s)
		if got := d.dataBreakpointSet(); len(got) != 2 || got[0].DataID != "persist" || got[1].DataID != "transient" {
			t.Fatalf("another session altered the original adapter's installed set: %+v", got)
		}
	}
}
