package workbench

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridScrollRows(offset, count int) *datasession.Table {
	total := 100_000_000
	page := &datasession.Table{
		Name: "events", QueryVersion: 1, Offset: offset, Total: total, SourceTotal: &total,
		ColumnOffset: 2, TotalColumns: 4,
		Columns: []datasession.Column{{Name: "id", Type: "integer"}, {Name: "item", Type: "list", Nested: true}},
		Rows:    make([][]*string, count), RowNames: make([]string, count),
	}
	for i := range count {
		id := strconv.Itoa(offset + i + 1)
		label := "row" + id
		page.Rows[i] = []*string{&id, &label}
		page.RowNames[i] = label
		page.CellDetails = append(page.CellDetails, datasession.CellDetail{Row: i + 1, Column: 2, Text: "detail" + id})
	}
	return page
}

func newGridScrollTab(offset int) *scienceTableTab {
	tab := &scienceTableTab{}
	tab.receivePage(gridScrollRows(offset, 30), datasession.Request{Op: "table", Limit: 30, ColumnLimit: 2, Query: "row", SortColumn: 3, Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "1"}}})
	g := &tab.grid
	g.accept(tab.page, tab.request, i18n.English)
	g.setContinuous(true)
	g.state.Scroll.Viewport = g.rowHeight() * 5
	return tab
}

func requireGridScroll(t *testing.T, g *scienceGrid, offset int) datasession.Request {
	t.Helper()
	req, ok := g.nextScrollRows()
	if !ok || !req.ScrollRows || !req.Silent || req.ScrollKey == 0 || req.Offset != offset || req.Op != "table" ||
		req.ColumnOffset != 2 || req.ColumnLimit != 2 || req.SortColumn != 3 || req.Query != "row" || len(req.Filters) != 1 ||
		req.PreviewID == "" && len(req.ColumnGuards) != 1 {
		t.Fatalf("expected one adjacent read at %d, got %+v", offset, req)
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("duplicate read before a reply")
	}
	return req
}

func TestScienceGridScrollWindow(t *testing.T) {
	tab := newGridScrollTab(0)
	g := &tab.grid
	g.measured, g.widths = true, []float32{82, 160, 200}
	g.state.Scroll.OffsetX = 19
	// Fill a three-block window. Each load retains exactly the previously
	// visible fractional pixel and every exported coordinate.
	appendRows := func(offset int) {
		t.Helper()
		g.state.Scroll.Offset = float32(g.Len()-6)*g.rowHeight() + 7
		top := g.scrollTopRow()
		req := requireGridScroll(t, g, offset)
		tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
		if g.page != tab.page || g.scrollTopRow() != top || g.state.Scroll.Offset != float32(top-g.page.Offset)*g.rowHeight()+7 ||
			g.request.Offset != g.page.Offset || g.request.Limit != 30 || g.request.Silent || g.request.ScrollRows || g.state.Scroll.OffsetX != 19 ||
			g.Len() > 90 || len(g.previews) != g.Len() || len(g.page.CellDetails) != g.Len() || !g.measured || g.widths[2] != 200 {
			t.Fatalf("row window lost viewport, schema, or page bounds at %d: offset %d, size %d, top %d", offset, g.page.Offset, g.Len(), g.scrollTopRow())
		}
	}
	appendRows(30)
	appendRows(60)
	g.startCells(57, 1, false)
	g.extendCells(59, 2)
	g.showDetail()
	g.export.includeRowNames = true
	snapshot := g.selectedFields()
	before, err := snapshot.tsv()
	if err != nil {
		t.Fatal(err)
	}
	if g.structure(59, 2) != "detail60" || g.Cell(59, 0) != "60  row60" {
		t.Fatal("bad fixture")
	}
	appendRows(90)
	if g.page.Offset != 30 || g.currentRow() != 29 || g.cells.anchorRow != 27 || g.selected.Len() != 3 || !g.inspecting ||
		g.structure(29, 2) != "detail60" || g.Cell(29, 0) != "60  row60" || g.structure(89, 2) != "detail120" {
		t.Fatal("forward eviction detached selection, labels or nested details from their records")
	}
	g.state.Scroll.Offset = 11
	req := requireGridScroll(t, g, 0)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(0, 30)})
	if g.scrollTopRow() != 30 || g.state.Scroll.Offset != 30*g.rowHeight()+11 || g.currentRow() != 59 || g.structure(0, 2) != "detail1" || g.structure(89, 2) != "detail90" {
		t.Fatal("prepending rows moved the visible record or retained an evicted detail")
	}
	if after, err := g.selectionTSV(); err != nil || after != before {
		t.Fatalf("selection changed across loads: %q (%v)", after, err)
	}
	g.selectPage()
	appendRows(90)
	if !g.selectionDropped || g.selected.Len() != 0 || g.inspecting || g.currentRow() != -1 {
		t.Fatal("silently retained part of an evicted selection")
	}
	if after, err := snapshot.tsv(); err != nil || after != before {
		t.Fatalf("save-dialog snapshot mutated: %q (%v)", after, err)
	}
	for i := 4; i < 32; i++ {
		appendRows(i * 30)
	}
}

