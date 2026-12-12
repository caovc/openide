package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceObjectsFilterKinds(t *testing.T) {
	for _, tc := range []struct {
		item datasession.Object
		want scienceObjectGroup
	}{
		{datasession.Object{Type: "tbl_df", Kind: "list", Table: true}, objectTables},
		{datasession.Object{Type: "matrix", Table: true}, objectTables},
		{datasession.Object{Type: "quantity", Kind: "numeric"}, objectVectors},
		{datasession.Object{Type: "POSIXct"}, objectVectors},
		{datasession.Object{Type: "factor"}, objectVectors},
		{datasession.Object{Type: "myList", Kind: "list"}, objectLists},
		{datasession.Object{Type: "function"}, objectFunctions},
		{datasession.Object{Type: "Model", Kind: "r6"}, objectEnvironments},
		{datasession.Object{Type: "anova_fit", Kind: "lm"}, objectModels},
		{datasession.Object{Type: "ggplot2::ggplot"}, objectPlots},
		{datasession.Object{Type: "plotly", Widget: true}, objectPlots},
		{datasession.Object{Type: "active", Binding: "active"}, objectDeferred},
		{datasession.Object{Type: "lazy", Binding: "lazy"}, objectDeferred},
		{datasession.Object{Type: "custom", Kind: "s4"}, objectOther},
	} {
		if got := objectGroup(&tc.item); got != tc.want {
			t.Errorf("group for %+v = %d, want %d", tc.item, got, tc.want)
		}
	}
}

func TestScienceObjectsFilterVisibility(t *testing.T) {
	v := &scienceObjectCatalog{}
	items := []datasession.Object{
		{Name: "nested", Type: "list", ChildCount: 2},
		{Name: ".notes", Type: "character"},
		{Name: ".Random.seed", Type: "integer", Builtin: true},
		{Name: ".Last.value", Type: "list", Builtin: true, ChildCount: 1},
	}
	v.sync(items, false)
	if v.filtering() || len(v.snapshot) != 4 || len(v.rows) != 2 || v.visible(1).root != ".notes" {
		t.Fatal("default view lost a hidden user variable or included system bindings")
	}
	expand := func(row scienceObjectRow, children ...datasession.Object) {
		t.Helper()
		v.pending = row.key
		v.receive(row.request("children"), datasession.Response{OK: true, Children: children}, nil)
		v.sync(items, false)
	}
	expand(v.rows[0], datasession.Object{Name: "x", Type: "character"},
		datasession.Object{Name: ".x", Type: "score", Kind: "numeric", Summary: "Needle"})
	selected := v.visible(1).key
	v.selected = selected
	v.filter.hidden, v.filter.groups = objectHide, objectVectors
	v.query.SetText("needle")
	v.sync(items, false)
	if !v.filtering() || v.matches != 1 || !slices.Equal(v.indices, []int{0, 2}) || !slices.Equal(v.visible(1).path, []int{2}) {
		t.Fatalf("lost the path to an identically named list field: %v", v.indices)
	}
	v.selected = v.visible(1).key
	v.query.SetText("")
	v.filter = scienceObjectFilter{builtin: objectShow, hidden: objectOnly}
	v.sync(items, false)
	if !slices.Equal(v.indices, []int{3, 4, 5}) || !v.showBuiltinRoots() {
		t.Fatalf("hidden bindings with system roots included: %v", v.indices)
	}
	last := v.visible(2)
	expand(last, datasession.Object{Name: "normal", Type: "integer"})
	v.filter = scienceObjectFilter{builtin: objectOnly}
	v.sync(items, false)
	if !slices.Equal(v.indices, []int{4, 5, 6}) || v.visible(2).root != ".Last.value" {
		t.Fatalf("children did not inherit built-in visibility: %v", v.indices)
	}
	v.pending = last.key
	v.resetEnvironmentFilter()
	v.sync(items, false)
	if v.filtering() || v.pending != 0 || len(v.rows) != 4 || v.selected != selected || v.visible(1).key != selected || v.visible(0).count != 2 {
		t.Fatal("reset lost a user branch, selection or retained a hidden system request")
	}
	v.receive(last.request("children"), datasession.Response{OK: true, Children: []datasession.Object{{Name: "late"}}}, nil)
	if len(v.rows) != 4 {
		t.Fatal("late reply resurrected a system binding")
	}
}

