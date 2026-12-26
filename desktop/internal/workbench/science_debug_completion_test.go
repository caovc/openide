package workbench

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func debugLocalFixture(d *debugState) {
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.state = "paused"
	d.frames = []core.DebugStackFrame{{ID: 15, Name: "inner()"}, {ID: 33, Name: "outer()"}}
	d.vars.scopes = []*debugVarNode{
		{scope: true, locals: true, ref: 5, name: "Locals", container: &debugVarContainer{ref: 5, complete: true, nodes: []*debugVarNode{
			{name: "localA", typeName: "<double>", depth: 1, parentRef: 5},
			{name: "localB", typeName: "function", depth: 1, parentRef: 5},
			{name: "净 额", depth: 1, parentRef: 5},
			{name: "dispatch()", depth: 1, parentRef: 5},
			{name: "..1", depth: 1, parentRef: 5},
			{name: "nested", depth: 2, parentRef: 5},
			{name: "foreign", depth: 1, parentRef: 8},
			{name: "lazy", depth: 1, parentRef: 5, typeName: "promise"},
			{name: "lazyArg", depth: 1, parentRef: 5, typeName: "<call>"},
			{name: "lazyAlias", depth: 1, parentRef: 5, typeName: "<symbol>"},
			{name: "active", depth: 1, parentRef: 5, typeName: "<active binding>"},
		}}},
		{scope: true, ref: 8, name: "Locals", container: &debugVarContainer{ref: 8, nodes: []*debugVarNode{{name: "global", depth: 1, parentRef: 8}}}},
	}
}

func debugCompletionLabels(m *debugLocalCompletion) []string {
	if m == nil {
		return nil
	}
	var names []string
	for _, item := range m.choices.edits.Items {
		names = append(names, item.Label)
	}
	return names
}

func TestDebugRLocalCompletionUsesOnlyTheLoadedScope(t *testing.T) {
	var d debugState
	d.addSession(&debugSession{})
	debugLocalFixture(&d)
	var field ui.Field
	open := func(code string) *debugLocalCompletion {
		t.Helper()
		field.SetText(code)
		if !d.openLocalCompletion(field.ID, field.GetEditor()) {
			t.Fatal("the loaded frame had no completion")
		}
		return d.watch.completion
	}
	all := open("")
	want := []string{"localA", "localB", "净 额", "dispatch()", "..1"}
	if got := debugCompletionLabels(all); !slices.Equal(got, want) {
		t.Fatalf("local names %q, want %q", got, want)
	}
	expected := []string{"localA", "localB", "`净 额`", "`dispatch()`", `base::get("..1", envir = base::environment(), inherits = FALSE)`}
	for i, item := range all.choices.edits.Items {
		if item.Insert != expected[i] || item.InsideCall {
			t.Fatalf("name %q became %q", item.Label, item.Insert)
		}
	}
	for _, draft := range []string{"# lo", `"lo`, "list$lo", "stats::lo", "obj@lo", "missing"} {
		if got := debugCompletionLabels(open(draft)); len(got) != 0 {
			t.Fatalf("unexpected candidates in %q: %q", draft, got)
		}
	}
	const draft = "净值 + loTail + 3"
	field.SetText(draft)
	editor := field.GetEditor()
	editor.MoveTo(len([]rune("净值 + lo")), false)
	if !d.openLocalCompletion(field.ID, editor) || !d.insertLocalCompletion(d.watch.completion, editor, 1) || d.watch.input != "净值 + localB + 3" {
		t.Fatalf("replaced the wrong token: %q", editor.String())
	}
	if !editor.Undo() || editor.String() != draft {
		t.Fatalf("undo gave %q", editor.String())
	}
	field.Select(0, 2)
	if d.openLocalCompletion(field.ID, editor) {
		t.Fatal("replaced a selection")
	}
}

func TestDebugRLocalCompletionRejectsStaleSelections(t *testing.T) {
	for _, what := range []string{"frame", "step", "session", "variables", "caret", "draft", "resume", "adapter"} {
		t.Run(what, func(t *testing.T) {
			var d debugState
			d.addSession(&debugSession{})
			debugLocalFixture(&d)
			var f ui.Field
			f.SetText("lo")
			e := f.GetEditor()
			if !d.openLocalCompletion(f.ID, e) {
				t.Fatal("could not open")
			}
			offered := d.watch.completion
			switch what {
			case "frame":
				d.vars.frame = 1
			case "step":
				d.clearStop()
				debugLocalFixture(&d)
			case "session":
				d.addSession(&debugSession{})
				d.selectSession(0)
			case "variables":
				d.vars.version++
			case "caret":
				e.MoveTo(0, false)
			case "draft":
				e.Insert("d")
			case "resume":
				d.state = "running"
			case "adapter":
				d.activeSession().adapterID = "other"
			}
			before := e.String()
			if d.insertLocalCompletion(offered, e, 0) || before != e.String() {
				t.Fatalf("applied stale item to %q", e.String())
			}
			if (what == "resume" || what == "adapter") && d.openLocalCompletion(f.ID, e) {
				t.Fatal("completion outside a paused R frame")
			}
		})
	}
}

func TestDebugRLocalCompletionUsesOnlyVisibleNamedFields(t *testing.T) {
	var d debugState
	d.addSession(&debugSession{})
	debugLocalFixture(&d)
	scope := d.vars.scopes[0]
	scope.expanded = true
	table := &debugVarNode{name: "sales", typeName: "<data.frame>", depth: 1, parentRef: scope.ref, ref: 18, expanded: true}
	scope.container.nodes = append(scope.container.nodes, table)
	c := &debugVarContainer{ref: table.ref, complete: true, nodes: []*debugVarNode{
		{name: "net price", typeName: "<double>", depth: 2, parentRef: table.ref},
		{name: "gross", typeName: "<double>", depth: 2, parentRef: table.ref},
		{name: "profit", value: "1", depth: 2, parentRef: table.ref},
		{name: "profit", value: "2", depth: 2, parentRef: table.ref},
		{name: "1", depth: 2, parentRef: table.ref},
		{name: "", depth: 2, parentRef: table.ref},
		{name: "other", depth: 2, parentRef: 99},
		{name: "grandchild", depth: 3, parentRef: table.ref},
		{name: "later", typeName: "<promise>", depth: 2, parentRef: table.ref},
		{name: "active", typeName: "<active binding>", depth: 2, parentRef: table.ref},
	}}
	table.container = c
	var field ui.Field
	check := func(text string, want ...string) {
		t.Helper()
		field.SetText(text)
		if !d.openLocalCompletion(field.ID, field.GetEditor()) {
			t.Fatal("could not open completion")
		}
		if got := debugCompletionLabels(d.watch.completion); !slices.Equal(got, want) {
			t.Fatalf("completion in %q: %q, want %q", text, got, want)
		}
	}
	check("sales$", "net price", "gross")
	check("sales$gr", "gross")
	for _, txt := range []string{"# sales$", "\"sales$", "object$sales$", "outer::sales$", "other$", "get('sales')$"} {
		check(txt)
	}
	const draft = "sum(sales$neOld)"
	field.SetText(draft)
	editor := field.GetEditor()
	editor.MoveTo(len("sum(sales$ne"), false)
	if !d.openLocalCompletion(field.ID, editor) || !d.insertLocalCompletion(d.watch.completion, editor, 0) ||
		d.watch.input != "sum(sales$`net price`)" || !editor.Undo() || editor.String() != draft {
		t.Fatalf("incorrect field replacement or undo: %q", editor.String())
	}
	for _, flag := range []*bool{&scope.expanded, &table.expanded, &c.complete, &c.loading, &c.omittedDuplicate, &d.vars.json, &d.vars.registersView} {
		*flag = !*flag
		check("sales$")
		*flag = !*flag
	}
	c.failure = "unavailable"
	check("sales$")
	c.failure = ""
	table.typeName = "<environment>"
	check("sales$")
	table.typeName = "<list>"
	check("sales$", "net price", "gross")
	offered := d.watch.completion
	table.expanded = false
	d.vars.version++
	if d.insertLocalCompletion(offered, editor, 0) || editor.String() != "sales$" {
		t.Fatal("a closed variable still accepted a field completion")
	}
}

