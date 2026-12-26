//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridAggregateDistribution(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		lang      i18n.Language
		width     int
		dark, sas bool
		scale     float64
	}{
		{"r-en", i18n.English, 960, false, false, 1},
		{"sas-zh", i18n.Chinese, 320, true, true, 2},
		{"r-split", i18n.English, 230, true, false, 1.5},
		{"sas-compact", i18n.English, 160, false, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAnalysisGrid(gridAggregateFixture(), datasession.Request{}, tc.lang, tc.dark)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.startCells(0, 4, false)
			g.extendCells(6, 3)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 530}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(tc.lang, id)) }
			click("desktop.science.grid.aggregate.open")
			click(gridSelectionDistribution)
			for _, name := range []string{"numeric", "text"} {
				if name == "text" {
					click("desktop.science.grid.aggregate.next")
				}
				analysisPaint(t, d)
				chart := g.aggregate.chart
				if chart == nil || len(chart.items) == 0 || len(f.sent) != 0 {
					t.Fatal("missing local chart")
				}
				analysisClick(t, d, chart.list.Label(1))
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-grid-distribution-"+tc.name+"-"+name+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
