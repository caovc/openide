package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestDebugRCurrentSelectionShortcut(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	const code = "localA + 1"
	doc := openDebugRLocalScript(t, h, "selection.R", code+"\nlocalB")
	debugLocalFixture(d)
	d.section, d.vars.frame, d.watch.input = debugSectionThreads, 1, "held"
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	s.busy = true
	t.Cleanup(func() {
		s.client.Close()
		s.client, s.debugging, s.busy = nil, nil, false
	})
	a.focusDocument(doc.id)
	doc.view.SetSelection(0, len(code))
	a.invalidator.Invalidate()
	h.settle()
	event := gfx.KeyEvent{Target: h.driver.Snapshot().Focused, Key: gfx.KeyEnter, Modifiers: ui.Primary}
	shown, ok := a.selectedDebugCode(p)
	if !ok || shown.inCurrentRSession(p) || a.focusedDocument(event.Target) != doc.view {
		t.Fatal("expected a focused editor and independent debugger")
	}
	target := d.activeSession()
	target.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	s.debugging = target
	key := a.debugSelectionKey()
	if !shown.inCurrentRSession(p) || !key.Valid() {
		t.Fatal("the shared frame has no Run Selection shortcut")
	}
	for _, keys := range []shortcuts.Overrides{
		{"editor.find": {shortcuts.Encode(key)}},
		{"science.run": {}},
	} {
		a.settings.Keymap = keys
		if a.debugSelectionKey().Valid() || a.scienceKey(event).Handled {
			t.Fatal("the frame claimed a reassigned key")
		}
	}
	a.settings.Keymap = nil
	p.trust.revision++
	if shown.inCurrentRSession(p) {
		t.Fatal("accepted a previous trust decision")
	}
	p.trust.revision--
	event.Repeat = true
	if !a.scienceKey(event).Handled || d.watch.evaluated != nil {
		t.Fatal("a held key ran the selection")
	}
	event.Repeat = false
	d.resumeID = "continue"
	a.scienceKey(event)
	d.resumeID = ""
	if d.watch.evaluated != nil {
		t.Fatal("a resuming frame accepted a selection")
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	// An immediate second press must not enqueue another side effect.
	a.scienceKey(event)
	request := k.request(t, h, "evaluate")
	if request.Expression != code || request.Context != "repl" || request.FrameID == nil || *request.FrameID != 33 ||
		doc.view.SelectedText() != code || d.watch.input != "held" || len(d.watch.history) > 0 {
		t.Fatalf("wrong frame, expression or draft: %+v", request)
	}
}

func TestDebugRCurrentSelectionToolbar(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	doc := openDebugRLocalScript(t, h, "inspect.R", "localA\nlocalB\n")
	debugLocalFixture(d)
	// Keep the separate Evaluate button in Threads & Variables hidden.
	d.section, d.vars.frame = debugSectionConsole, 1
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	s.busy, s.debugging = true, d.activeSession()
	s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	t.Cleanup(func() {
		s.client.Close()
		s.client, s.debugging, s.busy = nil, nil, false
	})
	doc.view.SetSelection(0, 6)
	h.redraw()
	h.settle()
	shown, ok := a.selectedDebugCode(p)
	if !ok {
		t.Fatal("missing the selected local")
	}
	label := shown.label(a.language())
	button := h.pageHit(label)
	if button.Disabled {
		t.Fatal("the shared frame's action is disabled")
	}
	at := center(button.Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	doc.view.SetSelection(7, 13)
	a.invalidator.Invalidate()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if d.watch.evaluated != nil || len(k.inspections) != 0 || d.section != debugSectionConsole {
		t.Fatalf("a press crossed a selection change: evaluated=%v pending=%d section=%s", d.watch.evaluated != nil, len(k.inspections), d.section)
	}
	// Reassigning the keyboard chord leaves an explicit click available.
	a.settings.Keymap = shortcuts.Overrides{"science.run": {}}
	h.redraw()
	h.clickNamed(label)
	request := k.request(t, h, "evaluate")
	if request.Expression != "localB" || request.FrameID == nil || *request.FrameID != 33 ||
		request.Context != "repl" || doc.view.SelectedText() != "localB" || d.section != debugSectionThreads {
		t.Fatalf("unexpected toolbar evaluation: %+v", request)
	}
}
