//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridProfileOutliers(t *testing.T) {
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
	}{{"r-en-160", 160, i18n.English, false, 2}, {"sas-zh-320", 320, i18n.Chinese, true, 1.5}, {"r-en-860", 860, i18n.English, false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridOutlierFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 900}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			shot := func(suffix string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-grid-profile-outliers-"+tc.name+suffix+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			f.inspectColumn(t, d, "#32")
			shot("")
			analysisClick(t, d, gridSelectOutliersLabel(tc.lang, 4))
			shot("-selected")
			checkLoadedOutliers(t, g)
		})
	}
}
