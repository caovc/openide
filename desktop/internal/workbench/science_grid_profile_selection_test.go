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

func gridProfileRangeFixture(lang i18n.Language, sas, dark bool) *analysisGrid {
	columns := []datasession.Column{
		{Name: "region", Type: "character"}, {Name: "score", Type: "numeric"}, {Name: "score", Type: "integer"},
	}
	values := []*string{new("10"), new("20"), new("30"), nil, new("NaN"), new("Inf"), new("0"), new("50"), new("40"), new("-Inf"), new("20")}
	if sas {
		columns[0].Length = 8
		columns[1].Length, columns[1].Format = 8, "BEST12."
		columns[2] = datasession.Column{Name: "id", Type: "numeric", Length: 8}
		values[4], values[5], values[9] = nil, nil, nil
	}
	rows := make([][]*string, len(values))
	for r, v := range values {
		rows[r] = []*string{new("East"), v, new(strconv.Itoa(r + 1))}
	}
	page := gridQualityPage(columns, rows)
	page.ColumnOffset, page.TotalColumns, page.QueryVersion = 30, 33, 1
	f := newAnalysisGrid(page, datasession.Request{Query: "East", ColumnOffset: 30}, lang, dark)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.hideOtherColumns([]int{1, 3})
	g.toggleFrozenRow(0)
	g.startCells(6, 1, false)
	return f
}

func TestScienceGridProfileSelectRange(t *testing.T) {
	for _, tc := range []struct {
		width int
		lang  i18n.Language
		sas   bool
	}{
		{160, i18n.English, false},
		{230, i18n.Chinese, true},
		{320, i18n.English, true},
		{860, i18n.Chinese, false},
	} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := gridProfileRangeFixture(tc.lang, tc.sas, tc.width == 230)
			g := &f.tab.grid
			page := g.page
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 590}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			f.inspectColumn(t, d, "#32")
			p := g.overview.profile
			if p == nil || p.span == nil || p.absolute != 32 || p.valid != 7 || p.span.interval != "[0, 10)" {
				t.Fatal("wrong loaded profile")
			}
			if tc.width < 245 || tc.lang == i18n.English && tc.width < 360 {
				scope := i18n.Shared(tc.lang, "desktop.science.grid.profile.scopePicker")
				if hit := gridScrollHit(t, d, scope); hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) {
					t.Fatalf("scope picker outside grid: %v", hit.Bounds)
				}
			}
			dragProfileEdge(t, d, p, true, 3)
			dragProfileEdge(t, d, p, false, 1)
			if p.span.interval != "[10, 30)" || g.columnShown(2) || g.selected.Len() != 1 || !g.selected.Has(6) || g.active != 1 {
				t.Fatal("changing the range selected cells before confirmation")
			}
			label := gridProfileSelectLabel(g.language, 3)
			hit := gridScrollHit(t, d, label)
			if hit.Disabled || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) || hit.Bounds.Bottom() > 590 ||
				hit.Bounds.Height < 18 || !strings.Contains(hit.Hint, "32") {
				t.Fatalf("missing or clipped selection action: %+v", hit)
			}
			if tc.width == 860 {
				// From the low thumb, Tab moves to the high thumb and then
				// the explicit selection action.
				for range 2 {
					if err := d.Key(gfx.KeyTab, 0); err != nil {
						t.Fatal(err)
					}
					analysisPaint(t, d)
				}
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
			} else {
				analysisClick(t, d, label)
			}
			analysisPaint(t, d)
			rows := g.selectedFields().rows
			if g.overview.open || g.overview.profile != nil || g.active != 2 || g.currentRow() != 0 ||
				d.Snapshot().Focused != g.frozenCells.At(2) || !g.columnShown(2) || !slices.Equal(rows, []int{0, 1, 10}) {
				t.Fatalf("wrong selection %v at %d/%d, focus %v", rows, g.currentRow(), g.active, d.Snapshot().Focused)
			}
			text, err := g.selectionTSV()
			if err != nil || text != "10\n20\n20" || g.aggregate.values[metricSum] != "50" || g.aggregate.values[metricValid] != "3" {
				t.Fatalf("clipboard %q (%v), metrics %v", text, err, g.aggregate.values)
			}
			if g.page != page || g.open || g.request.Query != "East" || g.request.ColumnOffset != 30 || len(f.sent) != 0 {
				t.Fatal("selection changed the query or requested data")
			}
			checkSelectionBars(t, g.aggregate.distributionChart(), "1", "0", "0", "0", "2")
		})
	}
}

