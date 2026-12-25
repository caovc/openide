package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridEqualRowsRestoreRange(t *testing.T) {
	for _, addFirst := range []bool{false, true} {
		page := gridFindData(8)
		page.Rows[0][1], page.Rows[7][1] = new("上海"), new("上海")
		g := &scienceGrid{}
		g.accept(page, datasession.Request{Op: "table", Name: page.Name}, i18n.English)
		g.toggleFrozenRow(0)
		// An upward selection ends on row five, not six.
		g.startCells(5, 2, false)
		g.extendCells(4, 2)
		if addFirst && (!g.selectNextOccurrence() || g.currentRow() != 7) {
			t.Fatal("add-next lost its initial ordering")
		}
		if !g.selectAllOccurrences() || g.currentRow() != 0 || !slices.Equal(g.occurrenceRows, []int{5, 4, 7, 0}) ||
			g.selected.Len() != 4 || g.bodySelected.Len() != 3 || g.selectAllOccurrences() {
			t.Fatalf("wrap or frozen selection changed: %v", g.occurrenceRows)
		}
		if !g.unselectOccurrence() || g.currentRow() != 7 || g.selected.Has(0) || !g.unselectOccurrence() {
			t.Fatal("undo did not remove additions in reverse order")
		}
		if g.canUnselectOccurrence() || g.unselectOccurrence() || g.currentRow() != 4 || g.cells.anchorRow != 5 ||
			g.active != 2 || g.selected.Len() != 2 || !g.selected.Has(4) || !g.selected.Has(5) || g.bodySelected.Len() != 2 {
			t.Fatal("undo removed an originally selected record or moved the original endpoint")
		}
	}
}

func TestScienceGridEqualRowsVisibleFields(t *testing.T) {
	page := gridFindData(8)
	// Compare the two retained fields in display order. Temperature differs
	// on every row. Literal NA in the city field is not a missing value.
	for _, row := range []int{1, 2, 4, 7} {
		page.Rows[row][1] = nil
	}
	page.Rows[0][1] = new("NA")
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: page.Name}, i18n.English)
	g.startCells(1, 5, false)
	g.extendCells(1, 2)
	g.snapshotCellOrder([]int{5, 2})
	if !g.selectAllOccurrences() || !slices.Equal(g.occurrenceRows, []int{1, 2, 4}) || g.selected.Has(0) || g.selected.Has(7) {
		t.Fatalf("hidden or missing value changed matches: %v", g.occurrenceRows)
	}
}

func TestScienceGridEqualRowsRequireReturnedCells(t *testing.T) {
	page := gridFindData(8)
	page.Rows[0][1], page.Rows[3][1] = nil, nil
	page.Rows[1], page.Rows[2] = page.Rows[1][:1], page.Rows[2][:1]
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: page.Name}, i18n.English)
	g.startCells(0, 2, false)
	if !g.selectAllOccurrences() || !slices.Equal(g.occurrenceRows, []int{0, 3}) {
		t.Fatalf("missing values matched unread cells: %v", g.occurrenceRows)
	}
	g.startCells(1, 2, false)
	if g.selectNextOccurrence() || g.selectAllOccurrences() || g.selected.Len() != 1 {
		t.Fatal("unread seed matched another unread or missing cell")
	}
}

func repeatedGridRecords() *datasession.Table {
	const rows, cols = 1500, 30
	page := &datasession.Table{Name: "repeated", Total: rows, Columns: make([]datasession.Column, cols), TotalColumns: cols, Rows: make([][]*string, rows)}
	for i := range rows {
		page.Rows[i] = make([]*string, cols)
		for c := range cols {
			if c%7 != 0 {
				value := "repeated " + strconv.Itoa(c)
				page.Rows[i][c] = &value
			}
		}
	}
	return page
}

func TestScienceGridEqualRowsWindow(t *testing.T) {
	page := repeatedGridRecords()
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: page.Name, Limit: 500}, i18n.English)
	g.toggleFrozenRow(16)
	g.selectGridRow(700)
	if !g.selectAllOccurrences() || g.currentRow() != 699 || g.selected.Len() != g.Len() || g.bodySelected.Len() != g.Len()-1 ||
		len(g.occurrenceRows) != g.Len() || g.selectAllOccurrences() {
		t.Fatalf("lost loaded records or revisited the seed: %d", g.selected.Len())
	}
	for i, row := range g.occurrenceRows {
		if row != (700+i)%g.Len() {
			t.Fatalf("wrong wrap at %d: row %d", i, row)
		}
	}
}

func BenchmarkScienceGridEqualRows(b *testing.B) {
	page := repeatedGridRecords()
	for _, pin := range []int{0, 17} {
		b.Run("frozen-"+strconv.Itoa(pin), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				g := &scienceGrid{page: page}
				g.frozenRow = pin
				g.state.Scroll.Viewport = 12 * g.rowHeight()
				g.selected.Add(700)
				g.syncGridSelection()
				g.state.Select(g.tableSlot(700))
				if !g.selectAllOccurrences() || g.selected.Len() != g.Len() || g.currentRow() != 699 {
					b.Fatal("incomplete whole-row selection")
				}
			}
		})
	}
}
