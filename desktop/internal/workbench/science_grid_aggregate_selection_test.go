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

func aggregateBarFixture(lang i18n.Language, sas bool) *analysisGrid {
	values := []string{"5", "2", "1", "1", "4", "0", "1"}
	rows := make([][]*string, len(values))
	for i, v := range values {
		rows[i] = []*string{new(strconv.Itoa(i)), new(v)}
	}
	page := gridQualityPage([]datasession.Column{{Name: "id", Type: "integer"}, {Name: "value", Type: "numeric"}}, rows)
	if sas {
		page.Columns[1].Length = 8
	}
	page.ColumnOffset, page.TotalColumns = 30, 32
	f := newAnalysisGrid(page, datasession.Request{Query: "East", ColumnOffset: 30}, lang, sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.toggleFrozenRow(2)
	g.startCells(0, 1, false)
	g.extendCells(5, 2)
	return f
}

func aggregateBarButton(lang i18n.Language, count int) string {
	return i18n.SharedFormat(lang, "desktop.science.grid.aggregate.selectBin", map[string]string{"count": strconv.Itoa(count)})
}

func TestScienceGridAggregateBarUI(t *testing.T) {
	for _, tc := range []struct {
		width    int
		lang     i18n.Language
		sas, key bool
	}{{160, i18n.English, false, false}, {320, i18n.Chinese, true, true}, {960, i18n.English, true, false}} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := aggregateBarFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			source, req := g.page, g.request
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 590}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.aggregate.open"))
			analysisClick(t, d, i18n.Shared(tc.lang, gridSelectionDistribution))
			chart := g.aggregate.chart
			checkSelectionBars(t, chart, "1", "2", "1", "0", "2")
			analysisClick(t, d, chart.list.Label(3))
			if !gridScrollHit(t, d, aggregateBarButton(tc.lang, 0)).Disabled {
				t.Fatal("empty bin offered a selection")
			}
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if !g.aggregate.open || g.selected.Len() != 6 {
				t.Fatal("empty bin changed selection")
			}
			analysisClick(t, d, chart.list.Label(1))
			hit := gridScrollHit(t, d, aggregateBarButton(tc.lang, 2))
			if hit.Disabled || hit.Hint == "" || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) || hit.Bounds.Bottom() > 590 || hit.Bounds.Height < 18 {
				t.Fatalf("missing select button: %+v", hit)
			}
			if tc.key {
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			} else {
				analysisClick(t, d, hit.Label)
			}
			text, err := g.selectionTSV()
			if g.aggregate.open || g.aggregate.chart != nil || err != nil || text != "1\n1" || !slices.Equal(g.selectedFields().rows, []int{2, 3}) || g.active != 2 || g.currentRow() != 2 || d.Snapshot().Focused != g.frozenCells.At(2) {
				t.Fatalf("wrong bar selection %v: %q (%v)", g.selectedFields().rows, text, err)
			}
			if len(f.sent) != 0 || source != g.page || !sameGridQuery(req, g.request) {
				t.Fatal("bar altered source query")
			}
		})
	}
}

func TestScienceGridAggregateBarBounds(t *testing.T) {
	f := aggregateBarFixture(i18n.English, false)
	g := &f.tab.grid
	s := &g.aggregate
	if !s.sync(g) {
		t.Fatal("no selection")
	}
	s.open, s.pane = true, gridSelectionBars
	chart := s.distributionChart()
	reject := func() {
		t.Helper()
		if g.selectAggregateBar(chart, 4) || !s.open || g.selected.Len() != 6 {
			t.Fatal("stale or invalid chart committed")
		}
	}
	g.selected.Remove(2)
	g.selected.Add(6)
	reject()
	g.selected.Remove(6)
	g.selected.Add(2)
	g.page.Stale = true
	reject()
	g.page.Stale = false
	chart.bins[4].count++
	reject()
	chart.bins[4].count--
	chart.bins[4].truncated = true
	reject()
	chart.bins[4].truncated = false
	g.keptColumns = []int{31}
	g.suppressedConstants = []int{32}
	if n := testing.AllocsPerRun(50, func() {
		if !g.canSelectAggregateBar(chart, 4) {
			t.Fatal("missing selection")
		}
	}); n != 0 {
		t.Fatalf("bar availability allocated %v", n)
	}
	if !g.selectAggregateBar(chart, 4) || !g.columnShown(2) || g.pendingColumn != 2 || !slices.Equal(g.selectedFields().rows, []int{0, 4}) {
		t.Fatal("lost upper endpoint or did not reveal hidden field")
	}
	pin := projectedPinGrid(i18n.English, false)
	g = &pin.tab.grid
	g.startCells(0, 3, false)
	s = &g.aggregate
	if !s.sync(g) {
		t.Fatal("missing pin")
	}
	s.open, s.pane = true, gridSelectionBars
	if !g.selectAggregateBar(s.distributionChart(), 0) || g.active != 3 || gridFieldNumber(g.page, g.active) != 34 || len(pin.sent) != 0 {
		t.Fatal("selected a different field instead of a projected pin")
	}
}

func TestScienceGridAggregateBarCategories(t *testing.T) {
	long := strings.Repeat("sample", 70)
	for _, sas := range []bool{false, true} {
		values := []*string{new(long + "A"), new(long + "B"), new(long + "B"), nil, new(""), new(" "), new("NA"), new("D"), new("E"), new("F"), new("G"), new(long + "B")}
		rows := make([][]*string, len(values))
		for i, v := range values {
			rows[i] = []*string{v}
		}
		g := gridQualityGrid(gridQualityPage([]datasession.Column{{Name: "site", Type: "character"}}, rows))
		g.startCells(0, 1, false)
		g.extendCells(len(values)-2, 1)
		s := &g.aggregate
		s.sas = sas
		if !s.sync(g) {
			t.Fatal("missing categories")
		}
		s.open, s.pane = true, gridSelectionBars
		chart := s.distributionChart()
		if chart.bins[4].others == 0 || g.selectAggregateBar(chart, 4) {
			t.Fatal("combined categories can be selected")
		}
		if !g.selectAggregateBar(chart, 0) || !slices.Equal(g.selectedFields().rows, []int{1, 2}) {
			t.Fatal("selected by display label or scanned outside range")
		}
	}
}

func TestScienceGridAggregateBarRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 selects from a histogram on an R grid")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `bar_cases <- data.frame(note=c("East", "East", NA_character_, "West", "East")); View(bar_cases)`})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.grid.page == nil || tab.grid.Len() != 5 {
		t.Fatalf("missing R table: %.170s", p.science.console)
	}
	g := &tab.grid
	source, req := g.page, g.request
	g.startCells(0, 1, false)
	g.extendCells(3, 1)
	h.frames()
	analysisClick(t, h.driver, h.shared("desktop.science.grid.aggregate.open"))
	analysisClick(t, h.driver, h.shared(gridSelectionDistribution))
	chart := g.aggregate.chart
	checkSelectionBars(t, chart, "2", "1")
	analysisClick(t, h.driver, chart.list.Label(0))
	analysisClick(t, h.driver, aggregateBarButton(g.language, 2))
	if !slices.Equal(g.selectedFields().rows, []int{0, 1}) || g.page != source || !sameGridQuery(req, g.request) || p.science.busy || h.driver.Snapshot().Focused != g.loadedRowFocus(0) {
		t.Fatal("frequency selection read or moved the R table")
	}
}
