package workbench

import (
	"strings"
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
	key := a.scienceRScriptKey("science.run")
	if !shown.inCurrentRSession(p) || !key.Valid() {
		t.Fatal("the shared frame has no Run Selection shortcut")
	}
	for _, keys := range []shortcuts.Overrides{
		{"editor.find": {shortcuts.Encode(key)}},
		{"science.run": {}},
	} {
		a.settings.Keymap = keys
		if a.scienceRScriptKey("science.run").Valid() || a.scienceKey(event).Handled {
			t.Fatal("the frame claimed a reassigned key")
		}
		// Repeat across the catalog refresh and the return to ordinary
		// execution. Neither state may take a different owner's key.
		event.Repeat = true
		s.debugging, s.debugRerun = nil, target
		if a.scienceKey(event).Handled {
			t.Fatal("a pending rerun claimed a reassigned key")
		}
		s.debugRerun, s.busy = nil, false
		if a.scienceKey(event).Handled || s.busy || doc.view.SelectedText() != code {
			t.Fatal("repeating a reassigned key ran code after detachment")
		}
		a.settings.Keymap = nil
		if !a.scienceKey(event).Handled || s.busy || doc.view.SelectedText() != code {
			t.Fatal("restoring the default during a hold ran the previous owner's key")
		}
		event.Repeat = false
		s.debugging, s.busy = target, true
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

func TestDebugRCurrentSelectionKeyOwners(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	doc := openDebugRLocalScript(t, h, "owners.R", "# %% First\nx <- 1\n# %% Second\nprint(x)\n")
	a.applyProjectTrust(p, false)
	doc.view.SetSelection(11, 17)
	a.focusDocument(doc.id)
	h.redraw()
	h.settle()
	target := h.driver.Snapshot().Focused
	if a.focusedDocument(target) != doc.view {
		t.Fatal("the R document did not own keyboard focus")
	}
	v := a.scienceRPreview(p, doc, true)
	primary, advance := a.scienceRScriptKey("science.run"), a.scienceRScriptKey("science.runCellAndAdvance")
	if !v.targets.Cells || !primary.Valid() || !advance.Valid() {
		t.Fatal("both built-in execution chords should be available")
	}
	run, next := shortcuts.Keycaps(primary), shortcuts.Keycaps(advance)
	check := func(enabled bool) {
		t.Helper()
		list := scienceDesktopActions(t, a)
		labels := a.scienceRLabels(v, a.language())
		buttons := a.scienceSessionButtons(p)
		if len(buttons) == 0 || (list["science.run"].shortcut == run) != enabled || (list["science.runCellAndAdvance"].shortcut == next) != enabled ||
			(labels.keys == run) != enabled || strings.Contains(labels.expressionHint, run) != enabled || strings.Contains(labels.next, next) != enabled ||
			strings.Contains(buttons[0].hint, run) != enabled {
			t.Fatalf("menu and toolbar did not follow key ownership: enabled=%t labels=%+v", enabled, labels)
		}
	}
	check(true)
	for _, owners := range []shortcuts.Overrides{
		{"editor.find": {shortcuts.Encode(primary), shortcuts.Encode(advance)}},
		{"science.run": {}, "science.runCellAndAdvance": {}},
	} {
		a.settings.Keymap = owners
		check(false)
		for _, event := range []gfx.KeyEvent{
			{Key: gfx.KeyEnter, Modifiers: ui.Primary, Target: target},
			{Key: gfx.KeyEnter, Modifiers: ui.Shift, Target: target},
			{Key: gfx.KeyEnter, Modifiers: ui.Primary, Target: s.panels.fieldID},
		} {
			if a.scienceKey(event).Handled || p.trust.asking || s.busy {
				t.Fatal("a disabled or reassigned execution chord ran code")
			}
		}
		a.settings.Keymap = nil
		check(true)
	}
}

func TestDebugRCurrentSelectionMenu(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	doc := openDebugRLocalScript(t, h, "menu.R", "localA\nlocalB\n")
	debugLocalFixture(d)
	doc.view.SetSelection(0, 6)
	if list := scienceDesktopActions(t, a); list[debugSelectionCommandID].id != "" || !list["science.run"].runnable() {
		t.Fatal("an independent debugger replaced the ordinary Run Selection action")
	}
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	s.busy, s.debugging = true, d.activeSession()
	s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	t.Cleanup(func() {
		s.client.Close()
		s.client, s.debugging, s.busy = nil, nil, false
	})
	d.vars.frame = 1
	cmd := desktopMenuCommand(t, a, debugSelectionCommandID)
	menu := nativeMenuBar{ready: true, sessions: a.sessions, catalog: (*App).desktopMenus}
	item := a.nativeMenuItem(cmd)
	shown, ok := a.selectedDebugCode(p)
	if !ok || cmd.title != shown.label(a.language()) || !cmd.runnable() || cmd.shortcut == "" || item.disabled ||
		scienceDesktopActions(t, a)["science.run"].id != "" {
		t.Fatal("expected one frame evaluation in place of Run Selection")
	}
	var code nativeMenuCode
	ready := a.nativeMenuState(&code)
	reject := func(reason string) {
		t.Helper()
		if ready == a.nativeMenuState(&code) || menu.selectItem(item).Handled {
			t.Fatalf("native menu survived %s", reason)
		}
		a.runCommand(cmd, surfacePalette)
		if d.watch.evaluated != nil || len(k.inspections) != 0 {
			t.Fatalf("stale action ran after %s", reason)
		}
	}
	doc.view.SetSelection(7, 13)
	reject("a different selection of the same length")
	doc.view.SetSelection(0, 6)
	d.vars.frame = 0
	reject("a frame change")
	d.vars.frame = 1
	d.vars.loading = true
	reject("a pending locals request")
	d.vars.loading = false
	d.vars.selection++
	reject("a new pause in the same frame")
	a.settings.Keymap = shortcuts.Overrides{"science.run": {}}
	fresh := desktopMenuCommand(t, a, debugSelectionCommandID)
	if fresh.shortcut != "" || !menu.selectItem(a.nativeMenuItem(fresh)).Handled {
		t.Fatal("unbinding the shortcut should leave the menu available")
	}
	request := k.request(t, h, "evaluate")
	if request.Expression != "localA" || request.FrameID == nil || *request.FrameID != 33 || request.Context != "repl" {
		t.Fatalf("unexpected menu evaluation: %+v", request)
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
	doc.view.SetSelection(7, 12)
	h.redraw()
	h.settle()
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

func TestDebugRCurrentSelectionConsole(t *testing.T) {
	for _, width := range []string{"wide", "narrow"} {
		t.Run(width, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d, s := h.app, &p.debug, &p.science
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			doc := openDebugRLocalScript(t, h, "selected.R", "localA\nlocalB\n")
			debugLocalFixture(d)
			d.section, d.vars.frame = debugSectionConsole, 1
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			if width == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			doc.view.SetSelection(0, 6)
			s.panels.prompt.SetText("keep <- 40")
			h.redraw()
			h.settleChain()
			// Independent debugging keeps the usual R console commands.
			ordinary := a.scienceSessionButtons(p)
			run := h.shared("desktop.science.run")
			if len(ordinary) < 2 || ordinary[0].part != "run-line" || ordinary[0].disabled || ordinary[0].label == run ||
				ordinary[1].part != "run-file" || ordinary[1].disabled {
				t.Fatal("an independent frame hid ordinary console commands or left their destination unclear")
			}
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			h.redraw()
			h.settleChain()
			shown, ok := a.debugMenuSelection(p)
			if !ok {
				t.Fatal("missing the paused selection")
			}
			label := shown.label(a.language())
			point := func() gfx.Point {
				t.Helper()
				hits := scienceConsoleHeaderHits(t, h)
				if width == "narrow" {
					if p.scienceLayout.menu != itemScience {
						h.click(center(hits[h.shared("desktop.science.panelOptions")].Bounds))
					}
					return center(h.popupHit(label))
				}
				hit, ok := hits[label]
				if _, file := hits[h.shared("desktop.science.runFile")]; !ok || hit.Disabled || file {
					t.Fatal("expected frame evaluation without a whole-file launcher")
				}
				return center(hit.Bounds)
			}
			at := point()
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			doc.view.SetSelection(7, 13)
			a.invalidator.Invalidate()
			h.settle()
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if len(k.inspections) != 0 || d.watch.evaluated != nil || d.section != debugSectionConsole {
				t.Fatal("a held button evaluated the replacement selection")
			}
			h.click(point())
			request := k.request(t, h, "evaluate")
			if request.Expression != "localB" || request.FrameID == nil || *request.FrameID != 33 ||
				s.panels.prompt.Text() != "keep <- 40" || d.section != debugSectionThreads {
				t.Fatalf("wrong frame, expression, or lost console draft: %+v", request)
			}
		})
	}
}

func TestDebugRCurrentSelectionMenuStalePalette(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d, s := h.app, &p.debug, &p.science
	doc := openDebugRLocalScript(t, h, "menu.R", "localA\nlocalB\n")
	debugLocalFixture(d)
	doc.view.SetSelection(0, 6)
	if list := scienceDesktopActions(t, a); list[debugSelectionCommandID].id != "" || !list["science.run"].runnable() {
		t.Fatal("an independent debugger replaced the ordinary Run Selection action")
	}
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	s.busy, s.debugging = true, d.activeSession()
	s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	t.Cleanup(func() {
		s.client.Close()
		s.client, s.debugging, s.busy = nil, nil, false
	})
	d.vars.frame = 1

	shown, ok := a.debugMenuSelection(p)
	if !ok {
		t.Fatal("selection missing")
	}
	a.openFindAction()
	a.everywhereView.query.SetText(shown.label(a.language()))
	h.redraw()
	h.frames()
	if a.everywhereView.actionCount != 1 || !h.shows(shown.label(a.language())) {
		t.Fatal("not viewing the paused selection action")
	}
	// A new pause can reuse the same frame label and the same menu row.
	d.vars.selection++
	a.runSelectedAction()
	if !a.everywhereView.open || d.watch.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("Enter ran a stale frame")
	}
	h.redraw()
	doc.view.SetSelection(7, 13)
	a.runSelectedAction()
	if !a.everywhereView.open || d.watch.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("Enter ran an unseen selection")
	}
	h.redraw()
	at := center(h.popupHit(shown.label(a.language())))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	doc.view.SetSelection(0, 6)
	h.redraw()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.frames()
	if !a.everywhereView.open || d.watch.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("a mouse press crossed to another selection")
	}
	h.sendClick(center(h.popupHit(shown.label(a.language()))))
	request := k.request(t, h, "evaluate")
	if request.Expression != "localA" || request.FrameID == nil || *request.FrameID != 33 {
		t.Fatalf("unexpected fresh click: %+v", request)
	}
}
