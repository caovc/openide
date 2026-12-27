package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugRFunctionBreakpointsFollowTheSession(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	session := d.activeSession()
	ark := conditionAdapter()
	session.adapter, session.adapterID = ark, ark.Declaration.AdapterID
	d.functionName = "draft"
	d.functionBreakpoints = []core.DebugFunctionBreakpoint{{Name: "calculateTotal", Enabled: true}}
	p.panels.breakpointsOpen = true
	h.redraw()
	h.settle()
	labels := a.text.Debug.Breakpoint
	note := h.shared("desktop.science.debug.functionLine")
	other := h.shared("desktop.science.debug.otherFunctions")
	if !h.shows(note) || !h.shows(other) || h.showsControl(labels.FunctionName) || h.showsControl(labels.AddFunction) {
		t.Fatal("Ark advertised function breakpoints or hid stored ones")
	}
	// A pending Add from a different debugger must not send anything.
	a.addFunctionBreakpoint(p)
	if len(d.functionBreakpoints) != 1 || d.functionName != "draft" || session.functionRevision.Load() != 0 {
		t.Fatal("sent or discarded another adapter's breakpoint draft")
	}
	h.clickNamed(labels.FunctionRow("calculateTotal"))
	h.settle()
	if len(d.functionBreakpoints) != 0 || h.shows(other) || !h.shows(note) || session.functionRevision.Load() != 0 {
		t.Fatal("removal did not stay local to the saved list")
	}
	// A third-party adapter may also use R as its DAP adapter ID.
	d.adapters[d.selectedAdapter] = ark
	session.adapter.PluginID = "other"
	h.redraw()
	h.settle()
	if !h.showsControl(labels.FunctionName) || !h.showsControl(labels.AddFunction) || h.shows(note) || d.functionName != "draft" {
		t.Fatal("another adapter lost its function entry field or draft")
	}
}

func TestDebugRFunctionBreakpointsBeforeLaunch(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	d := &p.debug
	d.adapters[d.selectedAdapter] = conditionAdapter()
	p.panels.breakpointsOpen = true
	h.redraw()
	h.settle()
	if h.showsControl(h.app.text.Debug.Breakpoint.FunctionName) || !h.shows(h.shared("desktop.science.debug.functionLine")) {
		t.Fatal("offered a function breakpoint before the selected Ark launch")
	}
	d.adapters[d.selectedAdapter].PluginID = "other"
	h.redraw()
	h.settle()
	if !h.showsControl(h.app.text.Debug.Breakpoint.FunctionName) {
		t.Fatal("other adapter cannot configure function breakpoints before launch")
	}
}
