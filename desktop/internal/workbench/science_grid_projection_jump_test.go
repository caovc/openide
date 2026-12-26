package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// #32 and #34 both have the display name "note". The ordinary page
// returned for #34 must agree with that pin, including missing values.
func projectionJumpWindow(g *scienceGrid) *datasession.Table {
	next := *g.page
	pin := g.page.PinColumns[0]
	next.ColumnOffset = pin.Column - 1
	next.Columns = []datasession.Column{pin.Field, {Name: "score", Type: "numeric"}}
	next.Rows = make([][]*string, len(g.page.Rows))
	for i := range next.Rows {
		next.Rows[i] = []*string{pin.Values[i], nil}
	}
	next.PinColumns = g.page.PinColumns[1:]
	return &next
}

func TestScienceGridProjectionJump(t *testing.T) {
	for _, tc := range []struct {
		name            string
		sas, dictionary bool
	}{
		{"R", false, false}, {"SAS", true, false}, {"R/catalog", false, true}, {"SAS/catalog", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(i18n.English, tc.sas)
			g := &f.tab.grid
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
				g.page.RowNames = nil
			}
			g.page.PinColumns[0].Values[3] = nil
			next := projectionJumpWindow(g)
			if tc.dictionary {
				columns := make([]datasession.Column, g.page.TotalColumns)
				copy(columns[g.page.ColumnOffset:], g.page.Columns)
				copy(columns[next.ColumnOffset:], next.Columns)
				columns[31] = g.page.PinColumns[1].Field
				g.catalog.columns = columns
			}
			g.request.SortColumn, g.request.Descending = 62, true
			old := g.page
			d := f.driver(t)
			hit, ok := g.headerRect(3)
			if !ok {
				t.Fatal("missing pinned header")
			}
			if err := d.Click(hit.X+18, center(hit).Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if len(f.sent) != 1 || g.page != old {
				t.Fatal("header did not issue exactly one jump")
			}
			req := f.sent[0]
			if req.CatalogToken == 0 || !req.StableOnly || !req.Silent || req.ColumnOffset != 33 ||
				len(req.ColumnGuards) != 1 || req.ColumnGuards[0].Column != 62 || req.SortColumn != 62 || !req.Descending {
				t.Fatalf("unguarded header jump %+v", req)
			}
			f.tab.receiveCatalog(req, datasession.Response{OK: true, Table: next})
			g.acceptArrivedPage(f.tab, g.language)
			if g.page != next || g.active != 1 || g.currentRow() != 0 || g.Cell(0, 1) != "confirmed" || g.Cell(3, 1) != g.missing || g.catalog.pin != nil || g.stale {
				t.Fatalf("wrong reference after jump, offset %d, active %d", g.page.ColumnOffset, g.active)
			}
		})
	}
}

func TestScienceGridProjectionJumpGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*datasession.Table)
	}{
		{"metadata", func(p *datasession.Table) { p.Columns[0].Label = "changed" }},
		{"duplicate", func(p *datasession.Table) { p.Rows[9][0] = p.PinColumns[0].Values[9] }},
		{"short", func(p *datasession.Table) { p.Rows[1] = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(i18n.English, false)
			g := &f.tab.grid
			old := g.page
			g.goToPinnedField(3, func(req datasession.Request) {
				next := projectionJumpWindow(g)
				tc.change(next)
				f.tab.receiveCatalog(req, datasession.Response{OK: true, Table: next})
			})
			if !g.stale || f.tab.page != old || g.catalog.pin != nil {
				t.Fatal("changed reference replaced or kept using the old page")
			}
		})
	}
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.request.SortColumn = 1 // an unseen sort key cannot be guarded
	g.goToPinnedField(3, func(datasession.Request) { t.Fatal("fell back to an unguarded jump") })
	if !g.catalog.failed || g.overview.search.Text() != "#34" {
		t.Fatal("missing retry target")
	}
	g.request.SortColumn = 0
	g.goToPinnedField(3, func(req datasession.Request) {
		g.toggleFrozenColumn(3)
		f.tab.receiveCatalog(req, datasession.Response{OK: true, Table: projectionJumpWindow(g)})
	})
	if g.stale || g.catalog.pin != nil || g.catalog.token != 0 || f.tab.page.ColumnOffset != 60 {
		t.Fatal("a retired reference kept navigating")
	}
}

func TestScienceGridProjectionJumpRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises duplicate R column names in an Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "ref_dup <- as.data.frame(lapply(1:65, function(i) 100L*i + 1:8)); names(ref_dup) <- paste0('v', 1:65); names(ref_dup)[c(2,4)] <- 'note'; ref_dup[[4]][6] <- NA_integer_"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "ref_dup", Limit: 5, ColumnLimit: 5, SortColumn: 1, Descending: true})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.TotalColumns != 65 {
		t.Fatal("missing R table")
	}
	g := &tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	req := g.request
	req.ColumnOffset = 60
	a.sendScienceTo(p, req, tab)
	h.settleChain()
	if len(g.page.PinColumns) != 2 || g.page.PinColumns[0].Column != 4 || !g.page.PinColumns[0].Field.Ambiguous {
		t.Fatal("R did not project both duplicate fields")
	}
	rows := slices.Clone(g.page.SourceRows)
	g.goToPinnedField(6, func(req datasession.Request) { a.sendScienceTo(p, req, tab) })
	h.settleChain()
	if g.page.ColumnOffset != 3 || g.page.Columns[0].Name != "note" || !slices.Equal(g.page.SourceRows, rows) || g.Cell(0, 1) != "408" ||
		g.Cell(2, 1) != g.missing || !g.request.Descending || g.request.SortColumn != 1 || g.stale || g.catalog.pin != nil || g.catalog.token != 0 {
		t.Fatalf("duplicate jump lost the R records, offset %d, rows %v, stale %v", g.page.ColumnOffset, g.page.SourceRows, g.stale)
	}
}