func debugEvaluateLabel(a *App) string {
	return i18n.SharedFormat(a.language(), "desktop.debug.evaluatePlaceholder", map[string]string{
		"evaluate": shortcuts.Keycaps(debugEvaluateChord), "watch": shortcuts.Keycaps(debugAddWatchChord),
	})
}

func TestDebugRLocalCompletionInsertsWithoutEvaluation(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	h.app.invalidator.Invalidate()
	h.typeInto(debugEvaluateLabel(h.app), func() { d.watch.input = "" }, "lo")
	trigger := gfx.KeyEvent{Key: gfx.KeySpace, Modifiers: gfx.ModifierControl}
	if h.app.debugLocalKey(trigger) {
		t.Fatal("handled a shortcut outside the expression field")
	}
	trigger.Target, trigger.Release = d.watch.fieldID, true
	if h.app.debugLocalKey(trigger) {
		t.Fatal("handled a shortcut release")
	}
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if names := debugCompletionLabels(d.watch.completion); !slices.Equal(names, []string{"localA", "localB"}) {
		t.Fatalf("Ctrl+Space did not offer frame names: %q", names)
	}
	h.key(gfx.KeyDown)
	h.key(gfx.KeyEnter)
	h.settle()
	if d.watch.input != "localB" || d.watch.completion != nil || d.watch.evaluated != nil || len(d.watch.entries) != 0 || len(k.inspections) != 0 {
		t.Fatalf("completion did more than insert a name: %q, calls %+v", d.watch.input, k.inspections)
	}
	h.key(gfx.KeyEnter)
	req := k.request(t, h, "evaluate")
	if req.FrameID == nil || *req.FrameID != 15 || req.Expression != "localB" || req.Context != "repl" {
		t.Fatalf("evaluation went to the wrong frame: %+v", req)
	}
	deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1"}})
}

func TestDebugRLocalCompletionButtonKeepsTheCaret(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	h.app.invalidator.Invalidate()
	h.typeInto(debugEvaluateLabel(h.app), func() { d.watch.input = "" }, "1 + loc")
	h.clickNamed(h.shared("desktop.science.debug.completeLocal"))
	if names := debugCompletionLabels(d.watch.completion); !slices.Equal(names, []string{"localA", "localB"}) {
		t.Fatalf("button did not open at the caret, got %q, focus on field %v", names, h.driver.Snapshot().Focused == d.watch.fieldID)
	}
	point := center(h.popupHit("localB"))
	if err := h.driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if d.watch.input != "1 + localB" || d.watch.completion != nil || h.driver.Snapshot().Focused != d.watch.fieldID || len(k.inspections) != 0 {
		t.Fatalf("after click, draft %q, focus on field %v, calls %+v", d.watch.input, h.driver.Snapshot().Focused == d.watch.fieldID, k.inspections)
	}
}

func TestDebugRLocalCompletionResolvesOnlyTheDisplayedPath(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	scope := d.vars.scopes[0]
	scope.expanded = true
	add := func(parent *debugVarNode, name, typ string, ref int64) *debugVarNode {
		node := &debugVarNode{name: name, typeName: typ, ref: ref, depth: parent.depth + 1, parentRef: parent.ref, parent: parent,
			expanded: true, container: &debugVarContainer{ref: ref, complete: true}}
		parent.container.nodes = append(parent.container.nodes, node)
		return node
	}
	model := add(scope, "model", "<list>", 14)
	fit := add(model, "拟合 甲", "<list>", 15)
	result := add(fit, "result", "<data.frame>", 16)
	amount := add(result, "净 额", "<double>", 0)
	add(add(scope, "result", "<list>", 17), "净额 local", "<double>", 0)
	var field ui.Field
	const prefix = "sum(model$`拟合 甲`$result$净"
	const draft = prefix + "Old)"
	check := func(want ...string) {
		t.Helper()
		field.SetText(draft)
		e := field.GetEditor()
		e.MoveTo(len([]rune(prefix)), false)
		if !d.openLocalCompletion(field.ID, e) {
			t.Fatal("the expression field had no frame")
		}
		if got := debugCompletionLabels(d.watch.completion); !slices.Equal(got, want) {
			t.Fatalf("unexpected labels: %q, want %q", got, want)
		}
	}
	check("净 额")
	offered := d.watch.completion
	d.vars.selection += 2 // Away and back before the click arrives.
	if d.insertLocalCompletion(offered, field.GetEditor(), 0) || field.Text() != draft {
		t.Fatal("accepted a field from another selection")
	}
	for _, node := range []*debugVarNode{model, fit, result, amount} {
		c := node.parent.container
		duplicate := *node
		duplicate.expanded = false
		c.nodes = append(c.nodes, &duplicate)
		check()
		c.nodes = c.nodes[:len(c.nodes)-1]
	}
	for _, flag := range []*bool{&scope.expanded, &model.expanded, &fit.expanded, &result.expanded, &fit.container.complete, &fit.container.loading, &fit.container.omittedDuplicate} {
		*flag = !*flag
		check()
		*flag = !*flag
	}
	result.parent = model
	check()
	result.parent = fit
	check("净 额")
	if !d.insertLocalCompletion(d.watch.completion, field.GetEditor(), 0) || d.watch.input != "sum(model$`拟合 甲`$result$`净 额`)" {
		t.Fatalf("bad field insertion: %q", field.Text())
	}
	d.frames = nil
	if d.openLocalCompletion(field.ID, field.GetEditor()) || d.localFields([]string{"model", "拟合 甲", "result"}) != nil {
		t.Fatal("offered a path without a frame")
	}
	h.settle()
	if len(k.inspections) != 0 || d.watch.evaluated != nil || len(d.watch.history) != 0 {
		t.Fatal("a field completion sent an inspection or evaluation")
	}
}

func TestDebugRLocalCompletionNavigatesBeforeFirstPaint(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.watch.rememberExpression("previous()")
	a.invalidator.Invalidate()
	h.typeInto(debugEvaluateLabel(a), func() { d.watch.input = "" }, "lo")
	for _, event := range []gfx.KeyEvent{
		{Key: gfx.KeySpace, Modifiers: gfx.ModifierControl},
		{Key: gfx.KeyDown},
		{Key: gfx.KeyEnter},
	} {
		event.Target = d.watch.fieldID
		if !a.debugLocalKey(event) {
			t.Fatalf("debug expression ignored key %v", event.Key)
		}
	}
	h.settle()
	if d.watch.input != "localB" || d.watch.evaluated != nil || len(k.inspections) > 0 {
		t.Fatalf("wrong unpainted completion: %q", d.watch.input)
	}
}

