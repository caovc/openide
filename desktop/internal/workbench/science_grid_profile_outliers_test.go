package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridOutlierFixture(lang i18n.Language, sas bool) *analysisGrid {
	page := gridQualityPage([]datasession.Column{
		{Name: "id", Type: "integer"}, {Name: "score", Type: "numeric"}, {Name: "site", Type: "character"},
	}, nil)
	for i := range 24 {
		score := new("4")
		switch i {
		case 0:
			score = nil
		case 1, 23:
			score = new("100")
		case 7, 13:
			if sas {
				score = nil
			} else if i == 7 {
				score = new("Inf")
			} else {
				score = new("NaN")
			}
		case 9:
			score = new("-100")
		case 18:
			score = new("0")
		}
		page.Rows = append(page.Rows, []*string{new(strconv.Itoa(24 - i)), score, new("North")})
	}
	page.Total, page.SourceTotal, page.ColumnOffset, page.TotalColumns = 24, new(24), 30, 33
	if sas {
		page.Columns[1].Length = 8
	}
	f := newAnalysisGrid(page, datasession.Request{ColumnOffset: 30, SortColumn: 31, Descending: true}, lang, sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.hideOtherColumns([]int{1, 3})
	g.toggleFrozenRow(1)
	g.startCells(6, 1, false)
	return f
}

func checkLoadedOutliers(t *testing.T, g *scienceGrid) {
	t.Helper()
	if g.overview.open || g.overview.profile != nil || g.currentRow() != 1 || g.active != 2 || !g.columnShown(2) ||
		!slices.Equal(g.selectedFields().rows, []int{1, 9, 18, 23}) || g.aggregate.values[metricSum] != "100" {
		t.Fatalf("wrong outlier selection %v at %d/%d", g.selectedFields().rows, g.currentRow(), g.active)
	}
	if text, err := g.selectionTSV(); err != nil || text != "100\n-100\n0\n100" {
		t.Fatalf("outliers copied as %q (%v)", text, err)
	}
}

func TestScienceGridProfileOutliers(t *testing.T) {
	for _, tc := range []struct {
		width int
		lang  i18n.Language
		sas   bool
	}{{160, i18n.English, false}, {230, i18n.Chinese, true}, {320, i18n.English, true}, {860, i18n.Chinese, false}} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := gridOutlierFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			page := g.page
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 900}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			f.inspectColumn(t, d, "#32")
			p := g.overview.profile
			if p == nil || p.lowerFence != 4 || p.upperFence != 4 || p.outsidePreview != "100, -100, 0, …" || g.loadedOutlierCount() != 4 || g.columnShown(2) || g.active != 1 {
				t.Fatal("expected four outliers and three examples before revealing the field")
			}
			label := gridSelectOutliersLabel(tc.lang, 4)
			hit := gridScrollHit(t, d, label)
			if hit.Disabled || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) || hit.Bounds.Height < 18 || hit.Bounds.Bottom() > 900 || !strings.Contains(hit.Hint, "32") {
				t.Fatalf("inaccessible outlier action: %+v", hit)
			}
			if tc.width == 860 {
				if err := d.Key(gfx.KeyTab, ui.Shift); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if d.Snapshot().Focused != hit.ID {
					t.Fatal("outliers unreachable from the chart")
				}
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
			} else {
				analysisClick(t, d, label)
			}
			analysisPaint(t, d)
			checkLoadedOutliers(t, g)
			if d.Snapshot().Focused != g.frozenCells.At(2) || g.page != page || len(f.sent) != 0 || g.request.SortColumn != 31 || !g.request.Descending {
				t.Fatal("selection changed page, sort, or frozen target")
			}
		})
	}
}

func TestScienceGridProfileOutliersStale(t *testing.T) {
	f := gridOutlierFixture(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	g.overview.open = true
	g.overview.showProfile(g, 1)
	p := g.overview.profile
	reject := func() {
		t.Helper()
		if g.selectLoadedOutliers() || !g.overview.open || g.columnShown(2) || g.currentRow() != 6 || g.active != 1 {
			t.Fatal("invalid mask or scope changed the selection")
		}
	}
	page := g.page
	other := *page
	g.page = &other
	reject()
	g.page = page
	p.scope = gridProfileScopeSource
	reject()
	p.scope = gridProfileScopeLoaded
	p.remote = &p.matched
	reject()
	p.remote = nil
	p.marked[9] = false
	reject()
	p.marked[9] = true
	p.outside[2] = "100"
	reject()
	p.outside[2] = "0"
	if !g.selectLoadedOutliers() {
		t.Fatal("valid mask rejected")
	}
	analysisPaint(t, d)
	checkLoadedOutliers(t, g)
}

func TestScienceGridProfileOutlierPreview(t *testing.T) {
	long := strings.Repeat("0", 110) + "123"
	p := &gridColumnProfile{outside: []string{long, long, long, long}}
	if got := p.outsideLabel(); got != strings.Repeat(strings.Repeat("0", 24)+"…, ", 3)+"…" || p.outside[3] != long {
		t.Fatal("outlier preview lost its bound or changed the original value")
	}
}

func BenchmarkScienceGridProfileOutlierSummary(b *testing.B) {
	rows := make([][]*string, 1500)
	for r := range rows {
		value := "4"
		if r%5 == 0 {
			value = strconv.Itoa(10000+r) + ".123456789"
		}
		rows[r] = []*string{&value}
	}
	page := gridQualityPage([]datasession.Column{{Name: "score", Type: "numeric"}}, rows)
	p := profileGridColumn(page, 0, gridProfileNumbers)
	if len(p.outside) != 300 {
		b.Fatalf("expected 300 outliers, got %d", len(p.outside))
	}
	count := strconv.Itoa(len(p.outside))
	for _, all := range []bool{true, false} {
		name := "preview"
		if all {
			name = "all-values"
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				values := p.outsidePreview
				if all {
					values = strings.Join(p.outside, ", ")
				}
				label := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.outside", map[string]string{"count": count, "values": values})
				if len(label) < len(values) {
					b.Fatal("missing examples")
				}
			}
		})
	}
}

func TestScienceGridProfileOutliersRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises profile outliers in a real Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "fence_set <- data.frame(id=24:1, score=c(NA,100,rep(4,5),Inf,4,-100,rep(4,3),NaN,rep(4,4),0,rep(4,4),100))"})
	send(datasession.Request{Op: "table", Name: "fence_set", SortColumn: 1, Descending: true, Limit: 100, ColumnLimit: 2})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 24 {
		t.Fatal("missing sorted page")
	}
	g, page := &tab.grid, tab.page
	profileHeaderMenu(t, h.driver, g, 2)
	h.clickLabeled(h.shared("desktop.science.grid.analysis.summary"))
	h.settleChain()
	if view := g.overview.profile; view == nil || view.valid != 21 || view.missing != 2 || view.excluded != 1 || g.loadedOutlierCount() != 4 {
		t.Fatal("wrong counts from loaded R cells")
	}
	h.clickLabeled(gridSelectOutliersLabel(g.language, 4))
	h.settleChain()
	checkLoadedOutliers(t, g)
	if p.science.busy || g.page != page || g.request.SortColumn != 1 || !g.request.Descending || g.open {
		t.Fatal("outlier selection changed the query or page")
	}
}
