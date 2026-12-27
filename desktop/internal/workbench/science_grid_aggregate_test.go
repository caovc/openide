package workbench

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// First four scores and notes reproduce the reference selection in
// docs/development/openide-jetbrains-grid-demo.R, including literal "NA".
func gridAggregateFixture() *datasession.Table {
	page := &datasession.Table{Name: "jb", Total: 8, TotalColumns: 6, Columns: []datasession.Column{
		{Name: "id", Type: "integer"}, {Name: "group", Type: "factor"}, {Name: "score", Type: "numeric", Label: "评分"},
		{Name: "note", Type: "character"}, {Name: "fixed", Type: "integer"}, {Name: "blank", Type: "numeric"},
	}}
	notes := []string{"", "NA", "", " ", "上海", "上海", "a\nb", "a\nc"}
	for i := range 8 {
		id := strconv.Itoa(i + 1)
		score := id
		if i == 7 {
			score = "100"
		}
		group := []string{"A", "B"}[i%2]
		fixed := "3"
		row := []*string{&id, &group, &score, &notes[i], &fixed, nil}
		if i == 0 {
			row[3] = nil
		}
		page.Rows = append(page.Rows, row)
	}
	return page
}

func TestScienceGridAggregateJB(t *testing.T) {
	page := gridAggregateFixture()
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	g.startCells(0, 3, false)
	g.extendCells(3, 3)
	s := &g.aggregate
	if !s.sync(g) || s.values[metricCount] != "4" || s.values[metricMissing] != "0" || s.values[metricMin] != "1" ||
		s.values[metricMedian] != "2.5" || s.values[metricMax] != "4" || s.summary != "Valid 4  ·  Sum 10  ·  Mean 2.5" {
		t.Fatalf("incorrect JB-10 selection: %+v", s)
	}
	if n := testing.AllocsPerRun(50, func() { s.sync(g) }); n != 0 {
		t.Fatalf("unchanged selection allocated %.1f objects per frame", n)
	}
	g.cells = gridCells{}
	g.selected.Clear()
	g.selected.Add(0)
	g.selected.Add(2)
	g.selected.Add(7)
	if !s.sync(g) || s.values[metricSum] != "104" || s.values[metricMedian] != "3" {
		t.Fatal("wrong disjoint summary")
	}
	g.selected.Remove(2)
	g.selected.Add(3)
	if !s.sync(g) || s.values[metricSum] != "105" || s.values[metricMedian] != "4" {
		t.Fatal("equal-sized selection reused different rows")
	}
	s.pinned = metricMedian
	s.open = true
	replacement := gridAggregateFixture()
	replacement.ColumnOffset, replacement.TotalColumns = 50, 56
	replacement.Columns[3].Name = "score"
	g.accept(replacement, datasession.Request{}, i18n.Chinese)
	if s.open || s.page != nil || s.summary != "" || s.pinned != metricMedian {
		t.Fatal("new page retained stale results or lost pinned calculation")
	}
	g.startCells(0, 3, false)
	g.extendCells(3, 4)
	if !s.sync(g) || s.column != 4 || s.values[metricValid] != "3" || s.values[metricMissing] != "1" || s.values[metricSum] != "" ||
		s.names[0] != "#53  score" || s.names[1] != "#54  score" {
		t.Fatal("mixed or duplicate columns were combined")
	}
	s.column = 3
	s.calculate()
	if s.values[metricMedian] != "2.5" || !strings.Contains(s.summary, "中位数 2.5") {
		t.Fatal("pinned value did not follow the ordinal")
	}
	g.selected.Clear()
	if s.sync(g) || s.page != nil || s.summary != "" {
		t.Fatal("evicted selection retained a summary")
	}
}

func TestScienceGridAggregateValues(t *testing.T) {
	text := func(s string) *string { return &s }
	for _, tc := range []struct {
		name                                  string
		col                                   datasession.Column
		cells                                 []*string
		valid, missing, excluded, sum, median string
	}{
		{"R", datasession.Column{Type: "numeric"}, []*string{nil, text("NaN"), text("Inf"), text("-Inf"), text("1.25"), text("2.75")}, "2", "2", "2", "4", "2"},
		{"precision", datasession.Column{Type: "integer64"}, []*string{text("9007199254740993"), text("42")}, "2", "0", "", "9007199254741035", "4503599627370517.5"},
		{"invalid int64", datasession.Column{Type: "integer64"}, []*string{text("9223372036854775808"), text("-9223372036854775808"), text("1e3"), text("1.5"), nil, text("3")}, "1", "1", "4", "3", "3"},
		{"cancellation", datasession.Column{Type: "numeric"}, []*string{text("1e308"), text("1"), text("-1e308")}, "3", "0", "", "1", "1"},
		{"SAS missing", datasession.Column{Type: "character", Length: 8}, []*string{text(" "), text(""), text("NA"), nil}, "1", "3", "", "", ""},
		{"SAS date", datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, []*string{text("730"), nil}, "1", "1", "", "", ""},
		{"format", datasession.Column{Type: "numeric", Length: 8}, []*string{text("1,230"), text("12%")}, "0", "0", "2", "", ""},
		{"nested", datasession.Column{Type: "list", Nested: true}, []*string{text("1"), nil}, "", "", "", "", ""},
		{"missing", datasession.Column{Type: "numeric"}, []*string{nil, nil}, "0", "2", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &datasession.Table{Columns: []datasession.Column{tc.col}, TotalColumns: 1, Total: len(tc.cells)}
			for _, v := range tc.cells {
				page.Rows = append(page.Rows, []*string{v})
			}
			g := &scienceGrid{}
			g.accept(page, datasession.Request{}, i18n.English)
			g.selectPage()
			s := &g.aggregate
			if !s.sync(g) || s.values[metricCount] != strconv.Itoa(len(tc.cells)) || s.values[metricValid] != tc.valid || s.values[metricMissing] != tc.missing ||
				s.values[metricExcluded] != tc.excluded || s.values[metricSum] != tc.sum || s.values[metricMedian] != tc.median ||
				(tc.excluded != "" || tc.sum == "") && s.note == "" {
				t.Fatalf("summary = %v, note %q", s.values, s.note)
			}
		})
	}
}

