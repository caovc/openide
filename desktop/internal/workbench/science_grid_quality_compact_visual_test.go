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
			f := newAnalysisGrid(gridQualityLongPage(), datasession.Request{ColumnOffset: 4030}, tc.lang, tc.sas || tc.width == 230)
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
			if q := f.tab.grid.overview.quality; q == nil || len(q.columns) != 7 || len(f.sent) != 0 {
				t.Fatal("no local quality summary")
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
