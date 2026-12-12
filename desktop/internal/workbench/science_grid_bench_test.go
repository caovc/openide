package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/uistyle"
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