func TestDebugRLocalHistoryKeepsDraftAndCaret(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	w.history = []string{"first()", "second()", "generated()"}
	w.historyLabels = map[string]string{"generated()": "model$fit"}
	a.invalidator.Invalidate()
	const draft = "净额 + 1"
	h.typeInto(debugEvaluateLabel(a), func() { w.input = "" }, draft)
	editor := a.debugLocalEditor(w.fieldID)
	editor.MoveTo(2, false)
	h.key(gfx.KeyUp)
	if w.input != "second()" {
		t.Fatalf("the most recent expression was %q", w.input)
	}
	editor.SetMarkedText("编", text.Range{})
	event := gfx.KeyEvent{Target: w.fieldID, Key: gfx.KeyDown}
	if a.debugLocalKey(event) || !editor.CompositionActive() {
		t.Fatal("recall interrupted the input method")
	}
	editor.CancelComposition()
	h.key(gfx.KeyUp)
	if w.input != "first()" {
		t.Fatalf("the oldest expression was %q", w.input)
	}
	// A watch added from the menu while browsing changes the history,
	// but Down still has to get back to the original draft.
	w.rememberExpression("third()")
	h.key(gfx.KeyDown)
	h.key(gfx.KeyDown)
	if w.input != draft || editor.Caret() != 2 || w.recall != nil {
		t.Fatalf("lost draft or Unicode caret: %q at %d", w.input, editor.Caret())
	}
	h.key(gfx.KeyUp)
	h.typeText(" + 4")
	if a.debugLocalKey(event) || w.input != "third() + 4" || w.recall != nil {
		t.Fatalf("recall overwrote an edit: %q", w.input)
	}
	event.Key = gfx.KeyUp
	editor.MoveTo(0, true)
	if a.debugLocalKey(event) {
		t.Fatal("recalled over a selection")
	}
	editor.MoveTo(0, false)
	d.activeSession().adapterID = "other"
	if a.debugLocalKey(event) {
		t.Fatal("another adapter received R history")
	}
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.state = "running"
	if a.debugLocalKey(event) || len(k.inspections) != 0 || w.evaluated != nil {
		t.Fatal("browsing ran a request or continued into the running session")
	}
}

func TestDebugRLocalRefreshKeepsEvaluationsAndWatches(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	a.addDebugWatchExpression(p, "readOnce()", "")
	watch := k.request(t, h, "evaluate")
	d.watch.input = "marker <- 41"
	a.evaluateDebugInput(p)
	req := k.request(t, h, "evaluate")
	if req.Context != "repl" || watch.Context != "watch" || d.canRefreshScienceLocals() || d.hasLocalFrame() {
		t.Fatal("offered old locals while user code was running")
	}
	d.watch.input = "unfinished +"
	d.vars.selected = d.vars.scopes[0].container.nodes[0]
	d.watch.completion = &debugLocalCompletion{}
	guard := a.debugVariableActionGuard(p, true)
	a.refreshScienceDebugLocals(p, false)
	deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "41"}})
	scopes := k.request(t, h, "scopes")
	if scopes.FrameID == nil || *scopes.FrameID != 15 || d.canRefreshScienceLocals() || guard() ||
		len(d.vars.scopes) != 0 || d.vars.selected != nil || d.watch.completion != nil {
		t.Fatal("a new evaluation retained the previous tree, menu or completion")
	}
	a.refreshScienceDebugLocals(p, false)
	deliverInspection(h, p, watch, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1L"}})
	deliverInspection(h, p, scopes, core.DebugOperationResult{Kind: "scopes", Scopes: []core.DebugScope{{
		PresentationHint: "locals", VariablesReference: 19, Expensive: true,
	}}})
	if !d.canRefreshScienceLocals() {
		t.Fatal("the refresh action did not become available after the scope reply")
	}
	a.invalidator.Invalidate()
	h.settle()
	h.clickNamed(h.shared("desktop.science.debug.refreshLocals"))
	manual := k.request(t, h, "scopes")
	if manual.FrameID == nil || *manual.FrameID != 15 || d.watch.input != "unfinished +" ||
		d.watch.evaluated == nil || d.watch.evaluated.value != "41" || d.watch.entries[0].value != "1L" ||
		!slices.Equal(d.watch.history, []string{"readOnce()", "marker <- 41"}) {
		t.Fatalf("refresh replayed or cleared evaluations: %+v", d.watch)
	}
}

func TestDebugRLocalEvaluationCopyTracksDisplayedResult(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	w.input = "draft"
	e := &debugWatchEntry{expression: "sum(\n  data$净额)", value: "one\ntwo\nthree\nfour", request: "first"}
	w.evaluated = e
	copyItem := func(key, want string) {
		t.Helper()
		a.invalidator.Invalidate()
		h.settle()
		h.rightClickAt(h.pageHit(w.evaluated.expression).Bounds)
		h.click(center(h.popupHit(h.shared(key))))
		if got := h.driver.Clipboard(); got != want || w.input != "draft" || len(k.inspections) != 0 {
			t.Fatalf("copy changed the draft or ran a request, clipboard %q, want %q", got, want)
		}
	}
	copyItem("native.copyValue", e.value)
	copyItem("native.copyExpression", e.expression)
	delayed := a.copyDebugEvaluation(p, e, "debug.evaluate.copyValue", e.value)
	w.evaluated = &debugWatchEntry{expression: "price", failure: "object 'price' not found", request: "second"}
	copyItem("desktop.science.debug.copyMessage", w.evaluated.failure)
	delayed()
	if h.driver.Clipboard() != w.evaluated.failure {
		t.Fatal("a delayed copy used a previous evaluation")
	}
	delayed = a.copyDebugEvaluation(p, w.evaluated, "debug.evaluate.copyExpression", w.evaluated.expression)
	other := &debugSession{id: "other", ctx: p.ctx, adapterID: integrations.R.DebugAdapterID}
	d.addSession(other)
	debugLocalFixture(d)
	d.watch.evaluated = e
	delayed()
	d.removeSession(other)
	if h.driver.Clipboard() != w.evaluated.failure {
		t.Fatal("a delayed copy crossed sessions")
	}
}

func TestDebugRPausedExpressionsKeepSourceAndDoNotRetry(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	const body = "count <- count + 1L; count * 3L"
	const source = "{ " + body + " }"
	w.input = "/print " + source
	a.evaluateDebugInput(p)
	request := k.request(t, h, "evaluate")
	if request.Expression != "/print "+body || request.Context != "repl" || w.evaluated.expression != w.input ||
		!slices.Equal(w.history, []string{w.input}) {
		t.Fatalf("modified the draft or sent the wrong command: %+v", request)
	}
	a.finishDebugOperationError(p, d.activeSession(), request.OperationID, context.DeadlineExceeded)
	h.settle()
	if len(k.inspections) != 0 || w.evaluated.failure == "" {
		t.Fatal("a timeout retried the expression or lost the failure")
	}
	w.input = source
	a.addDebugWatch(p)
	request = k.request(t, h, "evaluate")
	if request.Expression != body || request.Context != "watch" || w.entries[0].expression != source {
		t.Fatalf("modified the watch source or sent the wrong request: %+v", request)
	}
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "3L"}})
	message := h.shared("desktop.science.debug.frameControl")
	w.input = "count <- { count + 1L }"
	a.evaluateDebugInput(p)
	if w.evaluated.failure != message || w.evaluated.request != "" || d.localInputPending() || w.entries[0].earlier {
		t.Fatal("the rejected assignment appeared to have run")
	}
	a.printScienceDebugInput(p)()
	if w.evaluated.printed == nil || w.evaluated.printed.content.Text() != message {
		t.Fatal("the print window omitted the local diagnostic")
	}
	w.evaluated.printed.open = false
	w.input = "if(TRUE) count"
	a.addDebugWatch(p)
	if w.entries[1].failure != message || w.entries[1].pending != "" {
		t.Fatal("a control-flow watch was sent to the paused frame")
	}
	lookup := debugRLocalWatch(i18n.English, "count")
	a.addDebugWatchExpression(p, lookup, "count")
	request = k.request(t, h, "evaluate")
	if request.Expression != lookup {
		t.Fatal("changed the private generated lookup")
	}
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1L"}})
	w.beginEdit(2)
	w.edit.SetText(lookup + "; if(TRUE) count")
	a.commitDebugWatchEdit(p)
	h.settle()
	if w.entries[2].failure != message || w.entries[2].label != "" || len(k.inspections) != 0 || !d.canRefreshScienceLocals() {
		t.Fatal("editing a generated watch bypassed the frame check")
	}
	d.activeSession().adapterID = "other"
	w.input = source
	a.evaluateDebugInput(p)
	if k.request(t, h, "evaluate").Expression != source {
		t.Fatal("rewrote another adapter's expression")
	}
}