func TestScienceObjectsFilterPackage(t *testing.T) {
	v := &scienceObjectCatalog{}
	v.filter = scienceObjectFilter{builtin: objectOnly, groups: objectTables}
	v.environment = "package:stats"
	v.resetEnvironmentFilter()
	items := []datasession.Object{
		{Name: "customFit", Type: "myFit", Kind: "lm", Builtin: true},
		{Name: "fit", Type: "lm", Builtin: true},
		{Name: "deferred", Type: "lazy", Binding: "lazy", Builtin: true},
	}
	v.sync(items, false)
	if v.filtering() || len(v.indices) != len(items) || !slices.Equal(v.objectClasses(), []string{"lm", "myFit"}) {
		t.Fatalf("package defaults or class choices: %v, %v", v.indices, v.objectClasses())
	}
	v.filter.class = "lm"
	v.sync(items, false)
	if !slices.Equal(v.indices, []int{1}) {
		t.Fatalf("exact class matched a base class: %v", v.indices)
	}
	v.filter = scienceObjectFilter{builtin: objectHide}
	v.sync(items, false)
	if len(v.indices) != 0 || len(v.rows) != 3 {
		t.Fatal("hiding package bindings should hide their rows without dropping the snapshot")
	}
	v.resetEnvironmentFilter()
	v.sync([]datasession.Object{{Name: "x", Type: "factor", Builtin: true}}, false)
	if !slices.Equal(v.objectClasses(), []string{"factor"}) {
		t.Fatal("class choices survived replacement of the snapshot")
	}
}

func scienceFilterObjects() []datasession.Object {
	return []datasession.Object{
		{Name: "iris", Type: "data.frame", Table: true, Summary: "150 × 5"},
		{Name: "weights", Type: "numeric", Summary: "0.6, 0.4"},
		{Name: "fit", Type: "lm", Summary: "[12]"},
		{Name: ".notes", Type: "character"},
		{Name: "report", Type: "function", Summary: "(model)"},
	}
}

func TestScienceObjectsFilterMenu(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	s := &h.app.project.science
	v := &s.panels.objects
	s.objects = scienceFilterObjects()
	v.builtins = []datasession.Object{{Name: ".Random.seed", Type: "integer", Builtin: true}}
	h.app.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	click := func(label string) {
		t.Helper()
		h.clickNamed(label)
		h.settleChain()
	}
	button := h.shared("desktop.science.objects.filter.button")
	tables := h.shared("desktop.science.objects.filter.tables")
	models := h.shared("desktop.science.objects.filter.models")
	reset := h.shared("desktop.science.objects.filter.reset")
	click(button)
	if !h.pageHit(reset).Disabled {
		t.Fatal("reset should be disabled before a filter is active")
	}
	click(tables)
	if !s.panels.tablesOnly || !slices.Equal(v.indices, []int{0}) {
		t.Fatalf("table quick filter not synchronized: %v", v.indices)
	}
	click(models)
	if !v.filterOpen || s.panels.tablesOnly || !h.pageHit(tables).Checked || !h.pageHit(models).Checked ||
		!slices.Equal(v.indices, []int{0, 2}) {
		t.Fatalf("multi-select lost a type or dismissed the popup: %v", v.indices)
	}
	click(reset)
	if v.filterOpen || v.filtering() || len(v.indices) != len(s.objects) {
		t.Fatal("reset failed to restore the default projection")
	}
	click(button)
	click(h.shared("desktop.science.objects.filter.classes"))
	click("character")
	if !slices.Equal(v.indices, []int{3}) || v.filter.class != "character" {
		t.Fatal("selecting a class did not filter the tree")
	}
	click(h.shared("desktop.science.panels.tablesOnly"))
	if !slices.Equal(v.indices, []int{0}) || v.filter.class != "" {
		t.Fatal("the table shortcut retained an incompatible class")
	}
	click(button)
	click(h.shared("desktop.science.objects.filter.all"))
	click(h.format("desktop.science.objects.filter.builtin", map[string]string{"mode": h.shared("desktop.science.objects.filter.hide")}))
	click(h.shared("desktop.science.objects.filter.only"))
	if v.matches != 1 || v.visible(0).root != ".Random.seed" || s.client != nil {
		t.Fatal("only built-ins should use the local snapshot")
	}
	click(button)
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.filterOpen || !v.filtering() {
		t.Fatal("Escape should close the menu without resetting its choices")
	}
}
