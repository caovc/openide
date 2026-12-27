package workbench

import (
	"errors"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/rdebugtable"
)

func debugTableFixture(t *testing.T) (*harness, *project, *deferredInspectionKernel, *debugVarNode) {
	t.Helper()
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	debugLocalFixture(d)
	d.frames[0].Name = "inner(token='secret')"
	scope := d.vars.scopes[0].container
	local := scope.nodes[0]
	local.typeName, local.value, local.evaluateName = "<data.frame>", "<data.frame>", "dangerous()"
	return h, p, k, local
}

func TestDebugRTableLocalIdentity(t *testing.T) {
	h, p, k, local := debugTableFixture(t)
	d := &p.debug
	a := h.app
	if !d.canViewRTable(local) {
		t.Fatal("missing local table")
	}
	scope := d.vars.scopes[0].container
	for _, node := range []*debugVarNode{nil, d.vars.scopes[0], scope.nodes[1], scope.nodes[5], scope.nodes[8], d.vars.scopes[1].container.nodes[0], {name: local.name, depth: 1, typeName: local.typeName, parentRef: 5}} {
		if d.canViewRTable(node) {
			t.Fatal("a different or unsafe row was offered")
		}
	}
	for _, typ := range []string{"<symbol>", "<promise>", "<active binding>", "<call>", "<function>", "<list>"} {
		local.typeName = typ
		if d.canViewRTable(local) {
			t.Fatalf("offered %s", typ)
		}
	}
	local.typeName, local.value = "<raw>", "<raw>"
	if !d.canViewRTable(local) {
		t.Fatal("Ark omits dimensions and raw elements from its summary")
	}
	local.typeName = "<tbl_df>"
	scope.nodes = append(scope.nodes, local)
	if d.canViewRTable(local) {
		t.Fatal("duplicate binding")
	}
	scope.nodes = scope.nodes[:len(scope.nodes)-1]
	stale := a.openDebugRTable(p, local)
	p.trust.revision++
	stale()
	stale = a.openDebugRTable(p, local)
	d.vars.selection++
	stale()
	stale = a.openDebugRTable(p, local)
	d.vars.frame = 1
	stale()
	h.settle()
	if len(k.inspections) != 0 || d.vars.table != nil {
		t.Fatal("a stale menu opened a view")
	}
}

func TestDebugRTablePages(t *testing.T) {
	h, p, k, local := debugTableFixture(t)
	a, v := h.app, &p.debug.vars
	a.openDebugRTable(p, local)()
	op := k.request(t, h, "evaluate")
	view := v.table
	if op.Context != "watch" || op.FrameID == nil || *op.FrameID != 15 || strings.Contains(op.Expression, local.evaluateName) ||
		view == nil || strings.Contains(view.title, "secret") || !strings.Contains(view.title, local.name) {
		t.Fatal("missing frame or untrusted expression")
	}
	deliverInspection(h, p, op, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: `"ODF1:1:2:1:1:1:2:0:41::integer:32:42::character:6162:END"`}})
	if view.grid.page == nil || *view.grid.page.Rows[0][1] != "ab" {
		t.Fatalf("missing exact values %v", view.failure)
	}
	a.readDebugRTable(p, view, rdebugtable.Window{Name: "other"})
	a.readDebugRTable(p, view, rdebugtable.Window{Name: local.name, Row: 2})
	next := rdebugtable.Window{Name: local.name, Column: 1}
	a.readDebugRTable(p, view, next)
	a.readDebugRTable(p, view, next)
	op = k.request(t, h, "evaluate")
	if op.Expression != next.Expression() {
		t.Fatal("changed source")
	}
	deliverInspection(h, p, op, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: `"ODF1:1:3:1:2:1:2:0:41::integer:32:42::character:6162:END"`}})
	if !errors.Is(view.failure, rdebugtable.ErrChanged) || view.grid.page.TotalColumns != 2 {
		t.Fatal("mixed different dimensions")
	}
	a.openDebugRTable(p, local)()
	op = k.request(t, h, "evaluate")
	v.closeRTable()
	a.openDebugRTable(p, local)()
	current := k.request(t, h, "evaluate")
	deliverInspection(h, p, op, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: `"ODF1:binding"`}})
	if v.table == nil || v.table.pending != current.OperationID || v.table.failure != nil {
		t.Fatal("old reply reached the new table")
	}
	p.trust.revision++
	deliverInspection(h, p, current, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: `"ODF1:binding"`}})
	if v.table != nil || p.science.client != nil || len(p.debug.watch.entries) > 0 {
		t.Fatal("expired authorization did not close preview")
	}
}

func TestDebugRTableFrameReset(t *testing.T) {
	h, p, k, local := debugTableFixture(t)
	h.app.openDebugRTable(p, local)()
	op := k.request(t, h, "evaluate")
	old := p.debug.vars.table
	p.debug.vars.reset()
	deliverInspection(h, p, op, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: `"ODF1:binding"`}})
	if old.open || len(p.debug.vars.pending) > 0 || p.debug.vars.table != nil {
		t.Fatal("view survived selection change")
	}
}

func TestDebugRTableRejectsVisibleNamespaceMask(t *testing.T) {
	h, p, k, local := debugTableFixture(t)
	d := &p.debug
	open := h.app.openDebugRTable(p, local)
	scope := d.vars.scopes[0].container
	scope.nodes = append(scope.nodes, &debugVarNode{name: "::", typeName: "<active binding>", depth: 1, parentRef: scope.ref})
	open()
	h.settle()
	if d.canViewRTable(local) || d.vars.table != nil || len(k.inspections) > 0 {
		t.Fatal("a newly visible namespace mask reached the inspection")
	}
}
