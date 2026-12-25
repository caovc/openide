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

func TestVisualScienceGridMissing(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		width int
		sas   bool
		scale float64
	}{
		{"r-en", i18n.English, 500, false, 1},
		{"sas-zh", i18n.Chinese, 320, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridAggregateFixture()
			for i, row := range page.Rows {
				// A non-missing constant can have missing records.
				if i == 2 || i == 6 {
					row[4] = nil
				}
			}
			f := newAnalysisGrid(page, datasession.Request{}, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.toggleFrozenColumn(1)
			g.hideOtherColumns([]int{1, 2, 3})
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 520}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			analysisPaint(t, d)
			click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(tc.lang, id)) }
			capture := func(name string) {
				t.Helper()
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-missing-"+tc.name+"-"+name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			click("desktop.science.grid.overview")
			click("desktop.science.grid.quality.open")
			click("desktop.science.grid.quality.hideConstants")
			capture("quality")
			analysisClick(t, d, "2/8")
			capture("jump")
			if g.currentRow() != 2 || g.active != 5 || !g.columnShown(5) || g.columnShown(4) || len(f.sent) != 0 {
				t.Fatal("quality jump did not reveal just the target")
			}
			click("desktop.science.grid.find.toggle")
			if err := d.Type("上海"); err != nil {
				t.Fatal(err)
			}
			capture("find")
			if g.currentRow() != 4 || g.active != 4 || !g.columnShown(4) || g.columnShown(6) || len(f.sent) != 0 {
				t.Fatal("hidden matches should be visible during Find")
			}
		})
	}
}