func TestScienceGridScrollReversal(t *testing.T) {
	tab := newGridScrollTab(30)
	g := &tab.grid
	for _, start := range []int{60, 90} {
		g.state.Scroll.Offset = float32(g.Len()-5) * g.rowHeight()
		req := requireGridScroll(t, g, start)
		tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(start, 30)})
	}
	old := g.page
	g.state.Scroll.Offset = 85 * g.rowHeight()
	req := requireGridScroll(t, g, 120)
	// An opposite gesture before delivery makes the proposed eviction
	// unsafe: keep the current page and request the preceding rows.
	g.state.Scroll.Offset = 2
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(120, 30)})
	if g.page != old || g.scrollPending() || g.scrollError != "" || g.scrollTopRow() != 30 {
		t.Fatal("late read evicted rows under the viewport")
	}
	g.selected.Add(4)
	g.selected.Add(8)
	g.state.Select(89)
	req = requireGridScroll(t, g, 0)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(0, 30)})
	if g.scrollTopRow() != 30 || g.currentRow() != -1 || !g.selected.Has(34) || !g.selected.Has(38) || g.selectionDropped {
		t.Fatal("evicting an unselected cursor lost a disjoint selection")
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("idle window oscillated after a direction reversal")
	}
}

func TestScienceGridScrollGuards(t *testing.T) {
	tab := newGridScrollTab(40)
	g := &tab.grid
	g.setContinuous(false)
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("manual mode prefetched")
	}
	g.setContinuous(true)
	g.openColumnQuery(0)
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("changed table under an open query")
	}
	g.scienceQuery = scienceQuery{}
	g.request.SortColumn = 1 // Outside the current columns, no saved identity.
	if _, ok := g.nextScrollRows(); ok || g.scrollError == "" {
		t.Fatal("unidentified sort key was sent without a guard")
	}
	g.request.SortColumn = 3
	g.retryScroll()
	old := tab.page
	req := requireGridScroll(t, g, 10)
	tab.receiveScrollRows(req, datasession.Response{Error: "private interpreter diagnostic"})
	if g.scrollError != i18n.Shared(i18n.English, "desktop.science.grid.scroll.failed") || g.scrollPending() || g.page != old {
		t.Fatal("failed read replaced data or exposed diagnostics")
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("read failure retried automatically")
	}
	g.retryScroll()
	retry := requireGridScroll(t, g, 10)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(10, 30)})
	if !g.scrollMatches(retry) || g.page != old {
		t.Fatal("stale attempt consumed the retry")
	}
	bad := gridScrollRows(10, 30)
	bad.Columns[0].Name = "other"
	tab.receiveScrollRows(retry, datasession.Response{OK: true, Table: bad})
	if g.page != old || g.scrollError == "" {
		t.Fatal("merged a different schema")
	}
	g.retryScroll()
	req = requireGridScroll(t, g, 10)
	replacement := gridScrollRows(100, 30)
	tab.receivePage(replacement, g.filtered("different"))
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(10, 30)})
	g.accept(tab.page, tab.request, i18n.English)
	if !g.continuous || g.page != replacement || g.scrollError != "" || g.request.Query != "different" {
		t.Fatal("old reply superseded a filtered page")
	}
	req, ok := g.nextScrollRows()
	if !ok {
		t.Fatal("did not resume on replaced page")
	}
	tab.markStale()
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(70, 30)})
	if _, ok := g.nextScrollRows(); ok || !g.stale || g.scrollPending() || g.page != replacement {
		t.Fatal("execution did not disarm queued reads")
	}
}

