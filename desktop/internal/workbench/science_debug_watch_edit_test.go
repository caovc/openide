package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRWatchEditNeedsExplicitSubmission(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "first", value: "1"}, {expression: "second", value: "2"}}
	w.input = "unsent"
	a.invalidator.Invalidate()
	h.settle()
	edit := func(expression, draft string) {
		t.Helper()
		at := center(h.pageHit(expression).Bounds)
		if err := h.driver.DoubleClick(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		h.settle()
		h.typeInto(h.shared("native.editWatch"), func() { w.edit.SetText("") }, draft)
	}
	edit("first", "change()")
	late := a.submitDebugWatchEdit(p)
	h.clickNamed(debugEvaluateLabel(a))
	if !w.editOpen || w.edit.Text() != "change()" || w.entries[0].expression != "first" || w.entries[0].value != "1" || w.input != "unsent" || len(w.history) > 0 || len(k.inspections) > 0 {
		t.Fatal("leaving the R editor submitted the draft or lost the previous watch")
	}
	edit("second", "other()")
	resume := h.shared("desktop.science.debug.resumeWatchEdit")
	h.clickNamed(resume)
	late()
	if !w.editOpen || w.editIndex != 0 || w.edit.Text() != "change()" || w.entries[1].draft == nil || *w.entries[1].draft != "other()" || len(k.inspections) > 0 {
		t.Fatal("switching between watches confused or executed their drafts")
	}
	staleTrust := a.submitDebugWatchEdit(p)
	p.trust.revision++
	staleTrust()
	h.settle()
	if !w.editOpen || len(k.inspections) > 0 {
		t.Fatal("an edit from a previous trust decision reached Ark")
	}
	h.key(gfx.KeyEscape)
	h.settle()
	if w.editOpen || w.entries[0].draft != nil || w.entries[0].expression != "first" || len(k.inspections) > 0 {
		t.Fatal("Escape changed the committed watch")
	}
	a.removeDebugWatch(p, 0)
	a.invalidator.Invalidate()
	h.settle()
	h.clickNamed(resume)
	if !w.editOpen || w.editIndex != 0 || w.edit.Text() != "other()" {
		t.Fatal("the suspended draft did not follow its watch")
	}
	h.key(gfx.KeyEnter)
	req := k.request(t, h, "evaluate")
	if req.Context != "watch" || req.Expression != "other()" || req.FrameID == nil || *req.FrameID != 15 || w.editOpen || w.entries[0].draft != nil || w.input != "unsent" {
		t.Fatalf("Enter committed the wrong watch: %+v", req)
	}
}

func TestDebugRWatchEditStaysOutOfLaterFrames(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "x"}, {expression: "x"}}
	w.beginEdit(1)
	a.invalidator.Invalidate()
	h.settle()
	w.edit.SetText("sideEffect()")
	late := a.submitDebugWatchEdit(p)
	a.selectDebugFrame(p, 1)
	late()
	h.settle()
	var evaluated int
	for _, req := range k.inspections {
		if req.Kind != "evaluate" {
			continue
		}
		evaluated++
		if req.Expression != "x" || req.FrameID == nil || *req.FrameID != 33 {
			t.Fatalf("a pending edit leaked into the caller: %+v", req)
		}
	}
	if w.editOpen || evaluated != 2 || w.entries[0].draft != nil || w.entries[1].draft == nil || *w.entries[1].draft != "sideEffect()" {
		t.Fatal("moving to a new frame lost or mixed identical watches")
	}
	k.inspections = nil
	other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation}
	d.addSession(other)
	if len(d.watch.entries) > 0 {
		t.Fatal("another session inherited this watch")
	}
	d.removeSession(other)
	a.invalidator.Invalidate()
	h.settle()
	h.clickNamed(h.shared("desktop.science.debug.resumeWatchEdit"))
	if w.edit.Text() != "sideEffect()" || w.editIndex != 1 || len(k.inspections) > 0 {
		t.Fatal("returning to this session submitted the draft")
	}
	h.key(gfx.KeyEnter)
	req := k.request(t, h, "evaluate")
	if req.Expression != "sideEffect()" || req.FrameID == nil || *req.FrameID != 33 {
		t.Fatalf("explicit submission used the wrong frame: %+v", req)
	}
}

func TestDebugRWatchDraftUndoStaysInOneEdit(t *testing.T) {
	w := debugWatch{entries: []*debugWatchEntry{{expression: "first"}, {expression: "second"}}}
	start := func(index int, want string) {
		t.Helper()
		w.beginEdit(index)
		w.editExplicit = true
		editor := w.edit.GetEditor()
		if editor.Undo() || editor.Redo() || w.edit.Text() != want {
			t.Fatalf("undo crossed into another edit: %q, want %q", w.edit.Text(), want)
		}
	}
	start(0, "first")
	w.edit.SetText("touch()")
	start(1, "second")
	w.edit.SetText("other()")
	if !w.edit.GetEditor().Undo() || w.edit.Text() != "second" || !w.edit.GetEditor().Redo() || w.edit.Text() != "other()" {
		t.Fatal("undo or redo inside the second edit stopped working")
	}
	start(0, "touch()")
	w.endEdit()
	start(1, "other()")
	w.endEdit()
	start(0, "first")
}

func TestDebugRWatchEditProtectsIMEComposition(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "first"}, {expression: "second"}}
	w.beginEdit(0)
	a.invalidator.Invalidate()
	h.settle()
	const draft = "收入 + 1"
	h.typeInto(h.shared("native.editWatch"), func() { w.edit.SetText("") }, draft)
	compose := func() {
		t.Helper()
		if err := h.driver.Compose("zeng"); err != nil {
			t.Fatal(err)
		}
		h.settle()
		editor := w.edit.GetEditor()
		if !editor.CompositionActive() || editor.CommittedString() != draft {
			t.Fatalf("expected a composition over %q, got %q", draft, w.edit.Text())
		}
	}
	for _, key := range []gfx.Key{gfx.KeyEscape, gfx.KeyEnter} {
		compose()
		h.key(key)
		if !w.editOpen || w.entries[0].expression != "first" || len(k.inspections) > 0 {
			t.Fatalf("input method key %v cancelled or ran the watch", key)
		}
		// Enter may accept the candidate. Start the next scenario with
		// the same draft whether the input method committed or cancelled.
		w.edit.GetEditor().CancelComposition()
		w.edit.SetText(draft)
	}
	compose()
	w.beginEdit(1)
	if w.edit.Text() != "second" || w.edit.GetEditor().CompositionActive() {
		t.Fatal("composition followed the editor to the next watch")
	}
	w.beginEdit(0)
	if w.edit.Text() != draft || len(k.inspections) > 0 {
		t.Fatalf("saved uncommitted input: %q", w.edit.Text())
	}
}

func TestDebugWatchEditBlurForOtherAdapters(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.frames = []core.DebugStackFrame{{ID: 3, Name: "main"}}
	d.section = debugSectionThreads
	w := &d.watch
	w.entries = []*debugWatchEntry{{expression: "x"}}
	w.beginEdit(0)
	a.invalidator.Invalidate()
	h.settle()
	h.typeInto(h.shared("native.editWatch"), func() { w.edit.SetText("") }, "x+1")
	h.clickNamed(debugEvaluateLabel(a))
	req := k.request(t, h, "evaluate")
	if req.Expression != "x+1" || w.editOpen {
		t.Fatalf("the non-R blur changed: %+v", req)
	}
}
