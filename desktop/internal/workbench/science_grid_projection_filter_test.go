package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridProjectionFilter(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		sas  bool
	}{
		{"R", i18n.English, false}, {"SAS", i18n.Chinese, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(tc.lang, tc.sas)
			g := &f.tab.grid
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			pin := &g.page.PinColumns[1]
			pin.Values[1], pin.Values[2] = new("   "), new("NA")
			g.request.Filters = []datasession.Filter{{Column: 62, Op: "gt", Value: "2015"}}
			g.request.SortColumn, g.request.Descending = 62, true
			g.startCells(2, 4, false)
			g.extendCells(0, 4)
			d := f.driver(t)
			rect, ok := g.cellRect(0, 4)
			if !ok {
				t.Fatal("missing pin #32")
			}
			p := center(rect)
			if err := d.ClickButton(p.X, p.Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if m := g.cells.menu; m == nil || !strings.Contains(m.caption(g), "#32") {
				t.Fatal("menu lost the projected ordinal of a duplicate field")
			}
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.keep.only"))
			want := []string{"   ", "NA"}
			if tc.sas {
				want = want[1:]
			}
			if !g.open || len(g.filters) != 3 || g.filters[0].Column != 32 || g.filters[0].Op != "in" || !slices.Equal(g.filters[0].Values, want) ||
				g.filters[1].Column != 32 || g.filters[1].Op != "missing" || !g.filters[1].Or || g.filters[2].Column != 62 ||
				g.queryColumn(32) != pin.Field || !slices.Contains(g.scienceQuery.columns, 32) || g.problem(tc.lang) != "" ||
				len(f.sent) != 0 || len(g.request.Filters) != 1 {
				t.Fatalf("wrong pin draft: %+v / %v", g.filters, g.scienceQuery.columns)
			}
			req := g.applied(g.request)
			if req.ColumnOffset != 60 || req.SortColumn != 62 || !req.Descending {
				t.Fatal("changed the result window or ordering")
			}
			next := *g.page
			next.PinColumns = nil
			g.accept(&next, req, tc.lang)
			if g.queryMetadata[32] != pin.Field {
				t.Fatal("a missing projection erased the accepted filter type")
			}
			guards, rejected := g.refreshColumns()
			if len(rejected) != 0 || !slices.ContainsFunc(guards, func(c datasession.ColumnGuard) bool {
				return c.Column == 32 && c.Name == pin.Field.Name && c.Type == pin.Field.Type
			}) {
				t.Fatalf("lost guard for a previously pinned field: %+v", guards)
			}
		})
	}
}

func TestScienceGridProjectionFilterGuard(t *testing.T) {
	for _, tc := range []struct {
		name       string
		invalidate func(*scienceGrid)
	}{
		{"removed", func(g *scienceGrid) { g.toggleFrozenColumn(3) }},
		{"partial", func(g *scienceGrid) { g.page.PinColumns[0].Values = g.page.PinColumns[0].Values[:2] }},
		{"metadata", func(g *scienceGrid) { g.page.PinColumns[0].Field.Type = "integer" }},
		{"stale", func(g *scienceGrid) { g.page.Stale = true }},
		{"out of range", func(g *scienceGrid) { g.page.PinColumns[0].Column = 66 }},
		{"overlap", func(g *scienceGrid) { g.page.PinColumns[0].Column = 61 }},
		{"bridge", func(g *scienceGrid) { g.page.QueryVersion = 0 }},
		{"unsupported", func(g *scienceGrid) { g.page.PinVersion = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(i18n.English, false)
			g := &f.tab.grid
			rule, issue := g.gridValueRule(0, 3)
			if issue != "" || rule.Column != 34 || rule.Op != "eq" || rule.Value != "confirmed" {
				t.Fatalf("wrong single value: %+v %q", rule, issue)
			}
			g.startCells(1, 3, false)
			g.extendCells(0, 3)
			m := &gridContext{source: g.page, row: 0, column: 3}
			m.keep = g.gridKeepRule(m, false)
			g.cells.menu = m
			if m.keep.issue != "" || !slices.Equal(m.keep.rule.Values, []string{"confirmed", "approved"}) {
				t.Fatal("did not read the accepted pin")
			}
			tc.invalidate(g)
			g.openGridKeep(m, true)
			if _, reason := g.gridValueRule(0, 3); reason == "" || g.gridKeepRule(m, false).issue == "" || g.open {
				t.Fatal("an invalid pin could still add a condition")
			}
		})
	}
}

func TestScienceGridProjectionFilterRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises a pinned filter in an Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `pin_set <- data.frame(id=1:120,city=rep("North",120))
for(i in 3:65) pin_set[[paste0("v",i)]] <- i + pin_set$id
pin_set$city[c(118,116,5)] <- c("East","East Bay","East")
pin_set$city[119] <- NA_character_`})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "pin_set", SortColumn: 1, Descending: true, Limit: 50, ColumnLimit: 3})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.TotalColumns != 65 || tab.page.PinVersion != 1 {
		t.Fatal("missing wide table or pin support")
	}
	g := &tab.grid
	g.toggleFrozenColumn(2)
	next := g.request
	next.ColumnOffset = 60
	a.sendScienceTo(p, next, tab)
	h.settleChain()
	if g.page.ColumnOffset != 60 || len(g.page.PinColumns) != 1 || g.page.PinColumns[0].Column != 2 {
		t.Fatal("the pinned city was not included in the new window")
	}
	before, query := g.page, gridQuerySnapshot(g.request)
	h.sendNamed(h.shared("desktop.science.grid.find.toggle"))
	h.frames()
	if err := h.driver.Type("East"); err != nil {
		t.Fatal(err)
	}
	h.frames()
	if g.find.total != 2 || g.active != 4 {
		t.Fatalf("expected two hits in projected city, got %d in %d", g.find.total, g.active)
	}
	h.sendNamed(h.shared("desktop.science.grid.find.selectColumn"))
	h.frames()
	if g.find.open || g.page != before || !slices.Equal(g.selectedFields().rows, []int{2, 4}) {
		t.Fatal("failed to select just the returned city matches")
	}
	if err := h.driver.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.frames()
	h.sendNamed(h.shared("desktop.science.grid.keep.only"))
	h.frames()
	if !g.open || len(g.filters) != 1 || g.filters[0].Column != 2 || !slices.Equal(g.filters[0].Values, []string{"East", "East Bay"}) ||
		g.queryColumn(2).Name != "city" || g.page != before || !sameGridQuery(g.request, query) {
		t.Fatalf("did not draft the original field: %+v", g.filters)
	}
	h.sendNamed(h.shared("desktop.scienceQuery.apply"))
	h.settleChain()
	if g.page.ColumnOffset != 60 || len(g.page.PinColumns) != 1 || !slices.Equal(g.page.SourceRows, []int{118, 116, 5}) {
		t.Fatalf("wrong window or rows: %d, %v", g.page.ColumnOffset, g.page.SourceRows)
	}
	h.sendNamed(h.shared("desktop.science.grid.undoFilter"))
	h.settleChain()
	if g.page.Total != 120 || g.page.ColumnOffset != 60 || len(g.page.PinColumns) != 1 || !sameGridQuery(g.request, query) {
		t.Fatal("undo lost the column window, pin or sort order")
	}
}
