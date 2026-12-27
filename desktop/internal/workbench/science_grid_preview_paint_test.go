package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func gridPreviewFixture(n, fields int, lang i18n.Language, dark bool) *analysisGrid {
	columns := make([]datasession.Column, fields)
	for i := range columns {
		columns[i] = datasession.Column{Name: "visit_" + strconv.Itoa(i+1), Type: "numeric"}
	}
	columns[0] = datasession.Column{Name: "site", Type: "character"}
	columns[1] = datasession.Column{Name: "dose_mg", Type: "numeric"}
	columns[2] = datasession.Column{Name: "observation", Type: "character"}
	rows := make([][]*string, n)
	for r := range rows {
		row := make([]*string, fields)
		for j := range row {
			row[j] = new(strconv.Itoa(1000 + r + j))
		}
		row[0] = new([]string{"Seattle", "NY", "Montreal", "San Francisco", "南京"}[r%5])
		row[1] = new([]string{"2", "12.75", "100.03125", "7", "15.5"}[r%5])
		row[2] = new([]string{"Review", "Stable", "First visit after medication adjustment", "NA", ""}[r%5])
		if r%5 == 3 {
			row[1] = nil
		}
		rows[r] = row
	}
	table := gridQualityPage(columns, rows)
	table.SourceTotal = new(n)
	return newAnalysisGrid(table, datasession.Request{}, lang, dark)
}

func previewGridSlice(tb testing.TB, g *scienceGrid) {
	tb.Helper()
	names := make([]string, len(g.page.Columns))
	for i := range names {
		names[i] = strconv.Itoa(i + 1)
	}
	g.slice.open = true
	g.slice.draft.SetText("1-" + strconv.Itoa(g.Len()) + " | " + strings.Join(names, ","))
	if issue := g.applyLoadedSlice(); issue != "" {
		tb.Fatal(issue)
	}
}

func BenchmarkScienceGridPreviewPaint(b *testing.B) {
	for _, tc := range []struct {
		name       string
		rows, cols int
		swap       bool
	}{{"slice-100x6", 100, 6, false}, {"slice-1500x30", 1500, 30, false}, {"transpose-12x12", 12, 12, true},
		{"transpose-100x30", 100, 30, true}, {"transpose-500x50", 500, 50, true}} {
		b.Run(tc.name, func(b *testing.B) {
			f := gridPreviewFixture(tc.rows, tc.cols, i18n.English, false)
			g := &f.tab.grid
			if tc.swap {
				g.startCells(0, 1, false)
				g.extendCells(tc.rows-1, tc.cols)
				g.toggleTranspose()
				if !g.transpose.on {
					b.Fatal("no transposed data")
				}
			} else {
				previewGridSlice(b, g)
			}
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 960, Height: 610}), nil)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(d.Close)
			if err := d.Pump(); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := d.Paint(); err != nil {
					b.Fatal(err)
				}
			}
			if len(f.sent) != 0 || !g.slice.on && !g.transpose.on {
				b.Fatal("preview replaced the accepted table")
			}
		})
	}
}

func BenchmarkScienceGridTransposeFirstPaint(b *testing.B) {
	for _, tc := range []struct {
		name       string
		rows, cols int
	}{{"12x12", 12, 12}, {"100x30", 100, 30}, {"500x50", 500, 50}} {
		b.Run(tc.name, func(b *testing.B) {
			f := gridPreviewFixture(tc.rows, tc.cols, i18n.English, false)
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(tc.rows-1, tc.cols)
			g.toggleTranspose()
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 960, Height: 610}), nil)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(d.Close)
			if err := d.Pump(); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				g.transpose.view = nil
				if err := d.Paint(); err != nil {
					b.Fatal(err)
				}
			}
			if len(f.sent) != 0 || g.transpose.view == nil || len(g.transpose.view.columns) != tc.rows+1 {
				b.Fatal("wrong local swap")
			}
		})
	}
}
