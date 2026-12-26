package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugRWatchTreeKeepsIdenticalResultsSeparate(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.capabilities = &core.DebugCapabilities{SupportsSetVariable: true, SupportsDataBreakpoints: true}
	add := func() core.DebugInspectRequest {
		t.Helper()
		a.addDebugWatchExpression(p, "readOnce()", "")
		return k.request(t, h, "evaluate")
	}
	first, second := add(), add()
	// Reversed replies with identical labels and a reused reference
	// (also used by Locals) must still give independent trees.
	for _, request := range []core.DebugInspectRequest{second, first} {
		deliverInspection(h, p, request, core.DebugOperationResult{
			Kind: "evaluate", Variable: &core.DebugVariable{Value: "<list>", VariablesReference: 5, NamedVariables: 1},
		})
	}
	h.settleChain()
	w1, w2 := d.watch.entries[0], d.watch.entries[1]
	r1, r2 := w1.tree, w2.tree
	if r1 == nil || r2 == nil || r1 == r2 || len(k.inspections) != 0 || len(d.vars.watchRoots) != 0 || d.vars.evaluation != nil {
		t.Fatal("watch children were missing, shared, or read automatically")
	}
	request := func(ref int64) core.DebugInspectRequest {
		t.Helper()
		h.settleChain()
		r := k.request(t, h, "variables")
		if r.VariablesReference == nil || *r.VariablesReference != ref || r.Start == nil || *r.Start != 0 {
			t.Fatalf("wrong result page: %+v", r)
		}
		return r
	}
	a.toggleDebugWatchTree(p, 0, false)()
	deliverInspection(h, p, request(5), core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{
		{Name: "score", Value: "<data.frame>", VariablesReference: 8, EvaluateName: "readOnce()"},
	}})
	h.settleChain()
	if len(r1.container.nodes) != 1 {
		t.Fatal("the first watch had no nested field")
	}
	child := r1.container.nodes[0]
	if copyText, watch := d.variableExpressions(a.language(), child); copyText != "" || watch != "" || canEditDebugVariable(d, child) || child.resultOf != w1 {
		t.Fatal("a watch child was treated as an editable local or executable expression")
	}
	a.expandDebugNode(p, child)
	obsolete := request(8)
	a.toggleDebugWatchTree(p, 1, false)()
	current := request(5)
	if roots := d.vars.watchRoots; len(roots) != 2 || roots[0] != r2 || roots[1] != r1 {
		t.Fatal("opening a second watch hid or replaced the first")
	}
	d.vars.selected = child
	closeFirst := a.toggleDebugWatchTree(p, 0, true)
	a.removeDebugWatch(p, 0)
	closeFirst()
	if d.vars.pending[obsolete.OperationID] != nil || d.vars.pending[current.OperationID] == nil || d.vars.selected != nil || !r2.expanded {
		t.Fatal("removing a watch cancelled a neighbour, retained the removed selection, or retargeted a click")
	}
	deliverInspection(h, p, obsolete, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{{Name: "late", Value: "17"}}})
	deliverInspection(h, p, current, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{{Name: "correct", Value: "42"}}})
	h.settleChain()
	if len(child.container.nodes) != 0 || len(r2.container.nodes) != 1 || r2.container.nodes[0].name != "correct" || r2.container.nodes[0].resultOf != w2 {
		t.Fatal("a late child request reached the wrong result")
	}
	a.toggleDebugWatchTree(p, 0, true)()
	if len(d.vars.watchRoots) != 0 || r2.expanded {
		t.Fatal("closing the watch left its fields in the variable tree")
	}
	a.toggleDebugWatchTree(p, 0, false)()
	h.settleChain()
	if len(k.inspections) != 0 || d.vars.flatten()[1] != r2.container.nodes[0] {
		t.Fatal("reopening the result did not reuse its completed page")
	}
}

