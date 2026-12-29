package workbench

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func openDebugRGutter(t *testing.T, h *harness, d *document, line int) {
	t.Helper()
	d.view.GoToNavigation(line-1, 0, false)
	h.redraw()
	h.settleChain()
	cell, ok := d.view.CaretRect()
	if !ok {
		t.Fatal("missing caret in R script")
	}
	if err := h.driver.ClickButton(cell.X-24, cell.Y+cell.Height/2, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if d.gutterMenu == nil || d.gutterMenu.line != line-1 {
		t.Fatal("wrong gutter row")
	}
}

func TestDebugRGutterCompose(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	a, d := h.app, &p.debug
	doc := openDebugRLocalScript(t, h, "trial.R", "x <- 1\ny <- x+1\nprint(y)\n")
	original := []debugBreakpoint{{line: 1, condition: "TRUE"}, {line: 3, disabled: true}}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: slices.Clone(original)}
	words := a.text.Debug.Breakpoint
	add := h.shared("desktop.science.debug.addPoint")
	begin := func() {
		t.Helper()
		openDebugRGutter(t, h, doc, 2)
		h.popupClick(add)
		h.settleChain()
		if !d.breakpointEdit.open || d.breakpointEdit.line != 2 || !h.pageHit(words.Save).Disabled || !slices.Equal(d.breakpoints[doc.path], original) {
			t.Fatal("starting a draft installed a point or enabled an empty Save")
		}
	}
	begin()
	h.clickNamed(words.Cancel)
	if d.breakpointEdit.open || !slices.Equal(d.breakpoints[doc.path], original) {
		t.Fatal("cancel changed a line breakpoint")
	}
	begin()
	edit := &d.breakpointEdit
	edit.setFields("  x > 0 ", ">=2", " value {x} ")
	h.redraw()
	if !h.pageHit(words.Save).Disabled {
		t.Fatal("invalid hit count could install a breakpoint")
	}
	edit.hitCondition.SetText("2")
	h.redraw()
	h.clickNamed(words.Save)
	want := []debugBreakpoint{original[0], {line: 2, condition: "x > 0", hitCondition: "2", logMessage: "value {x}"}, original[1]}
	if edit.open || !slices.Equal(d.breakpoints[doc.path], want) {
		t.Fatalf("wrong saved points: %+v", d.breakpoints[doc.path])
	}
	openDebugRGutter(t, h, doc, 2)
	if h.hasPopupItem(add) || !h.hasPopupItem(words.Edit) {
		t.Fatal("an existing line must still offer Edit")
	}
	h.key(gfx.KeyEscape)
	other := openDebugRLocalScript(t, h, "other.go", "package trial\n")
	openDebugRGutter(t, h, other, 1)
	if h.hasPopupItem(add) || !h.hasPopupItem(a.text.Commands.ToggleBreakpoint) {
		t.Fatal("other languages acquired Ark actions")
	}
}

func TestDebugRGutterDraftExpires(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	s := d.activeSession()
	doc := openDebugRLocalScript(t, h, "score.R", "x <- 2\nprint(x)\n")
	label := h.shared("desktop.science.debug.addPoint")
	openDebugRGutter(t, h, doc, 2)
	at := center(h.popupHit(label))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.generation++
	h.redraw()
	h.settle()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if d.breakpointEdit.open || s.breakpointWrites != 0 {
		t.Fatal("a replacement session inherited the draft")
	}
	if h.hasPopupItem(label) {
		h.key(gfx.KeyEscape)
	}
	d.generation--
	openDebugRGutter(t, h, doc, 2)
	h.popupClick(label)
	edit := &d.breakpointEdit
	edit.logMessage.SetText("value {x}")
	h.redraw()
	if !edit.open || h.pageHit(a.text.Debug.Breakpoint.Save).Disabled || s.breakpointWrites != 0 {
		t.Fatal("a log point should be valid without sending it before Save")
	}
	replacement := debugBreakpoint{line: 2, condition: "x == 3"}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: {replacement}}
	h.redraw()
	if !h.pageHit(a.text.Debug.Breakpoint.Save).Disabled {
		t.Fatal("Save remained enabled over a different point")
	}
	a.saveBreakpointEdit(p)
	if s.breakpointWrites != 0 || !slices.Equal(d.breakpoints[doc.path], []debugBreakpoint{replacement}) {
		t.Fatal("stale Save overwrote a newer breakpoint")
	}
}

func TestDebugRGutterSaveWhileComposing(t *testing.T) {
	h := debugHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	doc := openDebugRLocalScript(t, h, "trial.R", "x <- 1\nprint(x)\n")
	openDebugRGutter(t, h, doc, 2)
	h.popupClick(h.shared("desktop.science.debug.addPoint"))
	h.settleChain()
	words := a.text.Debug.Breakpoint
	edit := &p.debug.breakpointEdit
	edit.condition.SetText("x > 1")
	h.redraw()
	if a.chrome.isOpen(catalogIndex[itemDebug]) || h.pageHit(words.Save).Disabled {
		t.Fatal("the gutter dialog required the Debug window")
	}
	h.click(center(h.pageHit(words.LogMessage).Bounds))
	if err := h.driver.Compose("shang"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if !edit.logMessage.GetEditor().CompositionActive() || !h.pageHit(words.Save).Disabled {
		t.Fatal("Save accepted a pending IME candidate")
	}
	a.saveBreakpointEdit(p)
	if !edit.open || len(p.debug.breakpoints[doc.path]) != 0 {
		t.Fatal("an IME draft installed a point")
	}
	if err := h.driver.Type("上海"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if h.pageHit(words.Save).Disabled {
		t.Fatal("committing the log message did not re-enable Save")
	}
	h.clickNamed(words.Save)
	want := debugBreakpoint{line: 2, condition: "x > 1", logMessage: "上海"}
	if edit.open || !slices.Equal(p.debug.breakpoints[doc.path], []debugBreakpoint{want}) {
		t.Fatal("the committed logpoint was not saved")
	}
}

func TestDebugRGutterHeldSave(t *testing.T) {
	h := debugHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	doc := openDebugRLocalScript(t, h, "trial.R", "x <- 1\nprint(x)\n")
	original := debugBreakpoint{line: 2, condition: "x > 1", disabled: true}
	p.debug.breakpoints = map[string][]debugBreakpoint{doc.path: {original}}
	openDebugRGutter(t, h, doc, 2)
	words := a.text.Debug.Breakpoint
	h.popupClick(words.Edit)
	h.settleChain()
	before := h.pageHit(words.Save)
	at := center(before.Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	field := h.pageHit(words.HitCondition).ID
	for i := 0; i < 8 && h.driver.Snapshot().Focused != field; i++ {
		h.key(gfx.KeyTab)
	}
	if h.driver.Snapshot().Focused != field {
		t.Fatal("Tab did not return to the hit count while holding Save")
	}
	if err := h.driver.Type("2"); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if latest := h.pageHit(words.Save); before.Disabled || latest.Disabled || before.ID == latest.ID {
		t.Fatal("changed inputs retained the old save button identity")
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if !p.debug.breakpointEdit.open || !slices.Equal(p.debug.breakpoints[doc.path], []debugBreakpoint{original}) {
		t.Fatal("release wrote the edited field")
	}
	h.clickNamed(words.Save)
	expected := original
	expected.hitCondition = "2"
	if p.debug.breakpointEdit.open || !slices.Equal(p.debug.breakpoints[doc.path], []debugBreakpoint{expected}) {
		t.Fatal("fresh Save changed more than the hit count")
	}
}