func TestDebugRPausedFrameRejectsDebuggerCallsBeforeDispatch(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	w := &d.watch
	message := h.shared("desktop.science.debug.frameControl")
	for _, code := range []string{"count <- 1; base::browser()", `"\151f"(TRUE,3L,4L)`, `"\x62rowser"()`, `("\u0064ebugonce")(f)`} {
		w.input = code
		a.evaluateDebugInput(p)
		if e := w.evaluated; e == nil || e.request != "" || e.failure != message || e.expression != w.input {
			t.Fatalf("sent part of %q or lost the rejection", code)
		}
	}
	w.input = "debugonce(f); f()"
	a.printScienceDebugInput(p)()
	if e := w.evaluated; e == nil || e.request != "" || e.printed == nil || e.printed.content.Text() != message {
		t.Fatal("printing allowed a nested stop")
	}
	w.evaluated.printed.open = false
	w.input = "debug(f); f()"
	a.addDebugWatch(p)
	a.refreshDebugWatches(p)
	h.settle()
	if len(w.entries) != 1 || w.entries[0].failure != message || w.entries[0].pending != "" ||
		d.localInputPending() || len(k.inspections) != 0 || !d.canRefreshScienceLocals() {
		t.Fatal("watch refresh sent a debugger call or blocked the frame")
	}
	d.activeSession().adapterID = "other"
	w.input = "debug(f)"
	a.evaluateDebugInput(p)
	if k.request(t, h, "evaluate").Expression != w.input {
		t.Fatal("an R-only check intercepted another adapter")
	}
}

func TestDebugRPrintUsesTheCurrentDraftOnce(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.vars.frame = 1
	const draft = "readOnce()"
	d.watch.input = draft
	action := a.printScienceDebugInput(p)
	action()
	action()
	request := k.request(t, h, "evaluate")
	if request.FrameID == nil || *request.FrameID != 33 || request.Expression != "/print "+draft || request.Context != "repl" ||
		!slices.Equal(d.watch.history, []string{draft}) || d.watch.input != draft {
		t.Fatalf("wrong target or modified draft: %+v", request)
	}
	entry := d.watch.evaluated
	if entry == nil || entry.expression != draft || entry.printed == nil || !entry.printed.open {
		t.Fatal("the click did not open the print output")
	}
	entry.printed.open = false
	const output = "  名称   净额\n1  汉字   42\n2  line   85"
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: output}})
	deliverInspection(h, p, k.request(t, h, "scopes"), core.DebugOperationResult{Kind: "scopes"})
	h.settle()
	if entry.printed.open || !entry.printed.content.ReadOnly || entry.printed.content.Text() != output || len(k.inspections) != 0 {
		t.Fatal("a late result reopened the window, changed its text or ran user code")
	}
	a.evaluateDebugInput(p)
	if next := k.request(t, h, "evaluate"); next.Expression != draft || d.watch.evaluated.printed != nil {
		t.Fatal("ordinary Enter inherited the print command")
	}
}

func TestDebugRPrintRejectsChangedInputAndFrames(t *testing.T) {
	for _, change := range []string{"draft", "frame", "session", "trust", "closing", "busy", "adapter"} {
		t.Run(change, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			debugLocalFixture(d)
			d.section = debugSectionThreads
			d.watch.input = "readOnce()"
			run := a.printScienceDebugInput(p)
			switch change {
			case "draft":
				d.watch.input = "changed()"
			case "frame":
				d.vars.reset()
				d.vars.frame = 1
			case "session":
				other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation}
				d.addSession(other)
				defer d.removeSession(other)
				d.selectSession(0)
			case "trust":
				p.trust.revision++
			case "closing":
				a.closingProject = true
			case "busy":
				d.resumeID = "continue"
			case "adapter":
				d.activeSession().adapterID = "other"
			}
			run()
			a.closingProject = false
			h.settle()
			if d.watch.evaluated != nil || len(k.inspections) != 0 || len(d.watch.history) != 0 {
				t.Fatalf("a stale print action ran after a %s change", change)
			}
		})
	}
}

func TestDebugREvaluationPagesAreReadOnlyAndBoundToOneResult(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.capabilities = &core.DebugCapabilities{SupportsSetVariable: true, SupportsDataBreakpoints: true}
	inspect := func() core.DebugInspectRequest {
		t.Helper()
		h.settleChain()
		return k.request(t, h, "variables")
	}
	refresh := func() {
		t.Helper()
		deliverInspection(h, p, k.request(t, h, "scopes"), core.DebugOperationResult{
			Kind: "scopes", Scopes: []core.DebugScope{{Name: "Local", PresentationHint: "locals", VariablesReference: 5, Expensive: true}},
		})
		h.settle()
		if len(k.inspections) != 0 {
			t.Fatalf("unexpected automatic evaluation or result read: %+v", k.inspections)
		}
	}
	d.watch.input = "readOnce()"
	a.evaluateDebugInput(p)
	deliverInspection(h, p, k.request(t, h, "evaluate"), core.DebugOperationResult{
		Kind: "evaluate", Variable: &core.DebugVariable{Value: "<list>", VariablesReference: 5, NamedVariables: debugVariablePageSize + 2},
	})
	refresh()
	root := d.vars.evaluation
	if root == nil || root.ref != 5 || root.expanded || len(d.vars.scopes) != 1 || d.vars.flatten()[0] != root {
		t.Fatal("missing collapsed result or mixed with the frame scopes")
	}
	a.expandDebugNode(p, root)
	read := inspect()
	if read.VariablesReference == nil || *read.VariablesReference != root.ref || read.Start == nil || *read.Start != 0 ||
		read.Count == nil || *read.Count != debugVariablePageSize || read.VariableFilter != "named" {
		t.Fatalf("wrong first result page: %+v", read)
	}
	page := make([]core.DebugVariable, debugVariablePageSize)
	for i := range page {
		page[i] = core.DebugVariable{Name: "item" + strconv.Itoa(i), Value: "7", EvaluateName: "readOnce()"}
	}
	page[1] = page[0] // two indistinguishable but separate list slots
	deliverInspection(h, p, read, core.DebugOperationResult{Kind: "variables", Variables: page})
	h.settleChain()
	if n := len(root.container.nodes); n != len(page) || root.container.complete {
		t.Fatalf("result contains %d entries and complete=%t", n, root.container.complete)
	}
	child := root.container.nodes[0]
	if next := root.container.nodes[1]; child == next || child.name != next.name || child.value != next.value {
		t.Fatal("an identical sibling in one result page was lost")
	}
	// The result even reuses the reference reported for Locals. Neither
	// that coincidence nor an evaluateName permits replaying the call.
	if copyText, watch := d.variableExpressions(a.language(), child); copyText != "" || watch != "" ||
		canEditDebugVariable(d, child) || child.resultOf != d.watch.evaluated {
		t.Fatal("a result item was treated as a local binding")
	}
	d.vars.flatten()
	if root.container.status == nil {
		t.Fatal("a large result had no row to load its remaining items")
	}
	a.chooseDebugVariable(p, root.container.status)
	last := inspect()
	if last.Start == nil || *last.Start != debugVariablePageSize || last.Count == nil || *last.Count != 2 {
		t.Fatalf("wrong final result page: %+v", last)
	}
	deliverInspection(h, p, last, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{page[0], {Name: "last", Value: "9"}}})
	h.settleChain()
	if !root.container.complete || len(root.container.nodes) != debugVariablePageSize+1 || root.container.nodes[debugVariablePageSize].name != "last" {
		t.Fatal("the final page repeated an earlier row or lost the new row")
	}
	// Refreshing the frame must not replay the expression. An old page
	// cannot reappear even when another evaluation uses the same text.
	a.refreshScienceDebugLocals(p, false)
	refresh()
	if root.container != nil || root.expanded {
		t.Fatal("manual refresh retained result children")
	}
	a.expandDebugNode(p, root)
	stale := inspect()
	a.evaluateDebugInput(p)
	again := k.request(t, h, "evaluate")
	deliverInspection(h, p, stale, core.DebugOperationResult{Kind: "variables", Variables: page})
	deliverInspection(h, p, again, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "42"}})
	refresh()
	if d.vars.evaluation != nil || len(root.container.nodes) != 0 || d.watch.evaluated.value != "42" {
		t.Fatal("a late page restored the previous result")
	}
}

