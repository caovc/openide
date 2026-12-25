package workbench

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridOverviewIndexedSearch(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	g, o := &tab.grid, &tab.grid.overview
	o.filter(g, true)
	if o.index != nil {
		t.Fatal("opening in schema order eagerly normalized the dictionary")
	}
	o.setOrder(g, gridOverviewName)
	o.search.SetText("SCORE")
	o.filter(g, false)
	if !slices.Equal(o.display(), []int{1}) {
		t.Fatal("unexpected local matches")
	}
	// The incoming full schema changes both the ordinal base and the result
	// set. A cached order from the smaller schema cannot be reused.
	cols[20] = datasession.Column{Name: "SCORE", Type: "Character", Label: "访视"}
	tab.receiveCatalog(g.catalogRequest(), datasession.Response{OK: true, Schema: cols})
	o.filter(g, false)
	if !slices.Equal(o.display(), []int{1, 20, 64}) || o.duplicates["score"] != 2 {
		t.Fatalf("case or duplicate identity lost in name order: %v", o.display())
	}
	o.setOrder(g, gridOverviewType)
	keys, order := &o.index.keys[0], &o.index.sorted[0]
	for _, tc := range []struct {
		query string
		want  []int
	}{
		{"sc", []int{20, 1, 64}}, {"分数", []int{1, 64}}, {"#65", []int{64}}, {"#66", nil}, {"SCOre", []int{20, 1, 64}},
	} {
		o.search.SetText(tc.query)
		o.filter(g, false)
		if !slices.Equal(o.display(), tc.want) || !slices.IsSorted(o.matches) || keys != &o.index.keys[0] || order != &o.index.sorted[0] {
			t.Fatalf("search %q lost order or rebuilt the index: %v", tc.query, o.display())
		}
	}
	o.setOrder(g, gridOverviewSchema)
	if !slices.Equal(o.display(), []int{1, 20, 64}) {
		t.Fatal("returning to schema order lost positions")
	}
}

func TestScienceGridOverviewIndexLimit(t *testing.T) {
	label := strings.Repeat("a", gridOverviewTextLimit/gridCatalogLimit)
	cols := make([]datasession.Column, gridCatalogLimit)
	for i := range cols {
		cols[i] = datasession.Column{Name: "value", Label: label}
	}
	cols[len(cols)-1].Label += "尾"
	g := &scienceGrid{page: &datasession.Table{Columns: cols[:1], TotalColumns: len(cols)}}
	g.catalog.columns = cols
	o := &g.overview
	o.order = gridOverviewType
	o.search.SetText("VAL")
	o.filter(g, true)
	if len(o.display()) != len(cols) || o.index == nil || o.index.keys != nil {
		t.Fatal("large schema hidden or retained beyond the text budget")
	}
	o.search.SetText("尾")
	o.filter(g, false)
	if !slices.Equal(o.display(), []int{len(cols) - 1}) || o.index.keys != nil {
		t.Fatal("text budget truncated search or kept the oversized strings")
	}
}

func TestScienceGridOverviewComposition(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.Chinese)
	g, o := &tab.grid, &tab.grid.overview
	tab.receiveCatalog(g.catalogRequest(), datasession.Response{OK: true, Schema: cols})
	d, err := app.NewDriver(gridCatalogPage(tab, true, 500, func(datasession.Request) { t.Fatal("typing requested another page") }), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	analysisClick(t, d, gridOverviewOrderLabel(g.language, gridOverviewName))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.searchColumns"))
	must(d.Compose("suifang"))
	if !o.search.GetEditor().CompositionActive() || len(o.display()) != len(cols) || o.query != "" {
		t.Fatal("uncommitted search changed the column list")
	}
	must(d.Type("随访"))
	if !slices.Equal(o.display(), []int{64}) || o.index == nil || o.index.keys == nil {
		t.Fatal("commit did not find the label at #65")
	}
	must(d.Key(gfx.KeyEscape, 0))
	if o.open || o.index != nil || o.shown != nil {
		t.Fatal("closed overview retained its text index")
	}
}

func wideOverviewColumns() []datasession.Column {
	cols := make([]datasession.Column, gridCatalogLimit)
	for i := range cols {
		j := (i * 2521) % len(cols)
		cols[i] = datasession.Column{Name: fmt.Sprintf("OBS_%04d_对照组_Study%04d_ID", j, j), Label: fmt.Sprintf("第%d名患者 / SCORE / 观察记录 — %d", j, j+1), Type: []string{"character", "numeric", "integer", "factor"}[i%4]}
	}
	return cols
}

func BenchmarkScienceGridOverviewWide(b *testing.B) {
	cols := wideOverviewColumns()
	for _, order := range []gridOverviewOrder{gridOverviewSchema, gridOverviewName, gridOverviewType} {
		b.Run(gridOverviewOrderLabel(i18n.English, order), func(b *testing.B) {
			g := &scienceGrid{page: &datasession.Table{Columns: cols[:30], TotalColumns: len(cols)}}
			g.active = 2
			g.catalog.columns = cols
			o := &g.overview
			o.order = order
			o.filter(g, true)
			b.ReportAllocs()
			for b.Loop() {
				for _, query := range []string{"s", "st", "stu", "stud", "study", "study1", "study10", "study107", "#3026", ""} {
					o.search.SetText(query)
					o.filter(g, false)
				}
			}
			if len(o.display()) != len(cols) {
				b.Fatal("missing fields after clearing query")
			}
		})
	}
}

// Exercise the actual Viva field, input routing, list and grid redraw. A
// common prefix matches every column, the most expensive case for a sort.
func BenchmarkScienceGridOverviewUI(b *testing.B) {
	cols := wideOverviewColumns()
	for _, order := range []gridOverviewOrder{gridOverviewSchema, gridOverviewName, gridOverviewType} {
		b.Run(gridOverviewOrderLabel(i18n.English, order), func(b *testing.B) {
			const shown = 30
			tab := &scienceTableTab{}
			page := &datasession.Table{Name: "wide", Total: 1, Columns: cols[:shown], TotalColumns: len(cols), Rows: [][]*string{make([]*string, shown)}}
			tab.receivePage(page, datasession.Request{Op: "table", Name: page.Name, ColumnLimit: shown})
			g := &tab.grid
			g.accept(tab.page, tab.request, i18n.English)
			g.catalog.columns, g.overview.order = cols, order
			d, err := app.NewDriver(gridCatalogPage(tab, false, 900, func(datasession.Request) { b.Fatal("search requested another page") }), nil)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(d.Close)
			for _, h := range d.Snapshot().Hits {
				if !h.IsLabel && h.Label == i18n.Shared(g.language, "desktop.science.grid.overview") {
					at := center(h.Bounds)
					if err := d.Click(at.X, at.Y); err != nil {
						b.Fatal(err)
					}
					break
				}
			}
			edit := func() {
				if err := d.Type("s"); err != nil {
					b.Fatal(err)
				}
				if g.overview.query != "s" || len(g.overview.display()) != len(cols) {
					b.Fatal("common prefix search lost columns")
				}
				if err := d.Key(gfx.KeyBackspace, 0); err != nil {
					b.Fatal(err)
				}
			}
			edit()
			b.ReportAllocs()
			for b.Loop() {
				edit()
			}
			if !g.overview.open || g.overview.query != "" || len(g.overview.display()) != len(cols) {
				b.Fatal("lost the catalog after clearing the search")
			}
		})
	}
}
