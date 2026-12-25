package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestDebugRFieldExpressionsBelongToTheDisplayedObject(t *testing.T) {
	var d debugState
	d.addSession(&debugSession{})
	debugLocalFixture(&d)
	scope := d.vars.scopes[0]
	scope.expanded = true
	field := &debugVarNode{name: "net price", typeName: "<double>", depth: 2, parentRef: 21}
	object := &debugVarNode{
		name: "table", typeName: "<data.frame>", depth: 1, parentRef: scope.ref, ref: field.parentRef, expanded: true,
		container: &debugVarContainer{ref: field.parentRef, complete: true, nodes: []*debugVarNode{field}},
	}
	scope.container.nodes = append(scope.container.nodes, object)
	const frame = "base::environment()"
	for _, tc := range []struct{ parent, child string }{
		{"table", "net price"}, {"成本 表", "总额"}, {"a`b", "if"}, {"list", "name\"]; stop('oops'); [\""},
	} {
		object.name, field.name = tc.parent, tc.child
		copyText, watch := d.variableExpressions(field)
		key := strconv.Quote(tc.child)
		if copyText != scienceObjectRootIn(tc.parent, frame)+"[["+key+"]]" ||
			watch != "base::.subset2("+scienceObjectLookup(tc.parent, frame)+", "+key+")" {
			t.Fatalf("incorrect expression for %q and %q: %q, %q", tc.parent, tc.child, copyText, watch)
		}
	}
	reject := func(node *debugVarNode) {
		t.Helper()
		if copyText, watch := d.variableExpressions(node); copyText != "" || watch != "" {
			t.Fatalf("offered expressions for an unavailable field: %q, %q", copyText, watch)
		}
	}
	detached := *field
	reject(&detached)
	object.container.nodes = append(object.container.nodes, &detached)
	reject(field)
	object.container.nodes = object.container.nodes[:1]
	for _, name := range []string{"1", "", "line\nbreak", "\x00", "\xff"} {
		field.name = name
		reject(field)
	}
	field.name = "value"
	for _, flag := range []*bool{&object.expanded, &scope.expanded, &object.container.complete, &object.container.omittedDuplicate} {
		*flag = !*flag
		reject(field)
		*flag = !*flag
	}
	d.state = "running"
	reject(field)
}

func TestDebugRLocalExpressionsAreSymbols(t *testing.T) {
	var d debugState
	s := &debugSession{adapterID: integrations.R.DebugAdapterID}
	d.addSession(s)
	d.vars.scopes = []*debugVarNode{{ref: 7, scope: true, locals: true}, {ref: 8, scope: true, name: "Locals"}}
	for _, tc := range []struct{ name, expected string }{
		{"marker", "marker"},
		{"dispatch()", "`dispatch()`"},
		{"if", "`if`"},
		{"净 额", "`净 额`"},
		{"a`b\\c", "`a\\`b\\\\c`"},
		{"x`; stop('oops'); `y", "`x\\`; stop('oops'); \\`y`"},
		{"..1", `base::get("..1", envir = base::environment(), inherits = FALSE)`},
		{"line\nname", `base::get("line\u000aname", envir = base::environment(), inherits = FALSE)`},
	} {
		node := &debugVarNode{name: tc.name, parentRef: 7, depth: 1}
		copyText, watch := d.variableExpressions(node)
		if copyText != tc.expected || watch != scienceObjectLookup(tc.name, "base::environment()") {
			t.Errorf("%q: copy %q, watch %q, want %q and a frame-local lookup", tc.name, copyText, watch, tc.expected)
		}
	}
	for _, node := range []*debugVarNode{
		d.vars.scopes[0],
		{name: "child", parentRef: 7, depth: 2},
		{name: "other", parentRef: 8, depth: 1},
		{name: "detached", parentRef: 0, depth: 1},
		{name: "bad\x00name", parentRef: 7, depth: 1},
		{name: "\xff", parentRef: 7, depth: 1},
	} {
		if copyText, watch := d.variableExpressions(node); copyText != "" || watch != "" {
			t.Errorf("invented an expression for %q: %q, %q", node.name, copyText, watch)
		}
	}
	node := &debugVarNode{name: "child", depth: 2, evaluateName: "parent[[1]]"}
	if copyText, watch := d.variableExpressions(node); copyText != node.evaluateName || watch != node.evaluateName {
		t.Fatal("discarded the adapter's explicit evaluation name")
	}
	s.adapterID = "other"
	node = &debugVarNode{name: "marker", parentRef: 7, depth: 1}
	if copyText, watch := d.variableExpressions(node); copyText != "marker" || watch != "" {
		t.Fatal("changed another adapter's copy or watch action")
	}
}

func TestDebugRLocalExpressionsKeepManualWatches(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.frames = []core.DebugStackFrame{{ID: 40}, {ID: 41}}
	d.vars.frame = 1
	check := func(expected string) {
		t.Helper()
		req := k.request(t, h, "evaluate")
		if req.FrameID == nil || *req.FrameID != 41 || req.Context != "watch" || req.Expression != expected {
			t.Fatalf("evaluated the wrong watch or frame: %+v", req)
		}
		deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "42"}})
	}
	const lookup = `base::get("marker", envir = base::environment(), inherits = FALSE)`
	d.vars.scopes = []*debugVarNode{{ref: 7, scope: true, locals: true}}
	_, expression := d.variableExpressions(&debugVarNode{name: "marker", parentRef: 7, depth: 1})
	a.addDebugWatchExpression(p, expression, "marker")
	check(lookup)
	d.watch.valuesCleared()
	if d.watch.entries[0].label != "marker" || d.watch.entries[0].value != "" {
		t.Fatal("a cleared watch must retain its label, not its old value")
	}
	d.watch.beginEdit(0)
	if d.watch.edit.Text() != lookup {
		t.Fatal("editing the generated watch did not show its R source")
	}
	d.watch.edit.SetText("marker + 1")
	a.commitDebugWatchEdit(p)
	check("marker + 1")
	d.watch.input = "marker"
	a.addDebugWatch(p)
	check("marker")
	if d.watch.entries[0].label != "" || d.watch.entries[1].label != "" || d.watch.input != "" {
		t.Fatal("manual watches retained a generated label or the submitted input")
	}
}