func TestDebugRSelectionRunsOnlyOnceInTheDisplayedFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	const source = "净额 <- localA + 1\n净额 * 2"
	doc := openAgentContextFile(t, h, "inspect.R", source)
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.vars.frame = 1
	d.watch.input = "my draft"
	d.watch.history = []string{"typed"}
	doc.view.SelectAll()
	shown, ok := a.selectedDebugCode(p)
	if !ok {
		t.Fatal("a paused R frame with editor text had no selection action")
	}
	a.evaluateScienceSelection(p, shown, false)
	a.evaluateScienceSelection(p, shown, false)
	request := k.request(t, h, "evaluate")
	if request.Context != "repl" || request.Expression != source || request.FrameID == nil || *request.FrameID != 33 ||
		d.watch.input != "my draft" || !slices.Equal(d.watch.history, []string{"typed"}) || len(k.inspections) != 0 ||
		doc.view.SelectedText() != source || d.watch.evaluated == nil || d.watch.evaluated.expression != source {
		t.Fatalf("selection changed the editor, history or target: %+v", request)
	}
	d.clearStop()
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "16"}})
	h.settle()
	if d.watch.evaluated != nil || len(k.inspections) != 0 {
		t.Fatal("an old evaluation or its variable refresh crossed a stop")
	}
}

func TestDebugRSelectionPrintUsesOneRequestInTheDisplayedFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	const code = "counter <- counter + 1\n  data.frame(counter)"
	const source = "{ " + code + " }"
	doc := openAgentContextFile(t, h, "inspect.R", source)
	debugLocalFixture(d)
	d.vars.frame = 1
	d.watch.input = "my draft"
	d.watch.history = []string{"typed"}
	menu := openDebugRSelectionMenu(t, h, doc, 0, len(source), 0)
	shown, ok := a.selectedDebugCode(p)
	if !ok {
		t.Fatal("no selection in the caller")
	}
	h.click(center(menu.print))
	a.evaluateScienceSelection(p, shown, true)
	request := k.request(t, h, "evaluate")
	if request.FrameID == nil || *request.FrameID != 33 || request.Context != "repl" || request.Expression != "/print "+code {
		t.Fatalf("wrong frame or print request: %+v", request)
	}
	e := d.watch.evaluated
	if d.section != debugSectionThreads || e == nil || e.printed == nil || !e.printed.open || e.expression != source ||
		doc.view.SelectedText() != source || d.watch.input != "my draft" || !slices.Equal(d.watch.history, []string{"typed"}) {
		t.Fatal("printing failed to open the result or changed the selection, draft or history")
	}
	const output = "  counter\n1      42"
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: output}})
	deliverInspection(h, p, k.request(t, h, "scopes"), core.DebugOperationResult{Kind: "scopes"})
	// Even after the refresh, a delayed click from the previous menu
	// cannot repeat an expression that may have changed the frame.
	a.evaluateScienceSelection(p, shown, true)
	h.settle()
	if !e.printed.content.ReadOnly || e.printed.content.Text() != output || len(k.inspections) != 0 || d.watch.evaluated != e {
		t.Fatal("changed the output or replayed the selection")
	}
}

func TestDebugRSelectionPrintRefusesNestedControlFlow(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	const source = "('if')(TRUE, localA, localB)"
	doc := openAgentContextFile(t, h, "inspect.R", source)
	debugLocalFixture(d)
	menu := openDebugRSelectionMenu(t, h, doc, 0, len(source), 0)
	h.click(center(menu.print))
	h.settle()
	e := d.watch.evaluated
	if e == nil || e.printed == nil || !e.printed.open || !e.printed.content.ReadOnly ||
		e.printed.content.Text() != h.shared("desktop.science.debug.frameControl") || e.request != "" ||
		len(k.inspections) != 0 || d.localInputPending() {
		t.Fatal("the menu sent unsafe code to Ark or lost the local diagnostic")
	}
}

type debugRSelectionMenu struct {
	evaluate, print gfx.Rect
}

// Use the editor menu with the Debug console visible, so the action can
// only come from the popup and not the similarly named toolbar button.
func openDebugRSelectionMenu(t *testing.T, h *harness, doc *document, from, to, line int) debugRSelectionMenu {
	t.Helper()
	p := h.app.project
	p.debug.section = debugSectionConsole
	x, y, _ := editorPointAt(t, h, doc.view, line, 3)
	doc.view.SetSelection(from, to)
	h.app.invalidator.Invalidate()
	if err := h.driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	at := center(h.popupHit(h.shared("desktop.contextMenu.moreRunDebug")))
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	number := strconv.Itoa(p.debug.vars.frame + 1)
	return debugRSelectionMenu{
		evaluate: h.popupHit(i18n.SharedFormat(h.app.language(), "desktop.science.debug.evaluateSelection", map[string]string{"number": number})),
		print:    h.popupHit(i18n.SharedFormat(h.app.language(), "desktop.science.debug.printSelection", map[string]string{"number": number})),
	}
}

func TestDebugRSelectionMenuRejectsStalePress(t *testing.T) {
	for _, change := range []string{"selection", "frame", "trust", "print selection", "print frame", "print busy"} {
		t.Run(change, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			doc := openAgentContextFile(t, h, "inspect.R", "localA\nlocalB\n")
			debugLocalFixture(d)
			d.watch.input = "unsent"
			menu := openDebugRSelectionMenu(t, h, doc, 0, 6, 0)
			at := center(menu.evaluate)
			what, printResult := strings.CutPrefix(change, "print ")
			if printResult {
				at = center(menu.print)
			}
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			switch what {
			case "selection":
				doc.view.SetSelection(7, 13)
			case "frame":
				d.vars.frame = 1
			case "trust":
				p.trust.revision++
			case "busy":
				d.resumeID = "continue"
			}
			a.invalidator.Invalidate()
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if d.watch.evaluated != nil || len(k.inspections) != 0 || d.watch.input != "unsent" || d.section != debugSectionConsole {
				t.Fatalf("a menu press survived a change to %s", change)
			}
		})
	}
}

