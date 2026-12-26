package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func wideOrdinalGrid(lang i18n.Language, sas bool) *analysisGrid {
	f := recordReadFixture(lang, sas, sas)
	g := &f.tab.grid
	g.catalog.columns = nil
	g.page.TotalColumns = 6508
	g.inspecting = false
	g.setContinuous(false)
	return f
}

func searchWideOrdinal(t *testing.T, d *app.Driver, f *analysisGrid, width int) string {
	t.Helper()
	g := &f.tab.grid
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	hint := i18n.Shared(g.language, "desktop.science.grid.catalog.numberHint")
	search := gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.searchColumns"))
	if search.Hint != hint {
		t.Fatalf("missing number hint: %q", search.Hint)
	}
	if err := d.Type("#6508"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	label := i18n.SharedFormat(g.language, "desktop.science.grid.catalog.jump", map[string]string{"column": "6508"})
	hit := gridScrollHit(t, d, label)
	if hit.Disabled || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(width) || hit.Bounds.Height < 20 || len(f.sent) != 0 || len(g.overview.matches) != 0 || g.catalog.columns != nil {
		t.Fatalf("direct jump unavailable or typing fetched metadata: %+v, requests %d", hit, len(f.sent))
	}
	return label
}

func TestScienceGridCatalogNumber(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		sas   bool
		width int
	}{
		{"R", i18n.English, false, 880}, {"SAS", i18n.Chinese, true, 260},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := wideOrdinalGrid(tc.lang, tc.sas)
			g := &f.tab.grid
			origin, query := g.page, gridQuerySnapshot(g.request)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 535}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			label := searchWideOrdinal(t, d, f, tc.width)
			if tc.sas {
				analysisClick(t, d, label)
			} else {
				recordSearchKey(t, d, gfx.KeyEnter)
			}
			if len(f.sent) != 1 || g.page != origin {
				t.Fatalf("requested %d pages or switched too early", len(f.sent))
			}
			req := f.sent[0]
			if req.Op != "table" || !req.Silent || !req.StableOnly || req.CatalogToken == 0 ||
				req.ColumnOffset != 6507 || req.ColumnLimit != g.request.ColumnLimit || req.Offset != 0 || req.Limit != 8 ||
				len(req.ColumnGuards) == 0 || !sameGridQuery(req, query) {
				t.Fatalf("unguarded jump or lost query: %+v", req)
			}
			recordSearchKey(t, d, gfx.KeyEnter)
			if len(f.sent) != 1 {
				t.Fatal("repeated Enter duplicated the read")
			}
			f.tab.receiveCatalog(req, datasession.Response{Interrupted: true})
			analysisPaint(t, d)
			if !g.catalog.failed || g.page != origin || g.overview.search.Text() != "#6508" {
				t.Fatal("interrupted read lost the query")
			}
			analysisClick(t, d, label)
			if len(f.sent) != 2 || f.sent[1].CatalogToken == req.CatalogToken {
				t.Fatal("retry reused the request")
			}
			page := *origin
			page.ColumnOffset = 6507
			page.Columns = []datasession.Column{{Name: "last", Type: "integer"}}
			page.Rows = make([][]*string, len(origin.Rows))
			for i := range page.Rows {
				text := strconv.Itoa(650801 + i)
				page.Rows[i] = []*string{&text}
			}
			f.tab.receiveCatalog(req, datasession.Response{OK: true, Table: &page})
			if f.tab.page != origin {
				t.Fatal("late first reply replaced the original page")
			}
			f.tab.receiveCatalog(f.sent[1], datasession.Response{OK: true, Table: &page})
			g.acceptArrivedPage(f.tab, tc.lang)
			analysisPaint(t, d)
			if g.page != &page || g.catalog.columns != nil || g.active != 1 || g.Cell(g.currentRow(), 1) != "650801" || !sameGridQuery(g.request, query) || g.stale {
				t.Fatalf("wrong window after jump: offset %d, active %d, row %d, stale %v", g.page.ColumnOffset, g.active, g.currentRow(), g.stale)
			}
		})
	}
}

func TestScienceGridCatalogNumberGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*datasession.Table)
	}{
		{"different width", func(p *datasession.Table) { p.TotalColumns++ }},
		{"wrong source", func(p *datasession.Table) { p.SourceRows[0]++ }},
		{"changed overlap", func(p *datasession.Table) { p.Columns[1].Name = "changed" }},
		{"short row", func(p *datasession.Table) { p.Rows[1] = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := wideOrdinalGrid(i18n.English, false)
			tab := f.tab
			g := &tab.grid
			g.page.ColumnOffset, g.request.ColumnOffset = 40, 40
			old := g.page
			g.request.SortColumn, g.request.SortKeys, g.request.Filters = 0, nil, nil
			for _, index := range []int{-1, 40, 45, 6508} {
				if _, ok := g.catalogJump(index); ok {
					t.Fatalf("accepted local or invalid index %d", index)
				}
			}
			req, ok := g.catalogJump(39)
			if !ok {
				t.Fatal("could not request the previous column")
			}
			next := *old
			next.ColumnOffset = 39
			next.SourceRows = slices.Clone(old.SourceRows)
			next.Rows = slices.Clone(old.Rows)
			next.Columns = append([]datasession.Column{{Name: "preceding", Type: "integer"}}, old.Columns[:5]...)
			tc.change(&next)
			tab.receiveCatalog(req, datasession.Response{OK: true, Table: &next})
			if tab.page != old || !g.stale {
				t.Fatal("an inconsistent jump replaced or kept using the old window")
			}
		})
	}
}

func TestScienceGridCatalogNumberRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises direct column numbers in an Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "wide_num <- structure(setNames(lapply(seq_len(6508L), function(i) 100L*i + 1:8), paste0('v', seq_len(6508L))), class='data.frame', row.names=1:8)"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "wide_num", SortColumn: 1, Descending: true, Limit: 4, Offset: 1, ColumnLimit: 5})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.TotalColumns != 6508 {
		t.Fatal("missing R table")
	}
	g := &tab.grid
	g.setContinuous(false)
	before, rows := g.page, slices.Clone(g.page.SourceRows)
	h.sendNamed(h.shared("desktop.science.grid.overview"))
	h.frames()
	if err := h.driver.Type("#6508"); err != nil {
		t.Fatal(err)
	}
	h.frames()
	if g.page != before || g.catalog.columns != nil || g.catalog.token != 0 || p.science.busy {
		t.Fatal("typing requested data")
	}
	if err := h.driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if g.page.ColumnOffset != 6507 || g.page.Offset != 1 || g.page.Columns[0].Name != "v6508" || g.Cell(0, 1) != "650807" ||
		!slices.Equal(g.page.SourceRows, rows) || g.catalog.columns != nil || g.catalog.token != 0 || g.request.SortColumn != 1 || !g.request.Descending {
		t.Fatalf("R jump lost the sorted window: offset %d, rows %v, stale %v", g.page.ColumnOffset, g.page.SourceRows, g.stale)
	}
}
