package workbench

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPagesAreIndependent(t *testing.T) {
	page := &datasession.Table{
		PreviewID: "p1", Name: "samples", Offset: 100, Total: 358, ColumnOffset: 30, TotalColumns: 51,
		Columns: []datasession.Column{{Name: "value", Type: "numeric"}, {Name: "value", Type: "character"}},
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Query: "search", SortColumn: 32}, i18n.English)
	if asc := g.sorted(1); asc.PreviewID != "p1" || asc.SortColumn != 31 || asc.Descending || asc.Query != "search" || asc.ColumnOffset != 30 || asc.Offset != 0 {
		t.Fatalf("wrong absolute sort request: %+v", asc)
	}
	desc := g.sorted(2)
	if desc.SortColumn != 32 || !desc.Descending {
		t.Fatalf("second click: %+v", desc)
	}
	if col, descending, ok := g.state.Sort(); !ok || col != 2 || descending {
		t.Fatal("an unaccepted request changed the displayed order")
	}
	if filtered := g.filtered("blue"); filtered.Offset != 0 || filtered.Query != "blue" || filtered.ColumnOffset != 30 || filtered.SortColumn != 32 {
		t.Fatalf("filter lost the active page or sort: %+v", filtered)
	}
	g.selected.Add(0)
	firstPage := *page
	firstPage.Offset = 0
	g.accept(&firstPage, desc, i18n.English)
	if clear := g.sorted(2); clear.SortColumn != 0 || clear.Descending || g.selected.Len() != 0 {
		t.Fatalf("third click or selection reset: %+v", clear)
	}
}

func TestScienceGridCopyPreservesValues(t *testing.T) {
	multiline, na, large := "text\twith\nquotes\"", "NA", strings.Repeat("样", 500)
	g := &scienceGrid{}
	g.accept(&datasession.Table{
		Name: "survey", Offset: 100, Total: 103,
		Columns: []datasession.Column{{Name: "value"}, {Name: "comment"}},
		Rows:    [][]*string{{&na, nil}, {nil, nil}, {&large, &multiline}},
	}, datasession.Request{}, i18n.English)
	if g.Cell(0, 0) != "101" || g.Cell(0, 1) != "NA" || g.Cell(0, 2) == g.Cell(0, 1) {
		t.Fatal("row index, a string and a missing value must be distinguishable")
	}
	if text := g.Cell(2, 1); !utf8.ValidString(text) || !strings.HasSuffix(text, "…") || len(text) > 260 {
		t.Fatalf("invalid bounded UTF-8 preview: %q", text)
	}
	if strings.ContainsAny(g.Cell(2, 2), "\r\n\t") {
		t.Fatal("multiline text reached single-line rendering")
	}
	g.selected.Add(2)
	g.selected.Add(0)
	copied, err := g.selectionTSV()
	want := "NA\t\n" + large + "\t\"text\twith\nquotes\"\"\""
	if err != nil || copied != want {
		t.Fatalf("copied %q, err=%v", copied, err)
	}
}

func TestScienceGridInteraction(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	table := &datasession.Table{
		Name: "records", Columns: []datasession.Column{{Name: "label", Type: "character"}, {Name: "rank", Type: "integer"}},
		Total: 10000, TotalColumns: 30, Rows: make([][]*string, 100),
	}
	for i := range table.Rows {
		name, rank := "sample", "12"
		table.Rows[i] = []*string{&name, &rank}
	}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{ColumnLimit: 2}, a.language())
	var requests []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(request datasession.Request) { requests = append(requests, request) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 420, Height: 290}), nil)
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
	click := func(rect gfx.Rect, ok bool) {
		t.Helper()
		if !ok {
			t.Fatal("table action not visible")
		}
		point := center(rect)
		if err := driver.Click(point.X, point.Y); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	clickAction := func(label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label && !hit.IsLabel {
				click(hit.Bounds, true)
				return
			}
		}
		t.Fatalf("no action %q", label)
	}
	pump()
	if _, offscreen := g.state.RowID(99); offscreen {
		t.Fatal("off-screen row was painted")
	}
	// The frozen index selects whole records even when the table is narrow.
	click(g.state.CellRect(0, 0))
	if err := driver.Key(gfx.KeyDown, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	pump()
	if g.selected.Len() != 2 {
		t.Fatalf("shift selection covers %d rows", g.selected.Len())
	}
	originalCopy := treeCopyText
	t.Cleanup(func() { treeCopyText = originalCopy })
	var copied string
	treeCopyText = func(value string) error { copied = value; return nil }
	if _, err := driver.ShortcutChord(primaryModifier(), 'c'); err != nil {
		t.Fatal(err)
	}
	pump()
	if copied != "sample\t12\nsample\t12" {
		t.Fatalf("keyboard copy returned %q", copied)
	}
	click(g.state.CellRect(1, 1))
	if err := driver.Key(gfx.KeyRight, 0); err != nil {
		t.Fatal(err)
	}
	pump()
	if _, err := driver.ShortcutChord(primaryModifier()|gfx.ModifierShift, 'c'); err != nil {
		t.Fatal(err)
	}
	pump()
	if g.active != 2 || copied != "12" {
		t.Fatalf("keyboard cell navigation landed on %d, copied %q", g.active, copied)
	}
	click(g.state.HeaderRect(2))
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.nextRows"))
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.nextColumns"))
	clickAction(i18n.SharedFormat(a.language(), "desktop.scienceGrid.rows", map[string]string{"first": "1", "last": "100", "total": "10000"}))
	if err := driver.Type("42"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	pump()
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.filter"))
	if err := driver.Type("sample"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	pump()
	if len(requests) != 5 || requests[0].SortColumn != 2 || requests[1].Offset != 100 || requests[2].ColumnOffset != 2 ||
		requests[3].Offset != 41 || requests[4].Query != "sample" {
		t.Fatalf("table requests: %+v", requests)
	}
	if err := driver.Resize(880, 390); err != nil {
		t.Fatal(err)
	}
	pump()
	heading, ok := g.state.HeaderRect(1)
	if !ok {
		t.Fatal("no heading to resize")
	}
	x, y := heading.X+heading.Width, center(heading).Y
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+60, y); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(x+60, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	pump()
	resized, ok := g.state.HeaderRect(1)
	if !ok || resized.Width != heading.Width+60 || len(requests) != 5 {
		t.Fatalf("dragging a heading separator should resize without sorting: %v -> %v", heading, resized)
	}
	if err := driver.DoubleClick(resized.X+resized.Width, y); err != nil {
		t.Fatal(err)
	}
	pump()
	if fitted, ok := g.state.HeaderRect(1); !ok || fitted.Width != heading.Width {
		t.Fatalf("double clicking the separator failed to restore width: %v", fitted)
	}
	cell, ok := g.state.CellRect(0, 1)
	if !ok {
		t.Fatal("first row disappeared")
	}
	if err := driver.DoubleClick(center(cell).X, center(cell).Y); err != nil {
		t.Fatal(err)
	}
	pump()
	if !g.inspecting || g.active != 1 || len(g.detail.lines) == 0 || g.detail.lines[0] != "sample" {
		t.Fatalf("detail did not follow the cell: open=%v column=%d lines=%q", g.inspecting, g.active, g.detail.lines)
	}
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.copyCell"))
	if copied != "sample" {
		t.Fatalf("cell copy returned %q", copied)
	}
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.close"))
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.actions"))
	clickAction(i18n.Shared(a.language(), "desktop.scienceGrid.spacious"))
	if !g.wideRows {
		t.Fatal("row spacing checkbox had no effect")
	}
}
