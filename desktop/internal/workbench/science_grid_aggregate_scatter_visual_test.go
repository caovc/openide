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
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridScatter(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name          string
		lang          i18n.Language
		width, height int
		dark, sas     bool
		scale         float64
	}{
		{"r-en", i18n.English, 960, 570, false, false, 1},
		{"sas-zh", i18n.Chinese, 320, 520, true, true, 2},
		{"r-split", i18n.English, 230, 460, true, false, 1.5},
		{"sas-compact", i18n.English, 160, 520, false, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			columns := []datasession.Column{{Name: "height_cm", Type: "numeric"}, {Name: "weight_kg", Type: "numeric"}}
			if tc.sas {
				columns[0].Length, columns[1].Length = 8, 8
			}
			rows := make([][]*string, 90)
			for i := range rows {
				x := 140 + (i*23)%52
				y := x - 104 + (i*7)%23
				rows[i] = []*string{new(strconv.Itoa(x)), new(strconv.Itoa(y))}
			}
			rows[4][0], rows[5][1] = nil, new("Inf")
			f := newAnalysisGrid(gridQualityPage(columns, rows), datasession.Request{}, tc.lang, tc.dark)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(g.Len()-1, 2)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			chart := openGridScatter(t, d, g)
			capture := func(stage string) {
				t.Helper()
				if err := win.Screenshot(filepath.Join(dir, "science-grid-scatter-"+tc.name+"-"+stage+".png")); err != nil {
					t.Fatal(err)
				}
			}
			capture("point")
			dragGridScatter(t, d, chart, gfx.Point{X: .23, Y: .72}, gfx.Point{X: .59, Y: .29})
			if chart.count < 1 || chart.count >= len(chart.points) || len(f.sent) != 0 {
				t.Fatal("no visible subset or unexpectedly read the session")
			}
			capture("box")
		})
	}
}
