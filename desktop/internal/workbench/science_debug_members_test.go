package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func debugMemberFixture(t *testing.T) (*harness, *deferredInspectionKernel, *debugVarNode) {
	t.Helper()
	h, _, _ := fakeConsoleArk(t)
	a, p := h.app, h.app.project
	k := &deferredInspectionKernel{Kernel: a.kernel}
	a.kernel = k
	session := pausedConsoleDebugger(t, h)
	d, s := &p.debug, &p.science
	debugLocalFixture(d)
	s.debugging, s.busy = session, true
	session.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	t.Cleanup(func() {
		s.panels.suggestions.close()
		d.clearStop()
		s.debugging, s.busy = nil, false
		a.kernel = k.Kernel
	})
	scope := d.vars.scopes[0]
	scope.expanded = true
	owner := &debugVarNode{name: "sales", typeName: "<data.frame>", value: "<data.frame>", depth: 1, parentRef: scope.ref, parent: scope, ref: 18}
	scope.container.nodes = append(scope.container.nodes, owner)
	s.panels.focusConsole = true
	h.redraw()
	h.settle()
	return h, k, owner
}

func TestDebugRConsoleMemberRead(t *testing.T) {
	h, k, owner := debugMemberFixture(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	v, m := &s.panels, &s.panels.suggestions
	v.prompt.SetText("sales$")
	a.refreshScienceSuggestions(s, false)
	h.settle()
	if len(k.inspections) > 0 || m.open || m.members != nil {
		t.Fatal("typing inspected an unexpanded object")
	}
	a.manualScienceSuggestions(s)
	a.manualScienceSuggestions(s)
	read := k.request(t, h, "variables")
	if read.Start == nil || *read.Start != 0 || read.Count == nil || *read.Count != debugVariablePageSize ||
		read.VariablesReference == nil || *read.VariablesReference != owner.ref || !s.suggestionEnter(a) {
		t.Fatalf("wrong first page or Return not consumed: %+v", read)
	}
	deliverInspection(h, p, read, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{
		{Name: "gross total", Type: "<double>", Value: "99", EvaluateName: "stop('must not run')"},
		{Name: "active", Type: "<active binding>"},
		{Name: "id", Type: "<integer>"}, {Name: "id", Type: "<integer>"},
		{Name: "lazy", Type: "promise"}, {Name: "year", Type: "<integer>"},
	}})
	if !m.current(v.editor) || len(m.edits.Items) != 2 || m.edits.Items[0].Label != "gross total" || m.edits.Items[1].Label != "year" ||
		m.members != nil || owner.expanded || owner.container != nil || len(k.inspections) > 0 || d.vars.frame != 1 || k.writes != 0 {
		t.Fatalf("unexpected columns or side effects: %+v", m.edits.Items)
	}
	v.prompt.SetText("sales$gr")
	a.refreshScienceSuggestions(s, false)
	if !m.current(v.editor) || len(m.edits.Items) != 1 || m.edits.Items[0].Label != "gross total" {
		t.Fatal("lost the caller's names on narrowing the prefix")
	}
	a.pickConsoleSuggestion(s, 0)
	if v.prompt.Text() != "sales$\x60gross total\x60" {
		t.Fatal("failed to quote a selected field")
	}
	d.vars.version++
	v.prompt.SetText("sales$")
	a.refreshScienceSuggestions(s, false)
	h.settle()
	if m.open || len(k.inspections) > 0 {
		t.Fatal("a tree change retained or automatically refreshed old names")
	}
}

