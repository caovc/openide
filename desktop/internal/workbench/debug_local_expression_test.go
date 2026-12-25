package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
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
		copyText, watch := d.variableExpressions(i18n.English, field)
		key := strconv.Quote(tc.child)
		if copyText != scienceObjectRootIn(tc.parent, frame)+"[["+key+"]]" ||
			!strings.Contains(watch, `n=`+strconv.Quote(tc.parent)+`,e=base::environment(),keys=base::c(`+key+`)`) ||
			!strings.Contains(watch, "base::.subset2(v,i)") {
			t.Fatalf("incorrect expression for %q and %q: %q, %q", tc.parent, tc.child, copyText, watch)
		}
	}
	reject := func(node *debugVarNode) {
		t.Helper()
		if copyText, watch := d.variableExpressions(i18n.English, node); copyText != "" || watch != "" {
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
		copyText, watch := d.variableExpressions(i18n.English, node)
		if copyText != tc.expected || !strings.Contains(watch, `n=`+strconv.Quote(tc.name)+`,e=base::environment()`) ||
			!strings.Contains(watch, "base::bindingIsActive(n,e)") || !strings.Contains(watch, `base::get("item",envir=box,inherits=FALSE)`) ||
			!strings.Contains(watch, `!isNamespaceLoaded("rlang")`) || !strings.Contains(watch, `rlang::env_binding_are_lazy(box,"item")`) {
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
		if copyText, watch := d.variableExpressions(i18n.English, node); copyText != "" || watch != "" {
			t.Errorf("invented an expression for %q: %q, %q", node.name, copyText, watch)
		}
	}
	node := &debugVarNode{name: "child", depth: 2, evaluateName: "parent[[1]]"}
	if copyText, watch := d.variableExpressions(i18n.English, node); copyText != node.evaluateName || watch != node.evaluateName {
		t.Fatal("discarded the adapter's explicit evaluation name")
	}
	s.adapterID = "other"
	node = &debugVarNode{name: "marker", parentRef: 7, depth: 1}
	if copyText, watch := d.variableExpressions(i18n.English, node); copyText != "marker" || watch != "" {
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
	lookup := debugRLocalWatch(i18n.English, "marker")
	d.vars.scopes = []*debugVarNode{{ref: 7, scope: true, locals: true}}
	_, expression := d.variableExpressions(i18n.English, &debugVarNode{name: "marker", parentRef: 7, depth: 1})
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

func TestDebugRHistoryKeepsGeneratedSourceBehindItsLabel(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	const path = "dispatch()"
	expression := debugRLocalWatch(i18n.English, path)
	w.rememberExpression(path)
	a.addDebugWatchExpression(p, expression, path)
	watch := k.request(t, h, "evaluate")
	deliverInspection(h, p, watch, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "12"}})
	a.invalidator.Invalidate()
	h.settle()
	var tip string
	for _, label := range h.driver.Snapshot().Labels {
		if label.Value != path {
			continue
		}
		at := center(label.Bounds)
		if err := h.driver.Move(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		tip = a.root.HoveredText().Text
		break
	}
	if tip != path+"\n"+expression {
		t.Fatalf("the generated watch lost its complete tooltip: %q", tip)
	}
	a.removeDebugWatch(p, 0)
	a.invalidator.Invalidate()
	h.settle()
	h.clickNamed(a.text.Debug.Watches)
	generated := path + " · " + a.text.Debug.Watches
	// Stack frames underneath the picker also expose RoleOption.
	layer := h.pageHit(generated).Layer
	var options []string
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleOption && hit.Layer == layer {
			options = append(options, hit.Label)
		}
	}
	if len(options) != 2 || options[0] != path || options[1] != generated {
		t.Fatalf("history confused a function call and a binding: %q", options)
	}
	h.click(center(h.popupHit(generated)))
	if w.input != expression || w.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("picking a generated history item ran code or inserted its label")
	}
	a.evaluateDebugInput(p)
	req := k.request(t, h, "evaluate")
	if req.Expression != expression || req.Context != "repl" || w.evaluated == nil || w.evaluated.label != path {
		t.Fatal("history did not retain the exact lookup with a short result label")
	}
	for i := range maxWatchHistory {
		w.rememberExpression(strconv.Itoa(i))
	}
	if len(w.history) != maxWatchHistory || len(w.historyLabels) != 0 {
		t.Fatal("discarded lookup retained a stale history label")
	}
}