func TestScienceGridScrollBoundaries(t *testing.T) {
	tab := newGridScrollTab(7)
	g := &tab.grid
	g.page.PreviewID, g.request.PreviewID = "preview", "preview"
	req := requireGridScroll(t, g, 0)
	if req.Limit != 7 || req.PreviewID != "preview" {
		t.Fatal("backward read crossed start or lost pinned identity")
	}
	part := gridScrollRows(0, 7)
	part.PreviewID = "preview"
	tab.markStale()
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
	if g.Len() != 37 || g.scrollTopRow() != 7 || g.stale {
		t.Fatal("lost pinned preview on execution")
	}
	g.page.Total = 40
	g.state.Scroll.Offset = 32 * g.rowHeight()
	req = requireGridScroll(t, g, 37)
	if req.Limit != 3 {
		t.Fatal("read crossed the last row")
	}
	tail := gridScrollRows(37, 3)
	tail.Total, tail.PreviewID = 40, "preview"
	g.selectPage()
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: tail})
	if _, ok := g.nextScrollRows(); ok || g.Len() != 40 || g.selected.Len() != 37 || g.selected.Has(39) {
		t.Fatal("loaded scope extended selection or fetched beyond the result")
	}
}

func TestScienceGridScrollTabs(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	show := func(name string, req datasession.Request) *scienceTableTab {
		t.Helper()
		page := gridScrollRows(0, 30)
		page.Name = name
		if !a.showScienceTable(p, nil, page, req) {
			t.Fatal("failed to open table", name)
		}
		return p.science.tables.recent
	}
	first := show("first", datasession.Request{Op: "table"})
	if first.grid.continuous {
		t.Fatal("expected manual mode by default")
	}
	first.grid.setContinuous(true)
	second := show("second", datasession.Request{Op: "table"})
	if !second.grid.continuous {
		t.Fatal("new interactive table ignored the last mode")
	}
	if third := show("third", datasession.Request{Op: "table", AgentCall: "agent"}); third.grid.continuous {
		t.Fatal("agent table inherited background reads")
	}
	if reused := show("second", datasession.Request{Op: "table", Silent: true}); reused != second || reused.grid.continuous || !first.grid.continuous {
		t.Fatal("silent refresh exceeded its authorization or changed another table")
	}
}

func TestScienceGridScrollWheel(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	tab := newGridScrollTab(0)
	g := &tab.grid
	var requests []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { requests = append(requests, req) })
	}})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 940, Height: 360}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.Pump())
	rect, ok := g.state.CellRect(1, 1)
	if !ok || len(requests) != 0 {
		t.Fatal("unexpected initial viewport")
	}
	where := center(rect)
	wheel := gfx.ScrollEvent{X: where.X, Y: where.Y, DeltaY: 2000, Precise: true}
	for i := 1; i <= 3; i++ {
		must(d.Scroll(wheel))
		must(d.Pump())
		if len(requests) != i || requests[i-1].Offset != i*30 {
			t.Fatalf("wheel %d: missing or duplicate read, %d requests at offset %.1f", i, len(requests), g.state.Scroll.Offset)
		}
		last := g.Len() - 1
		anchor, ok := g.state.CellRect(last, 1)
		if !ok {
			t.Fatal("last visible record not painted")
		}
		if i == 3 {
			pt := center(anchor)
			must(d.Click(pt.X, pt.Y))
			must(d.Pump())
			if g.currentRow() != last {
				t.Fatal("last cell did not receive focus")
			}
		}
		top := g.scrollTopRow()
		req := requests[i-1]
		tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
		must(d.Resize(941+i, 360))
		must(d.Pump())
		after, visible := g.state.CellRect(i*30-g.page.Offset-1, 1)
		if g.scrollTopRow() != top || !visible || after.Y != anchor.Y {
			t.Fatalf("visible record moved on read %d: %.1f to %.1f", i, anchor.Y, after.Y)
		}
	}
	must(d.Key(gfx.KeyDown, 0))
	must(d.Pump())
	if g.currentRow()+g.page.Offset != 90 {
		t.Fatalf("keyboard focus moved after eviction: row %d", g.currentRow()+g.page.Offset)
	}
	must(d.Chord(primaryModifier(), "a"))
	must(d.Pump())
	if g.selected.Len() != g.Len() || g.Len() != 90 {
		t.Fatal("select all must be confined to loaded rows")
	}
	wheel.DeltaY = -5000
	must(d.Scroll(wheel))
	must(d.Pump())
	if len(requests) != 4 || requests[3].Offset != 0 {
		t.Fatal("reverse scrolling missed the preceding block")
	}
}

