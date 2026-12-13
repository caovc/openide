package workbench

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func gridProfileFixture() *datasession.Table {
	page := &datasession.Table{Name: "demo", Total: 120, TotalColumns: 3, Columns: []datasession.Column{
		{Name: "id", Type: "integer"}, {Name: "group", Type: "factor"}, {Name: "净 额", Type: "numeric", Label: "Net amount"},
	}}
	ten, thirty := "10", "30"
	for i := range 120 {
		id, group := strconv.Itoa(i+1), []string{"A", "B", "C"}[i%3]
		amount := []*string{&ten, nil, &thirty, &ten}[i%4]
		page.Rows = append(page.Rows, []*string{&id, &group, amount})
	}
	return page
}

func TestScienceGridProfileCurrentPage(t *testing.T) {
	page := gridProfileFixture()
	all := page.Rows
	var group, filtered [][]*string
	for _, row := range all {
		if *row[1] == "A" {
			group = append(group, row)
			if row[2] != nil {
				filtered = append(filtered, row)
			}
		}
	}
	for _, tc := range []struct {
		rows           [][]*string
		valid, missing int
		rate           string
	}{{all[:100], 75, 25, "25%"}, {all[100:], 15, 5, "25%"}, {all, 90, 30, "25%"}, {group, 30, 10, "25%"}, {filtered, 30, 0, "0%"}, {nil, 0, 0, ""}, {all[1:2], 0, 1, "100%"}} {
		page.Rows = tc.rows
		p := profileGridColumn(page, 2, gridProfileNumbers)
		if p.rows != len(tc.rows) || p.valid != tc.valid || p.missing != tc.missing || gridProfilePercent(p.missing, p.rows) != tc.rate {
			t.Fatalf("wrong page denominator or missing count for %d rows: %+v", len(tc.rows), p)
		}
		if tc.valid == 0 {
			if len(p.bins) != 0 {
				t.Fatal("empty sample fabricated a distribution")
			}
			continue
		}
		if p.minimum != 10 || p.maximum != 30 || p.mean != 50.0/3 || len(p.bins) != gridProfileBars ||
			p.bins[0].label != "[10, 14)" || p.bins[4].label != "[26, 30]" || p.bins[0].count != 2*p.valid/3 || p.bins[4].count != p.valid/3 {
			t.Fatalf("wrong finite summary: %+v", p)
		}
	}
	page.Rows = all
	groupProfile := profileGridColumn(page, 1, gridProfileValues)
	want := []gridProfileBin{{label: `"A"`, count: 40, value: "A"}, {label: `"B"`, count: 40, value: "B"}, {label: `"C"`, count: 40, value: "C"}}
	if groupProfile.distinct != 3 || !slices.Equal(groupProfile.bins, want) {
		t.Fatalf("frequency counts included unobserved levels: %+v", groupProfile)
	}
}

func TestScienceGridProfileNumbers(t *testing.T) {
	page := &datasession.Table{Columns: []datasession.Column{{Type: "double"}}}
	profile := func(values ...string) *gridColumnProfile {
		page.Rows = nil
		for _, value := range values {
			page.Rows = append(page.Rows, []*string{&value})
		}
		return profileGridColumn(page, 0, gridProfileNumbers)
	}
	p := profile("1", "2", "3", "4", "5", "6")
	for i, b := range p.bins {
		if b.count != 1 && i < 4 || i == 4 && b.count != 2 {
			t.Fatal("interior boundary assigned twice or to wrong bin", p.bins)
		}
	}
	p = profile("4", "4", "4", "NaN", "-Inf", "Inf", "0x1p1", "08:30", "$42")
	if p.valid != 3 || p.excluded != 5 || p.missing != 1 || p.mean != 4 || len(p.bins) != 1 || p.bins[0].count != 3 {
		t.Fatalf("constant/non-finite values: %+v", p)
	}
	high := profileNumberText(math.MaxFloat64)
	p = profile(high, high, "1", "-"+high, "-"+high)
	if p.mean != 0.2 || len(p.bins) != gridProfileBars || p.bins[0].count != 2 || p.bins[2].count != 1 || p.bins[4].count != 2 {
		t.Fatalf("extremes overflowed: %+v", p)
	}
	p = profile("1", profileNumberText(math.Nextafter(1, 2)))
	if len(p.bins) != 1 || p.bins[0].count != 2 {
		t.Fatalf("fabricated unrepresentable ranges: %+v", p.bins)
	}
	page.Columns[0].Type = "integer64"
	p = profile("9007199254740993")
	if p.excluded != 1 || len(p.bins) > 0 {
		t.Fatal("lossy integer reported as a measured value")
	}
}

