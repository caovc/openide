package workbench

import (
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

// Three loaded rows: fixed is 3 in every cell, blank is all missing, and part
// has one 3. Temporarily hiding constants takes fixed and part off the screen
// and leaves blank and mix. Showing them restores source order. A later row
// page keeps that view, and another column window clears it. The loaded
// cells, the East query and total 3 stay, and the grid does not ask for rows.
func TestScienceGridHideLoadedConstants(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.quality.hideConstants",
		"desktop.science.grid.quality.showConstants",
		"desktop.science.grid.quality.constantHideTip",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	tipEN := i18n.Shared(i18n.English, "desktop.science.grid.quality.constantHideTip")
	tipZH := i18n.Shared(i18n.Chinese, "desktop.science.grid.quality.constantHideTip")
	if !strings.Contains(tipEN, "entirely missing") || !strings.Contains(tipEN, "unchanged") || !strings.Contains(tipEN, "non-missing") ||
		!strings.Contains(tipZH, "整列缺失") || !strings.Contains(tipZH, "保持不变") || !strings.Contains(tipZH, "非缺失值恒定") {
		t.Fatalf("tip does not keep all-missing columns: %q / %q", tipEN, tipZH)
	}
	fixed := [3]string{"3", "3", "3"}
	part := [3]string{"3", "", ""}
	mix := [3]string{"A", "B", "C"}
	rows := make([][]*string, 3)
	for i := range rows {
		row := []*string{&fixed[i], nil, nil, &mix[i]}
		if i == 0 {
			row[2] = &part[0]
		}
		rows[i] = row
	}
	page := &datasession.Table{
		Name: "jb", Total: 3, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "fixed", Type: "integer"},
			{Name: "blank", Type: "numeric"},
			{Name: "part", Type: "integer"},
			{Name: "mix", Type: "character"},
		},
		Rows:     rows,
		RowNames: []string{"case-01", "case-02", "case-03"},
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30,
	}, i18n.English)
	g.widths = []float32{0, 120, 120, 120, 120}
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
			g.page.Total != 3 || g.page.SourceTotal != nil || len(sent) != 0 {
			t.Fatalf("hide rewrote the page: query %q sort %d desc %v total %d source %v sent %d",
				g.request.Query, g.request.SortColumn, g.request.Descending, g.page.Total, g.page.SourceTotal, len(sent))
		}
	}
	pump()
	click("desktop.science.grid.overview")
	click("desktop.science.grid.quality.open")
	paint()
	q := g.overview.quality
	if q == nil || q.rows != 3 {
		t.Fatalf("quality = %+v", q)
	}
	for _, col := range q.columns {
		switch col.name {
		case "fixed":
			if col.constant != gridConstantSame || col.constantValue != "3" {
				t.Fatalf("fixed = %v %q", col.constant, col.constantValue)
			}
		case "blank":
			if col.constant != gridConstantAllMissing {
				t.Fatalf("blank = %v", col.constant)
			}
		case "part":
			if col.constant != gridConstantNonMissing || col.constantValue != "3" {
				t.Fatalf("part = %v %q", col.constant, col.constantValue)
			}
		case "mix":
			if col.constant != gridConstantNone {
				t.Fatalf("mix = %v", col.constant)
			}
		default:
			t.Fatalf("unexpected column %s", col.name)
		}
	}
	click("desktop.science.grid.quality.hideConstants")
	paint()
	sameQuery()
	if g.page != page || g.page.ColumnOffset != 0 || !slices.Equal(g.suppressedConstants, []int{1, 3}) ||
		!slices.Equal(g.display, []int{0, 2, 4}) || g.keptColumns != nil {
		t.Fatalf("hide did not keep blank and mix: offset %d suppressed %v display %v kept %v page %v",
			g.page.ColumnOffset, g.suppressedConstants, g.display, g.keptColumns, g.page == page)
	}
	hidden(1)
	hidden(3)
	if headerX(2) >= headerX(4) {
		t.Fatalf("blank %v is not before mix %v", headerX(2), headerX(4))
	}
	if g.raw(0, 1) == nil || *g.raw(0, 1) != "3" || g.raw(0, 2) != nil || g.raw(1, 3) != nil ||
		g.raw(0, 3) == nil || *g.raw(0, 3) != "3" || g.Cell(0, 4) != "A" || g.Cell(1, 4) != "B" || g.Cell(2, 4) != "C" {
		t.Fatal("hide rewrote loaded cells")
	}
	click("desktop.science.grid.quality.showConstants")
	paint()
	sameQuery()
	if g.suppressedConstants != nil || len(g.display) != 0 || g.page != page {
		t.Fatalf("show left a custom order: suppressed %v display %v", g.suppressedConstants, g.display)
	}
	if headerX(1) >= headerX(2) || headerX(2) >= headerX(3) || headerX(3) >= headerX(4) {
		t.Fatalf("source order was not restored: %v %v %v %v", headerX(1), headerX(2), headerX(3), headerX(4))
	}
	click("desktop.science.grid.quality.hideConstants")
	paint()
	sameQuery()
	fixedNext, partNext, west := "3", "9", "West"
	rowPage := *page
	rowPage.Offset = 3
	rowPage.Rows = [][]*string{{&fixedNext, nil, &partNext, &west}}
	g.accept(&rowPage, g.request, i18n.English)
	paint()
	sameQuery()
	if g.page == page || page.Rows[0][3] == nil || *page.Rows[0][3] != "A" || g.page.Offset != 3 || g.page.ColumnOffset != 0 ||
		!slices.Equal(g.suppressedConstants, []int{1, 3}) || !slices.Equal(g.display, []int{0, 2, 4}) ||
		g.raw(0, 1) == nil || *g.raw(0, 1) != "3" || g.raw(0, 3) == nil || *g.raw(0, 3) != "9" || g.Cell(0, 4) != "West" {
		t.Fatalf("a later row page dropped the hide or rewrote the first page: offset %d suppressed %v fixed %q part %q mix %q",
			g.page.Offset, g.suppressedConstants, g.Cell(0, 1), g.Cell(0, 3), g.Cell(0, 4))
	}
	hidden(1)
	hidden(3)
	if headerX(2) >= headerX(4) {
		t.Fatal("the later row page put a constant back on screen")
	}
	left, right := "p61", "p62"
	window := &datasession.Table{
		Name: page.Name, ColumnOffset: 60, TotalColumns: 62, Total: 3,
		Columns: []datasession.Column{{Name: "c61", Type: "character"}, {Name: "c62", Type: "character"}},
		Rows:    [][]*string{{&left, &right}},
	}
	g.accept(window, g.request, i18n.English)
	paint()
	sameQuery()
	if g.suppressedConstants != nil || g.page.ColumnOffset != 60 || g.page.Total != 3 || g.page.SourceTotal != nil ||
		g.Cell(0, 1) != "p61" || g.Cell(0, 2) != "p62" || g.request.Query != "East" || len(sent) != 0 {
		t.Fatalf("column window kept a hidden constant or invented a count: suppressed %v cell %q/%q offset %d total %d source %v sent %d",
			g.suppressedConstants, g.Cell(0, 1), g.Cell(0, 2), g.page.ColumnOffset, g.page.Total, g.page.SourceTotal, len(sent))
	}
	if headerX(1) >= headerX(2) {
		t.Fatalf("new window did not show both columns: %v %v", headerX(1), headerX(2))
	}
}
