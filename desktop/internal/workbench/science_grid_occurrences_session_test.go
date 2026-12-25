package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Exercise the actual keyboard and context-menu routes on one filtered
// Ark tab. Rows 11 and 12 fail the arm filter, row 13 fails the search.
func TestScienceGridEqualRowsKeepRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises selection, filtering and undo on an Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(r datasession.Request) { t.Helper(); a.sendScience(p, r); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `
matches <- data.frame(
    id = 1:13, arm = c(rep("A", 10), "B", "B", "A"),
    note = c(NA, " ", "", "NaN", "上海", "NA", "x", "NA", "上海", NA, NA, "上海", NA),
    city = ifelse(1:13 %in% c(5, 8, 9, 10, 11, 13), "上海", "杭州"),
    region = c(rep("East", 12), "West"), stringsAsFactors = FALSE)`})
	outside := datasession.Filter{Column: 2, Op: "eq", Value: "A", Group: 1}
	send(datasession.Request{Op: "table", Name: "matches", Limit: 100, ColumnLimit: 5, Query: "East", SortColumn: 1, Descending: true,
		Filters: []datasession.Filter{outside}, FilterDraft: []datasession.Filter{outside}})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil {
		t.Fatalf("missing R table: %.240s", p.science.console)
	}
	g := &tab.grid
	check := func(ids ...int) {
		t.Helper()
		if p.science.tables.recent != tab || tab.page == nil || g.page != tab.page || g.open || g.stale || p.science.busy ||
			g.request.Query != "East" || g.request.SortColumn != 1 || !g.request.Descending || g.page.Total != len(ids) ||
			g.page.SourceTotal == nil || *g.page.SourceTotal != 13 || !slices.Equal(g.page.SourceRows, ids) {
			t.Fatalf("expected source rows %v on the same sorted tab, got %+v", ids, tab.page)
		}
	}
	initial := []int{10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	check(initial...)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	drag := func(column, from, to int) {
		t.Helper()
		first, ok := g.cellRect(from, column)
		last, visible := g.cellRect(to, column)
		if !ok || !visible {
			t.Fatalf("column %d, rows %d and %d must be visible", column, from, to)
		}
		start, end := center(first), center(last)
		must(h.driver.Press(start.X, start.Y, gfx.PointerButtonPrimary))
		must(h.driver.Move(end.X, end.Y))
		must(h.driver.Release(end.X, end.Y, gfx.PointerButtonPrimary))
		h.frames()
		if g.currentRow() != to || g.active != column || g.selected.Len() != max(from, to)-min(from, to)+1 {
			t.Fatalf("unexpected drag endpoint %d, %d or size %d", g.currentRow(), g.active, g.selected.Len())
		}
	}
	startPage, original := g.page, gridQuerySnapshot(g.request)
	drag(4, 2, 1)
	must(h.driver.Chord(gridSelectAllOccurrencesChord()))
	h.frames()
	data, err := g.selectionTSV()
	if err != nil || data != "上海\n上海\n上海\n上海" || !slices.Equal(g.occurrenceRows, []int{2, 1, 5, 0}) {
		t.Fatalf("wrong matches %v, TSV %q (%v)", g.occurrenceRows, data, err)
	}
	for _, want := range []int{5, 1} {
		must(h.driver.Chord(gridUnselectOccurrenceChord()))
		h.frames()
		if g.currentRow() != want {
			t.Fatalf("undo focused row %d, want %d", g.currentRow(), want)
		}
	}
	if g.canUnselectOccurrence() || g.selected.Len() != 2 || !g.selected.Has(1) || !g.selected.Has(2) || g.page != startPage {
		t.Fatal("undo changed the original range or replaced the page")
	}
	// One missing note, literal NA and 上海. Dropping parentheses around
	// this inclusion would admit records outside the original arm.
	drag(3, 0, 2)
	click := func(id string) { t.Helper(); h.sendNamed(h.shared(id)); h.settleChain() }
	preview := func() {
		t.Helper()
		must(h.driver.Key(gfx.KeyF10, ui.Shift))
		h.frames()
		click("desktop.science.grid.keep.only")
		if !g.open || len(g.filters) != 3 || g.filters[0].Column != 3 || g.filters[0].Op != "in" ||
			!slices.Equal(g.filters[0].Values, []string{"上海", "NA"}) || g.filters[1].Column != 3 || g.filters[1].Op != "missing" ||
			!g.filters[1].Or || g.filters[1].Group == 0 || g.filters[1].Group != g.filters[0].Group ||
			!sameGridFilters(g.filters[2:], original.Filters) || g.filterUndo != nil || !sameGridQuery(g.request, original) || g.page != startPage {
			t.Fatalf("unexpected filter draft or premature query: %+v", g.filters)
		}
	}
	preview()
	click("ui.cancel")
	check(initial...)
	if g.filterUndo != nil || g.page != startPage || g.selected.Len() != 3 || !sameGridQuery(g.request, original) {
		t.Fatal("cancel changed the selection or filters")
	}
	preview()
	click("desktop.scienceQuery.apply")
	check(10, 9, 8, 6, 5, 1)
	if !g.canUndoGridFilter() || g.page == startPage {
		t.Fatal("apply did not load a reversible result")
	}
	click("desktop.science.grid.undoFilter")
	check(initial...)
	if g.canUndoGridFilter() || !sameGridQuery(g.request, original) {
		t.Fatal("undo did not restore the exact accepted query and consume its step")
	}
}
