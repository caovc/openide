package workbench

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Selecting city and score hides the two note columns, including the one
// that was pinned. Restore puts the loaded window back in source order.
// Neither step asks for rows, and the loaded page total stays 3.
func TestScienceGridHideOtherColumns(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.context.hideOthers",
		"desktop.science.grid.context.restoreColumns",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	noteA, city, score, noteB := "n-a", "Nanjing", "1006", "other"
	noteA2, city2, score2, noteB2 := "n-b", "Hangzhou", "1005", "other2"
	noteA3, city3, score3, noteB3 := "n-c", "Suzhou", "1004", "other3"
	page := &datasession.Table{
		Name: "observations", PreviewID: "view-hide", QueryVersion: 1,
		ColumnOffset: 30, TotalColumns: 34, Offset: 0, Total: 3,
		Columns: []datasession.Column{
			{Name: "note", Type: "character"},
			{Name: "city", Type: "character"},
			{Name: "score", Type: "character"},
			{Name: "note", Type: "character"},
		},
		Rows: [][]*string{
			{&noteA, &city, &score, &noteB},
			{&noteA2, &city2, &score2, &noteB2},
			{&noteA3, &city3, &score3, &noteB3},
		},
	}
	filter := datasession.Filter{Column: 31, Op: "eq", Value: "A"}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{
		Query: "East", SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{filter}, Limit: 100, ColumnLimit: 30,
	}, i18n.English)
	if g.page.SourceTotal != nil || g.page.Total != 3 {
		t.Fatal("fixture invented a source total")
	}
	g.widths = []float32{0, 160, 160, 160, 160}
	g.toggleFrozenColumn(4)
	g.startCells(2, 2, false)
	g.extendCells(0, 3)
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1100, Height: 720}), nil)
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
	click := func(key string) {
		t.Helper()
		text := i18n.Shared(i18n.English, key)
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
	headerX := func(column int) float32 {
		t.Helper()
		rect, ok := g.headerRect(column)
		if !ok {
			t.Fatalf("column %d has no header", column)
		}
		return rect.X
	}
	hidden := func(column int) {
		t.Helper()
		if _, ok := g.headerRect(column); ok {
			t.Fatalf("column %d is still on screen", column)
		}
	}
	sameQuery := func() {
		t.Helper()
		if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			!reflect.DeepEqual(g.request.Filters, []datasession.Filter{filter}) ||
			g.page.Total != 3 || g.page.SourceTotal != nil || len(sent) != 0 {
			t.Fatalf("hide rewrote the page: query %q sort %d desc %v filters %+v total %d source %v sent %d",
				g.request.Query, g.request.SortColumn, g.request.Descending, g.request.Filters,
				g.page.Total, g.page.SourceTotal, len(sent))
		}
	}
	pump()
	origin, ok := g.cellRect(0, 2)
	if !ok {
		t.Fatal("city is not on screen")
	}
	if err := driver.ClickButton(center(origin).X, center(origin).Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	pump()
	click("desktop.science.grid.context.hideOthers")
	paint()
	sameQuery()
	if g.page.ColumnOffset != 30 || g.frozenColumn != 0 || !slices.Equal(g.keptColumns, []int{32, 33}) {
		t.Fatalf("hide did not keep city and score: offset %d pin %d kept %v", g.page.ColumnOffset, g.frozenColumn, g.keptColumns)
	}
	if !slices.Equal(g.display, []int{0, 2, 3}) {
		t.Fatalf("visible order = %v, want index, city, score", g.display)
	}
	hidden(1)
	hidden(4)
	if headerX(2) >= headerX(3) {
		t.Fatalf("city %v is not before score %v", headerX(2), headerX(3))
	}
	if g.Cell(0, 1) != "n-a" || g.Cell(0, 2) != "Nanjing" || g.Cell(0, 3) != "1006" || g.Cell(0, 4) != "other" {
		t.Fatal("hide rewrote loaded cells")
	}
	copied, err := g.selectionTSV()
	if err != nil {
		t.Fatal(err)
	}
	wantCopy := "Nanjing\t1006\nHangzhou\t1005\nSuzhou\t1004"
	if copied != wantCopy || strings.Contains(copied, "other") || strings.Contains(copied, "n-a") {
		t.Fatalf("copy = %q, want %q", copied, wantCopy)
	}
	origin, ok = g.cellRect(0, 2)
	if !ok {
		t.Fatal("city left the screen")
	}
	if err := driver.ClickButton(center(origin).X, center(origin).Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	pump()
	click("desktop.science.grid.context.restoreColumns")
	paint()
	sameQuery()
	if g.keptColumns != nil || len(g.display) != 0 || g.frozenColumn != 0 {
		t.Fatalf("restore left a custom order: kept %v display %v pin %d", g.keptColumns, g.display, g.frozenColumn)
	}
	if headerX(1) >= headerX(2) || headerX(2) >= headerX(3) || headerX(3) >= headerX(4) {
		t.Fatalf("source order was not restored: %v %v %v %v", headerX(1), headerX(2), headerX(3), headerX(4))
	}
	g.startCells(2, 2, false)
	g.extendCells(0, 3)
	g.hideOtherColumns(g.columnsToKeep(2))
	cityNext, scoreNext := "Nanjing-2", "1006-2"
	noteNext, otherNext := "n-a2", "other-2"
	rowPage := *page
	rowPage.Offset = 3
	rowPage.Rows = [][]*string{{&noteNext, &cityNext, &scoreNext, &otherNext}}
	g.accept(&rowPage, g.request, i18n.English)
	paint()
	sameQuery()
	if g.page.Offset != 3 || g.page.ColumnOffset != 30 || !slices.Equal(g.keptColumns, []int{32, 33}) ||
		!slices.Equal(g.display, []int{0, 2, 3}) || g.Cell(0, 2) != "Nanjing-2" || g.Cell(0, 1) != "n-a2" {
		t.Fatalf("a later row page dropped the hide or invented cells: offset %d kept %v display %v city %q note %q",
			g.page.Offset, g.keptColumns, g.display, g.Cell(0, 2), g.Cell(0, 1))
	}
	hidden(1)
	left, right := "p61", "p62"
	window := &datasession.Table{
		Name: page.Name, PreviewID: page.PreviewID, QueryVersion: 1,
		ColumnOffset: 60, TotalColumns: 64, Total: 3,
		Columns: []datasession.Column{{Name: "c61", Type: "character"}, {Name: "c62", Type: "character"}},
		Rows:    [][]*string{{&left, &right}},
	}
	g.accept(window, g.request, i18n.English)
	paint()
	if g.keptColumns != nil || g.page.ColumnOffset != 60 || g.page.Total != 3 || g.page.SourceTotal != nil ||
		g.Cell(0, 1) != "p61" || g.Cell(0, 2) != "p62" || g.request.Query != "East" || g.request.SortColumn != 2 ||
		!g.request.Descending || !reflect.DeepEqual(g.request.Filters, []datasession.Filter{filter}) || len(sent) != 0 {
		t.Fatalf("column window kept a hidden column or invented a count: kept %v cell %q/%q offset %d total %d source %v sent %d",
			g.keptColumns, g.Cell(0, 1), g.Cell(0, 2), g.page.ColumnOffset, g.page.Total, g.page.SourceTotal, len(sent))
	}
	if headerX(1) >= headerX(2) {
		t.Fatalf("new window did not show both columns: %v %v", headerX(1), headerX(2))
	}
}
