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

const (
	gridSelectionMetrics      = "desktop.science.grid.aggregate.metrics"
	gridSelectionDistribution = "desktop.science.grid.aggregate.distribution"
)

func checkSelectionBars(t *testing.T, d *gridAggregateChart, counts ...string) {
	t.Helper()
	if d == nil || len(d.items) != len(counts) {
		t.Fatalf("distribution %+v, want counts %v", d, counts)
	}
	for i, count := range counts {
		if d.items[i].count != count || d.items[i].percent == "" || d.list.Label(i) != d.items[i].description {
			t.Fatalf("bar %d: %+v, want count %s", i, d.items[i], count)
		}
	}
}

func TestScienceGridAggregateDistributionSelection(t *testing.T) {
	page := gridAggregateFixture()
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	g.startCells(0, 3, false)
	g.extendCells(3, 3)
	s := &g.aggregate
	if !s.sync(g) || s.chart != nil {
		t.Fatal("the default status built an unopened distribution")
	}
	d := s.distributionChart()
	checkSelectionBars(t, d, "1", "1", "0", "1", "1")
	if d.items[0].percent != "25%" || d.items[2].fraction != 0 || !strings.HasSuffix(d.items[4].name, "4]") || !strings.Contains(d.title, "n = 4") {
		t.Fatalf("wrong scope, endpoints or denominator: %+v", d)
	}
	if n := testing.AllocsPerRun(50, func() { s.sync(g); s.distributionChart() }); n != 0 {
		t.Fatalf("unchanged histogram allocates %.1f objects per frame", n)
	}
	// Same selection size, with a distant record replacing row 2.
	g.selected.Remove(1)
	g.selected.Add(7)
	if !s.sync(g) || s.chart != nil {
		t.Fatal("disjoint selection reused a stale chart")
	}
	d = s.distributionChart()
	checkSelectionBars(t, d, "3", "0", "0", "0", "1")
	if !strings.HasSuffix(d.items[4].name, "100]") || d.items[0].percent != "75%" {
		t.Fatal("disjoint selection omitted the last record")
	}
	g.selected.Clear()
	if s.sync(g) || s.chart != nil || s.page != nil {
		t.Fatal("dropped selection retained its distribution")
	}
	f := projectedPinGrid(i18n.English, false)
	g = &f.tab.grid
	g.startCells(0, 3, false)
	if !g.aggregate.sync(g) || gridFieldNumber(g.page, g.aggregate.column) != 34 {
		t.Fatal("missing off-window reference")
	}
	d = g.aggregate.distributionChart()
	checkSelectionBars(t, d, "1")
	if d.items[0].name != strconv.Quote("confirmed") || len(f.sent) != 0 {
		t.Fatal("the chart read another column or made a session request")
	}
}

func TestScienceGridAggregateDistributionValues(t *testing.T) {
	for _, tc := range []struct {
		name      string
		column    datasession.Column
		values    []*string
		sas       bool
		breakdown string
		bars      []string
		labels    []string
	}{
		{"R text", datasession.Column{Type: "character"}, []*string{nil, new(""), new(" "), new("NA"), new("NaN"), new("")}, false,
			"Valid 5 · Missing 1 · Excluded 0", []string{"2", "1", "1", "1"}, []string{`""`, `" "`, `"NA"`, `"NaN"`}},
		{"SAS text", datasession.Column{Type: "character"}, []*string{nil, new(""), new(" "), new("NA"), new("\t")}, true,
			"Valid 2 · Missing 3 · Excluded 0", []string{"1", "1"}, []string{`"NA"`, `"\t"`}},
		{"numeric", datasession.Column{Type: "numeric"}, []*string{nil, new("NaN"), new("Inf"), new("-Inf"), new("4"), new("4")}, false,
			"Valid 2 · Missing 2 · Excluded 2", []string{"2"}, []string{"4"}},
		{"integer64", datasession.Column{Type: "integer64"}, []*string{new("9007199254740993"), new("42")}, false,
			"Valid 2 · Missing 0 · Excluded 0", []string{"1", "1"}, []string{"9007199254740993", "42"}},
		{"malformed integer64", datasession.Column{Type: "integer64"}, []*string{new("9007199254740993"), new("1e3"), nil}, false,
			"Valid 1 · Missing 1 · Excluded 1", []string{"1"}, []string{"9007199254740993"}},
		{"factor", datasession.Column{Type: "factor"}, []*string{new("B"), new("A"), new("C"), new("D"), new("E"), new("F"), new("A")}, false,
			"Valid 7 · Missing 0 · Excluded 0", []string{"2", "1", "1", "1", "2"}, []string{`"A"`, `"B"`, `"C"`, `"D"`, "Other (2)"}},
		{"none", datasession.Column{Type: "numeric"}, []*string{nil, new("NaN"), new("Inf")}, false,
			"Valid 0 · Missing 2 · Excluded 1", nil, nil},
		{"nested", datasession.Column{Type: "list", Nested: true}, []*string{new("list")}, false, "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &datasession.Table{Columns: []datasession.Column{tc.column}, TotalColumns: 1, Total: len(tc.values)}
			for _, v := range tc.values {
				page.Rows = append(page.Rows, []*string{v})
			}
			g := &scienceGrid{}
			g.accept(page, datasession.Request{}, i18n.English)
			g.selectPage()
			s := &g.aggregate
			s.sas = tc.sas
			if !s.sync(g) {
				t.Fatal("missing statistics")
			}
			d := s.distributionChart()
			checkSelectionBars(t, d, tc.bars...)
			if d.breakdown != tc.breakdown || len(d.items) == 0 && (d.title != "" || d.note == "") {
				t.Fatalf("unexplained or inconsistent totals: %+v", d)
			}
			for i, label := range tc.labels {
				if d.items[i].name != label {
					t.Fatalf("bar %d named %q, want %q", i, d.items[i].name, label)
				}
			}
		})
	}
}

