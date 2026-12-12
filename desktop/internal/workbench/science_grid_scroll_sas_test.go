package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Every observation ties on the ORDER BY key. Only the second field
// distinguishes rows, including an empty string and a missing value.
func sasScrollRows(offset, count, total int) *datasession.Table {
	page := &datasession.Table{
		Name: "WORK.EVENTS", QueryVersion: 1, Offset: offset, Total: total, TotalColumns: 2,
		Columns: []datasession.Column{{Name: "KEY", Type: "numeric", Length: 8}, {Name: "VALUE", Type: "character", Length: 12}},
		Rows:    make([][]*string, count),
	}
	key := "1"
	for i := range count {
		value := strconv.Itoa(offset + i)
		page.Rows[i] = []*string{&key, &value}
	}
	return page
}

func sasScrollTab(offset, count, total int) *scienceTableTab {
	tab := &scienceTableTab{}
	tab.receivePage(sasScrollRows(offset, count, total), datasession.Request{Op: "table", Limit: count, SortColumn: 1})
	g := &tab.grid
	g.accept(tab.page, tab.request, i18n.English)
	g.setContinuous(true)
	g.state.Scroll.Viewport = 20 * g.rowHeight()
	return tab
}

func requireSASWindow(t *testing.T, g *scienceGrid) (datasession.Request, *datasession.Table) {
	t.Helper()
	req, ok := g.nextScrollRows()
	if !ok || !g.prepareSASWindow(&req) || !g.scrollMatches(req) || req.Limit > 500 ||
		req.SortColumn != 1 || len(req.ColumnGuards) != 1 || !req.Silent || !req.ScrollRows {
		t.Fatalf("missing bounded SAS window at %d: %+v", g.scrollTopRow(), req)
	}
	return req, sasScrollRows(req.Offset, req.Limit, g.page.Total)
}

func TestScienceGridScrollSASWindow(t *testing.T) {
	for _, count := range []int{100, 500} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			tab := sasScrollTab(0, count, 1203)
			g := &tab.grid
			g.state.Scroll.Offset = float32(count-21)*g.rowHeight() + 5
			top := g.scrollTopRow()
			g.startCells(count-15, 2, false)
			g.extendCells(count-13, 2)
			g.showDetail()
			g.state.Select(2) // Independent Ctrl+arrow cursor, outside the rectangle.
			before := g.selectedFields()
			value, _ := before.tsv()
			g.Cell(count-15, 2)
			req, part := requireSASWindow(t, g)
			tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
			local := count - 15 - part.Offset
			if tab.page != part || g.page != part || g.scrollTopRow() != top || g.state.Scroll.Offset != float32(top-part.Offset)*g.rowHeight()+5 ||
				g.Len() != min(count*3, 500) || g.previews[local] != nil || !g.inspecting || g.cells.anchorColumn != 2 || g.active != 2 || g.selected.Len() != 3 ||
				g.cells.anchorRow != local || g.cells.row != local+2 || count == 500 && g.state.Selected() != local {
				t.Fatal("SAS did not replace the window and retain the original rectangle")
			}
			if after, err := g.selectionTSV(); err != nil || value != after {
				t.Fatal("SAS scroll widened or changed the selected fields")
			}
			if _, ok := g.nextScrollRows(); ok {
				t.Fatal("stationary window fetched again")
			}
		})
	}
}

func TestScienceGridScrollSASTies(t *testing.T) {
	for _, test := range []string{"swapped", "missing"} {
		t.Run(test, func(t *testing.T) {
			tab := sasScrollTab(0, 500, 1000)
			g := &tab.grid
			old := tab.page
			g.state.Scroll.Offset = 480 * g.rowHeight()
			g.startCells(488, 2, false)
			req, part := requireSASWindow(t, g)
			if test == "swapped" {
				part.Rows[3], part.Rows[4] = part.Rows[4], part.Rows[3]
			} else {
				part.Rows[499-part.Offset][1] = nil
			}
			tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
			if tab.page != old || g.page != old || !g.stale || g.scrollPending() || g.selected.Len() != 0 {
				t.Fatal("changed overlap was combined with an earlier SAS result")
			}
			if _, ok := g.nextScrollRows(); ok {
				t.Fatal("stale SAS window continued reading")
			}
		})
	}
}

func TestScienceGridScrollSASReverse(t *testing.T) {
	tab := sasScrollTab(500, 500, 1203)
	g := &tab.grid
	g.state.Scroll.Offset = 480 * g.rowHeight()
	req, part := requireSASWindow(t, g)
	if req.Offset != 703 || req.Limit != 500 {
		t.Fatal("SAS tail did not end on the final record")
	}
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
	if g.scrollTopRow() != 980 || g.Len() != 500 || g.Cell(499, 2) != "1202" {
		t.Fatal("tail read lost position")
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("read past final SAS record")
	}
	g.state.Scroll.Offset = 0
	req, part = requireSASWindow(t, g)
	g.state.Scroll.Offset = 480 * g.rowHeight()
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
	if g.page.Offset != 703 || g.scrollTopRow() != 1183 {
		t.Fatal("late reverse read evicted visible records")
	}
	g.state.Scroll.Offset = 0
	req, part = requireSASWindow(t, g)
	tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
	if g.page != part || g.page.Offset >= 703 || g.scrollTopRow() != 703 {
		t.Fatal("failed to scroll back from the final record")
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("backward SAS window oscillated")
	}

	full := sasScrollTab(0, 500, 1000)
	g = &full.grid
	g.state.Scroll.Viewport = 500 * g.rowHeight()
	req, ok := g.nextScrollRows()
	if !ok || g.prepareSASWindow(&req) || g.scrollPending() {
		t.Fatal("requested the entire current window again")
	}
	if _, ok := g.nextScrollRows(); ok {
		t.Fatal("full viewport entered an idle request loop")
	}
}