func wideScrollColumnName(absolute int) string {
	switch absolute {
	case 1:
		return "id"
	case 2, 65:
		return "score"
	default:
		return "v" + strconv.Itoa(absolute)
	}
}

func wideScrollValue(row, col int) string {
	if row == 7 && col == 64 {
		return "65008"
	}
	if row == 7 && col == 1 {
		return "2008"
	}
	return strconv.Itoa(row+1) + ":" + strconv.Itoa(col+1)
}

func wideScrollPage(rowOffset, rows, colOffset, cols, totalRows, totalCols int) *datasession.Table {
	page := &datasession.Table{
		Name: "jb_wide", QueryVersion: 1,
		Offset: rowOffset, Total: totalRows,
		ColumnOffset: colOffset, TotalColumns: totalCols,
		Columns:  make([]datasession.Column, cols),
		Rows:     make([][]*string, rows),
		RowNames: make([]string, rows),
	}
	for j := range cols {
		absolute := colOffset + j + 1
		page.Columns[j] = datasession.Column{Name: wideScrollColumnName(absolute), Type: "integer"}
	}
	for i := range rows {
		abs := rowOffset + i
		page.RowNames[i] = fmt.Sprintf("case-%02d", abs+1)
		page.Rows[i] = make([]*string, cols)
		for j := range cols {
			value := wideScrollValue(abs, colOffset+j)
			page.Rows[i][j] = &value
		}
	}
	return page
}

func wideScrollPart(req datasession.Request, totalRows, totalCols int) *datasession.Table {
	cols := min(req.ColumnLimit, totalCols-req.ColumnOffset)
	page := wideScrollPage(req.Offset, req.Limit, req.ColumnOffset, cols, totalRows, totalCols)
	if req.Name != "" {
		page.Name = req.Name
	}
	page.PreviewID = req.PreviewID
	return page
}

func newWideScrollTab() *scienceTableTab {
	tab := &scienceTableTab{}
	tab.receivePage(wideScrollPage(0, 40, 0, 30, 400, 65), datasession.Request{Op: "table", Limit: 40, ColumnLimit: 30, SortColumn: 1})
	g := &tab.grid
	g.accept(tab.page, tab.request, i18n.English)
	g.setContinuous(true)
	g.state.Scroll.Viewport = 5 * g.rowHeight()
	g.state.Scroll.ViewportWidth = 220
	g.state.Scroll.ContentWidth = 900
	return tab
}

func placeWideRow(g *scienceGrid, row int, extra float32) {
	g.state.Scroll.Offset = float32(row-g.page.Offset)*g.rowHeight() + extra
}

func wideID(g *scienceGrid) string {
	local := g.scrollTopRow() - g.page.Offset
	if local < 0 || local >= len(g.page.RowNames) {
		return ""
	}
	return g.page.RowNames[local]
}

func assertContiguousWide(t *testing.T, g *scienceGrid) {
	t.Helper()
	if g.page.Offset < 0 || g.Len() == 0 || g.page.Offset+g.Len() > g.page.Total || len(g.page.RowNames) != g.Len() {
		t.Fatalf("window %d+%d / %d names %d", g.page.Offset, g.Len(), g.page.Total, len(g.page.RowNames))
	}
	seen := make(map[string]struct{}, g.Len())
	for i, name := range g.page.RowNames {
		want := fmt.Sprintf("case-%02d", g.page.Offset+i+1)
		if name != want {
			t.Fatalf("row %d is %s, want %s", g.page.Offset+i, name, want)
		}
		if _, ok := seen[name]; ok {
			t.Fatalf("duplicate row %s", name)
		}
		seen[name] = struct{}{}
		if len(g.page.Rows[i]) != len(g.page.Columns) {
			t.Fatalf("short row %d", g.page.Offset+i)
		}
	}
}

func assertScrollNote(t *testing.T, n gridScrollNote, row, rowN, col, colN int) {
	t.Helper()
	if !n.done || n.wait < 0 || n.rowOffset != row || n.rowLimit != rowN || n.columnOffset != col || n.columnLimit != colN {
		t.Fatalf("note %+v, want row %d+%d column %d limit %d", n, row, rowN, col, colN)
	}
}

