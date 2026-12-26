package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPagingGuards(t *testing.T) {
	for _, tc := range []struct {
		name, button string
		sas          bool
	}{
		{"rows", "desktop.scienceGrid.nextRows", false},
		{"columns", "desktop.scienceGrid.nextColumns", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(i18n.English, tc.sas, tc.sas)
			g := &f.tab.grid
			g.closeDetail()
			g.page.Total = 16
			*g.page.SourceTotal = 16
			g.request.FilterDraft = append(slices.Clone(g.request.Filters), datasession.Filter{Column: 5, Paused: true, Op: "eq", Value: "5001"})
			original, query := g.page, gridQuerySnapshot(g.request)
			d := f.driver(t)
			analysisClick(t, d, i18n.Shared(g.language, tc.button))
			if len(f.sent) != 1 {
				t.Fatalf("sent %d requests", len(f.sent))
			}
			req := f.sent[0]
			guards, rejected := g.refreshColumns()
			if len(rejected) != 0 || len(guards) != 4 || !slices.Equal(req.ColumnGuards, guards) || !sameGridQuery(req, query) ||
				req.Refresh || req.Silent || req.ScrollRows || len(g.request.ColumnGuards) != 0 ||
				!slices.ContainsFunc(guards, func(c datasession.ColumnGuard) bool { return c.Column == 5 && c.Paused && c.Name == "v5" }) {
				t.Fatalf("page lost a saved guard or changed the query: %+v", req)
			}
			next := *original
			next.Offset, next.ColumnOffset = req.Offset, req.ColumnOffset
			if tc.sas {
				next.RejectedColumns = []int{3}
			} else {
				next.RemappedColumns = []datasession.RemappedColumn{{Column: 1, To: 2, Name: "v1"}}
			}
			f.tab.receivePage(&next, req)
			if f.tab.page != original || !g.stale || g.page != original || !sameGridQuery(g.request, query) {
				t.Fatal("accepted a different query while navigating")
			}
		})
	}
}

func TestScienceGridPagingCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*scienceGrid)
	}{
		{"legacy", func(g *scienceGrid) { g.page.QueryVersion = 0 }},
		{"preview", func(g *scienceGrid) { g.request.PreviewID, g.page.PreviewID = "pinned", "pinned" }},
		{"duplicate", func(g *scienceGrid) { g.request.SortColumn = 2 }},
		{"unknown", func(g *scienceGrid) { g.request.SortColumn = 55 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(i18n.English, false, false)
			g := &f.tab.grid
			tc.edit(g)
			req := g.pagingRequest()
			if !sameGridQuery(req, g.request) || req.PreviewID != g.request.PreviewID || len(req.ColumnGuards) != 0 {
				t.Fatalf("partial guards or changed query: %+v", req)
			}
		})
	}
}

func TestScienceGridPagingGuardsRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises manual paging past a moved R sort key")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "guard_grid <- data.frame(id=1:12, rev=12:1, amount=101:112, note=201:212)"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "guard_grid", Limit: 4, ColumnLimit: 3, SortColumn: 1, Descending: true,
		Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "101"}}})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil {
		t.Fatal("missing R table")
	}
	g := &tab.grid
	h.sendNamed(h.shared("desktop.scienceGrid.nextRows"))
	h.settleChain()
	old := g.page
	if g.stale || old.Offset != 4 || !slices.Equal(old.SourceRows, []int{8, 7, 6, 5}) || len(tab.request.ColumnGuards) != 0 {
		t.Fatal("failed to page an unchanged query")
	}
	// Change the binding between reads without a workbench notification.
	reply, err := p.science.client.Do(t.Context(), datasession.Request{Op: "execute", Code: "guard_grid <- guard_grid[c(2,1,3,4)]"})
	if err != nil || !reply.OK {
		t.Fatalf("could not move the sort key: %v", err)
	}
	h.sendNamed(h.shared("desktop.scienceGrid.nextColumns"))
	h.settleChain()
	if !g.stale || tab.page != old || g.page != old || g.request.SortColumn != 1 || len(g.request.Filters) != 1 {
		t.Fatal("a column page changed the accepted sort or filter")
	}
	a.sendScienceTo(p, g.refreshRequest(), tab)
	h.settleChain()
	if g.stale || g.request.SortColumn != 2 || g.page.Columns[1].Name != "id" || !slices.Equal(g.page.SourceRows, []int{12, 11, 10, 9}) {
		t.Fatal("refresh did not follow id")
	}
}

func TestScienceGridPagingGuardsReturn(t *testing.T) {
	const lang = i18n.English
	f := scienceGridScrollPage(lang, false, 200)
	g := &f.grid
	g.page.QueryVersion = 1
	g.setContinuous(true)
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 620, Height: 380}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	g.state.Scroll.Offset = 20*g.rowHeight() + 7
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.scroll.toggle"))
	if len(f.sent) != 1 || f.sent[0].Offset != 20 || len(f.sent[0].ColumnGuards) != 1 || f.sent[0].ColumnGuards[0].Name != "id" {
		t.Fatal("returning to manual pages lost the top row or sort guard")
	}
	analysisClick(t, d, g.rowJump.label)
	if err := d.Type("42"); err != nil {
		t.Fatal(err)
	}
	recordSearchKey(t, d, gfx.KeyEnter)
	if len(f.sent) != 2 || f.sent[1].Offset != 41 || !slices.Equal(f.sent[1].ColumnGuards, f.sent[0].ColumnGuards) {
		t.Fatal("a direct row jump dropped the sort guard")
	}
	empty := gridScrollRows(90, 0)
	manual := newAnalysisGrid(empty, datasession.Request{Op: "table", Name: empty.Name, Offset: 90, SortColumn: 3, Limit: 30}, lang, false)
	driver := manual.driver(t)
	analysisClick(t, driver, i18n.Shared(lang, "desktop.science.grid.firstPage"))
	if len(manual.sent) != 1 || manual.sent[0].Offset != 0 || len(manual.sent[0].ColumnGuards) != 1 || manual.sent[0].ColumnGuards[0].Column != 3 {
		t.Fatal("first page from an empty window lost the original sort")
	}
}
