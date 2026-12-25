//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func gridQualitySASPage() *datasession.Table {
	columns := []datasession.Column{
		{Name: "id", Type: "numeric", Length: 8},
		{Name: "status", Type: "character", Length: 16},
		{Name: "region", Type: "character", Length: 32},
		{Name: "arm", Type: "character", Length: 8},
		{Name: "score", Type: "numeric", Length: 8},
		{Name: "note", Type: "character", Length: 32},
		{Name: "visit", Type: "numeric", Length: 8},
	}
	rows := make([][]*string, 500)
	for i := range rows {
		rows[i] = []*string{new(strconv.Itoa(i + 1)), nil, nil, new("A"), new(strconv.Itoa(i % 7)), new("初访"), new("1")}
		if i%5 == 0 {
			rows[i][4] = nil
		}
		if i%2 == 0 {
			rows[i][5] = nil
		}
	}
	rows[0][2] = new("高风险地区")
	page := gridQualityPage(columns, rows)
	page.ColumnOffset, page.TotalColumns, page.SourceTotal = 4030, 4037, new(500)
	return page
}

func TestVisualScienceGridQualityCompact(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		width int
		lang  i18n.Language
		sas   bool
		scale float64
	}{
		{"r-en-160", 160, i18n.English, false, 2},
		{"r-zh-230", 230, i18n.Chinese, false, 1.5},
		{"sas-zh-320", 320, i18n.Chinese, true, 2},
		{"r-en-600", 600, i18n.English, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridQualityLongPage()
			if tc.sas {
				page = gridQualitySASPage()
			}
			f := newAnalysisGrid(page, datasession.Request{ColumnOffset: 4030}, tc.lang, tc.sas || tc.width == 230)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 550}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.overview"))
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.quality.open"))
			analysisPaint(t, d)
			q := f.tab.grid.overview.quality
			if q == nil || len(q.columns) != 7 || len(f.sent) != 0 {
				t.Fatal("no local quality summary")
			}
			if tc.sas && (q.rows != 500 || q.columns[0].missing != 500 || q.columns[1].missing != 499) {
				t.Fatal("incorrect SAS loaded denominator")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-quality-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
			analysisClick(t, d, i18n.Shared(tc.lang, qualitySelectAll))
			if !f.tab.grid.overview.quality.selectAll {
				t.Fatal("the missing-cell selector did not respond")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-quality-"+tc.name+"-all.png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
