package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// A moved sort key may lie outside both windows and leave their
// overlapping values unchanged. Only refresh can adopt a new ordinal.
func TestScienceGridScrollRemap(t *testing.T) {
	for _, mode := range []string{"rows", "SAS", "columns"} {
		t.Run(mode, func(t *testing.T) {
			tab := newGridScrollTab(30)
			g := &tab.grid
			if mode == "columns" {
				tab = newWideScrollTab()
				g = &tab.grid
				placeWideRow(g, 20, 9)
				g.state.Scroll.OffsetX = g.state.Scroll.MaxX()
			} else {
				g.request.SortColumn = 1
				g.request.Filters = nil
				g.queryMetadata = gridQueryMetadata{1: {Name: "score", Type: "integer"}}
			}
			old, query := g.page, gridQuerySnapshot(g.request)
			req, ok := g.nextScrollRows()
			if !ok || !g.dispatchScroll(&req, mode == "SAS") || len(req.ColumnGuards) == 0 || req.ColumnGuards[0].Column != 1 {
				t.Fatalf("unguarded window %+v", req)
			}
			part := gridScrollRows(req.Offset, req.Limit)
			if mode == "columns" {
				part = wideScrollPart(req, 400, 65)
			}
			part.RemappedColumns = []datasession.RemappedColumn{{Column: 1, To: 2, Name: req.ColumnGuards[0].Name}}
			tab.receiveScrollRows(req, datasession.Response{OK: true, Table: part})
			g.acceptArrivedPage(tab, i18n.English)
			if !g.stale || g.page != old || tab.page != old || g.scrollPending() || !sameGridQuery(g.request, query) {
				t.Fatal("prefetch mixed a remapped query with the accepted result")
			}
			if _, ok := g.nextScrollRows(); ok {
				t.Fatal("continued reading under a moved sort key")
			}
		})
	}
}