func TestScienceGridProfileRMissing(t *testing.T) {
	// Wire form of c(NA_real_, NaN, Inf, 1). R keeps NaN visible, but
	// missing and present filters select it as a missing observation.
	nan, inf, one := "NaN", "Inf", "1"
	page := &datasession.Table{Columns: []datasession.Column{{Type: "numeric"}}, Rows: [][]*string{{nil}, {&nan}, {&inf}, {&one}}}
	p := profileGridColumn(page, 0, gridProfileNumbers)
	if p.missing != 2 || p.excluded != 1 || p.valid != 1 || p.mean != 1 || gridProfilePercent(p.missing, p.rows) != "50%" {
		t.Fatalf("numeric NA, NaN and infinity: %+v", p)
	}
	page.Rows = page.Rows[:2]
	for _, tc := range []struct {
		col     datasession.Column
		mode    gridProfileMode
		literal bool
	}{
		{datasession.Column{Type: "numeric"}, gridProfileNumbers, false},
		{datasession.Column{Type: "double"}, gridProfileNumbers, false},
		{datasession.Column{Type: "Date", Storage: "double"}, gridProfileValues, false},
		{datasession.Column{Type: "POSIXct", Storage: "double"}, gridProfileValues, false},
		{datasession.Column{Type: "hms", Storage: "double"}, gridProfileValues, false},
		{datasession.Column{Type: "difftime", Storage: "double"}, gridProfileCounts, false},
		{datasession.Column{Type: "haven_labelled", Storage: "double"}, gridProfileValues, false},
		{datasession.Column{Type: "haven_labelled", Storage: "character"}, gridProfileValues, true},
		{datasession.Column{Type: "character"}, gridProfileValues, true},
		{datasession.Column{Type: "factor", Storage: "integer"}, gridProfileValues, true},
	} {
		page.Columns[0] = tc.col
		p = profileGridColumn(page, 0, tc.mode)
		if tc.literal {
			if p.valid != 1 || p.missing != 1 || len(p.bins) != 1 || p.bins[0].label != `"NaN"` {
				t.Fatalf("%+v lost a literal NaN: %+v", tc.col, p)
			}
		} else if p.missing != 2 || p.valid != 0 || p.excluded != 0 || len(p.bins) != 0 || gridProfilePercent(p.missing, p.rows) != "100%" {
			t.Fatalf("%+v disagrees with R's missing filter: %+v", tc.col, p)
		}
	}
	// Complex observations with a NaN in either component arrive as null.
	z := "1+2i"
	page.Columns[0] = datasession.Column{Type: "complex"}
	page.Rows = [][]*string{{nil}, {nil}, {&z}}
	p = profileGridColumn(page, 0, gridProfileCounts)
	if p.missing != 2 || p.valid != 1 || len(p.bins) != 0 {
		t.Fatalf("complex missingness: %+v", p)
	}
}

func TestScienceGridProfileStringsAndIncompleteData(t *testing.T) {
	empty, na, space := "", "NA", " "
	start := strings.Repeat("长", 310)
	x, y := start+"x", start+"y"
	page := &datasession.Table{Columns: []datasession.Column{{Type: "character"}}, Rows: [][]*string{{nil}, {&empty}, {&na}, {&space}, {&x}, {&y}}}
	p := profileGridColumn(page, 0, gridProfileValues)
	if p.valid != 5 || p.missing != 1 || p.distinct != 5 || len(p.bins) != 5 || !p.shortened || p.bins[0].label != `""` || p.bins[1].label != `"NA"` || p.bins[2].label != `" "` || !utf8.ValidString(p.bins[3].label) || p.bins[3].label == p.bins[4].label {
		t.Fatalf("literal and missing cells or long prefixes collapsed: %+v", p)
	}
	for i := range 494 {
		value := strconv.Itoa(i)
		page.Rows = append(page.Rows, []*string{&value})
	}
	p = profileGridColumn(page, 0, gridProfileValues)
	if p.distinct != 499 || len(p.bins) != gridProfileBars || p.bins[4].others != 495 || p.bins[4].count != 495 {
		t.Fatalf("high-cardinality values were silently dropped: %+v", p)
	}
	page.Rows = append(page.Rows, nil)
	p = profileGridColumn(page, 0, gridProfileValues)
	if !p.incomplete || len(p.bins) != 0 {
		t.Fatal("treated an absent cell as a missing value")
	}
	page.Columns[0].Nested = true
	p = profileGridColumn(page, 0, gridProfileCounts)
	if !p.nested || p.valid != 0 || len(p.bins) != 0 {
		t.Fatal("counted nested preview strings")
	}
}
