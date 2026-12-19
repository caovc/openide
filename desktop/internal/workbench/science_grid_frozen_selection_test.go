package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Selection and exported coordinates are loaded positions. Viva indexes
// its body without the pinned record, even when both axes are pinned.
func TestScienceGridFrozenSelection(t *testing.T) {
	table, req := scoreTable(nil, 0, 0, nil)
	table.RowNames = []string{"a", "b", "c", "pin", "e", "f", "g", "h"}
	table.SourceRows = []int{19, 16, 14, 12, 11, 7, 5, 3}
	rows := 20
	table.SourceTotal = &rows
	f := newAnalysisGrid(table, req, i18n.English, true)
	g := &f.tab.grid
	g.export.includeRowNames = true
	g.toggleFrozenRow(3)
	g.toggleFrozenColumn(2)
	d := f.driver(t)
	click := func(row, column int) {
		t.Helper()
		rect, ok := g.cellRect(row, column)
		if !ok {
			t.Fatalf("missing cell (%d,%d)", row, column)
		}
		pt := center(rect)
		if err := d.Click(pt.X, pt.Y); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	check := func(row int, name, score string) {
		t.Helper()
		if g.currentRow() != row || !g.selected.Has(row) || g.selected.Len() != 1 || g.active != 2 {
			t.Fatalf("wanted source %d, current=%d active=%d selected=%v", table.SourceRows[row], g.currentRow(), g.active, slices.Collect(g.selected.All()))
		}
		for slot := 0; slot < g.tableLen(); slot++ {
			if g.state.Chosen(slot) != (g.dataRow(slot) == row) {
				t.Fatalf("native selection highlighted loaded row %d for %d", g.dataRow(slot), row)
			}
		}
		if text, err := g.selectionTSV(); err != nil || text != name+"\t"+score {
			t.Fatalf("clipboard lost the row name: %q %v", text, err)
		}
		s := g.selectedFields()
		if text, err := s.encode(t.Context(), ',', true, true); err != nil || text != "row.names,score\n"+name+","+score+"\n" {
			t.Fatalf("export lost the original record: %q %v", text, err)
		}
	}
	click(5, 2)
	check(5, "f", "6")
	if err := d.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	check(6, "g", "7")
	header, ok := g.selectionBand(2)
	if _, scrolling := g.selectionBand(0); !ok || header != g.headings[2].rect || scrolling {
		t.Fatal("selection outline did not follow the pinned column")
	}
	snapshot := g.selectedFields()

	// Loaded row 4 sits above the body. Moving from visible row 3 to
	// visible row 5 must leave it out of both the outline and the copy.
	start, startOK := g.cellRect(2, 2)
	end, endOK := g.cellRect(4, 2)
	if !startOK || !endOK {
		t.Fatal("missing rows on either side of the pin")
	}
	from, to := center(start), center(end)
	if err := d.Press(from.X, from.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.Move(to.X, to.Y); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(to.X, to.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if value, err := g.selectionTSV(); err != nil || value != "c\t3\ne\t5" || g.selected.Has(3) {
		t.Fatalf("drag included the pin or skipped a visible row: %q %v", value, err)
	}
	click(2, 2)
	if err := d.Key(gfx.KeyDown, ui.Shift); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if value, err := g.selectionTSV(); err != nil || value != "c\t3\ne\t5" {
		t.Fatalf("keyboard range changed the selected column or included the pin: %q %v", value, err)
	}
	click(3, 2)
	check(3, "pin", "4")
	if text, err := snapshot.tsv(); err != nil || text != "g\t7" {
		t.Fatalf("previous export changed after clicking the pin: %s %v", text, err)
	}
	g.toggleFrozenRow(3)
	analysisPaint(t, d)
	check(3, "pin", "4")
	if len(f.sent) != 0 {
		t.Fatal("selection fetched another table")
	}
}

func TestScienceGridFrozenSelectionScroll(t *testing.T) {
	tab := newGridScrollTab(0)
	g := &tab.grid
	g.toggleFrozenRow(3)
	g.export.includeRowNames = true
	for _, offset := range []int{30, 60} {
		g.state.Scroll.Offset = float32(g.tableLen()-5) * g.rowHeight()
		req := requireGridScroll(t, g, offset)
		tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
	}
	g.startCells(57, 1, false)
	g.extendCells(59, 1)
	snap := g.selectedFields()
	g.state.Scroll.Offset = float32(g.tableLen()-5) * g.rowHeight()
	top := g.scrollTopRow()
	req := requireGridScroll(t, g, 90)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
	// This test accepts windows before the next paint. Chosen consults
	// the previous paint's length; the bound selection is already current.
	if g.frozenRow != 0 || g.page.Offset != 30 || g.currentRow() != 29 || g.state.Selection != &g.selected ||
		!g.state.Selection.Has(27) || !g.state.Selection.Has(28) || !g.state.Selection.Has(29) || g.scrollTopRow() != top {
		t.Fatalf("eviction jumped to another row: pin=%d offset=%d current=%d top=%d, expected top=%d", g.frozenRow, g.page.Offset, g.currentRow(), g.scrollTopRow(), top)
	}
	before, err := snap.tsv()
	after, currentErr := g.selectionTSV()
	if err != nil || currentErr != nil || before != "row58\t58\nrow59\t59\nrow60\t60" || before != after {
		t.Fatalf("frozen source eviction changed a retained selection: %q %q %v %v", before, after, err, currentErr)
	}
}

func TestScienceGridFrozenIdentity(t *testing.T) {
	for _, action := range []string{"filter", "search", "record", "refresh", "unchanged"} {
		t.Run(action, func(t *testing.T) {
			page, req := scoreTable(nil, 0, 0, nil)
			page.SourceRows = []int{8, 7, 6, 5, 4, 3, 2, 1}
			g := &scienceGrid{}
			g.accept(page, req, i18n.English)
			g.toggleFrozenRow(1)
			g.toggleFrozenColumn(2)
			next := *page
			next.SourceRows = slices.Clone(page.SourceRows)
			switch action {
			case "filter":
				req.Filters = []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}}
			case "search":
				req.Query = "A"
			case "record":
				next.SourceRows[1], next.SourceRows[2] = next.SourceRows[2], next.SourceRows[1]
			case "refresh":
				req.Refresh = true
			}
			g.accept(&next, req, i18n.English)
			if (g.frozenRow != 0) != (action == "unchanged") || g.frozenColumn != 2 {
				t.Fatalf("pin changed identity: row=%d column=%d", g.frozenRow, g.frozenColumn)
			}
		})
	}
}

func TestScienceGridFrozenSelectionFocus(t *testing.T) {
	page := gridQualityJB()
	page.Rows[0][3], page.Rows[5][3] = page.Rows[5][3], nil
	f := newAnalysisGrid(page, datasession.Request{}, i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenRow(2)
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.quality.open"))
	analysisClick(t, d, "1/8")
	checkFocus := func(row, column int) {
		t.Helper()
		focused := d.Snapshot().Focused
		slot, inBody := focused.In(g.state.Rows())
		if !inBody || slot != g.tableSlot(row) || g.currentRow() != row || g.active != column || g.selected.Len() != 1 || !g.selected.Has(row) {
			t.Fatalf("wanted loaded row %d column %d, got row %d column %d, focused slot %d in body %v", row, column, g.currentRow(), g.active, slot, inBody)
		}
	}
	checkFocus(5, 4)
	rect, ok := g.cellRect(6, 0)
	if !ok {
		t.Fatal("row number below the pin is missing")
	}
	point := center(rect)
	if err := d.ClickButton(point.X, point.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.context.selectRow"))
	checkFocus(6, 0)
	if err := d.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	checkFocus(7, 0)
	if len(f.sent) != 0 {
		t.Fatal("local row navigation fetched another table")
	}
}

func TestScienceGridFrozenSelectionMissingScroll(t *testing.T) {
	page := gridQualityJB()
	page.Rows[0][3], page.Rows[5][3] = page.Rows[5][3], nil
	g := gridQualityGrid(page)
	g.toggleFrozenRow(2)
	scroll, h := &g.state.Scroll, g.rowHeight()
	scroll.Viewport = 3 * h
	g.overview.showQuality(g)
	if !g.jumpQualityMissing(3) || g.currentRow() != 5 || scroll.Offset != 3*h {
		t.Fatalf("missing row should be centered at scrolling slot 4, got row %d offset %g", g.currentRow(), scroll.Offset)
	}
	g.toggleFrozenRow(5)
	scroll.Offset = h
	g.overview.showQuality(g)
	if !g.jumpQualityMissing(3) || g.currentRow() != 5 || scroll.Offset != h {
		t.Fatal("jumping to the pinned record scrolled the body")
	}
}
