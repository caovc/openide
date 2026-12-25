package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRWatchPressTracksDisplayedEntry(t *testing.T) {
	for _, action := range []string{"refresh", "remove", "remove while running"} {
		t.Run(action, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			debugLocalFixture(d)
			d.section = debugSectionThreads
			entry := func(id string) *debugWatchEntry {
				e := &debugWatchEntry{expression: "readOnce()"}
				if action != "remove while running" {
					e.earlier, e.request, e.value = true, id, "7"
				}
				return e
			}
			if action == "remove while running" {
				d.clearStop()
				d.state = "running"
			}
			old, next := entry("old"), entry("new")
			d.watch.entries = []*debugWatchEntry{old}
			a.invalidator.Invalidate()
			h.settle()
			label := a.text.Debug.RemoveWatch
			if action == "refresh" {
				label = i18n.SharedFormat(a.language(), "desktop.science.debug.refreshWatch", map[string]string{"expression": old.expression})
			}
			button, row := h.pageHit(label), h.pageHit(old.expression)
			at := center(button.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			// An identical expression can still have different side effects.
			a.removeDebugWatch(p, 0)
			d.watch.entries = append(d.watch.entries, next)
			a.invalidator.Invalidate()
			h.settle()
			current := h.pageHit(label)
			if center(current.Bounds) != at || current.ID == button.ID || row.ID == h.pageHit(next.expression).ID {
				t.Fatal("a replacement watch reused the previous row or action")
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if len(k.inspections) != 0 || len(d.watch.entries) != 1 || d.watch.entries[0] != next {
				t.Fatal("an old release evaluated or removed the replacement watch")
			}
			h.click(at)
			if action == "refresh" {
				if req := k.request(t, h, "evaluate"); req.Expression != next.expression || req.Context != "watch" {
					t.Fatalf("a fresh click evaluated another expression: %+v", req)
				}
			} else if len(d.watch.entries) != 0 {
				t.Fatal("a fresh click failed to remove the replacement watch")
			}
		})
	}
}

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

func TestDebugRWatchMenuRetriesOnlyTheFailedExpression(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	const message = "object 'price' not found\n请检查名称"
	target := &debugWatchEntry{expression: "price", failure: message, request: "failed"}
	other := &debugWatchEntry{expression: "readOnce()", value: "1L", request: "other"}
	d.watch.entries = []*debugWatchEntry{target, other}
	d.watch.input = "draft +"
	a.invalidator.Invalidate()
	h.settle()
	open := func() { h.rightClickAt(h.pageHit(target.expression).Bounds) }
	open()
	h.click(center(h.popupHit(h.shared("desktop.science.debug.copyMessage"))))
	if h.driver.Clipboard() != message || len(k.inspections) != 0 || d.watch.input != "draft +" {
		t.Fatal("copying the watch failure evaluated a watch or replaced the draft")
	}
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.refreshWatch", map[string]string{"expression": target.expression})
	open()
	h.click(center(h.popupHit(label)))
	request := k.request(t, h, "evaluate")
	if request.Context != "watch" || request.Expression != "price" || target.failure != "" || target.pending != request.OperationID {
		t.Fatalf("retry did not replace the displayed failure: %+v", request)
	}
	blocked := a.refreshRWatch(p, 0, surfaceContextMenu)
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "41"}})
	blocked()
	d.vars.loading = true
	blocked = a.refreshRWatch(p, 0, surfaceContextMenu)
	d.vars.loading = false
	blocked()
	h.settle()
	if len(k.inspections) != 0 || target.value != "41" || other.request != "other" || other.value != "1L" || d.watch.input != "draft +" {
		t.Fatal("a retry ran another watch or a busy action ran later")
	}
}

func TestDebugRWatchProgressBelongsToTheDisplayedEvaluation(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	label := h.shared("desktop.science.debug.evaluating")
	progress := func(want bool) {
		t.Helper()
		a.invalidator.Invalidate()
		h.settle()
		if h.shows(label) != want {
			t.Fatalf("wanted pending indicator %v", want)
		}
	}
	a.addDebugWatchExpression(p, "price", "")
	first := k.request(t, h, "evaluate")
	progress(true)
	deliverInspection(h, p, first, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "previous"}})
	progress(false)
	if !h.shows("previous") {
		t.Fatal("the first result never replaced the progress label")
	}
	a.refreshDebugWatches(p)
	retry := k.request(t, h, "evaluate")
	progress(true)
	if h.shows("previous") {
		t.Fatal("a pending refresh showed its old value as the new result")
	}
	h.rightClickAt(h.pageHit("price").Bounds)
	copyValue := h.pageHit(h.shared("native.copyValue"))
	if !copyValue.Disabled {
		t.Fatal("an old result could still be copied during its replacement")
	}
	h.key(gfx.KeyEscape)
	deliverInspection(h, p, first, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "late"}})
	progress(true)
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: retry.OperationID, Message: "retry failed",
	}}})
	progress(false)
	if !h.shows("retry failed") {
		t.Fatal("a failed evaluation kept a pending indicator")
	}
	d.watch.input = "price + 1"
	a.evaluateDebugInput(p)
	one := k.request(t, h, "evaluate")
	d.watch.input = "price + 2"
	a.evaluateDebugInput(p)
	two := k.request(t, h, "evaluate")
	d.watch.input = "unfinished +"
	progress(true)
	deliverInspection(h, p, two, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "latest"}})
	progress(false)
	if !d.localInputPending() || d.watch.input != "unfinished +" || !h.shows("latest") {
		t.Fatal("an earlier request hid the displayed evaluation or changed the draft")
	}
	d.clearStop()
	deliverInspection(h, p, one, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "late"}})
	progress(false)
	if d.watch.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("a late reply restored the old result")
	}
}

func TestDebugRWatchMenuCannotCrossSessions(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	setup := func() *debugWatchEntry {
		debugLocalFixture(d)
		d.section = debugSectionThreads
		entry := &debugWatchEntry{expression: "readOnce()", value: "1L", request: "first"}
		d.watch.entries = []*debugWatchEntry{entry}
		a.invalidator.Invalidate()
		h.settle()
		return entry
	}
	before := setup()
	late := a.refreshRWatch(p, 0, surfaceContextMenu)
	h.rightClickAt(h.pageHit(before.expression).Bounds)
	at := center(h.popupHit(before.refreshLabel(a.language(), true)))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation}
	d.addSession(other)
	after := setup()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	d.removeSession(other)
	late()
	h.settle()
	if len(k.inspections) != 0 || before.request != "first" || after.request != "first" {
		t.Fatal("an earlier menu evaluated a watch across sessions")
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