func TestDebugRSelectionRevalidatesEditorAndSession(t *testing.T) {
	for _, change := range []string{"frame", "new stop", "another session", "session round trip", "adapter", "trust", "closing", "continue", "selection", "document", "edited", "extra caret"} {
		t.Run(change, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			doc := openAgentContextFile(t, h, "inspect.R", "localA\nlocalB\n")
			debugLocalFixture(d)
			doc.view.SetSelection(0, 6)
			shown, ok := a.selectedDebugCode(p)
			if !ok {
				t.Fatal("no editor selection")
			}
			switch change {
			case "frame":
				d.vars.frame = 1
			case "new stop":
				d.vars.reset()
				debugLocalFixture(d)
			case "another session", "session round trip":
				other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation}
				d.addSession(other)
				defer d.removeSession(other)
				debugLocalFixture(d)
				if change == "session round trip" {
					d.selectSession(0)
				}
			case "adapter":
				d.activeSession().adapterID = "other"
			case "trust":
				p.trust.revision++
			case "closing":
				a.closingProject = true
			case "continue":
				d.resumeID = "pending"
			case "selection":
				doc.view.SetSelection(7, 13)
			case "document":
				openAgentContextFile(t, h, "second.R", "localB").view.SelectAll()
			case "edited":
				if err := doc.view.ApplyEdits([]editorview.TextEdit{{Text: "localB"}}); err != nil {
					t.Fatal(err)
				}
				doc.view.SetSelection(0, 6)
			case "extra caret":
				if !doc.view.CloneCaretBelow() {
					t.Fatal("could not add a second caret")
				}
			}
			a.evaluateScienceSelection(p, shown, false)
			a.evaluateScienceSelection(p, shown, true)
			a.closingProject = false
			h.settle()
			if len(k.inspections) != 0 || d.watch.evaluated != nil {
				t.Fatalf("a delayed click ran code after %s", change)
			}
		})
	}
}

func TestDebugRResumeCanceledBeforeItReachesTheAdapter(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	run := &breakpointOrderKernel{Kernel: k, source: 1, filters: 1, mute: 1}
	a.kernel = run
	debugLocalFixture(d)
	session := d.activeSession()
	session.operationMu.Lock()
	a.continueDebug(p)
	id := d.resumeID
	a.finishDebugOperationError(p, session, id, context.DeadlineExceeded)
	session.operationMu.Unlock()
	h.settleChain()
	if id == "" || len(run.executions) != 0 || len(d.vars.pending) != 0 || !d.currentRFrame() || d.resumeFailure != a.text.Debug.TimedOut {
		t.Fatal("a timed out R resume reached the adapter after its cancellation")
	}
	d.failure = "unrelated adapter failure"
	d.clearStop()
	if d.resumeFailure != "" || d.failure != "unrelated adapter failure" {
		t.Fatal("leaving the stop should discard only the refused resume")
	}
}

func TestDebugRResumeBeforeStackTrace(t *testing.T) {
	for _, outcome := range []string{"refused", "continued", "canceled queue", "stack failed", "thread list"} {
		t.Run(outcome, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			run := &breakpointOrderKernel{Kernel: k, source: 1, filters: 1, mute: 1}
			a.kernel = run
			debugLocalFixture(d)
			session := d.activeSession()
			d.frames = nil
			d.vars.reset()
			var stack core.DebugInspectRequest
			if outcome == "thread list" {
				d.threads, d.pausedThread, d.selectedThread = nil, nil, 0
			} else {
				a.inspectDebugStack(p, 7)
				stack = k.request(t, h, "stackTrace")
				if outcome == "stack failed" {
					a.finishDebugOperationError(p, session, stack.OperationID, context.DeadlineExceeded)
				}
			}
			if outcome == "canceled queue" {
				session.breakpointWrites = 1
			}
			a.executeDebug(p, "next")
			a.executeDebug(p, "next")
			h.settleChain()
			control := d.resumeID
			switch outcome {
			case "thread list":
				a.applyDebugThreads(p, []core.DebugThread{{ID: 7, Name: "main"}})
			case "stack failed":
			default:
				deliverInspection(h, p, stack, core.DebugOperationResult{
					Kind: "stackTrace", StackFrames: []core.DebugStackFrame{{ID: 15, Name: "inner()"}},
				})
			}
			a.continueDebug(p)
			h.settleChain()
			if !d.resumingRFrame() || len(d.frames) != 0 || len(k.inspections) != 0 || control != d.resumeID {
				t.Fatal("a late stack reset the pending command or started an inspection")
			}
			if outcome == "canceled queue" {
				if len(run.executions) != 0 || d.queuedResume == nil {
					t.Fatal("a step bypassed the pending breakpoint change")
				}
				a.finishDebugBreakpointChange(p, session, false)
			} else {
				if len(run.executions) != 1 || run.executions[0].command != "next" || control == "" || control != run.operationID {
					t.Fatal("the same stop accepted more than one command before its stack arrived")
				}
				if outcome == "continued" {
					a.applyDebugUpdate(p, session, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{Type: "continued"}}})
					h.settleChain()
					if d.resumingRFrame() || d.vars.deferredStack != nil || len(k.inspections) != 0 || len(d.frames) != 0 {
						t.Fatal("a resumed stop published the old stack")
					}
					return
				}
				a.applyDebugUpdate(p, session, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
					Type: "operationFailed", OperationID: control, Message: "cannot step",
				}}})
				if d.resumeFailure != "cannot step" {
					t.Fatal("the late stack hid the adapter refusal")
				}
			}
			if d.resumingRFrame() || d.vars.deferredStack != nil {
				t.Fatal("a canceled control did not release its stop")
			}
			switch outcome {
			case "stack failed":
				if d.vars.failure != a.text.Debug.TimedOut || d.vars.loading {
					t.Fatal("the original stack failure is no longer retryable")
				}
			case "thread list":
				request := k.request(t, h, "stackTrace")
				if request.ThreadID == nil || *request.ThreadID != 7 {
					t.Fatal("the paused thread was not restored")
				}
			default:
				request := k.request(t, h, "scopes")
				if request.FrameID == nil || *request.FrameID != 15 || len(d.frames) != 1 {
					t.Fatal("the deferred stack was not restored after a refusal")
				}
			}
		})
	}
}

func TestDebugRResumeOwnsTheDisplayedFrameWithoutAnEvaluation(t *testing.T) {
	for _, command := range []string{"continue", "next", "stepIn", "stepOut"} {
		t.Run(command, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			run := &breakpointOrderKernel{Kernel: k, source: 1, filters: 1, mute: 1}
			a.kernel = run
			debugLocalFixture(d)
			d.status = a.text.Debug.Paused
			session := d.activeSession()
			d.watch.input = "sideEffect()"
			a.executeDebug(p, command)
			a.continueDebug(p)
			a.activateDebugFrame(p, session, d.vars.selection, 1)
			a.evaluateDebugInput(p)
			a.addDebugWatch(p)
			h.settleChain()
			id := run.operationID
			if id == "" || d.resumeID != id || len(run.executions) != 1 || run.executions[0].command != command ||
				d.vars.frame != 0 || d.currentRFrame() || len(k.inspections) != 0 || d.watch.input != "sideEffect()" || len(d.watch.entries) != 0 {
				t.Fatal("a control action accepted another request before the adapter replied")
			}
			a.finishDebugOperationError(p, session, id, context.DeadlineExceeded)
			a.invalidator.Invalidate()
			h.settle()
			if !d.currentRFrame() || d.resumeFailure != a.text.Debug.TimedOut || d.status != a.text.Debug.Paused ||
				!h.shows(a.text.Debug.TimedOut) {
				t.Fatal("a timed out control left the R frame unusable")
			}
			a.executeDebug(p, command)
			a.invalidator.Invalidate()
			h.settleChain()
			if len(run.executions) != 2 || run.operationID == id || !d.resumingRFrame() ||
				d.resumeFailure != "" || h.shows(a.text.Debug.TimedOut) {
				t.Fatal("the refused control could not be retried")
			}
			a.applyDebugUpdate(p, session, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "operationFailed", OperationID: id, Message: "late"}}})
			if d.failure != "" || d.resumeFailure != "" || d.resumeID != run.operationID {
				t.Fatal("an old reply unlocked a newer request")
			}
			a.applyDebugUpdate(p, session, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{Type: "stateChanged", State: "running"}}})
			if d.resumingRFrame() || d.resumeID != "" || len(d.vars.pending) != 0 {
				t.Fatal("the completed command outlived its stop")
			}
		})
	}
}

