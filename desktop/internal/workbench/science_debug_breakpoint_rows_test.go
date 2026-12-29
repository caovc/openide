package workbench

import (
	"testing"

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