func TestScienceGridScrollColumns(t *testing.T) {
	tab := newWideScrollTab()
	g := &tab.grid
	placeWideRow(g, 20, 9)
	g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
	if wideID(g) != "case-21" || g.state.Scroll.MaxX() <= 1 {
		t.Fatalf("fixture top %s max %.0f", wideID(g), g.state.Scroll.MaxX())
	}
	req, ok := g.nextScrollRows()
	if !ok || !req.ScrollRows || !req.Silent || req.ColumnOffset != 30 || req.Offset != 8 || req.Limit != 40 || req.ColumnLimit != 30 || len(req.ColumnGuards) != 1 {
		t.Fatalf("column window %+v", req)
	}
	// A reverse that leaves the requested rows must keep the current record.
	placeWideRow(g, 2, 0)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: wideScrollPart(req, 400, 65)})
	g.acceptArrivedPage(tab, i18n.English)
	if g.scrollError != "" || g.scrollPending() || g.page.ColumnOffset != 0 || wideID(g) != "case-03" || len(g.page.Columns) != 30 {
		t.Fatalf("superseded column page applied: col %d id %s err %q", g.page.ColumnOffset, wideID(g), g.scrollError)
	}

	placeWideRow(g, 20, 9)
	req, ok = g.nextScrollRows()
	if !ok || req.ColumnOffset != 30 || req.Offset != 8 || req.Limit != 40 {
		t.Fatalf("second column window %+v ok %v", req, ok)
	}
	placeWideRow(g, 12, 4)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: wideScrollPart(req, 400, 65)})
	g.acceptArrivedPage(tab, i18n.English)
	if g.page.ColumnOffset != 30 || len(g.page.Columns) != 30 || g.page.Offset != 8 || g.scrollTopRow() != 12 || wideID(g) != "case-13" {
		t.Fatalf("column 30 lost the reversed row: offset %d top %d id %s", g.page.Offset, g.scrollTopRow(), wideID(g))
	}
	assertContiguousWide(t, g)
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("landing on column 30 bounced to the previous window")
	}

	placeWideRow(g, 8, 0)
	if wideID(g) != "case-09" {
		t.Fatalf("reverse anchor %s", wideID(g))
	}
	back, ok := g.nextScrollRows()
	if !ok || back.ColumnOffset != 30 || back.Offset != 0 || back.Limit != 8 {
		t.Fatalf("reverse row read %+v ok %v", back, ok)
	}
	tab.receiveScrollRows(back, datasession.Response{OK: true, Table: wideScrollPart(back, 400, 65)})
	if g.page.ColumnOffset != 30 || g.page.Offset != 0 || g.Len() != 48 || g.scrollTopRow() != 8 || wideID(g) != "case-09" {
		t.Fatalf("prepend moved column %d offset %d len %d id %s", g.page.ColumnOffset, g.page.Offset, g.Len(), wideID(g))
	}
	assertContiguousWide(t, g)

	g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
	next, ok := g.nextScrollRows()
	if !ok || next.ColumnOffset != 60 || next.Offset != 0 || next.Limit != 40 || next.ColumnLimit != 30 {
		t.Fatalf("column 60 %+v ok %v", next, ok)
	}
	tab.receiveScrollRows(next, datasession.Response{OK: true, Table: wideScrollPart(next, 400, 65)})
	g.acceptArrivedPage(tab, i18n.English)
	last := g.raw(7, 5)
	if g.page.ColumnOffset != 60 || len(g.page.Columns) != 5 || g.page.Columns[4].Name != "score" || last == nil || *last != "65008" || wideID(g) != "case-09" || g.scrollTopRow() != 8 {
		t.Fatalf("last column: offset %d cols %d id %s top %d", g.page.ColumnOffset, len(g.page.Columns), wideID(g), g.scrollTopRow())
	}
	assertContiguousWide(t, g)
	g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
	if _, ok := g.nextScrollRows(); ok || g.state.Scroll.OffsetX != g.state.Scroll.MaxX() || g.page.ColumnOffset+len(g.page.Columns) != 65 {
		t.Fatal("scrollbar could not rest on the last column")
	}
	if again := g.raw(7, 5); again == nil || *again != "65008" {
		t.Fatal("last column value changed while the scrollbar was at the end")
	}

	g.state.Scroll.OffsetX = 0
	left, ok := g.nextScrollRows()
	if !ok || left.ColumnOffset != 30 || left.Offset != 0 || left.Limit != 40 {
		t.Fatalf("reverse column window %+v ok %v", left, ok)
	}
	tab.receiveScrollRows(left, datasession.Response{OK: true, Table: wideScrollPart(left, 400, 65)})
	g.acceptArrivedPage(tab, i18n.English)
	if g.page.ColumnOffset != 30 || len(g.page.Columns) != 30 || wideID(g) != "case-09" || g.scrollTopRow() != 8 {
		t.Fatalf("left window spliced columns or moved %s", wideID(g))
	}
	assertContiguousWide(t, g)
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("left landing bounced forward")
	}
	if len(g.notes) != 5 || g.peakRows < 48 || g.peakColumns < 30 {
		t.Fatalf("notes %d peak rows %d cols %d", len(g.notes), g.peakRows, g.peakColumns)
	}
	assertScrollNote(t, g.notes[0], 8, 40, 30, 30)
	assertScrollNote(t, g.notes[1], 8, 40, 30, 30)
	assertScrollNote(t, g.notes[2], 0, 8, 30, 30)
	assertScrollNote(t, g.notes[3], 0, 40, 60, 30)
	assertScrollNote(t, g.notes[4], 0, 40, 30, 30)
	if g.notes[4].peakRows < 48 || g.notes[4].peakColumns < 30 {
		t.Fatalf("peak was not kept: %+v", g.notes[4])
	}
}

