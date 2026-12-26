package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Request rows above the current 31–120 window, then reverse the wheel
// while the request is pending. A replacement ending at row 90 must wait
// if even one pixel of row 91 has entered the body below the frozen row.
func TestScienceGridFrozenRowReverse(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sas   bool
		extra float32
	}{
		{"R/boundary", false, 0},
		{"R/partial", false, 1},
		{"SAS/boundary", true, 0},
		{"SAS/partial", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := newGridScrollTab(30)
			g := &tab.grid
			tab.receivePage(gridScrollRows(30, 90), tab.request)
			g.accept(tab.page, tab.request, i18n.English)
			g.toggleFrozenRow(1)
			original := g.page
			req := requireGridScroll(t, g, 0)
			if !g.dispatchScroll(&req, tc.sas) || req.Offset != 0 || tc.sas && req.Limit != 90 || !tc.sas && req.Limit != 30 {
				t.Fatalf("unexpected adjacent read %+v", req)
			}
			g.state.Scroll.Offset = 54*g.rowHeight() + tc.extra
			selected := 59
			if tc.extra > 0 {
				selected++
			}
			g.startCells(selected, 1, false)
			before := g.Cell(selected, 1)
			tab.receiveScrollRows(req, datasession.Response{OK: true, Table: gridScrollRows(req.Offset, req.Limit)})
			if g.scrollTopRow() != 85 || g.frozenRow != 32 || g.scrollError != "" || g.scrollPending() || g.stale ||
				g.currentRow() < 0 || g.Cell(g.currentRow(), 1) != before {
				t.Fatalf("reversal lost top record, selection or pin: top %d, selection %d, pin %d", g.scrollTopRow(), g.currentRow(), g.frozenRow)
			}
			if tc.extra > 0 {
				if g.page != original || tab.page != original || before != "91" || g.state.Scroll.Offset != 54*g.rowHeight()+1 {
					t.Fatal("prefetch evicted a partially visible row")
				}
			} else if g.page == original || g.page.Offset != 0 || before != "90" || g.state.Scroll.Offset != 84*g.rowHeight() {
				t.Fatal("rejected a window containing every visible row")
			}
		})
	}
}
