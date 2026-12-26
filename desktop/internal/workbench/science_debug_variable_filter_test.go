package workbench

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestDebugRVariableFilterPreservesExpandedAncestors(t *testing.T) {
	price := &debugVarNode{name: "净 额", typeName: "<Double>", depth: 2, value: "private"}
	first := &debugVarNode{name: "first", typeName: "list", depth: 1, ref: 9, expanded: true, container: &debugVarContainer{
		ref: 9, nodes: []*debugVarNode{{name: "other", depth: 2}, price}, planned: true,
	}}
	collapsed := &debugVarNode{name: "hidden", depth: 1, ref: 8, container: &debugVarContainer{
		ref: 8, nodes: []*debugVarNode{{name: "净 额", depth: 2}}, complete: true,
	}}
	local := &debugVarNode{name: "Subtotal", typeName: "integer", depth: 1, value: "净 额"}
	scope := &debugVarNode{scope: true, locals: true, name: "Locals", expanded: true, container: &debugVarContainer{
		nodes: []*debugVarNode{first, collapsed, local}, complete: true,
	}}
	field := &debugVarNode{name: "TOTAL", depth: 1}
	watch := &debugVarNode{scope: true, name: "Watch: private", expanded: true, container: &debugVarContainer{
		nodes: []*debugVarNode{field}, complete: true,
	}}
	v := debugVariables{scopes: []*debugVarNode{scope}, watchRoots: []*debugVarNode{watch}, selected: local, filter: &debugRVariableFilter{}}
	check := func(text string, want ...*debugVarNode) {
		t.Helper()
		v.filter.input.SetText(text)
		for range 2 {
			if got := v.filteredRVariables(); !slices.Equal(got, want) || !slices.Equal(v.rows, want) {
				t.Fatalf("query %q gave %+v, want %+v", text, got, want)
			}
		}
	}
	check("  净 ", scope, first, price)
	if v.selected != nil || collapsed.expanded || first.container.loading {
		t.Fatal("an invisible row stayed editable or a hidden variable was read")
	}
	check("dOUB", scope, first, price)
	check("total", watch, field, scope, local)
	check("private")
	first.expanded = false
	v.version++
	check("净")
	first.expanded = true
	v.version++
	check("净", scope, first, price)
	v.registersView = true
	check("净")
	v.registersView = false
	check("净", scope, first, price)
	check("", watch, field, scope, first, first.container.nodes[0], price, first.container.status, collapsed, local)
	v.reset()
	if v.filter != nil {
		t.Fatal("another frame inherited the filter")
	}
}

func TestDebugRVariableFilterUsesTheCachedTreeOnly(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	d.section = debugSectionConsole
	d.vars.json = true
	d.vars.scopes[0].expanded = true
	d.watch.input = "unsent"
	h.app.invalidator.Invalidate()
	h.settle()
	h.click(debugRMoreMenuPoint(t, h))
	h.click(center(h.popupHit(h.shared("desktop.science.debug.filterVariables"))))
	label := h.shared("desktop.science.debug.filterNameOrType")
	h.settleUntil("the focused filter", func() bool {
		field, ok := h.findPageHit(label)
		return ok && field.ID == h.driver.Snapshot().Focused
	})
	h.typeText("净")
	h.settleUntil("the matching row", func() bool { return len(d.vars.rows) == 2 && d.vars.rows[1].name == "净 额" })
	h.key(gfx.KeyEscape)
	if d.vars.filter == nil || d.vars.filter.input.Text() != "" || len(d.vars.rows) <= 2 {
		t.Fatal("Escape did not restore the open tree")
	}
	h.typeText("not present")
	h.settleUntil("the empty search", func() bool { return h.shows(h.shared("desktop.science.debug.noVisibleMatches")) })
	h.key(gfx.KeyEscape)
	h.key(gfx.KeyEscape)
	if d.vars.filter != nil || d.watch.input != "unsent" || d.section != debugSectionThreads || d.vars.json || len(k.inspections) != 0 {
		t.Fatal("search changed the evaluation draft, inspected a variable or lost the selected view")
	}
}