func TestDebugRLocalRefreshAfterQueuedResume(t *testing.T) {
	for _, outcome := range []string{"switch", "new session", "failed write", "continued", "new stop", "refused", "refused after late input"} {
		t.Run(outcome, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			run := &breakpointOrderKernel{Kernel: k, source: 1, filters: 1, mute: 1}
			a.kernel = run
			session := d.activeSession()
			other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation, adapterID: integrations.R.DebugAdapterID}
			defer func() {
				if d.hasSession(other) {
					d.removeSession(other)
				}
			}()
			if outcome == "switch" {
				d.addSession(other)
				d.selectSession(0)
			}
			debugLocalFixture(d)
			d.section = debugSectionThreads
			d.vars.scopes[0].container.nodes[0].value = "7"
			reply := func(value string) {
				t.Helper()
				request := k.request(t, h, "evaluate")
				deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: value}})
			}
			a.addDebugWatchExpression(p, "localA", "")
			reply("7")
			entry := d.watch.entries[0]
			d.watch.input = "localA <- 41"
			a.evaluateDebugInput(p)
			session.breakpointWrites = 1
			a.continueDebug(p)
			if outcome == "refused after late input" {
				a.finishDebugBreakpointChange(p, session, true)
			}
			reply("41")
			h.settle()
			checkEarlier := func() {
				t.Helper()
				// deliverInspection injects the event directly, without the
				// transport callback that normally schedules the next paint.
				a.invalidator.Invalidate()
				h.settle()
				button, ok := h.findPageHit(entry.refreshLabel(a.language(), false))
				if !ok || !button.Disabled || !h.shows("7") || !h.shows(h.shared("desktop.science.debug.earlierWatch")) {
					t.Fatalf("pending Continue: refresh=%v disabled=%v value=%v warning=%v", ok, button.Disabled, h.shows("7"), h.shows(h.shared("desktop.science.debug.earlierWatch")))
				}
				if outcome == "refused" || outcome == "refused after late input" {
					control, queued := d.resumeID, d.queuedResume
					a.activateDebugFrame(p, session, d.vars.selection, 1)
					a.selectDebugThread(p, 8)
					d.watch.input = "sideEffect()"
					a.evaluateDebugInput(p)
					a.addDebugWatch(p)
					d.watch.beginEdit(0)
					d.watch.edit.SetText("changed()")
					a.commitDebugWatchEdit(p)
					h.settle()
					if d.resumeID != control || d.queuedResume != queued || d.selectedThread != 7 || d.vars.frame != 0 ||
						d.watch.input != "sideEffect()" || !d.watch.editOpen || d.watch.edit.Text() != "changed()" ||
						len(d.watch.entries) != 1 || d.watch.entries[0] != entry || len(k.inspections) != 0 {
						t.Fatal("a pending Continue let an action replace the frame, run code or commit a draft")
					}
					d.watch.endEdit()
					h.settle()
				}
			}
			checkEarlier()
			if (d.queuedResume == nil) != (outcome == "refused after late input") || !entry.earlier || entry.value != "7" || len(k.inspections) != 0 {
				t.Fatal("a completed assignment must label the watch but defer reading the frame")
			}
			switch outcome {
			case "switch":
				d.selectSession(1)
			case "new session":
				d.addSession(other)
			case "new stop":
				d.clearStop()
			}
			if outcome != "refused after late input" {
				a.finishDebugBreakpointChange(p, session, outcome != "failed write")
			}
			wantExecutions := 0
			switch outcome {
			case "continued", "refused", "refused after late input":
				h.settleChain()
				checkEarlier()
				if !d.pausedRFrame() || d.currentRFrame() || d.hasLocalFrame() || !d.busyRLocals() ||
					d.canRefreshScienceLocals() || a.debugVariableActionGuard(p, true)() {
					t.Fatal("the old variable references remained usable after sending Continue")
				}
				a.refreshScienceDebugLocals(p, false)
				a.refreshEarlierRWatch(p, 0)()
				h.settle()
				if len(run.executions) != 1 || run.operationID == "" || len(k.inspections) != 0 {
					t.Fatal("the deferred read ran before the adapter answered Continue")
				}
				wantExecutions = 1
				refused := core.DebugEvent{Type: "operationFailed", OperationID: run.operationID, Message: "cannot resume"}
				if outcome == "continued" {
					a.applyDebugUpdate(p, session, core.DebugUpdate{State: "running", Events: []core.DebugEvent{
						{Type: "stateChanged", State: "running"}, refused,
					}})
					h.settleChain()
					if d.vars.refreshLocals != nil || d.resumeID != "" || d.failure != "" || d.resumeFailure != "" || len(k.inspections) != 0 {
						t.Fatal("a late refusal touched the resumed frame")
					}
					return
				}
				a.applyDebugUpdate(p, session, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{refused}})
				if d.resumeFailure != refused.Message {
					t.Fatal("the adapter refusal must stay visible")
				}
			case "new stop":
				h.settleChain()
				if len(k.inspections) != 0 || len(run.executions) != 0 || d.vars.refreshLocals != nil {
					t.Fatal("a replaced stop re-read the old frame")
				}
				return
			}
			read := k.request(t, h, "scopes")
			if read.SessionID != session.id || read.FrameID == nil || *read.FrameID != 15 {
				t.Fatalf("refreshed a different frame: %+v", read)
			}
			// The old session may receive its response in the background.
			a.applyDebugUpdate(p, session, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
				Type: "operationCompleted", OperationID: read.OperationID, Result: &core.DebugOperationResult{
					Kind: "scopes", Scopes: []core.DebugScope{{VariablesReference: 19, Expensive: true}},
				},
			}}})
			if d.hasSession(other) {
				if d.activeSession() != other || len(d.vars.scopes) != 0 || d.watch.evaluated != nil {
					t.Fatal("the hidden reply changed the shown session")
				}
				d.selectSession(0)
				d.removeSession(other)
			}
			h.settleChain()
			if !d.canRefreshScienceLocals() || d.vars.refreshLocals != nil || len(d.vars.scopes) != 1 || d.vars.scopes[0].ref != 19 ||
				d.watch.evaluated == nil || d.watch.evaluated.value != "41" || !entry.earlier || entry.value != "7" ||
				len(k.inspections) != 0 || len(run.executions) != wantExecutions {
				t.Fatal("cancelling Continue lost the assignment, repeated the watch, or kept old locals")
			}
		})
	}
}