func TestScienceGridScrollColumnRetry(t *testing.T) {
	tab := newWideScrollTab()
	g := &tab.grid
	g.setContinuous(false)
	g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("manual mode prefetched a column window")
	}
	g.setContinuous(true)
	req, ok := g.nextScrollRows()
	if !ok || req.ColumnOffset != 30 || req.Offset != 0 || req.Limit != 40 || req.ScrollKey == 0 {
		t.Fatalf("column read %+v", req)
	}
	tab.receiveScrollRows(req, datasession.Response{Error: "connection reset by peer"})
	if g.scrollPending() || g.page.ColumnOffset != 0 || g.Len() != 40 || g.scrollError != i18n.Shared(i18n.English, "desktop.science.grid.scroll.failed") {
		t.Fatalf("disconnect replaced rows: %q", g.scrollError)
	}
	g.retryScroll()
	req, ok = g.nextScrollRows()
	if !ok || req.ColumnOffset != 30 || req.Offset != 0 {
		t.Fatal("retry did not repeat the same column window")
	}
	short := wideScrollPart(req, 400, 65)
	short.Rows = short.Rows[:len(short.Rows)-1]
	short.RowNames = short.RowNames[:len(short.RowNames)-1]
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: short})
	if g.scrollError == "" || g.page.ColumnOffset != 0 || g.Len() != 40 || len(g.page.Columns) != 30 {
		t.Fatal("short column window was merged")
	}
	failed := req
	g.retryScroll()
	req, ok = g.nextScrollRows()
	if !ok || req.ScrollKey == failed.ScrollKey || req.ColumnOffset != 30 {
		t.Fatal("retry reused the failed attempt")
	}
	tab.receiveScrollRows(failed, datasession.Response{OK: true, Table: wideScrollPart(failed, 400, 65)})
	if !g.scrollPending() || g.page.ColumnOffset != 0 || g.Len() != 40 {
		t.Fatal("stale column page was applied")
	}
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: wideScrollPart(req, 400, 65)})
	g.acceptArrivedPage(tab, i18n.English)
	if g.scrollError != "" || g.page.ColumnOffset != 30 || len(g.page.Columns) != 30 || g.Len() != 40 || wideID(g) != "case-01" {
		t.Fatalf("retry id %s col %d len %d err %q", wideID(g), g.page.ColumnOffset, g.Len(), g.scrollError)
	}
	assertContiguousWide(t, g)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: wideScrollPart(req, 400, 65)})
	if g.Len() != 40 || len(g.page.Columns) != 30 || wideID(g) != "case-01" {
		t.Fatal("duplicate column response extended the window")
	}
	for _, note := range g.notes {
		if !note.done || note.wait < 0 || note.columnOffset != 30 || note.columnLimit != 30 {
			t.Fatalf("unrecorded column attempt %+v", note)
		}
	}
}
