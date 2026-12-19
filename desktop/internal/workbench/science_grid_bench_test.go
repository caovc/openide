package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func benchmarkGrid(rows int) *scienceGrid {
	const columns = 25
	table := &datasession.Table{
		Name: "observations", Total: 1_000_000, TotalColumns: columns,
		Columns: make([]datasession.Column, columns), Rows: make([][]*string, rows),
	}
	for column := range table.Columns {
		kind := "numeric"
		if column%8 == 0 {
			kind = "character"
		}
		table.Columns[column] = datasession.Column{Name: "c" + strconv.Itoa(column+1), Type: kind}
	}
	note := "field\tnote\n" + strings.Repeat("说明", 64)
	for i := range table.Rows {
		table.Rows[i] = make([]*string, columns)
		for j := range table.Columns {
			value := strconv.Itoa(1 + i*columns + j)
			if j%8 == 0 {
				value = note
			}
			table.Rows[i][j] = &value
		}
	}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{Limit: rows, ColumnLimit: columns}, i18n.English)
	return g
}

// Compare the same 500 cells with and without cached UTF-8 grid previews.
// A full-view benchmark below also measures native layout and input routing.
func BenchmarkScienceGridPreview(b *testing.B) {
	for _, mode := range []string{"format", "cached"} {
		b.Run(mode, func(b *testing.B) {
			g := benchmarkGrid(1000)
			for row := range 20 {
				g.Cell(row, 1)
			}
			b.ReportAllocs()
			var total int
			for b.Loop() {
				for row := range 20 {
					for col := 1; col <= 25; col++ {
						if mode == "cached" {
							total += len(g.Cell(row, col))
						} else {
							total += len(gridText(*g.raw(row, col)))
						}
					}
				}
			}
			if total == 0 {
				b.Fatal("empty table preview")
			}
		})
	}
}

func BenchmarkScienceGridScroll(b *testing.B) {
	for _, rows := range []int{100, 1000} {
		b.Run(strconv.Itoa(rows)+"x25", func(b *testing.B) {
			a := &App{systemLanguage: i18n.English}
			a.theme, a.colors = lightLook()
			g := benchmarkGrid(rows)
			page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
				a.scienceGridPage(c, g, false, func(datasession.Request) { b.Fatal("scroll fetched another page") })
			}})
			driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 1120, Height: 560}), nil)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(driver.Close)
			rect, ok := g.state.CellRect(1, 1)
			if !ok {
				b.Fatal("table was not painted")
			}
			point := center(rect)
			wheel := gfx.ScrollEvent{X: point.X, Y: point.Y, DeltaY: 48, Precise: true}
			if err := driver.Scroll(wheel); err != nil {
				b.Fatal(err)
			}
			if g.state.Scroll.Offset == 0 {
				b.Fatal("scroll missed the table")
			}
			b.ReportAllocs()
			for i := 1; b.Loop(); i++ {
				if i%32 == 0 {
					wheel.DeltaY = -wheel.DeltaY
				}
				if err := driver.Scroll(wheel); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Measure the work added by an active scale at the R scroll cache limit.
// Rebuilding levels happens on window acceptance. Painting touches only
// the currently visible rows, even when the source has 100,000 records.
func BenchmarkScienceGridScale(b *testing.B) {
	g := benchmarkGrid(1500)
	g.page.Total = 100_000
	r := gridColumnRange{hasEndpoints: true, minimum: 1, maximum: 2_500_000, valid: g.page.Total, rows: g.page.Total}
	if !g.enableScale(2, r) {
		b.Fatal("missing source scale")
	}
	a := &App{}
	a.theme, a.colors = lightLook()
	b.Run("window-1500", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			g.refreshScale()
		}
	})
	b.Run("visible-20", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			for row := range 20 {
				if _, ok := a.gridScaleCell(g, row, 2); !ok {
					b.Fatal("visible cell lost its scale")
				}
			}
		}
	})
}

// Separate the bounded local page calculation from the remote result;
// the latter is a reply of at most 32 labels, never 100,000 cell strings.
func BenchmarkScienceGridFrequencies(b *testing.B) {
	for _, distinct := range []int{4, 1500} {
		b.Run("loaded-"+strconv.Itoa(distinct), func(b *testing.B) {
			page := benchmarkGrid(1500).page
			for i := range page.Rows {
				value := strconv.Itoa(i % distinct)
				page.Rows[i][0] = &value
			}
			b.ReportAllocs()
			for b.Loop() {
				p := profileGridColumn(page, 0, gridProfileValues)
				if p.distinct != distinct || len(p.bins) != min(gridProfileBars, distinct) {
					b.Fatal("missing local frequencies")
				}
			}
		})
	}
	b.Run("source-100000", func(b *testing.B) {
		distinct := 100_000
		answer := datasession.ColumnProfile{Distinct: &distinct, MoreValues: true}
		for i := range 32 {
			answer.Counts = append(answer.Counts, datasession.ProfileCount{Value: strconv.Itoa(i), Count: 1})
		}
		b.ReportAllocs()
		for b.Loop() {
			p := gridMatchedProfile{}
			p.valid = distinct
			p.frequencies(&answer)
			if len(p.bins) != gridProfileBars || p.bins[4].count != distinct-4 {
				b.Fatal("incomplete frequency total")
			}
		}
	})
}