func TestScienceGridAggregateLargeIntegers(t *testing.T) {
	for _, tc := range []struct {
		name, kind, sum, mean, median string
		values                        []string
	}{
		{"positive", "integer64", "9007199254740993", "4503599627370496.5", "4503599627370496.5", []string{"4503599627370496", "4503599627370497"}},
		{"negative", "integer64", "-9007199254740993", "-4503599627370496.5", "-4503599627370496.5", []string{"-4503599627370497", "-4503599627370496"}},
		{"maximum pair", "integer64", "18446744073709551613", "9223372036854775806.5", "9223372036854775806.5", []string{"9223372036854775806", "9223372036854775807"}},
		{"minimum pair", "integer64", "-18446744073709551613", "-9223372036854775806.5", "-9223372036854775806.5", []string{"-9223372036854775807", "-9223372036854775806"}},
		{"opposites", "integer64", "0", "0", "0", []string{"-9223372036854775807", "9223372036854775807"}},
		{"repeating", "numeric", "13510798882111489", "4503599627370496.3333333333333333", "4503599627370496", []string{"4503599627370496", "4503599627370496", "4503599627370497"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &datasession.Table{Columns: []datasession.Column{{Type: tc.kind}}, TotalColumns: 1, Total: len(tc.values)}
			for _, value := range tc.values {
				page.Rows = append(page.Rows, []*string{&value})
			}
			g := &scienceGrid{}
			g.accept(page, datasession.Request{}, i18n.English)
			g.selectPage()
			s := &g.aggregate
			if !s.sync(g) || s.values[metricSum] != tc.sum || s.values[metricMean] != tc.mean || s.values[metricMedian] != tc.median ||
				s.values[metricMin] != tc.values[0] || s.values[metricMax] != tc.values[len(tc.values)-1] || s.note != "" {
				t.Fatalf("imprecise integer summary: %v, note %q", s.values, s.note)
			}
		})
	}
}

func TestScienceGridAggregateInteger64MixedSelection(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		const first, second = "9007199254740992", "9007199254740993"
		page := gridQualityPage([]datasession.Column{{Name: "cost", Type: "numeric"}, {Name: "id", Type: "integer64", Storage: "double"}}, [][]*string{
			{new("1.25"), new(first)}, {new("2.5"), new(second)}, {new("3.75"), new(second)}, {new("0.5"), nil}, {new("0"), new(second)},
		})
		g := &scienceGrid{}
		g.accept(page, datasession.Request{}, lang)
		g.startCells(0, 1, false)
		g.extendCells(3, 2)
		s := &g.aggregate
		rounded := i18n.Shared(lang, "desktop.science.grid.aggregate.roundedMean")
		if !s.sync(g) || s.column != 2 || s.values[metricValid] != "3" || s.values[metricMissing] != "1" || s.values[metricExcluded] != "" ||
			s.values[metricSum] != "27021597764222978" || s.values[metricMean] != "9007199254740992.6666666666666667" ||
			s.values[metricMedian] != second || s.note != rounded || !strings.Contains(rounded, "16") || !strings.Contains(s.hint, rounded) {
			t.Fatalf("large integers: %v, note %q", s.values, s.note)
		}
		s.column = 1
		s.calculate()
		if s.values[metricSum] != "8" || s.values[metricMean] != "2" || s.values[metricMedian] != "1.875" || s.note != "" || s.barsMode != gridProfileNumbers {
			t.Fatalf("ordinary decimals inherited integer mode: %v, note %q", s.values, s.note)
		}
		s.column = 2
		s.calculate()
		s.open, s.pane = true, gridSelectionBars
		chart := s.distributionChart()
		checkSelectionBars(t, chart, "2", "1")
		if chart.items[0].name != second || chart.items[1].name != first || !g.selectAggregateBar(chart, 0) || g.selected.Len() != 2 || !g.selected.Has(1) || !g.selected.Has(2) {
			t.Fatal("selection merged adjacent IDs or included a row outside the original range")
		}
	}
}

