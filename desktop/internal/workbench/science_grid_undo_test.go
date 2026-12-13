package workbench

import (
	"reflect"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Applying keep-matching adds the parenthesized mix. One click asks for the
// previous filter again. The local mask hits 2 of 3 rows, and that 2 is not
// written onto the page. Total stays the loaded window length.
func TestScienceGridUndoLastFilter(t *testing.T) {
	for _, key := range []string{"desktop.science.grid.undoFilter"} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	shanghai, literal := "上海", "NA"
	outside := datasession.Filter{Column: 31, Op: "eq", Value: "A", Group: 1}
	g, m := gridKeepFixture(datasession.Column{Name: "note", Type: "character"}, nil, &shanghai, &literal)
	g.page.Total = len(g.page.Rows)
	g.page.Offset = 0
	g.request.Offset = 0
	if g.page.SourceTotal != nil || g.page.Total != 3 {
		t.Fatal("fixture invented a source total")
	}
	g.request.Query = "East"
	g.request.SortColumn, g.request.Descending = 2, true
	g.request.Filters = []datasession.Filter{outside}
	// The fixture menu has no row identity. Leave it off while the page paints.
	held := g.cells.menu
	g.cells.menu = nil
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 960, Height: 720}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	label := func(key string) string { return i18n.Shared(i18n.English, key) }
	click := func(key string) {
		t.Helper()
		text := label(key)
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			hit := hits[i]
			if !hit.IsLabel && !hit.Disabled && hit.Label == text {
				if err := driver.ClickButton(center(hit.Bounds).X, center(hit.Bounds).Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				pump()
				return
			}
		}
		var labels []string
		for _, hit := range hits {
			if hit.Label != "" {
				labels = append(labels, hit.Label)
			}
		}
		t.Fatalf("missing action %s\n%s", key, strings.Join(labels, "\n"))
	}
	shown := func(key string) bool {
		t.Helper()
		text := label(key)
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == text {
				return true
			}
		}
		return false
	}
	pump()
	m.keep = g.gridKeepRule(m, false)
	g.cells.menu = held
	g.openGridKeep(m, false)
	g.cells.menu = nil
	if !g.open || m.keep == nil || m.keep.issue != "" {
		t.Fatalf("keep draft did not open: %+v", m.keep)
	}
	paint()
	if !g.open {
		t.Fatal("paint closed the draft")
	}
	if shown("desktop.science.grid.undoFilter") {
		t.Fatal("the draft offered undo before apply")
	}
	click("ui.cancel")
	if len(sent) != 0 || g.filterUndo != nil || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" {
		t.Fatalf("cancel changed the accepted filter: sent %d undo %v", len(sent), g.filterUndo != nil)
	}
	m.keep = g.gridKeepRule(m, false)
	g.cells.menu = held
	g.openGridKeep(m, false)
	g.cells.menu = nil
	if !g.open || m.keep == nil || m.keep.issue != "" {
		t.Fatalf("keep draft did not reopen: %+v", m.keep)
	}
	paint()
	click("desktop.scienceQuery.apply")
	if len(sent) != 1 || len(sent[0].Filters) != 3 || sent[0].Filters[0].Op != "in" || sent[0].Filters[1].Op != "missing" || !sent[0].Filters[1].Or ||
		sent[0].Filters[0].Group == 0 || sent[0].Filters[0].Group != sent[0].Filters[1].Group || !reflect.DeepEqual(sent[0].Filters[2], outside) ||
		sent[0].Query != "East" || sent[0].SortColumn != 2 || !sent[0].Descending {
		t.Fatalf("apply did not keep the grouped mix and the previous query: %+v", sent)
	}
	query := scienceQuery{source: g.page}
	formula := query.filterFormula(i18n.English, sent[0].Filters)
	const wantFormula = `(32  note Is one of "上海", "NA" Or 32  note Is missing) And (31  note Equals "A")`
	if formula != wantFormula {
		t.Fatalf("formula %q", formula)
	}
	inSet := []bool{false, true, true}
	missing := []bool{true, false, false}
	groupA := []bool{true, true, false}
	n, err := datasession.CountFilterMatches(sent[0].Filters, [][]bool{inSet, missing, groupA})
	if err != nil || n != 2 {
		t.Fatalf("grouped mix kept %d (%v), want 2", n, err)
	}
	if g.page.Total != 3 || g.page.SourceTotal != nil || g.page.Total == n {
		t.Fatalf("apply published the local mask as a row count: total %d source %v", g.page.Total, g.page.SourceTotal)
	}
	filtered := *g.page
	g.accept(&filtered, sent[0], i18n.English)
	paint()
	if !shown("desktop.science.grid.undoFilter") {
		t.Fatal("applied filter had no undo")
	}
	click("desktop.science.grid.undoFilter")
	if len(sent) != 2 || len(sent[1].Filters) != 1 || !reflect.DeepEqual(sent[1].Filters[0], outside) || sent[1].FilterDraft != nil ||
		sent[1].Query != "East" || sent[1].SortColumn != 2 || !sent[1].Descending || sent[1].Offset != 0 || sent[1].ColumnOffset != 30 ||
		sent[1].Op != "table" {
		t.Fatalf("undo request = %+v", sent[1:])
	}
	if g.page.Total != 3 || g.page.SourceTotal != nil || len(g.page.Rows) != 3 || g.page.Rows[1][1] == nil || *g.page.Rows[1][1] != "上海" {
		t.Fatal("undo rewrote the loaded page or invented a source total")
	}
	pump()
	if shown("desktop.science.grid.undoFilter") || len(sent) != 2 {
		t.Fatalf("undo stayed armed or sent again: sent %d", len(sent))
	}
	g.offerFilterUndo(sent[1], sent[0])
	if _, ok := g.undoFilterRequest(); !ok {
		t.Fatal("the applied query did not match the undo step")
	}
	sorted := sent[0]
	sorted.SortColumn, sorted.Descending = 1, false
	sortedPage := *g.page
	g.accept(&sortedPage, sorted, i18n.English)
	if _, ok := g.undoFilterRequest(); ok || g.page.Total != 3 || g.page.SourceTotal != nil {
		t.Fatal("a later sort kept undo or changed the loaded total")
	}
}
