package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridCatalogRemap(t *testing.T) {
	for _, mode := range []string{"dictionary", "number", "record"} {
		t.Run(mode, func(t *testing.T) {
			f := recordReadFixture(i18n.English, false, false)
			g := &f.tab.grid
			g.setContinuous(false)
			old, query := g.page, gridQuerySnapshot(g.request)
			var req datasession.Request
			var reply datasession.Response
			var ok bool
			if mode == "record" {
				g.detail.outside, g.detail.outsideNumber = true, 65
				req, ok = g.recordReadRequest(f.app.project.science.client)
				if !ok {
					t.Fatal("no record read")
				}
				text := "65008"
				reply = recordReadReply(g, req, &text)
			} else {
				target := g.catalog.columns[64]
				if mode == "number" {
					old.TotalColumns = 6508
					g.catalog.columns = nil
				}
				req, ok = g.catalogJump(old.TotalColumns - 1)
				if !ok {
					t.Fatal("no column request")
				}
				next := *old
				next.ColumnOffset, next.Columns = req.ColumnOffset, []datasession.Column{target}
				next.Rows = make([][]*string, len(old.Rows))
				for i := range next.Rows {
					next.Rows[i] = []*string{nil}
				}
				reply = datasession.Response{OK: true, Table: &next}
			}
			reply.Table.RemappedColumns = []datasession.RemappedColumn{{Column: 1, To: 2, Name: "v1"}, {Column: 3, To: 4, Name: "v3"}}
			f.tab.receiveCatalog(req, reply)
			if !g.stale || g.page != old || f.tab.page != old || !sameGridQuery(g.request, query) ||
				g.catalog.record != nil || g.catalog.token != 0 || g.detail.read != nil {
				t.Fatal("a remapped read retained a result or replaced the original guarded query")
			}
		})
	}
}

// The second explicit table read returns the original sorted data while
// replacing the binding. The next guarded read follows v1 to position 2,
// so identical source rows alone cannot detect this change.
func TestScienceGridCatalogRemapRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises a moved sort key in an Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `local({
  n <- 4130L
  data <- structure(setNames(lapply(seq_len(n),function(i) 100L*i + 1:6),paste0("v",seq_len(n))),class="data.frame",row.names=1:6)
  data[[2]] <- 106:101
  seen <- 0L
  makeActiveBinding("moving_grid", function() {
    seen <<- seen+1L
    if (seen==1L) return(data)
    rm("moving_grid",envir=.GlobalEnv)
    assign("moving_grid",data[c(2L,1L,3:n)],envir=.GlobalEnv)
    data
  }, .GlobalEnv)
})`})
	h.settleChain()
	first := datasession.Request{Op: "table", Name: "moving_grid", Limit: 100, ColumnLimit: 30}
	a.sendScience(p, first)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.TotalColumns != 4130 {
		t.Fatal("missing wide R table")
	}
	first.SortColumn = 1
	a.sendScienceTo(p, first, tab)
	h.settleChain()
	g := &tab.grid
	old := g.page
	if old.Columns[0].Name != "v1" || !slices.Equal(old.SourceRows, []int{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("unexpected starting order %v", old.SourceRows)
	}
	jump, ok := g.catalogJump(4096)
	if !ok || len(jump.ColumnGuards) != 1 || jump.ColumnGuards[0].Name != "v1" {
		t.Fatal("missing sort guard")
	}
	a.sendScienceTo(p, jump, tab)
	h.settleChain()
	if !g.stale || tab.page != old || g.page != old || g.request.SortColumn != 1 {
		t.Fatal("accepted a moved key as the original sort")
	}
	a.sendScienceTo(p, g.refreshRequest(), tab)
	h.settleChain()
	if g.stale || g.request.SortColumn != 2 || g.page.Columns[1].Name != "v1" || !slices.Equal(g.page.SourceRows, old.SourceRows) {
		t.Fatalf("explicit refresh did not follow v1, sort %d, rows %v", g.request.SortColumn, g.page.SourceRows)
	}
}