func TestDebugRLocalRefreshLabelsEarlierWatches(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	reply := func(req core.DebugInspectRequest, value string) {
		deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: value}})
	}
	a.addDebugWatchExpression(p, "readOnce()", "")
	reply(k.request(t, h, "evaluate"), "1L")
	a.addDebugWatchExpression(p, "localA", "")
	early := k.request(t, h, "evaluate")
	d.watch.input = "localA <- 41"
	a.evaluateDebugInput(p)
	reply(k.request(t, h, "evaluate"), "41")
	scopes := k.request(t, h, "scopes")
	busy := a.refreshEarlierRWatch(p, 0)
	first, second := d.watch.entries[0], d.watch.entries[1]
	deliverInspection(h, p, scopes, core.DebugOperationResult{Kind: "scopes"})
	a.refreshEarlierRWatch(p, 1)()
	reply(early, "7")
	busy()
	h.settle()
	if len(k.inspections) != 0 || !first.earlier || !second.earlier || first.value != "1L" || second.value != "7" {
		t.Fatal("an outstanding watch replaced a newer result or ran twice")
	}
	again := a.refreshEarlierRWatch(p, 1)
	again()
	again()
	fresh := k.request(t, h, "evaluate")
	if fresh.Context != "watch" || fresh.Expression != "localA" || second.value != "" || !first.earlier {
		t.Fatalf("the refresh affected an unrelated expression: %+v", fresh)
	}
	reply(fresh, "41")
	reply(early, "7")
	again()
	h.settle()
	if len(k.inspections) != 0 || !first.earlier || second.earlier || second.value != "41" {
		t.Fatal("an old watch reply or a repeated click replaced the explicit refresh")
	}
	late := a.refreshEarlierRWatch(p, 0)
	other := &debugSession{id: "other", adapterID: integrations.R.DebugAdapterID, ctx: p.ctx}
	d.addSession(other)
	d.removeSession(other)
	late()
	removed := a.refreshEarlierRWatch(p, 0)
	a.removeDebugWatch(p, 0)
	removed()
	h.settle()
	if len(k.inspections) != 0 || len(d.watch.entries) != 1 || d.watch.entries[0] != second {
		t.Fatal("a stale action evaluated the replacement watch")
	}
	d.watch.input = "stop('partial')"
	a.evaluateDebugInput(p)
	partial := k.request(t, h, "evaluate")
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: partial.OperationID, Message: "partial",
	}}})
	scopes = k.request(t, h, "scopes")
	deliverInspection(h, p, scopes, core.DebugOperationResult{Kind: "scopes"})
	if !second.earlier || second.value != "41" {
		t.Fatal("a failed command could have partially changed a binding")
	}
	late = a.refreshEarlierRWatch(p, 0)
	d.clearStop()
	late()
	h.settle()
	if second.earlier || second.value != "" || len(k.inspections) != 0 {
		t.Fatal("resume kept a result or allowed an old refresh")
	}
}

func TestDebugRLocalRefreshDiscardsEarlierReads(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	evaluate := func(input string) core.DebugInspectRequest {
		t.Helper()
		d.watch.input = input
		a.evaluateDebugInput(p)
		return k.request(t, h, "evaluate")
	}
	first := evaluate("localA <- 1")
	second := evaluate("localA <- 2")
	deliverInspection(h, p, second, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "2"}})
	h.settle()
	if len(k.inspections) != 0 || d.canRefreshScienceLocals() {
		t.Fatal("read locals between two outstanding expressions")
	}
	deliverInspection(h, p, first, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1"}})
	stale := k.request(t, h, "scopes")
	if d.watch.evaluated == nil || d.watch.evaluated.value != "2" {
		t.Fatal("an earlier reply replaced the latest result")
	}
	third := evaluate(`{localA <- 3; stop("partial")}`)
	a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
		Type: "operationFailed", OperationID: third.OperationID, Message: "partial",
	}}})
	latest := k.request(t, h, "scopes")
	deliverInspection(h, p, stale, core.DebugOperationResult{Kind: "scopes", Scopes: []core.DebugScope{{VariablesReference: 99, Expensive: true}}})
	if !d.vars.loading || len(d.vars.scopes) != 0 || d.watch.evaluated.failure != "partial" {
		t.Fatal("an old scope reply repopulated the tree after a failed expression")
	}
	deliverInspection(h, p, latest, core.DebugOperationResult{Kind: "scopes"})
	if !d.canRefreshScienceLocals() {
		t.Fatal("an empty scope prevented a manual refresh")
	}
	finished, timedOut := evaluate("localA <- 4"), evaluate("nextValue()")
	deliverInspection(h, p, finished, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "4"}})
	a.finishDebugOperationError(p, d.activeSession(), timedOut.OperationID, context.DeadlineExceeded)
	k.request(t, h, "scopes") // The timeout must not hide the earlier assignment.
}

func TestDebugRLocalRefreshBlocksOldActionsDuringInput(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	root := d.vars.scopes[0]
	list := &debugVarNode{name: "table", typeName: "<list>", value: "<list>", depth: 1, parentRef: root.ref, ref: 19}
	root.expanded = true
	root.container.nodes = []*debugVarNode{list}
	a.invalidator.Invalidate()
	h.settle()
	current := a.debugVariableActionGuard(p, false)
	if !current() {
		t.Fatal("fresh root action was unavailable")
	}
	d.watch.input = "table <- list(total = 42)"
	a.evaluateDebugInput(p)
	req := k.request(t, h, "evaluate")
	if current() || !d.busyRLocals() {
		t.Fatal("a pending REPL request left the earlier variable menu active")
	}
	late := a.debugVariableActionGuard(p, false)
	h.clickNamed("table = <list>")
	h.key(gfx.KeyRight)
	h.settleChain()
	if list.expanded || d.vars.selected != nil || len(k.inspections) > 0 {
		t.Fatal("the old tree used a stale reference while input was pending")
	}
	h.clickNamed(debugEvaluateLabel(a))
	if !a.debugLocalKey(gfx.KeyEvent{Target: d.watch.fieldID, Key: gfx.KeySpace, Modifiers: gfx.ModifierControl}) ||
		d.watch.completion != nil || d.watch.input != req.Expression {
		t.Fatal("completion during evaluation used an old binding or changed the draft")
	}
	deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "<list>"}})
	scopes := k.request(t, h, "scopes")
	deliverInspection(h, p, scopes, core.DebugOperationResult{Kind: "scopes"})
	if d.busyRLocals() || late() || current() || !a.debugVariableActionGuard(p, false)() {
		t.Fatal("new locals retained a menu from the previous variable tree")
	}
}

func TestDebugRLocalRefreshAndRetryShareOneRead(t *testing.T) {
	for _, first := range []string{"refresh", "retry", "typing", "changed frame"} {
		t.Run(first, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			debugLocalFixture(d)
			d.vars.scopes, d.vars.failure = nil, "timed out"
			retry := a.retryDebugInspection(p)
			frame := int64(15)
			switch first {
			case "refresh":
				a.refreshScienceDebugLocals(p, false)
				retry()
			case "retry":
				retry()
				a.refreshScienceDebugLocals(p, false)
			case "typing":
				d.watch.input = "x <- 1"
				a.evaluateDebugInput(p)
				retry()
				req := k.request(t, h, "evaluate")
				deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1"}})
			case "changed frame":
				a.selectDebugFrame(p, 1)
				frame = 33
				retry()
			}
			if req := k.request(t, h, "scopes"); req.FrameID == nil || *req.FrameID != frame {
				t.Fatalf("wrong frame on retry: %+v", req)
			}
		})
	}
}

func TestDebugRLocalRefreshOnlyCurrentFrame(t *testing.T) {
	for _, scenario := range []string{"frame", "resume", "closing", "timeout", "other adapter"} {
		t.Run(scenario, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			debugLocalFixture(d)
			if scenario == "other adapter" {
				d.activeSession().adapterID = "other"
			}
			d.watch.input = "x <- 1"
			a.evaluateDebugInput(p)
			req := k.request(t, h, "evaluate")
			switch scenario {
			case "frame":
				a.selectDebugFrame(p, 1)
				if r := k.request(t, h, "scopes"); r.FrameID == nil || *r.FrameID != 33 {
					t.Fatal("wrong frame after selection")
				}
			case "resume":
				d.clearStop()
			case "closing":
				a.closingProject = true
				defer func() { a.closingProject = false }()
			case "timeout":
				a.finishDebugOperationError(p, d.activeSession(), req.OperationID, context.DeadlineExceeded)
			}
			deliverInspection(h, p, req, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "1"}})
			h.settle()
			if len(k.inspections) != 0 {
				t.Fatalf("unexpected refresh on %s: %+v", scenario, k.inspections)
			}
		})
	}
}
