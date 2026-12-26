package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func gridOverviewMissingFixture(lang i18n.Language, sas bool) *analysisGrid {
	one, blank, pad, nan := "1", "", "   ", "NaN"
	page := gridQualityPage([]datasession.Column{
		{Name: "id", Type: "integer"}, {Name: "score", Type: "numeric", Storage: "double", Label: "Baseline", Ambiguous: true},
		{Name: "note", Type: "character"}, {Name: "score", Type: "numeric", Label: "Day 7", Ambiguous: true},
		{Name: "detail", Type: "list", Nested: true}, {Name: "partial", Type: "character"},
	}, [][]*string{
		{&one, &nan, &blank, nil, nil, &one},
		{&one, nil, &pad, &one, nil, &one},
		{&one, &one, nil, &one, nil, &one},
		{&one, &one, &nan, &one, nil},
	})
	page.Total = 26
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 4}, lang, sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	return f
}

func TestScienceGridOverviewMissing(t *testing.T) {
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		want := []int{1, 2, 3, 0, 4, 5}
		if sas {
			lang = i18n.Chinese
			want = []int{2, 1, 3, 0, 4, 5}
		}
		f := gridOverviewMissingFixture(lang, sas)
		g := &f.tab.grid
		g.startCells(2, 1, false)
		d := f.driver(t)
		o := &g.overview
		analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.overview"))
		if o.rates != nil {
			t.Fatal("ordinary overview scanned cells")
		}
		if gridOverviewOrderLabel(lang, gridOverviewMissing) == i18n.Shared(lang, "desktop.science.grid.quality.open") {
			t.Fatal("sort control shares the quality panel's accessible name")
		}
		analysisClick(t, d, gridOverviewOrderLabel(lang, gridOverviewMissing))
		r := o.rates
		if !r.current(g) || !slices.Equal(o.display(), want) || !slices.IsSorted(o.matches) || o.fields.Selected() != 3 || g.active != 1 {
			t.Fatalf("wrong order or cursor: sas=%v order=%v selected=%d", sas, o.display(), o.fields.Selected())
		}
		share := "2/4"
		if sas {
			share = "3/4"
		}
		if !strings.Contains(o.fields.Label(0), share) || r.rate(4).percent != "" || r.rate(5).percent != "" || r.rate(0).percent != "0%" {
			t.Fatalf("wrong labels for loaded rows: %q", o.fields.Label(0))
		}
		analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.searchColumns"))
		if err := d.Type("score"); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if r != o.rates || !slices.Equal(o.display(), []int{1, 3}) {
			t.Fatal("search rescanned rows or lost a duplicate")
		}
		if err := d.Key(gfx.KeyDown, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if o.fields.Selected() != 1 {
			t.Fatal("keyboard did not select the second matching score")
		}
		analysisClick(t, d, gridOverviewOrderLabel(lang, gridOverviewName))
		if o.rates != nil || o.display()[o.fields.Selected()] != 3 {
			t.Fatal("changing order changed the selected field")
		}
		analysisClick(t, d, gridOverviewOrderLabel(lang, gridOverviewMissing))
		if err := d.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if o.open || o.rates != nil || o.order != gridOverviewSchema || len(f.sent) != 0 || g.active != 1 || g.currentRow() != 2 {
			t.Fatal("closed sort retained a page, sent a request or changed the grid cursor")
		}
	}
}

func TestScienceGridOverviewMissingCatalog(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	g := &tab.grid
	o := &g.overview
	g.page.ColumnOffset = 62
	g.page.Columns = cols[62:]
	g.page.Rows = [][]*string{{new("1"), new("2"), nil}, {nil, new("3"), nil}}
	o.filter(g, true)
	o.setOrder(g, gridOverviewMissing)
	local := o.rates
	if !slices.Equal(o.display(), []int{2, 0, 1}) {
		t.Fatal("wrong window order")
	}
	g.catalog.columns = cols
	o.matches = nil
	o.filter(g, false)
	if o.rates == local || !slices.Equal(o.display()[:4], []int{64, 62, 63, 0}) || o.rates.rate(1).percent != "" {
		t.Fatal("catalog assigned loaded percentages to unmeasured columns")
	}
	o.search.SetText("score")
	o.filter(g, false)
	if !slices.Equal(o.display(), []int{64, 1}) {
		t.Fatal("an unrated duplicate came first")
	}
	o.search.SetText("#2")
	o.filter(g, false)
	if !slices.Equal(o.display(), []int{1}) {
		t.Fatal("ordinal search followed the display order")
	}
	o.search.SetText("")
	o.filter(g, false)
	before := o.rates
	next := *g.page
	next.Rows = [][]*string{{new("1"), nil, new("2")}}
	g.page = &next
	o.filter(g, false)
	if o.rates == before || o.display()[0] != 63 {
		t.Fatal("page replacement reused stale rates")
	}
	g.stale = true
	o.filter(g, false)
	if o.rates != nil || o.order != gridOverviewSchema || !slices.IsSorted(o.display()) {
		t.Fatal("stale table still shows percentages")
	}
}

func BenchmarkScienceGridOverviewMissing(b *testing.B) {
	f := gridPreviewFixture(1500, 30, i18n.English, false)
	g := &f.tab.grid
	o := &g.overview
	o.filter(g, true)
	b.Run("open", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			o.setOrder(g, gridOverviewMissing)
			o.setOrder(g, gridOverviewSchema)
		}
	})
	o.setOrder(g, gridOverviewMissing)
	b.Run("search", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			o.search.SetText("v")
			o.filter(g, false)
			o.search.SetText("")
			o.filter(g, false)
		}
	})
}