func TestDebugRNestedFieldRequiresVisibleUnambiguousAncestors(t *testing.T) {
	var d debugState
	d.addSession(&debugSession{})
	debugLocalFixture(&d)
	scope := d.vars.scopes[0]
	scope.expanded = true
	add := func(parent *debugVarNode, name, kind string, ref int64) *debugVarNode {
		n := &debugVarNode{name: name, typeName: kind, ref: ref, parentRef: parent.ref, parent: parent, depth: parent.depth + 1, expanded: true, container: &debugVarContainer{ref: ref, complete: true}}
		parent.container.nodes = append(parent.container.nodes, n)
		return n
	}
	root := add(scope, "model", "<list>", 10)
	fit := add(root, "拟合 甲", "<list>", 11)
	table := add(fit, "result", "<data.frame>", 12)
	key := add(table, "净 额", "<double>", 0)
	const readable = `model[["拟合 甲"]][["result"]][["净 额"]]`
	watched := debugRLocalWatch(i18n.English, "model", "拟合 甲", "result", "净 额")
	check := func(ok bool) {
		t.Helper()
		copyText, watch := d.variableExpressions(i18n.English, key)
		if ok && (copyText != readable || watch != watched) || !ok && (copyText != "" || watch != "") {
			t.Fatalf("unexpected expressions at valid=%t: copy=%q, watch=%q", ok, copyText, watch)
		}
	}
	check(true)
	for _, ancestor := range []*debugVarNode{root, fit, table} {
		for _, flag := range []*bool{&ancestor.expanded, &ancestor.container.complete, &ancestor.container.loading, &ancestor.container.omittedDuplicate} {
			*flag = !*flag
			check(false)
			*flag = !*flag
		}
		typ := ancestor.typeName
		ancestor.typeName = "<environment>"
		check(false)
		ancestor.typeName = typ
		ancestor.container.ref++
		check(false)
		ancestor.container.ref--
		duplicate := *ancestor.container.nodes[0]
		ancestor.container.nodes = append(ancestor.container.nodes, &duplicate)
		check(false)
		ancestor.container.nodes = ancestor.container.nodes[:1]
	}
	for _, name := range []string{"", "1", "a\nb", "\x00"} {
		fit.name = name
		check(false)
	}
	fit.name = "拟合 甲"
	// The same adapter reference at another path cannot identify the row.
	alias := add(root, "别名", "<list>", fit.ref)
	table.parent = alias
	check(false)
	table.parent = fit
	table.depth++
	check(false)
	table.depth--
	table.parent = nil
	check(false)
	table.parent = fit
	check(true)
	d.vars.scopes = nil
	check(false)
}

func TestDebugRNestedFieldActionRejectsLateClicks(t *testing.T) {
	for _, change := range []string{"closed branch", "frame", "session round trip", "project closing", "resumed"} {
		t.Run(change, func(t *testing.T) {
			p := &project{}
			a := &App{project: p}
			d := &p.debug
			d.addSession(&debugSession{})
			debugLocalFixture(d)
			current := a.debugVariableActionGuard(p, true)
			if !current() {
				t.Fatal("fresh field action disabled")
			}
			switch change {
			case "closed branch":
				d.vars.version++
			case "frame":
				d.vars.reset()
			case "session round trip":
				d.addSession(&debugSession{})
				d.selectSession(0)
			case "project closing":
				a.closingProject = true
			case "resumed":
				d.state = "running"
			}
			if current() {
				t.Fatal("an old field menu can still copy or evaluate")
			}
		})
	}
}
