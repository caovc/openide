package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The cheaper selection path must produce identical edge labels and bin
// counts, even where decimal intervals collapse to adjacent binary64 values.
func TestScienceGridAggregateDistributionPrecision(t *testing.T) {
	for _, values := range [][]string{
		{"1", "2", "3", "4", "5", "6"},
		{"-1e308", "1e308", "4e-307"},
		{"-0", "0", "-0", "0"},
		{"1.000000000000002", "1.000000000000001", "1.0000000000000004"},
		{"NaN", "Inf", "-Inf", "1", "NA"},
		{"4.94e-324", "9.88e-324", "0"},
	} {
		page := &datasession.Table{Columns: []datasession.Column{{Name: "x", Type: "numeric"}}}
		var selected []int
		for i, v := range values {
			page.Rows = append(page.Rows, []*string{&v})
			selected = append(selected, i)
		}
		full := profileGridColumn(page, 0, gridProfileNumbers)
		if !full.fences {
			t.Fatal("the full column lost its quartiles")
		}
		got := profileGridRows(page, 0, gridProfileNumbers, false, selected)
		if got.fences || got.valid != full.valid || got.missing != full.missing || got.excluded != full.excluded || !slices.Equal(full.bins, got.bins) {
			t.Fatalf("input %v, selected bins %v, full bins %v", values, got.bins, full.bins)
		}
	}
}

func TestScienceGridAggregateDistributionDates(t *testing.T) {
	for _, tc := range []struct {
		col           datasession.Column
		first, second string
	}{
		{datasession.Column{Type: "Date", Storage: "double"}, "2024-02-29", "2024-03-01"},
		{datasession.Column{Type: "POSIXct", Storage: "double", TimeZone: "UTC"}, "2024-02-29 23:59:59", "2024-03-01 00:00:00"},
		{datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, "730", "731"},
		{datasession.Column{Type: "numeric", Length: 8, Format: "DATETIME20."}, "2024-02-29 23:59:59", "2024-03-01 00:00:00"},
	} {
		page := gridQualityPage([]datasession.Column{tc.col}, [][]*string{{&tc.first}, {nil}, {&tc.second}, {&tc.first}})
		g := gridQualityGrid(page)
		g.selectPage()
		s := &g.aggregate
		if !s.sync(g) || s.values[metricSum] != "" || s.values[metricMissing] != "1" {
			t.Fatal("date treated as a numeric amount")
		}
		d := s.distributionChart()
		checkSelectionBars(t, d, "2", "1")
		if d.items[0].name != strconv.Quote(tc.first) || d.items[1].name != strconv.Quote(tc.second) || d.items[0].percent != "66.7%" {
			t.Fatalf("%+v reinterpreted a returned date: %v", tc.col, d.items)
		}
	}
}

func TestScienceGridAggregateDistributionWideNames(t *testing.T) {
	for _, width := range []int{230, 320} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			page := gridAggregateFixture()
			page.ColumnOffset, page.TotalColumns = 4030, 4036
			prefix := strings.Repeat("跨月测量🌱", 60)
			page.Columns[2].Name, page.Columns[3].Name = prefix+"甲", prefix+"乙"
			f := newAnalysisGrid(page, datasession.Request{}, i18n.English, true)
			g := &f.tab.grid
			g.startCells(0, 4, false)
			g.extendCells(3, 3)
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 430}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(g.language, id)) }
			click("desktop.science.grid.aggregate.open")
			click(gridSelectionDistribution)
			s := &g.aggregate
			if len(s.names) != 2 || !strings.HasPrefix(s.names[0], "#4033") || !strings.HasPrefix(s.names[1], "#4034") || !utf8.ValidString(s.names[0]) || !utf8.ValidString(s.names[1]) {
				t.Fatalf("lost the ordinal or split a code point: %v", s.names)
			}
			for _, id := range []string{"desktop.science.grid.aggregate.previous", "desktop.science.grid.aggregate.next", "desktop.science.grid.aggregate.close"} {
				r := gridScrollHit(t, d, i18n.Shared(g.language, id)).Bounds
				if r.Width < 16 || r.X < 0 || r.Right() > float32(width) || r.Y < 0 || r.Y+r.Height > 430 {
					t.Fatalf("control %q clipped at %d: %v", id, width, r)
				}
			}
			click("desktop.science.grid.aggregate.next")
			if s.column != 4 || s.values[metricValid] != "3" || len(f.sent) != 0 {
				t.Fatal("a clipped label redirected the selected column")
			}
			click("desktop.science.grid.aggregate.previous")
			if s.column != 3 || s.values[metricMedian] != "2.5" {
				t.Fatal("previous did not restore the score column")
			}
		})
	}
}

func TestScienceGridAggregateDistributionLabels(t *testing.T) {
	g := gridQualityGrid(gridAggregateFixture())
	g.startCells(0, 3, false)
	g.extendCells(6, 3)
	if !g.aggregate.sync(g) {
		t.Fatal("missing aggregate")
	}
	d := g.aggregate.distributionChart()
	if len(d.items) != 5 || d.items[1].name != "≈[2.2, 3.4)" || !strings.HasPrefix(d.list.Label(1), "[2.2, 3.4000000000000004)") || d.items[4].name != "≈[5.8, 7]" {
		t.Fatalf("rounded or exact interval lost: %v", d.items)
	}
	if b := gridNumericBin(1, 1.0000000000000002, 2, true); b.compact != "" || b.label != "[1, 1.0000000000000002]" {
		t.Fatalf("adjacent numbers collapsed: %v", b)
	}
}