func TestDebugRConsoleMemberStale(t *testing.T) {
	h, k, owner := debugMemberFixture(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	v, m := &s.panels, &s.panels.suggestions
	for _, mode := range []string{"frame", "tree", "handle", "input", "resume", "escape", "composition"} {
		v.prompt.SetText("sales$")
		a.manualScienceSuggestions(s)
		read := k.request(t, h, "variables")
		if m.members == nil {
			t.Fatalf("%s: missing pending caller request", mode)
		}
		switch mode {
		case "frame":
			d.vars.selection++
		case "tree":
			d.vars.version++
		case "handle":
			owner.ref++
		case "input":
			m.noteInputChange()
		case "resume":
			d.resumeID = "continue"
		case "escape":
			h.key(gfx.KeyEscape)
		case "composition":
			if err := h.driver.Compose("shang"); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if !v.editor.CompositionActive() {
				t.Fatal("lost pending composition")
			}
			a.manualScienceSuggestions(s)
		}
		deliverInspection(h, p, read, core.DebugOperationResult{Kind: "variables", Variables: []core.DebugVariable{{Name: "old"}}})
		h.settle()
		if m.open || m.members != nil || d.vars.memberNames != nil || len(k.inspections) > 0 {
			t.Fatalf("stale %s reply survived or requested another page", mode)
		}
		d.resumeID = ""
	}
}

func TestDebugRConsoleMemberScope(t *testing.T) {
	h, k, owner := debugMemberFixture(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	scope := d.vars.scopes[0]
	for _, kind := range []string{"environment", "<environment>", "<promise>", "<call>", "<active binding>", "<matrix>", "<custom>", ""} {
		owner.typeName = kind
		s.panels.prompt.SetText("sales$")
		a.manualScienceSuggestions(s)
		if s.panels.suggestions.members != nil {
			t.Fatalf("unsupported receiver %q triggered a read", kind)
		}
	}
	owner.typeName = "<list>"
	for _, code := range []string{"other$", "get('sales')$", "sales[[1]]$", "sales$nested$", "sales@", "sales()$", "# sales$", "'sales$"} {
		s.panels.prompt.SetText(code)
		a.manualScienceSuggestions(s)
		if s.panels.suggestions.members != nil {
			t.Fatalf("indirect receiver %q triggered a read", code)
		}
	}
	before := *owner
	for _, change := range []func(*debugVarNode){
		func(n *debugVarNode) { n.ref = 0 }, func(n *debugVarNode) { n.expensive = true },
		func(n *debugVarNode) { n.named = debugVariablePageSize + 1 }, func(n *debugVarNode) { n.resultOf = &debugWatchEntry{} },
		func(n *debugVarNode) { scope.expanded = false }, func(n *debugVarNode) { scope.container.complete = false },
	} {
		change(owner)
		if d.consoleMemberObject([]string{"sales"}) != nil {
			t.Fatal("read a missing, partial, hidden, expensive or ambiguous receiver")
		}
		scope.expanded, scope.container.complete = true, true
		*owner = before
	}
	alias := before
	alias.name = "another"
	scope.container.nodes = append(scope.container.nodes, &alias)
	if d.consoleMemberObject([]string{"sales"}) != nil {
		t.Fatal("read an aliased DAP handle")
	}
	h.settle()
	if len(k.inspections) > 0 || k.writes != 0 {
		t.Fatal("an unsupported receiver requested inspection")
	}
}

func TestDebugRConsoleMemberPage(t *testing.T) {
	owner := &debugVarNode{}
	page := make([]core.DebugVariable, debugVariablePageSize+1)
	page[0], page[1] = core.DebugVariable{Name: "duplicate"}, core.DebugVariable{Name: "actual", Type: "numeric"}
	page[debugVariablePageSize] = page[0]
	if got := debugConsoleMemberNames(owner, page); !slices.Equal(got, []debugMember{{name: "actual", kind: "numeric"}}) {
		t.Fatalf("unpaged duplicate survived: %+v", got)
	}
	if got := debugConsoleMemberNames(owner, page[:debugVariablePageSize]); len(got) != 0 {
		t.Fatal("treated a full unresolved page as a complete name set")
	}
	owner.named = debugVariablePageSize
	if got := debugConsoleMemberNames(owner, page[:debugVariablePageSize]); len(got) != 2 {
		t.Fatal("dropped a complete named page")
	}
	if got := debugConsoleMemberNames(owner, page[:1]); len(got) != 0 {
		t.Fatal("accepted a partial named page")
	}
}
