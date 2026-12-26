package workbench

import (
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
)

// Trigger the real deadline callback after the request was accepted. Waiting
// for an arbitrary fraction of the adapter's timeout would race slow hosts.
func expireDebugInspection(t *testing.T, h *harness, p *project, request core.DebugInspectRequest) {
	t.Helper()
	op, ok := p.debug.vars.pending[request.OperationID]
	if !ok || op.timer == nil || !op.timer.Reset(0) {
		t.Fatalf("%s has no live deadline", request.Kind)
	}
	awaitStateWithin(t, h, 10*time.Second, request.Kind+" deadline", func() bool {
		_, waiting := p.debug.vars.pending[request.OperationID]
		return !waiting
	})
}

func TestDebugInspectionTimeoutRetryAndLateReply(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	a.inspectDebugStack(p, d.selectedThread)
	stack := k.request(t, h, "stackTrace")
	expireDebugInspection(t, h, p, stack)
	if d.vars.loading || d.vars.failure != a.text.Debug.TimedOut || d.failure != "" || d.rTimeoutID != "" {
		t.Fatal("the unanswered stack left the session blocked")
	}
	h.clickShared("ui.retry")
	stack = k.request(t, h, "stackTrace")
	deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: []core.DebugStackFrame{{ID: 1, Name: "main"}}})
	scopes := k.request(t, h, "scopes")
	previous := &debugWatchEntry{expression: "count", value: "3"}
	d.watch.evaluated = previous
	expireDebugInspection(t, h, p, scopes)
	if d.vars.loading || !h.shows(a.text.Debug.TimedOut) || h.shows(a.text.Debug.LoadingVariables) || d.state != "paused" {
		t.Fatal("a silent adapter must leave the frame usable and offer a retry")
	}
	h.clickShared("ui.retry")
	retry := k.request(t, h, "scopes")
	result := core.DebugOperationResult{Kind: "scopes", Scopes: []core.DebugScope{{
		Name: "locals", VariablesReference: 2, Expensive: true,
	}}}
	deliverInspection(h, p, scopes, result)
	if !d.vars.loading || len(d.vars.scopes) != 0 || d.watch.evaluated != previous {
		t.Fatal("the late answer satisfied a retry or the retry cleared the evaluation")
	}
	deliverInspection(h, p, retry, result)
	if d.vars.loading || d.vars.failure != "" || len(d.vars.scopes) != 1 {
		t.Fatal("the retry failed to restore scopes")
	}
	node := d.vars.scopes[0]
	a.expandDebugNode(p, node)
	h.settleChain()
	page := k.request(t, h, "variables")
	expireDebugInspection(t, h, p, page)
	if node.container.loading || node.container.failure != a.text.Debug.TimedOut || d.vars.failure != "" {
		t.Fatal("an unanswered variable page should fail only its own row")
	}
}

func TestDebugRInspectionTimeoutKeepsStopAvailableWithoutReplaying(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	a.inspectDebugThreads(p)
	earlier := k.request(t, h, "threads")
	d.watch.input = "slow()"
	a.printScienceDebugInput(p)()
	request := k.request(t, h, "evaluate")
	expireDebugInspection(t, h, p, request)
	hint := a.scienceDebugTimeoutHint()
	entry := d.watch.evaluated
	if entry == nil || entry.printed == nil || !entry.printed.open || !entry.printed.content.ReadOnly ||
		entry.printed.content.Text() != a.text.Debug.TimedOut || !h.showsWrapped(hint) || d.localInputPending() {
		t.Fatal("the timed-out print lost the output or its recovery hint")
	}
	entry.printed.open = false
	deliverInspection(h, p, earlier, core.DebugOperationResult{Kind: "threads", Threads: []core.DebugThread{{ID: 7}}})
	d.section = debugSectionConsole
	a.invalidator.Invalidate()
	h.settle()
	if d.rTimeoutID != request.OperationID || !h.showsWrapped(hint) || h.pageHit(a.text.Debug.Stop).Disabled ||
		d.state != "paused" || len(k.inspections) != 0 {
		t.Fatal("a delayed request must leave the debugger open with Stop available, without replaying R")
	}
	other := &debugSession{id: "another", generation: d.generation, ctx: p.ctx}
	d.addSession(other)
	if d.rTimeoutID != "" {
		t.Fatal("another debug session inherited the timeout")
	}
	d.removeSession(other)
	if d.rTimeoutID != request.OperationID {
		t.Fatal("switching sessions lost the timeout")
	}
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "42"}})
	a.invalidator.Invalidate()
	h.settle()
	if d.rTimeoutID != "" || h.showsWrapped(hint) || entry.value != "" || entry.failure != a.text.Debug.TimedOut ||
		len(k.inspections) != 0 {
		t.Fatal("the late answer should only dismiss the recovery hint")
	}
}

func TestDebugRInspectionTimeoutClearsOnAnAdapterRefusal(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.watch.input = "slow()"
	a.evaluateDebugInput(p)
	request := k.request(t, h, "evaluate")
	expireDebugInspection(t, h, p, request)
	refuse := func(id, code string) {
		t.Helper()
		a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
			Type: "operationFailed", OperationID: id, Command: "evaluate", Code: code, Message: "model failed",
		}}})
	}
	refuse("frame-other-evaluate-1", "adapterRejected")
	for _, code := range []string{"timedOut", "cancelled", debugStaleReference, ""} {
		refuse(request.OperationID, code)
		if d.rTimeoutID != request.OperationID {
			t.Fatalf("%q incorrectly signaled recovery", code)
		}
	}
	refuse(request.OperationID, "adapterRejected")
	a.invalidator.Invalidate()
	h.settle()
	if d.rTimeoutID != "" || h.showsWrapped(a.scienceDebugTimeoutHint()) ||
		d.watch.evaluated.failure != a.text.Debug.TimedOut || d.failure != "" || len(k.inspections) != 0 {
		t.Fatal("a late R error should dismiss only the timeout hint")
	}
	a.evaluateDebugInput(p)
	expireDebugInspection(t, h, p, k.request(t, h, "evaluate"))
	a.evaluateDebugInput(p)
	retry := k.request(t, h, "evaluate")
	refuse(request.OperationID, "adapterRejected")
	if d.rTimeoutID == "" || !d.localInputPending() {
		t.Fatal("a previous error dismissed the next timeout or answered the retry")
	}
	refuse(retry.OperationID, "adapterRejected")
	if d.rTimeoutID != "" || d.watch.evaluated.failure != "model failed" || d.localInputPending() {
		t.Fatal("the retry returned an R error but Ark still appeared unresponsive")
	}
}