func TestScienceGridProfileSelectCategory(t *testing.T) {
	long := strings.Repeat("测量🌱", 600)
	left, right := long+"甲"+long, long+"乙"+long
	page := gridQualityPage([]datasession.Column{{Name: "site", Type: "character"}}, [][]*string{
		{&left}, {&right}, {&left}, {nil}, {&right}, {new("NA")}, {new("")}, {new(" ")}, {new("other")},
	})
	f := newAnalysisGrid(page, datasession.Request{}, i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "site")
	p := g.overview.profile
	if p == nil || p.span != nil || !p.shortened || p.bins[0].label != p.bins[1].label || p.bins[0].value == p.bins[1].value {
		t.Fatal("expected two distinct categories with the same shortened label")
	}
	if err := d.Key(gfx.KeyEnd, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if _, ok := g.loadedProfileSelection(); ok {
		t.Fatal("combined categories offered as one value")
	}
	for _, key := range []gfx.Key{gfx.KeyHome, gfx.KeyDown} {
		if err := d.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	analysisClick(t, d, gridProfileSelectLabel(g.language, 2))
	if text, err := g.selectionTSV(); err != nil || text != right+"\n"+right || !slices.Equal(g.selectedFields().rows, []int{1, 4}) || len(f.sent) != 0 {
		t.Fatalf("category selection used its display prefix: %v, %v", g.selectedFields().rows, err)
	}
}

func TestScienceGridProfileSelectBounds(t *testing.T) {
	f := gridProfileRangeFixture(i18n.English, false, false)
	g := &f.tab.grid
	g.overview.open = true
	g.overview.showProfile(g, 1)
	p := g.overview.profile
	p.syncProfileRange(g.language)
	p.setProfileRange(3, 5, g.language)
	original := p.distributionChart(g.language)
	if p.distributionChart(g.language) != original || p.distributionChart(i18n.Chinese).title == original.title {
		t.Fatal("did not reuse the same presentation or refresh the language")
	}
	reject := func() {
		t.Helper()
		if g.selectLoadedProfile() || g.overview.profile != p || g.selected.Len() != 1 || !g.selected.Has(6) || g.columnShown(2) {
			t.Fatal("invalid local selection changed the table")
		}
	}
	page := g.page
	other := *page
	g.page = &other
	reject()
	g.page = page
	g.page.Stale = true
	reject()
	g.page.Stale = false
	p.scope = gridProfileScopeMatches
	reject()
	p.scope = gridProfileScopeLoaded
	p.remote = &p.matched
	reject()
	p.remote = nil
	p.bins[3].truncated = true
	reject()
	p.bins[3].truncated = false
	p.bins[3].count++
	reject()
	p.bins[3].count--
	if !g.selectLoadedProfile() || !slices.Equal(g.selectedFields().rows, []int{2, 7, 8}) {
		t.Fatal("last bin lost its inclusive upper endpoint")
	}
}

func TestScienceGridProfileSelectSpecialValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		col    datasession.Column
		sas    bool
		values []*string
		rows   []int
	}{
		{"constant integer64", datasession.Column{Type: "integer64"}, false, []*string{new("4"), nil, new("9007199254740992"), new("4")}, []int{0, 3}},
		{"R empty", datasession.Column{Type: "character"}, false, []*string{new(""), new(" "), nil, new(""), new("NA")}, []int{0, 3}},
		{"R Date", datasession.Column{Type: "Date", Storage: "double"}, false, []*string{new("2024-03-01"), new("2024-02-29"), nil, new("2024-02-29")}, []int{1, 3}},
		{"SAS date", datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, true, []*string{new("730"), new("731"), new("730"), nil}, []int{0, 2}},
		{"SAS fallback", datasession.Column{Type: "character"}, true, []*string{new(" "), new("NA"), new(""), nil, new("NA"), new("  ")}, []int{1, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.col.Name = "v"
			rows := make([][]*string, len(tc.values))
			for i, v := range tc.values {
				rows[i] = []*string{v}
			}
			page := gridQualityPage([]datasession.Column{tc.col}, rows)
			f := newAnalysisGrid(page, datasession.Request{}, i18n.English, false)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			d := f.driver(t)
			f.inspectColumn(t, d, "v")
			analysisClick(t, d, gridProfileSelectLabel(g.language, len(tc.rows)))
			if got := g.selectedFields().rows; !slices.Equal(got, tc.rows) || g.aggregate.values[metricValid] != "2" || len(f.sent) != 0 {
				t.Fatalf("wrong rows %v or denominator %v", got, g.aggregate.values)
			}
		})
	}
}

func TestScienceGridProfileSelectScopePicker(t *testing.T) {
	t.Run("R", func(t *testing.T) { checkGridProfileScopePicker(t, false) })
	t.Run("SAS", func(t *testing.T) { checkGridProfileScopePicker(t, true) })
}

