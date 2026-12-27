package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceQueryValuesRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises live distinct values")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	selectControl := func(key string) { t.Helper(); h.sendNamed(h.shared(key)); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "buckets <- list(data.frame(id=1:4, group=LETTERS[1:4], site=c('East','East','East','West'), stringsAsFactors=FALSE)); ids <- data.frame(id=1:120)"})
	send(datasession.Request{Op: "table", Name: "buckets", ObjectPath: []int{1}, Limit: 50, ColumnLimit: 3, Query: "East", Filters: []datasession.Filter{
		{Column: 2, Op: "in", Values: []string{"A"}}, {Column: 1, Op: "between", Value: "1", Upper: "2"},
	}})
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.PreviewID == "" || tab.page.Total != 1 || tab.grid.raw(0, 1) == nil || *tab.grid.raw(0, 1) != "1" {
		t.Fatalf("missing filtered nested preview: %.500s", s.console)
	}
	g := &tab.grid
	const query = "desktop.scienceQuery.title"
	const apply = "desktop.scienceQuery.apply"
	checkGroups := func(want ...string) {
		t.Helper()
		page, console := tab.page, s.console
		h.sendNamed(strconv.Quote("A"))
		h.settleChain()
		if g.values == nil || g.values.failed || g.values.token != 0 || !slices.Equal(g.values.matches, want) || !slices.Equal(g.values.selected, []string{"A"}) || tab.page != page || s.console != console {
			t.Fatalf("want candidates %v in the accepted preview; picker=%+v", want, g.values)
		}
		h.key(gfx.KeyEscape)
		if !g.open || g.values != nil {
			t.Fatal("dismissal lost the conditions dialog")
		}
	}
	selectControl(query)
	selectControl("desktop.scienceQuery.upper")
	h.key(gfx.KeyEnd)
	h.key(gfx.KeyBackspace)
	h.typeText("3")
	if g.filters[1].Upper != "3" || g.request.Filters[1].Upper != "2" {
		t.Fatal("failed to edit just the draft upper bound")
	}
	checkGroups("A", "B")
	selectControl(apply)
	if g.open || tab.page.Total != 1 || len(g.request.Filters) != 2 || g.request.Filters[1].Upper != "3" {
		t.Fatal("new bound not applied")
	}
	selectControl(query)
	checkGroups("A", "B", "C")
	selectControl("desktop.scienceQuery.dropFilter")
	if len(g.filters) != 1 || g.filters[0].Column != 2 {
		t.Fatal("expected to remove just the bound on id")
	}
	selectControl(apply)
	selectControl(query)
	// Without the numeric condition the global East search still excludes D.
	checkGroups("A", "B", "C")
	selectControl("ui.cancel")

	send(datasession.Request{Op: "table", Name: "ids", Limit: 50, ColumnLimit: 1, Filters: []datasession.Filter{{Column: 1, Op: "in", Values: []string{"1"}}}})
	tab = s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Name != "ids" || tab.page.Total != 1 {
		t.Fatal("missing second filtered table")
	}
	g = &tab.grid
	selectControl(query)
	h.sendNamed(strconv.Quote("1"))
	h.settleChain()
	if g.values == nil || len(g.values.matches) != 100 || !g.values.more {
		t.Fatalf("expected 100 of 120 ids, got %+v", g.values)
	}
	selectControl("desktop.scienceQuery.values.selectAll")
	selectControl("desktop.scienceQuery.values.find")
	h.typeText("120")
	h.key(gfx.KeyEnter)
	h.settleChain()
	if !slices.Equal(g.values.matches, []string{"120"}) || len(g.values.selected) != 100 {
		t.Fatal("search did not preserve the capped selection")
	}
	only := func(count string) {
		t.Helper()
		h.sendNamed(i18n.SharedFormat(a.language(), "desktop.scienceQuery.values.selected", map[string]string{"count": count, "limit": "100"}))
	}
	only("100")
	h.sendNamed("1")
	only("99")
	h.sendNamed("120")
	before := slices.Clone(g.values.selected[:99])
	selectControl("desktop.scienceQuery.values.deselectShown")
	if !slices.Equal(g.values.selected, before) || g.values.picked("120") || tab.page.Total != 1 || g.request.Filters[0].Values[0] != "1" {
		t.Fatal("deselecting the searched id changed earlier selections or the source table")
	}
	selectControl("desktop.scienceQuery.values.selectAll")
	selectControl("desktop.scienceQuery.values.use")
	if len(g.filters[0].Values) != 100 || tab.page.Total != 1 {
		t.Fatal("inner confirmation changed the table or lost a selection")
	}
	selectControl(apply)
	if tab.page.Total != 100 || len(tab.page.Rows) != 50 || len(g.request.Filters) != 1 || slices.Contains(g.request.Filters[0].Values, "1") || !slices.Contains(g.request.Filters[0].Values, "120") || g.raw(0, 1) == nil || *g.raw(0, 1) != "2" {
		t.Fatal("applied IN should contain ids 2–100 and 120, starting with 2 on page one")
	}
}
