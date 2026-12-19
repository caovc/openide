package workbench

import (
	"os"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Exercise the actual background dispatcher and reply routing. R can share
// the same compact integer sequence among all forty columns. The desktop
// should only ever see a few hundred rows and four columns at once.
func TestScienceGridScrollRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the million-row grid against Rscript")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `events <- structure(setNames(rep(list(seq_len(1000000L)), 40L), paste0("v", 1:40)), class="data.frame", row.names=c(NA_integer_, -1000000L))`})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "events", Offset: 825, Limit: 100, ColumnLimit: 4,
		SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 1, Op: "ge", Value: "999001"}}})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.grid.page != tab.page || tab.page.SourceTotal == nil || *tab.page.SourceTotal != 1_000_000 ||
		tab.page.Total != 1000 || tab.page.TotalColumns != 40 || tab.grid.Len() != 100 {
		t.Fatalf("unexpected initial R table: %s", s.console)
	}
	g := &tab.grid
	// Force a normal viewport repaint and wait for submitted session work.
	// Once both margins are quiet, further paints must not issue new reads.
	settle := func(wantKey uint64, start, end int) {
		t.Helper()
		a.invalidator.Invalidate()
		h.settleChain()
		if g.scrollKey != wantKey || g.scrollPending() || g.scrollError != "" || s.busy || g.stale ||
			g.page.Offset != start || g.page.Offset+g.Len() != end || g.Len() > 300 || len(g.page.Columns) != 4 ||
			!g.continuous || g.request.SortColumn != 1 || !g.request.Descending || len(g.request.Filters) != 1 {
			t.Fatalf("unexpected read #%d: loaded [%d,%d), pending %v, error %q, stale %v, console %s", g.scrollKey, g.page.Offset, g.page.Offset+g.Len(), g.scrollPending(), g.scrollError, g.stale, s.console)
		}
		if len(g.page.SourceRows) != g.Len() {
			t.Fatal("scroll merge dropped the R source positions")
		}
		for i := range g.Len() {
			want := 1_000_000 - g.page.Offset - i
			if cell := g.raw(i, 4); cell == nil || *cell != strconv.Itoa(want) || g.page.SourceRows[i] != want {
				t.Fatalf("gap or duplicated filtered result at row %d", g.page.Offset+i)
			}
		}
		a.invalidator.Invalidate()
		h.frames()
		if g.scrollKey != wantKey {
			t.Fatal("an idle viewport repeatedly fetched data")
		}
	}
	g.setContinuous(true)
	settle(1, 725, 925)
	if g.scrollTopRow() != 825 {
		t.Fatal("backfill moved the requested row")
	}
	columns := g.request
	columns.ColumnOffset, columns.Offset = 36, g.scrollTopRow()
	a.sendScienceTo(p, columns, tab)
	settle(2, 725, 925)
	if g.page.ColumnOffset != 36 || g.page.Columns[3].Name != "v40" {
		t.Fatal("column change lost the last four fields")
	}
	g.state.Scroll.ScrollTo(float32(g.Len()) * g.rowHeight())
	settle(3, 725, 1000)
	g.state.Scroll.ScrollTo(0)
	settle(4, 625, 925)
	if g.scrollTopRow() != 725 {
		t.Fatal("reverse read moved the first visible row")
	}
}

// At -benchtime=8500x each subbenchmark traverses a million rows forward
// and back. Supply fresh provider blocks so retention regressions cannot
// hide behind aliases to one immutable fixture. No live interpreter is used.
func BenchmarkScienceGridScrollWindow(b *testing.B) {
	const total, block = 1_000_000, 500
	for _, provider := range []string{"R", "SAS"} {
		b.Run(provider, func(b *testing.B) {
			fetch := func(start int) *datasession.Table {
				data := &datasession.Table{
					Name: "events", QueryVersion: 1, Offset: start, Total: total, TotalColumns: 2,
					Columns: []datasession.Column{{Name: "id", Type: "numeric"}, {Name: "item", Type: "character"}},
					Rows:    make([][]*string, block),
				}
				if provider == "R" {
					data.SourceRows = make([]int, block)
					data.RowNames = make([]string, block)
					data.Columns[1] = datasession.Column{Name: "item", Type: "list", Nested: true}
				} else {
					data.Name = "WORK.EVENTS"
					data.Columns[0].Length, data.Columns[1].Length = 8, 32
				}
				for i := range block {
					id := strconv.Itoa(start + i + 1)
					data.Rows[i] = []*string{&id, nil}
					if provider == "R" {
						data.SourceRows[i] = start + i + 1
						data.RowNames[i] = id
						if i%50 == 0 {
							data.CellDetails = append(data.CellDetails, datasession.CellDetail{Row: i + 1, Column: 2, Text: id})
						}
					}
				}
				return data
			}
			tab := &scienceTableTab{}
			tab.receivePage(fetch(0), datasession.Request{Op: "table", Limit: block, ColumnLimit: 2, SortColumn: 1})
			g := &tab.grid
			g.accept(tab.page, tab.request, i18n.English)
			g.setContinuous(true)
			g.state.Scroll.Viewport = 20 * g.rowHeight()
			forward, peak, turns := true, 0, 0
			b.ReportAllocs()
			for b.Loop() {
				if forward && g.page.Offset+g.Len() == total || !forward && g.page.Offset == 0 {
					turns++
					forward = !forward
				}
				g.state.Scroll.Offset = 0
				if forward {
					g.state.Scroll.Offset = float32(g.Len()-20) * g.rowHeight()
				}
				top := g.scrollTopRow()
				for i := range 20 {
					g.Cell(top-g.page.Offset+i, 1)
				}
				req, ok := g.nextScrollRows()
				if !ok || provider == "SAS" && !g.prepareSASWindow(&req) || req.Limit != block {
					b.Fatal("read stalled at", top)
				}
				tab.receiveScrollRows(req, datasession.Response{OK: true, Table: fetch(req.Offset)})
				if g.scrollTopRow() != top || g.Len() > 3*block || provider == "SAS" && g.Len() > block || len(g.previews) != g.Len() || g.scrollError != "" ||
					*g.raw(0, 1) != strconv.Itoa(g.page.Offset+1) || *g.raw(g.Len()-1, 1) != strconv.Itoa(g.page.Offset+g.Len()) {
					b.Fatal("unbounded or discontinuous window at", top)
				}
				if _, ok := g.nextScrollRows(); ok {
					b.Fatal("unnecessary extra request at", top)
				}
				peak = max(peak, g.Len())
			}
			b.ReportMetric(float64(peak), "peak-rows")
			b.ReportMetric(float64(turns), "reversals")
			b.ReportMetric(block, "rows/op")
		})
	}
}