func checkGridProfileScopePicker(t *testing.T, sas bool) {
	page, req := scoreTable(nil, 0, 0, nil)
	if sas {
		page.Columns[0].Type, page.Columns[0].Length = "character", 8
		page.Columns[1].Length = 8
	}
	f := newAnalysisGrid(page, req, i18n.English, false)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 230, Height: 548}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	f.inspectColumn(t, d, "score")
	g := &f.tab.grid
	picker := i18n.Shared(g.language, "desktop.science.grid.profile.scopePicker")
	wantReads := 0
	for _, scope := range []gridProfileScope{gridProfileScopeMatches, gridProfileScopeSource, gridProfileScopeLoaded} {
		analysisClick(t, d, picker)
		analysisClick(t, d, gridProfileScopeLabel(g.language, scope))
		// R computes explicit whole-column summaries from stored values.
		// Unfiltered matches and source share that one read. SAS has all rows here.
		if !sas && scope == gridProfileScopeMatches {
			wantReads = 1
			if len(f.sent) != 1 || f.sent[0].Op != "columnProfile" || f.sent[0].ProfileColumn != 2 || len(f.sent[0].Filters) != 0 {
				t.Fatalf("unexpected whole-column requests: %+v", f.sent)
			}
			f.reply(t, d, strings.Replace(analysisScoreReply, `"outsideRows":[19]`, `"outsideRows":[8]`, 1))
		}
		p := g.overview.profile
		if p == nil {
			t.Fatalf("picker dismissed the profile for scope %d", scope)
		}
		if p.scope != scope || p.loading || p.rows != 8 || p.valid != 8 || len(f.sent) != wantReads {
			t.Fatalf("wanted scope %d, got %d, loading=%v, rows=%d, valid=%d, reads=%d", scope, p.scope, p.loading, p.rows, p.valid, len(f.sent))
		}
		if _, ok := g.loadedProfileSelection(); ok != (scope == gridProfileScopeLoaded) {
			t.Fatal("a matching or source summary offered a local selection")
		}
	}
	p := g.overview.profile
	dragProfileEdge(t, d, p, true, 3)
	dragProfileEdge(t, d, p, false, 1)
	if hit := gridScrollHit(t, d, gridProfileSelectLabel(g.language, 0)); !hit.Disabled || g.selectLoadedProfile() || g.selected.Len() != 0 {
		t.Fatal("empty bins offered a selection")
	}
}

func TestScienceGridProfileSelectRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises loaded bin selection in a real Ark tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "bin_set <- data.frame(id=1:120, score=rep(c(0,10,20,30,40,50,NA,NaN,Inf,20),12))"})
	send(datasession.Request{Op: "table", Name: "bin_set", SortColumn: 1, Descending: true, Limit: 10, ColumnLimit: 2})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 10 || tab.page.Total != 120 {
		t.Fatal("expected ten of 120 sorted rows")
	}
	g, page := &tab.grid, tab.page
	h.clickLabeled(h.shared("desktop.science.grid.overview"))
	h.typeText("score")
	h.clickLabeled(h.shared("desktop.science.grid.profile.open"))
	h.settleChain()
	view := g.overview.profile
	if view == nil || view.span == nil || view.valid != 7 || view.missing != 2 || view.excluded != 1 || view.scope != gridProfileScopeLoaded {
		t.Fatal("incorrect loaded score counts")
	}
	dragProfileEdge(t, h.driver, view, true, 3)
	dragProfileEdge(t, h.driver, view, false, 1)
	if view.span.interval != "[10, 30)" || p.science.busy || g.selected.Len() != 0 {
		t.Fatal("range gesture submitted a query or changed the selection")
	}
	h.clickLabeled(gridProfileSelectLabel(g.language, 3))
	h.settleChain()
	rows := g.selectedFields().rows
	if p.science.busy || g.page != page || g.open || g.overview.open || !slices.Equal(rows, []int{0, 7, 8}) ||
		g.request.SortColumn != 1 || !g.request.Descending || len(g.request.Filters) != 0 {
		t.Fatalf("selection escaped the loaded window: rows %v, query %+v", rows, g.request)
	}
	if text, err := g.selectionTSV(); err != nil || text != "20\n20\n10" || g.aggregate.values[metricSum] != "50" {
		t.Fatalf("selection and summary disagree: %q (%v), %v", text, err, g.aggregate.values)
	}
}

func BenchmarkScienceGridProfileSelectLoaded(b *testing.B) {
	columns := make([]datasession.Column, 30)
	for i := range columns {
		columns[i] = datasession.Column{Name: "score" + strconv.Itoa(i), Type: "numeric"}
	}
	rows := make([][]*string, 1500)
	for i := range rows {
		rows[i] = make([]*string, len(columns))
		rows[i][7] = new(strconv.Itoa(i % 11))
	}
	g := gridQualityGrid(gridQualityPage(columns, rows))
	g.overview.open = true
	g.overview.showProfile(g, 7)
	p := g.overview.profile
	p.syncProfileRange(g.language)
	p.setProfileRange(0, 5, g.language)
	for _, refresh := range []bool{true, false} {
		name := "cached"
		if refresh {
			name = "build"
		}
		b.Run(name, func(b *testing.B) {
			p.distributionChart(g.language)
			b.ReportAllocs()
			for b.Loop() {
				if refresh {
					p.chart = nil
				}
				if len(p.distributionChart(g.language).items) != 5 {
					b.Fatal("missing chart")
				}
			}
		})
	}
	b.Run("commit", func(b *testing.B) {
		g.overview.open, g.overview.profile = true, p
		if !g.selectLoadedProfile() || g.selected.Len() != len(rows) {
			b.Fatal("wrong initial selection")
		}
		b.ReportAllocs()
		for b.Loop() {
			g.overview.open, g.overview.profile = true, p
			if !g.selectLoadedProfile() || g.selected.Len() != len(rows) {
				b.Fatal("lost loaded rows")
			}
		}
	})
}