func TestDebugRStackTimeoutClearsOnRecoveryOrNextStop(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.clearStack()
	a.inspectDebugStack(p, d.selectedThread)
	stack := k.request(t, h, "stackTrace")
	expireDebugInspection(t, h, p, stack)
	if d.rTimeoutID != stack.OperationID || d.vars.loading || !h.showsWrapped(a.scienceDebugTimeoutHint()) {
		t.Fatal("a missing stack hid the recovery options")
	}
	a.inspectDebugThreads(p)
	threads := k.request(t, h, "threads")
	expireDebugInspection(t, h, p, threads)
	deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace"})
	if d.rTimeoutID != threads.OperationID {
		t.Fatal("an old answer cleared a newer timeout")
	}
	a.inspectDebugThreads(p)
	retry := k.request(t, h, "threads")
	deliverInspection(h, p, retry, core.DebugOperationResult{Kind: "threads", Threads: []core.DebugThread{{ID: 7}}})
	if d.rTimeoutID != "" {
		t.Fatal("a successful retry left Ark marked as unresponsive")
	}
	a.inspectDebugStack(p, d.selectedThread)
	expireDebugInspection(t, h, p, k.request(t, h, "stackTrace"))
	d.clearStop()
	if d.rTimeoutID != "" {
		t.Fatal("a new stop retained the old timeout")
	}
}

func TestDebugInspectionDeadlineStopsOnSelectionAndResume(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 1}, {ID: 2}}
	a.selectDebugFrame(p, 0)
	first := k.request(t, h, "scopes")
	timer := d.vars.pending[first.OperationID].timer
	a.selectDebugFrame(p, 1)
	if timer == nil || timer.Stop() {
		t.Fatal("the previous frame's deadline was still running")
	}
	second := k.request(t, h, "scopes")
	timer = d.vars.pending[second.OperationID].timer
	a.debugThreadResumed(p, d.selectedThread)
	if timer == nil || timer.Stop() || len(d.vars.pending) != 0 || d.vars.loading {
		t.Fatal("the resumed thread retained outstanding requests")
	}
}

func TestDebugInspectionDeadlineStopsOnDisconnect(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	d.frames = []core.DebugStackFrame{{ID: 1}}
	h.app.selectDebugFrame(p, 0)
	request := k.request(t, h, "scopes")
	timer := d.vars.pending[request.OperationID].timer
	d.removeSession(d.activeSession())
	if timer == nil || timer.Stop() || d.vars.loading || len(d.vars.pending) != 0 || len(d.frames) != 0 {
		t.Fatal("the closed session retained its last frame or its pending request")
	}
}

func TestDebugThreadListFollowsStopAcrossFrameChanges(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	a.inspectDebugThreads(p)
	old := k.request(t, h, "threads")
	// A second pause may arrive without an intervening continued event.
	d.clearStop()
	thread := int64(8)
	d.selectedThread, d.pausedThread = thread, &thread
	a.inspectDebugThreads(p)
	current := k.request(t, h, "threads")
	d.frames = []core.DebugStackFrame{{ID: 1}, {ID: 2}}
	a.selectDebugFrame(p, 1)
	k.request(t, h, "scopes")
	deliverInspection(h, p, current, core.DebugOperationResult{Kind: "threads", Threads: []core.DebugThread{{ID: 8}}})
	deliverInspection(h, p, old, core.DebugOperationResult{Kind: "threads", Threads: []core.DebugThread{{ID: 7}}})
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: old.OperationID, Command: "threads", Message: "previous stop",
	}}})
	if len(d.threads) != 1 || d.threads[0].ID != 8 || d.selectedThread != 8 || d.vars.frame != 1 ||
		len(d.frames) != 2 || d.failure != "" || d.threadsFailure != "" {
		t.Fatal("switching frames lost the current stop's threads or let an older stop select a thread")
	}
}

func TestDebugThreadListTimeoutRetryWithoutStoppedThreadID(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.clearStop()
	a.inspectDebugThreads(p)
	first := k.request(t, h, "threads")
	expireDebugInspection(t, h, p, first)
	if d.threadsFailure != a.text.Debug.TimedOut || d.failure != "" || d.vars.failure != "" {
		t.Fatal("unanswered thread list should fail only in the stack pane")
	}
	h.clickShared("ui.retry")
	next := k.request(t, h, "threads")
	deliverInspection(h, p, next, core.DebugOperationResult{Kind: "threads", Threads: []core.DebugThread{{ID: 8}}})
	if d.threadsFailure != "" || d.selectedThread != 8 || d.pausedThread == nil {
		t.Fatal("the retried thread list did not select an available thread")
	}
	if stack := k.request(t, h, "stackTrace"); stack.ThreadID == nil || *stack.ThreadID != 8 {
		t.Fatal("the retried thread list did not request the selected stack")
	}
}
