package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// The live selection is reused. Escape must restore both the saved rows
// and the add-match history, while explicitly committing a new set of
// rows must leave a pending export on its original, independent snapshot.
func TestScienceGridBulkSelectionSnapshots(t *testing.T) {
	for _, pin := range []int{-1, 5} {
		t.Run(strconv.Itoa(pin), func(t *testing.T) {
			page := gridFindData(8)
			page.Rows[2][4], page.Rows[5][4] = nil, nil
			g := gridQualityGrid(page)
			if pin >= 0 {
				g.toggleFrozenRow(pin)
			}
			check := func(row, column int, rows ...int) {
				t.Helper()
				if g.currentRow() != row || g.active != column || !slices.Equal(g.selectedFields().rows, rows) {
					t.Fatalf("wanted %d/%d and %v, got %d/%d and %v", row, column, rows, g.currentRow(), g.active, g.selectedFields().rows)
				}
				if pin < 0 {
					if g.state.Selection != &g.selected {
						t.Fatal("table detached from the live selection")
					}
					return
				}
				want := len(rows)
				if slices.Contains(rows, pin) {
					want--
				}
				if g.state.Selection != &g.bodySelected || g.bodySelected.Len() != want {
					t.Fatal("scrolling selection includes a pinned or retired row")
				}
				for _, r := range rows {
					if r != pin && !g.bodySelected.Has(g.tableSlot(r)) {
						t.Fatalf("scrolling selection lost row %d", r)
					}
				}
			}
			find := func(query string) {
				t.Helper()
				g.toggleFind()
				if !g.find.open {
					t.Fatal("Find did not open")
				}
				g.find.field.SetText(query)
				g.updateFind()
			}
			g.startCells(4, 2, false)
			if !g.selectNextOccurrence() {
				t.Fatal("missing equal city")
			}
			check(5, 2, 4, 5)
			city := g.selectedFields()
			g.export.pending = city
			find("East")
			g.toggleFind()
			check(5, 2, 4, 5)
			if !g.unselectOccurrence() {
				t.Fatal("closing Find lost the previous undo history")
			}
			check(4, 2, 4)
			if !g.selectNextOccurrence() {
				t.Fatal("could not restore both cities")
			}
			find("East")
			if !g.selectFindColumn() || g.canUnselectOccurrence() || g.export.pending != city {
				t.Fatal("new selection kept old undo history or replaced the export")
			}
			check(0, 3, 0, 1, 4, 5)
			regions := g.selectedFields()
			g.overview.showQuality(g)
			q := g.overview.quality
			q.selectAll = true
			q.columns[0].first = 5
			if g.jumpQualityMissing(4) {
				t.Fatal("inconsistent first position replaced the selection")
			}
			check(0, 3, 0, 1, 4, 5)
			q.columns[0].first = 2
			if !g.jumpQualityMissing(4) {
				t.Fatal("could not select missing statuses")
			}
			check(2, 5, 2, 5)
			statuses := g.selectedFields()
			find("Verified")
			g.toggleFind()
			check(2, 5, 2, 5)
			g.startCells(7, 1, false)
			check(7, 1, 7)
			g.accept(nil, datasession.Request{}, i18n.English)
			if g.selected.Len() != 0 {
				t.Fatal("cleared page retained the live selection")
			}
			for _, want := range []struct {
				snapshot *gridSelection
				text     string
			}{{city, "上海\n上海"}, {regions, "East\nEast\nEast\nEast"}, {statuses, "\"\"\n\"\""}} {
				if text, err := want.snapshot.tsv(); err != nil || text != want.text {
					t.Fatalf("selection snapshot changed to %q: %v", text, err)
				}
			}
		})
	}
}

// Time committing the selected rows after a completed search or quality
// scan. The initial selection grows the live grid before the warm loop.
func BenchmarkScienceGridBulkSelection(b *testing.B) {
	for _, step := range []int{1, 50} {
		columns := make([]datasession.Column, 30)
		for i := range columns {
			columns[i] = datasession.Column{Name: "v" + strconv.Itoa(i+1), Type: "character"}
		}
		rows := make([][]*string, 1500)
		for row := range rows {
			rows[row] = make([]*string, len(columns))
			if row%step == 0 {
				rows[row][7] = new("hit")
			} else {
				rows[row][8] = new("value")
			}
		}
		page := gridQualityPage(columns, rows)
		want := len(page.Rows) / step
		b.Run("find/"+strconv.Itoa(want), func(b *testing.B) {
			g := gridQualityGrid(page)
			g.toggleFind()
			f := g.find.gridFindSession
			f.field.SetText("hit")
			f.key.query = "hit"
			g.applyGridFind(f.scan(b.Context(), f.key, nil))
			saved := g.find
			if !g.selectFindColumn() || g.selected.Len() != want || g.active != 8 {
				b.Fatal("wrong search selection")
			}
			b.ReportAllocs()
			for b.Loop() {
				g.find = saved
				if !g.selectFindColumn() || g.selected.Len() != want {
					b.Fatal("search selection changed")
				}
			}
		})
		b.Run("missing/"+strconv.Itoa(want), func(b *testing.B) {
			g := gridQualityGrid(page)
			g.overview.showQuality(g)
			q := g.overview.quality
			q.selectAll = true
			if !g.jumpQualityMissing(8) || g.selected.Len() != want || g.active != 9 {
				b.Fatal("wrong quality selection")
			}
			b.ReportAllocs()
			for b.Loop() {
				g.overview.quality = q
				if !g.jumpQualityMissing(8) || g.selected.Len() != want {
					b.Fatal("quality selection changed")
				}
			}
		})
	}
}