func TestScienceGridAggregateDistributionIncomplete(t *testing.T) {
	page := gridAggregateFixture()
	page.Rows[2] = page.Rows[2][:1]
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	g.startCells(0, 3, false)
	g.extendCells(3, 3)
	if !g.aggregate.sync(g) {
		t.Fatal("missing selection")
	}
	d := g.aggregate.distributionChart()
	if d.note != i18n.Shared(g.language, "desktop.science.grid.profile.incomplete") || d.breakdown != "" || len(d.items) != 0 {
		t.Fatal("an unavailable cell was treated as missing or included in a partial histogram")
	}
}

func TestScienceGridAggregateDistributionLongValues(t *testing.T) {
	prefix := strings.Repeat("地🌱", 120)
	page := &datasession.Table{Columns: []datasession.Column{{Name: "label", Type: "character"}}, TotalColumns: 1, Total: 3,
		Rows: [][]*string{{new(prefix + "A")}, {new(prefix + "B")}, {new(prefix + "B")}}}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	g.selectPage()
	s := &g.aggregate
	if !s.sync(g) {
		t.Fatal("missing selection")
	}
	d := s.distributionChart()
	checkSelectionBars(t, d, "2", "1")
	if !strings.HasSuffix(d.items[0].name, `B"`) || !strings.HasSuffix(d.items[1].name, `A"`) ||
		d.note != i18n.Shared(g.language, "desktop.science.grid.profile.shortened") || strings.Contains(d.list.Label(0), prefix) {
		t.Fatal("the chart grouped clipped strings or retained a long cell")
	}
}

func TestScienceGridAggregateDistributionUI(t *testing.T) {
	for _, width := range []int{230, 320, 960} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			lang := i18n.English
			if width == 320 {
				lang = i18n.Chinese
			}
			f := newAnalysisGrid(gridAggregateFixture(), datasession.Request{}, lang, width < 400)
			f.app.project.science.provider = &integrations.SAS
			g := &f.tab.grid
			g.startCells(0, 4, false)
			g.extendCells(3, 3)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 560}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			label := func(id string) string { return i18n.Shared(lang, id) }
			click := func(id string) { t.Helper(); analysisClick(t, d, label(id)) }
			key := func(k gfx.Key) {
				t.Helper()
				if err := d.Key(k, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			click("desktop.science.grid.aggregate.open")
			s := &g.aggregate
			if !s.open || s.pane != gridSelectionSummary || s.chart != nil {
				t.Fatal("unexpected initial chart")
			}
			tab := gridScrollHit(t, d, label(gridSelectionDistribution))
			if tab.Role != gfx.RoleTab || tab.Bounds.Width < 28 || tab.Bounds.X < 0 || tab.Bounds.Right() > float32(width) {
				t.Fatalf("distribution tab clipped at %d: %+v", width, tab)
			}
			click(gridSelectionDistribution)
			checkSelectionBars(t, s.chart, "1", "1", "0", "1", "1")
			key(gfx.KeyLeft)
			if s.pane != gridSelectionSummary || s.chart != nil || !gridScrollHit(t, d, label(gridSelectionMetrics)).Selected {
				t.Fatal("keyboard did not return to metrics or clear the chart")
			}
			key(gfx.KeyRight)
			checkSelectionBars(t, s.chart, "1", "1", "0", "1", "1")
			for _, item := range s.chart.items {
				hit := gridScrollHit(t, d, item.description)
				if hit.Role != gfx.RoleOption || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(width) {
					t.Fatalf("missing or clipped accessible bar at %d: %+v", width, hit)
				}
			}
			analysisClick(t, d, s.chart.list.Label(0))
			key(gfx.KeyDown)
			if s.chart.list.Selected() != 1 || g.active != 3 || g.selected.Len() != 4 {
				t.Fatal("arrow key moved the table instead of the chart")
			}
			click("desktop.science.grid.aggregate.next")
			checkSelectionBars(t, s.chart, "1")
			if s.column != 4 || s.values[metricMissing] != "3" || s.chart.items[0].name != `"NA"` || s.chart.items[0].percent != "100%" {
				t.Fatal("SAS blank cells entered the frequency denominator")
			}
			key(gfx.KeyEscape)
			if s.open || s.chart != nil || s.pane != gridSelectionSummary || g.selected.Len() != 4 || g.active != 3 || len(f.sent) != 0 {
				t.Fatal("closing the distribution changed the selection or retained the chart")
			}
		})
	}
}

func TestScienceGridAggregateDistributionRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 opens the selection distribution on a real R table")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `selected <- data.frame(score=c(1,2,3,4,999), note=c(NA_character_, "NA", "", " ", "outside")); View(selected)`})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.grid.page == nil || tab.grid.Len() != 5 {
		t.Fatalf("missing R page: %.240s", p.science.console)
	}
	g := &tab.grid
	original, req := g.page, g.request
	from, ok := g.cellRect(0, 2)
	to, shown := g.cellRect(3, 1)
	if !ok || !shown {
		t.Fatal("drag endpoints were not visible")
	}
	start, end := center(from), center(to)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(h.driver.Press(start.X, start.Y, gfx.PointerButtonPrimary))
	must(h.driver.Move(end.X, end.Y))
	must(h.driver.Release(end.X, end.Y, gfx.PointerButtonPrimary))
	h.frames()
	click := func(id string) { t.Helper(); h.sendNamed(h.shared(id)); h.frames() }
	click("desktop.science.grid.aggregate.open")
	click(gridSelectionDistribution)
	s := &g.aggregate
	checkSelectionBars(t, s.chart, "1", "1", "0", "1", "1")
	if s.column != 1 || s.values[metricMax] != "4" || !slices.Equal(s.rows, []int{0, 1, 2, 3}) {
		t.Fatal("R histogram included an unselected outlier")
	}
	click("desktop.science.grid.aggregate.next")
	checkSelectionBars(t, s.chart, "1", "1", "1")
	if s.values[metricMissing] != "1" || s.values[metricValid] != "3" || s.chart.items[0].name != `"NA"` || s.chart.items[1].name != `""` || s.chart.items[2].name != `" "` {
		t.Fatal("literal NA, empty and blank were not separate R values")
	}
	must(h.driver.Key(gfx.KeyEscape, 0))
	h.frames()
	if s.open || s.chart != nil || g.page != original || g.selected.Len() != 4 || g.active != 1 || p.science.busy || !sameGridQuery(req, g.request) {
		t.Fatal("chart navigation changed the R query or reloaded the table")
	}
}

func BenchmarkScienceGridAggregateDistribution(b *testing.B) {
	for _, kind := range []string{"numeric", "character"} {
		page := &datasession.Table{Total: 1500, TotalColumns: 1, Columns: []datasession.Column{{Name: "id", Type: kind}}}
		for i := range page.Total {
			page.Rows = append(page.Rows, []*string{new(strconv.Itoa(i))})
		}
		g := &scienceGrid{}
		g.accept(page, datasession.Request{}, i18n.English)
		g.selectPage()
		s := &g.aggregate
		if !s.sync(g) || len(s.rows) != page.Total {
			b.Fatal("incomplete selection")
		}
		for _, cached := range []bool{false, true} {
			b.Run(kind+"/cached-"+strconv.FormatBool(cached), func(b *testing.B) {
				s.distributionChart()
				b.ReportAllocs()
				for b.Loop() {
					if !cached {
						s.chart = nil
					}
					if !s.sync(g) || len(s.distributionChart().items) != gridProfileBars {
						b.Fatal("incomplete chart")
					}
				}
			})
		}
	}
}
