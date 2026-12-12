package workbench

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func gridComparisonPage() *datasession.Table {
	a, b, c, d := "Batch 24\nLot b\nVerified", "Batch 24\nLot c\nVerified", "Batch 24\nLot Δ\nPending", ""
	return &datasession.Table{
		Name: "samples", Columns: []datasession.Column{{Name: "notes", Type: "character"}, {Name: "remarks", Type: "character"}},
		Rows:     [][]*string{{&a, &b}, {&b, &d}, {&c, nil}, {&d, nil}},
		RowNames: []string{"River", "Bay", "Cove", "Beach"},
		Total:    104, Offset: 100, TotalColumns: 32, ColumnOffset: 30,
	}
}

func TestScienceGridCompareSelection(t *testing.T) {
	g := &scienceGrid{}
	g.accept(gridComparisonPage(), datasession.Request{}, i18n.English)
	if g.canCompareValues() {
		t.Fatal("empty selection enabled")
	}
	g.startCells(2, 1, false)
	if g.canCompareValues() {
		t.Fatal("one cell enabled")
	}
	g.extendCells(1, 1)
	if !g.canCompareValues() {
		t.Fatal("two cells disabled")
	}
	g.extendCells(0, 1)
	g.openComparison()
	d := &g.compare
	if !d.open || len(d.cells) != 3 || !d.different || d.nested || d.bounded || !slices.Equal(d.changes, []int{1, 2}) {
		t.Fatalf("wrong comparison state open=%v cells=%d changes=%v", d.open, len(d.cells), d.changes)
	}
	for i, expected := range []string{"b", "c", "Δ"} {
		p := d.lines[1].parts[i]
		if p.before != "Lot " || p.mark != expected || p.after != "" {
			t.Errorf("part %d %+v", i, p)
		}
	}
	if d.cells[2].title != "notes" || !strings.Contains(d.cells[2].position, "103") || !strings.Contains(d.cells[2].position, "31") || !strings.Contains(d.cells[2].position, "Cove") {
		t.Fatalf("missing coordinates %+v", d.cells[2])
	}
	g.startCells(0, 1, false)
	g.extendCells(3, 1)
	if g.canCompareValues() {
		t.Fatal("four cells enabled")
	}
	g.startCells(1, 1, false)
	g.extendCells(2, 2)
	if g.canCompareValues() {
		t.Fatal("2x2 selection enabled")
	}
	g.startCells(0, 2, false)
	g.extendCells(0, 1)
	g.openComparison()
	if len(d.cells) != 2 || d.cells[1].title != "remarks" || !strings.Contains(d.cells[1].position, "32") {
		t.Fatal("horizontal selection did not preserve column order")
	}
	g.stale = true
	if g.canCompareValues() {
		t.Fatal("stale page enabled")
	}
	g.accept(gridComparisonPage(), datasession.Request{}, i18n.English)
	if g.compare.open || g.compare.cells != nil {
		t.Fatal("page replacement retained the old comparison")
	}
}

func TestScienceGridCompareRawValues(t *testing.T) {
	same := "same"
	for _, tc := range []struct {
		name, a, b string
		bounded    bool
	}{
		{"rounding", "2.000003", "2.000004", false},
		{"line endings", "x\r\ny", "x\ny", false},
		{"trailing newline", "x\n", "x", false},
		{"after preview", strings.Repeat("汉", 120) + "α", strings.Repeat("汉", 120) + "β", true},
		{"large", strings.Repeat("汉", 1<<18) + "α", strings.Repeat("汉", 1<<18) + "β", true},
		{"blank lines", strings.Repeat("\n", 1<<18) + "α", strings.Repeat("\n", 1<<18) + "β", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &scienceGrid{}
			page := gridComparisonPage()
			page.Rows[0] = []*string{&tc.a, &tc.b}
			g.accept(page, datasession.Request{}, i18n.English)
			g.selected.Add(0)
			g.openComparison()
			d := &g.compare
			if !d.open || !d.different || d.bounded != tc.bounded || len(d.lines) > gridCompareMaxLines || *d.cells[1].raw != tc.b {
				t.Fatalf("raw comparison bounded=%v different=%v lines=%d", d.bounded, d.different, len(d.lines))
			}
			for _, line := range d.lines {
				for _, part := range line.parts {
					if !utf8.ValidString(part.before + part.mark + part.after) {
						t.Fatal("split UTF-8")
					}
				}
			}
			if tc.name == "after preview" && d.lines[0].parts[0].mark != "α" {
				t.Fatal("lost change outside grid preview")
			}
		})
	}
	for _, nested := range []bool{false, true} {
		g := &scienceGrid{}
		page := gridComparisonPage()
		page.Columns[1].Nested = nested
		page.Rows[0] = []*string{&same, &same}
		g.accept(page, datasession.Request{}, i18n.English)
		g.selected.Add(0)
		g.openComparison()
		if !g.compare.open || g.compare.nested != nested || g.compare.different || len(g.compare.changes) != 0 {
			t.Fatal("equal summaries must retain the nested flag")
		}
		g.selected.Clear()
		g.selected.Add(3)
		g.openComparison()
		if !g.compare.different || !g.compare.lines[0].changed || g.compare.lines[0].parts[0].mark == g.compare.lines[0].parts[1].mark {
			t.Fatal("missing value confused with empty string")
		}
	}
}

func TestScienceGridCompareDialog(t *testing.T) {
	const lang = i18n.English
	f := scienceGridScrollPage(lang, false, 4)
	g := &f.grid
	g.accept(gridComparisonPage(), datasession.Request{}, lang)
	g.startCells(0, 1, false)
	g.extendCells(2, 1)
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 760, Height: 500}), nil)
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
	click := func(key string) {
		t.Helper()
		hit := gridScrollHit(t, d, i18n.Shared(lang, key))
		if hit.Disabled {
			t.Fatalf("unexpected disabled control %s", key)
		}
		point := center(hit.Bounds)
		must(d.Click(point.X, point.Y))
		must(d.Pump())
	}
	must(d.Pump())
	click("desktop.scienceGrid.actions")
	click("desktop.science.grid.compare.title")
	if !g.compare.open || g.actionsOpen {
		t.Fatal("comparison did not replace the menu")
	}
	click("desktop.science.grid.compare.next")
	if g.compare.list.Selected() != 1 {
		t.Fatal("did not jump to the first difference")
	}
	click("desktop.science.grid.compare.next")
	if g.compare.list.Selected() != 2 {
		t.Fatal("did not jump to the second difference")
	}
	must(d.Resize(320, 500))
	must(d.Pump())
	click("desktop.science.grid.compare.previous")
	if g.compare.list.Selected() != 1 {
		t.Fatal("narrow dialog did not jump back")
	}
	click("desktop.science.grid.compare.close")
	if g.compare.open || g.selected.Len() != 3 || len(f.sent) != 0 {
		t.Fatal("closing the local comparison should preserve the selection and avoid server calls")
	}
}
