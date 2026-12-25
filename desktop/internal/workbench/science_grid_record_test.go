package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Collect a snapshot for assertions. The UI resolves only visible fields.
func (g *scienceGrid) recordFields(query string) []gridRecordField {
	matches := g.matchRecordColumns(query)
	fields := make([]gridRecordField, len(matches))
	for i, match := range matches {
		fields[i] = g.recordField(match)
	}
	return fields
}

// The loaded window is only absolute column 2. The catalog also names column
// 65 score. This page is already sorted descending, so row 8 is case-1 and
// its loaded score is 2008. Column 65 is not on the page, so 65008 must not appear.
func TestScienceGridRecordSearchKeepsOffWindowValuesUnread(t *testing.T) {
	score := datasession.Column{Name: "score", Label: "随访", Type: "numeric"}
	catalog := make([]datasession.Column, 65)
	for i := range catalog {
		catalog[i] = datasession.Column{Name: "c" + strconv.Itoa(i+1), Type: "numeric"}
	}
	catalog[1] = score
	catalog[64] = datasession.Column{Name: "score", Label: "末次", Type: "numeric"}

	values := make([]string, 8)
	names := make([]string, 8)
	rows := make([][]*string, 8)
	for i := range 8 {
		values[i] = strconv.Itoa(1000 + i)
		names[i] = "case-" + strconv.Itoa(8-i)
		rows[i] = []*string{&values[i]}
	}
	values[7] = "2008"
	page := &datasession.Table{
		Name: "jb_wide", Total: 8, TotalColumns: 65, ColumnOffset: 1,
		Columns: []datasession.Column{score}, Rows: rows, RowNames: names,
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Query: "kept", SortColumn: 1, Descending: true}, i18n.English)
	g.catalog.columns = catalog
	g.startCells(7, 1, false)
	g.showDetail()

	got := g.recordFields("score")
	if len(got) != 2 || got[0].Number != 2 || got[1].Number != 65 ||
		got[0].Column.Name != "score" || got[1].Column.Name != "score" ||
		got[0].Column.Label != "随访" || got[1].Column.Label != "末次" ||
		got[0].Column.Type != "numeric" || got[1].Column.Type != "numeric" {
		t.Fatalf("score fields = %+v", got)
	}
	if !got[0].Loaded || got[0].Missing || got[0].Value != "2008" || got[0].Local != 1 {
		t.Fatalf("loaded score = %+v", got[0])
	}
	if got[1].Loaded || got[1].Missing || got[1].Local != 0 || got[1].Value != "" {
		t.Fatalf("off-window score invented a value: %+v", got[1])
	}
	if len(g.recordFields("SCORE")) != 2 || len(g.recordFields(" Score")) != 2 {
		t.Fatal("column search was case sensitive or kept surrounding spaces")
	}
	if follow := g.recordFields("随访"); len(follow) != 1 || follow[0].Number != 2 || follow[0].Value != "2008" {
		t.Fatalf("label 随访 = %+v", follow)
	}
	if last := g.recordFields("末次"); len(last) != 1 || last[0].Number != 65 || last[0].Loaded || last[0].Value != "" {
		t.Fatalf("label 末次 = %+v", last)
	}
	if len(g.recordFields("2008")) != 0 || len(g.recordFields("65008")) != 0 || len(g.recordFields("numeric")) != 0 || len(g.recordFields("case-1")) != 0 {
		t.Fatal("search matched a cell value, a type, or a row name")
	}
	if numbered := g.recordFields("#65"); len(numbered) != 1 || numbered[0].Number != 65 || numbered[0].Loaded || numbered[0].Value != "" {
		t.Fatalf("#65 = %+v", numbered)
	}
	if loaded := g.recordFields("#2"); len(loaded) != 1 || !loaded[0].Loaded || loaded[0].Value != "2008" {
		t.Fatalf("#2 = %+v", loaded)
	}
	window := g.recordFields("")
	if len(window) != 1 || window[0].Number != 2 || !window[0].Loaded || window[0].Value != "2008" {
		t.Fatalf("empty search left the loaded window: %+v", window)
	}

	short := append([]datasession.Column(nil), catalog[:64]...)
	g.catalog.columns = short
	if stale := g.recordFields("score"); len(stale) != 1 || stale[0].Number != 2 || stale[0].Value != "2008" {
		t.Fatalf("unmatched catalog supplied column 65: %+v", stale)
	}
	g.catalog.columns = catalog

	if !g.stepRecord(-1) || g.currentRow() != 6 || g.rowName(6) != "case-2" {
		t.Fatalf("previous record row %d name %q", g.currentRow(), g.rowName(g.currentRow()))
	}
	moved := g.recordFields("score")
	if len(moved) != 2 || moved[0].Value != "1006" || moved[1].Loaded || moved[1].Value != "" {
		t.Fatalf("previous record values = %+v", moved)
	}
	if g.stepRecord(1) == false || g.currentRow() != 7 || g.rowName(7) != "case-1" || g.recordFields("score")[0].Value != "2008" {
		t.Fatal("next record did not return along the current sort")
	}
	if g.stepRecord(1) || g.currentRow() != 7 {
		t.Fatal("next record moved past the last sorted row")
	}
	if g.request.Query != "kept" || g.filter.Text() != "kept" || g.request.SortColumn != 1 || !g.request.Descending ||
		g.request.Offset != 0 || g.request.ColumnOffset != 1 || g.Len() != 8 || g.page != page || g.page.SourceTotal != nil ||
		g.page.ColumnOffset != 1 || g.page.Total != 8 {
		t.Fatalf("record search changed the accepted page: query %q sort %d desc %v rows %d total %d source %v",
			g.request.Query, g.request.SortColumn, g.request.Descending, g.Len(), g.page.Total, g.page.SourceTotal)
	}

	g.startCells(0, 1, false)
	if g.stepRecord(-1) || g.currentRow() != 0 || g.rowName(0) != "case-8" {
		t.Fatal("previous record left the first row of the current sort")
	}
	g.closeDetail()
	if g.inspecting || g.currentRow() != 7 || g.active != 1 || g.rowName(7) != "case-1" || g.recordFields("score")[0].Value != "2008" {
		t.Fatalf("close returned row %d column %d open %v", g.currentRow(), g.active, g.inspecting)
	}
}
