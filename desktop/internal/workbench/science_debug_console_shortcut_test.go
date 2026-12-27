package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func TestDebugRConsoleDraftShortcut(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	doc := openDebugRLocalScript(t, h, "score.R", "localB\n")
	doc.view.SetSelection(0, 6)
	debugLocalFixture(d)
	d.section, d.vars.frame = debugSectionConsole, 1
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
	a.ensureScienceLayout(p)
	a.selectScienceTool(p, itemScience)
	v := &s.panels
	s.busy, s.debugging = true, d.activeSession()
	s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	const source = "localA\nstop('不要执行')"
	v.prompt.SetText(source)
	v.prompt.Select(6, 6)
	h.redraw()
	if v.editor == nil || h.driver.Snapshot().Focused != v.fieldID {
		t.Fatal("the prompt did not get focus")
	}
	key := a.scienceRScriptKey("science.run")
	event := gfx.KeyEvent{Target: v.fieldID, Key: gfx.KeyEnter, Modifiers: ui.Primary}
	title := i18n.SharedFormat(a.language(), "desktop.science.debug.session.evaluateSelection", map[string]string{"number": "2"})
	button := i18n.SharedFormat(a.language(), "desktop.science.debug.session.evaluateDraft", map[string]string{"number": "2"})
	if strings.Contains(h.pageHit(button).Hint, shortcuts.Keycaps(key)) || !a.scienceKey(event).Handled || d.watch.evaluated != nil {
		t.Fatal("the shortcut offered to execute an unselected draft")
	}
	v.prompt.Select(6, 7)
	a.scienceKey(event)
	v.prompt.Select(6, 0)
	plain := gfx.KeyEvent{Target: v.fieldID, Key: gfx.KeyEnter}
	if !a.scienceKey(plain).Handled || d.watch.evaluated != nil || v.prompt.Text() != source {
		t.Fatal("plain Return or a blank selection executed a draft")
	}
	if len(a.notifications.list) == 0 || !strings.Contains(a.notifications.list[0].text, shortcuts.Keycaps(key)) {
		t.Fatal("plain Return did not explain how to evaluate the selection")
	}
	plain.Modifiers = ui.Shift
	if !a.scienceKey(plain).Handled || v.prompt.Text() != "\n"+source[6:] {
		t.Fatal("Shift+Return no longer inserts a line break")
	}
	v.prompt.SetText(source)
	v.prompt.Select(6, 0)
	v.editor.SetMarkedText("编", text.Range{})
	if a.scienceKey(event).Handled {
		t.Fatal("intercepted a composing input method")
	}
	v.editor.CancelComposition()
	v.prompt.Select(6, 0)
	for _, keys := range []shortcuts.Overrides{{"editor.find": {shortcuts.Encode(key)}}, {"science.run": {}}} {
		a.settings.Keymap = keys
		h.redraw()
		if h.pageHit(title).Hint != title || a.debugConsoleDraftNotice(p) != h.shared("desktop.science.debug.session.draft") || a.scienceKey(event).Handled {
			t.Fatal("claimed a shortcut assigned to another command")
		}
	}
	a.settings.Keymap = nil
	h.redraw()
	if !strings.Contains(h.pageHit(title).Hint, shortcuts.Keycaps(key)) || len(k.inspections) != 0 || d.watch.evaluated != nil {
		t.Fatal("missing the owning shortcut or started an evaluation early")
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	event.Repeat = true
	if !a.scienceKey(event).Handled {
		t.Fatal("a repeated key escaped the paused prompt")
	}
	request := k.request(t, h, "evaluate")
	if request.FrameID == nil || *request.FrameID != 33 || request.Expression != "localA" || request.Context != "repl" || v.prompt.Text() != source ||
		v.editor.Caret() != 0 || len(v.history) != 0 || doc.view.SelectedText() != "localB" || a.consoleFrameResult(p) == nil {
		t.Fatalf("wrong selection, input or frame: %+v", request)
	}
	bound := s.debugging
	s.debugging, s.busy = nil, false
	if !a.scienceKey(event).Handled || s.busy || len(v.history) != 0 || v.prompt.Text() != source {
		t.Fatal("holding through detachment submitted a global command")
	}
	s.debugging, s.busy = bound, true
	event.Release = true
	a.scienceKey(event)
	if s.debugEnterHeld {
		t.Fatal("the console retained ownership after release")
	}
}
