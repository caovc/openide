package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRBreakpointRowActions(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	a, d := h.app, &p.debug
	doc := openDebugRLocalScript(t, h, "score.R", "x <- 1\ny <- 2\nz <- 3\n")
	other := openDebugRLocalScript(t, h, "extra.R", "x <- 4\n")
	point := debugBreakpoint{line: 2, condition: "x > 0", hitCondition: "2", logMessage: "value {x}"}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: {point}}
	show := func() {
		t.Helper()
		a.openToolWindow(itemDebug)
		p.panels.breakpointsOpen = true
		h.redraw()
		h.settleChain()
	}
	show()
	const label = "score.R:2"
	row := h.pageHit(label)
	for n := 0; n < 12 && h.driver.Snapshot().Focused != row.ID; n++ {
		h.key(gfx.KeyTab)
	}
	if h.driver.Snapshot().Focused != row.ID {
		t.Fatal("a keyboard user could not focus the breakpoint")
	}
	h.key(gfx.KeyEnter)
	h.settleChain()
	if line, _ := doc.view.Caret(); line != 1 || a.selectedEditorDocument() != doc || p.panels.breakpointsOpen ||
		len(d.breakpoints[doc.path]) != 1 || d.breakpoints[doc.path][0] != point {
		t.Fatal("Enter must preserve options and go to the requested line")
	}
	show()
	remove := h.shared("debugger.removeBreakpoint") + " · " + label
	at := center(h.pageHit(remove).Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.breakpoints[other.path] = []debugBreakpoint{{line: 1}}
	h.redraw()
	h.settle()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if !p.panels.breakpointsOpen || len(d.breakpoints) != 2 {
		t.Fatal("a resort redirected a held delete")
	}
	h.clickNamed(remove)
	if !p.panels.breakpointsOpen || len(d.breakpoints) != 1 || len(d.breakpoints[other.path]) != 1 {
		t.Fatal("explicit removal must leave the other row and the dialog intact")
	}
	h.rightClickNamed("extra.R:1")
	h.popupClick(h.shared("debugger.removeBreakpoint"))
	if len(d.breakpoints) != 0 || !p.panels.breakpointsOpen {
		t.Fatal("context removal did not keep the dialog open")
	}
}

func TestDebugBreakpointOtherAdapterKeepsRowAction(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	doc := openDebugRLocalScript(t, h, "score.go", "package score\n")
	p.debug.breakpoints = map[string][]debugBreakpoint{doc.path: {{line: 1}}}
	h.app.openToolWindow(itemDebug)
	p.panels.breakpointsOpen = true
	h.redraw()
	h.settle()
	h.clickNamed("score.go:1")
	if len(p.debug.breakpoints) != 0 || !p.panels.breakpointsOpen {
		t.Fatal("generic breakpoint list behavior changed")
	}
}

func movedRBreakpointFixture(t *testing.T, h *harness, p *project) (debugBreakpointRow, *document, string) {
	t.Helper()
	doc := openDebugRLocalScript(t, h, "score.R", "x <- 1\n\nprint(x)\nx + 1\n")
	openDebugRLocalScript(t, h, "other.R", "x <- 2\n")
	d, s := &p.debug, p.debug.activeSession()
	s.captureDebugScripts(p)
	point := debugBreakpoint{line: 2, condition: "x > 0", hitCondition: "2", logMessage: "value {x}"}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: {point}}
	line := int64(3)
	s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: doc.path, RequestedLine: &point.line, ID: 6, Verified: true, Line: &line})
	h.app.openToolWindow(itemDebug)
	p.panels.breakpointsOpen = true
	h.redraw()
	h.settleChain()
	label := i18n.SharedFormat(h.app.language(), "desktop.science.debug.jumpBoundLine", map[string]string{"line": "3"})
	return debugBreakpointRow{path: doc.path, breakpoint: point}, doc, label
}

func TestDebugRBreakpointJumpToBoundLine(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	debugLocalFixture(&p.debug)
	row, doc, label := movedRBreakpointFixture(t, h, p)
	h.rightClickNamed("score.R:2")
	h.popupClick(label)
	h.settleChain()
	if line, _ := doc.view.Caret(); line != 2 || h.app.selectedEditorDocument() != doc || p.panels.breakpointsOpen || !row.current(p) {
		t.Fatal("jumping to the Ark binding must preserve the request and its options")
	}
	p.panels.breakpointsOpen = true
	h.redraw()
	h.settleChain()
	h.clickNamed("score.R:2")
	if line, _ := doc.view.Caret(); line != 1 || !row.current(p) {
		t.Fatal("the row should still select the requested line")
	}
}

func TestDebugRBreakpointHeldBoundJump(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	s := d.activeSession()
	row, doc, label := movedRBreakpointFixture(t, h, p)
	h.rightClickNamed("score.R:2")
	at := center(h.popupHit(label))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	newLine := int64(4)
	s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: doc.path, RequestedLine: &row.breakpoint.line, ID: 6, Verified: true, Line: &newLine})
	h.redraw()
	h.settle()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if !p.panels.breakpointsOpen || h.app.selectedEditorDocument() == doc || !row.current(p) {
		t.Fatal("a new binding redirected the held action")
	}
}

func TestDebugRBreakpointBoundJumpExpires(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	s := d.activeSession()
	row, doc, label := movedRBreakpointFixture(t, h, p)
	get := func() debugRBoundLine { return a.rBoundLine(p, row) }
	initial := get()
	if initial.line != 3 {
		t.Fatal("missing Ark binding")
	}
	changed := func(why string) {
		t.Helper()
		if get() == initial {
			t.Fatalf("stale jump survived %s", why)
		}
	}
	p.trust.revision++
	changed("a trust change")
	p.trust.revision--
	d.vars.sourceSerial++
	changed("leaving the active session")
	d.vars.sourceSerial--
	points := d.breakpoints[doc.path]
	points[0].condition = "x == 2"
	changed("a new condition")
	points[0] = row.breakpoint
	reports := s.bindings.reports[doc.path]
	report := reports[2]
	for _, line := range []int64{0, 2, 90} {
		updated := report
		updated.Line = &line
		reports[2] = updated
		if get().line != 0 {
			t.Fatalf("unexpected jump to %d", line)
		}
	}
	reports[2] = report
	s.adapterID = "other"
	changed("a different adapter")
	debugLocalFixture(d)
	h.rightClickNamed("score.R:2")
	h.popupHit(label)
	s.bindings.scripts[doc.path] = debugScriptVersion{edited: true}
	h.redraw()
	h.settleChain()
	if h.showsControl(label) {
		t.Fatal("still offering an obsolete source line")
	}
	h.popupClick(h.shared("git.jumpToSource"))
	if line, _ := doc.view.Caret(); line != 1 || !row.current(p) {
		t.Fatal("ordinary source navigation was lost after an edit")
	}
}