func TestDebugRWatchTreeRejectsDelayedPagesFromTheSameExpression(t *testing.T) {
	for _, stage := range []string{"plan", "reply", "reduction"} {
		t.Run(stage, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			debugLocalFixture(d)
			d.section = debugSectionThreads
			watch := func() {
				t.Helper()
				r := k.request(t, h, "evaluate")
				if r.Expression != "counter()" || r.Context != "watch" {
					t.Fatalf("unexpected re-evaluation: %+v", r)
				}
				deliverInspection(h, p, r, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "<list>", VariablesReference: 11}})
			}
			a.addDebugWatchExpression(p, "counter()", "")
			watch()
			entry := d.watch.entries[0]
			old := entry.tree
			lateToggle := a.toggleDebugWatchTree(p, 0, false)
			a.toggleDebugWatchTree(p, 0, false)()
			var page core.DebugInspectRequest
			late := func() {
				deliverInspection(h, p, page, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{{Name: "obsolete", Value: "-1"}}})
			}
			if stage != "plan" {
				h.settleChain()
				page = k.request(t, h, "variables")
				if stage == "reduction" {
					late()
				}
			}
			// Do not pump between queuing the plan/reduction and replacing
			// the result. Its window callback must observe the replacement.
			a.evaluateDebugWatch(p, 0)
			watch()
			if stage == "reply" {
				late()
			}
			lateToggle()
			h.settleChain()
			if old == nil || old.container == nil || len(old.container.nodes) != 0 || d.vars.currentResult(old) ||
				entry.tree == nil || entry.tree == old || entry.tree.expanded || len(d.vars.watchRoots) != 0 || len(k.inspections) != 0 {
				t.Fatalf("the old %s outlived a refresh with the same handle", stage)
			}
			d.watch.beginEdit(0)
			d.watch.edit.SetText("7")
			a.commitDebugWatchEdit(p)
			deliverInspection(h, p, k.request(t, h, "evaluate"), core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "7"}})
			if entry.tree != nil || d.watch.entries[0].tree != nil {
				t.Fatal("an edited scalar retained a watch tree")
			}
		})
	}
}

func TestDebugRWatchTreeExpiresAfterFrameInput(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	a.addDebugWatchExpression(p, "table", "local table")
	deliverInspection(h, p, k.request(t, h, "evaluate"), core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "<data.frame>", VariablesReference: 24}})
	entry := d.watch.entries[0]
	if entry.tree == nil || entry.watchTreeName() != "local table" {
		t.Fatal("the watch tree did not use the generated label")
	}
	for _, change := range []string{"trust", "resume", "thread"} {
		open := a.toggleDebugWatchTree(p, 0, false)
		switch change {
		case "trust":
			p.trust.revision++
		case "resume":
			d.resumeID = "continue"
		case "thread":
			d.selectedThread++
		}
		open()
		if entry.tree.expanded {
			t.Fatalf("a stale button expanded after a change of %s", change)
		}
		d.resumeID = ""
		d.selectedThread = 7
	}
	a.toggleDebugWatchTree(p, 0, false)()
	h.settleChain()
	page := k.request(t, h, "variables")
	a.addDebugWatchExpression(p, "other", "")
	late := k.request(t, h, "evaluate")
	d.watch.input = "table <- 7"
	a.evaluateDebugInput(p)
	deliverInspection(h, p, k.request(t, h, "evaluate"), core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "7"}})
	deliverInspection(h, p, late, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "<list>", VariablesReference: 24}})
	deliverInspection(h, p, page, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{{Name: "expired", Value: "42"}}})
	deliverInspection(h, p, k.request(t, h, "scopes"), core.DebugOperationResult{Kind: "scopes"})
	h.settleChain()
	for _, item := range d.watch.entries {
		if !item.earlier || item.tree != nil || len(d.vars.watchRoots) != 0 || len(k.inspections) != 0 {
			t.Fatal("an earlier watch was replayed or offered an expired result")
		}
	}
}