func gridAggregatePage(t *testing.T, lang i18n.Language, dark, mixed bool) (*scienceGrid, *ui.Page) {
	a := &App{systemLanguage: lang}
	if dark {
		a.theme, a.colors = darkLook()
	} else {
		a.theme, a.colors = lightLook()
	}
	g := &scienceGrid{}
	g.accept(gridAggregateFixture(), datasession.Request{}, lang)
	if mixed {
		g.startCells(0, 4, false)
	} else {
		g.startCells(0, 3, false)
	}
	g.extendCells(3, 3)
	return g, ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("selection requested session data") })
	}})
}

func TestScienceGridAggregateInteraction(t *testing.T) {
	original, copied := treeCopyText, ""
	t.Cleanup(func() { treeCopyText = original })
	treeCopyText = func(value string) error { copied = value; return nil }
	for _, width := range []int{310, 540, 1160} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			const lang = i18n.English
			g, page := gridAggregatePage(t, lang, width == 540, true)
			d, err := app.NewDriver(ui.Configure(page, app.Config{Width: width, Height: 530}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			click := func(label string) {
				t.Helper()
				r := gridScrollHit(t, d, label).Bounds
				if r.Width < 14 || r.X < 0 || r.Right() > float32(width) || r.Y < 0 || r.Y+r.Height > 530 {
					t.Fatalf("%q outside the window: %+v", label, r)
				}
				pt := center(r)
				must(d.Click(pt.X, pt.Y))
				must(d.Pump())
			}
			must(d.Pump())
			click(i18n.Shared(lang, "desktop.science.grid.aggregate.open"))
			if !g.aggregate.open {
				t.Fatal("statistics popover did not open")
			}
			copied = ""
			copyLabel := func(id gridMetric) string {
				return i18n.SharedFormat(lang, "desktop.science.grid.aggregate.copy", map[string]string{"metric": id.label(lang)})
			}
			click(copyLabel(metricSum))
			if copied != "10" {
				t.Fatalf("expected only the sum, copied %q", copied)
			}
			click(i18n.SharedFormat(lang, "desktop.science.grid.aggregate.pin", map[string]string{"metric": metricMedian.label(lang)}))
			if !strings.Contains(g.aggregate.summary, "Median 2.5") {
				t.Fatal("pinning did not update the status bar")
			}
			click(i18n.Shared(lang, "desktop.science.grid.aggregate.next"))
			click(copyLabel(metricMissing))
			if copied != "1" || g.aggregate.column != 4 || g.aggregate.values[metricMean] != "" {
				t.Fatal("notes inherited score statistics")
			}
			click(i18n.Shared(lang, "desktop.science.grid.aggregate.previous"))
			click(i18n.Shared(lang, "desktop.science.grid.aggregate.unpin"))
			if !strings.Contains(g.aggregate.summary, "Sum 10") {
				t.Fatal("default summary not restored")
			}
			must(d.Key(gfx.KeyEscape, 0))
			must(d.Pump())
			if g.aggregate.open {
				t.Fatal("Escape did not dismiss the statistics")
			}
			table := gridAggregateFixture()
			table.Columns[2].Type = "integer64"
			*table.Rows[0][2], *table.Rows[1][2] = "4503599627370496", "4503599627370497"
			g.accept(table, datasession.Request{}, lang)
			g.startCells(0, 3, false)
			g.extendCells(1, 3)
			must(d.Paint())
			click(i18n.Shared(lang, "desktop.science.grid.aggregate.open"))
			for _, id := range []gridMetric{metricSum, metricMean, metricMedian} {
				want := "4503599627370496.5"
				if id == metricSum {
					want = "9007199254740993"
				}
				copied = ""
				click(copyLabel(id))
				if copied != want {
					t.Fatalf("%s copied %q, want %q", id.label(lang), copied, want)
				}
			}
		})
	}
}

func TestScienceGridAggregateRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 verifies displayed values from R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `jb <- data.frame(score=c(1:7, 100), note=c(NA_character_, "NA", "", " ", "上海","上海","a\\nb","a\\nc"))`})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "jb"})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.grid.page == nil || tab.grid.Len() != 8 {
		t.Fatalf("R table unavailable: %s", p.science.console)
	}
	g := &tab.grid
	g.startCells(0, 1, false)
	g.extendCells(3, 1)
	a.invalidator.Invalidate()
	h.settleChain()
	if g.aggregate.values[metricSum] != "10" || g.aggregate.values[metricMean] != "2.5" {
		t.Fatalf("real R summary: %s", g.aggregate.summary)
	}
	g.startCells(0, 2, false)
	g.extendCells(3, 2)
	a.invalidator.Invalidate()
	h.settleChain()
	if g.aggregate.values[metricValid] != "3" || g.aggregate.values[metricMissing] != "1" {
		t.Fatal("R empty strings or literal NA were treated as missing")
	}
}
