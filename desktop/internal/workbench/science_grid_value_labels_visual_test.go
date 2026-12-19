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

func TestVisualScienceGridValueLabels(t *testing.T) {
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
		dark          bool
		width, height int
	}{
		{"light-en", i18n.English, false, 900, 680},
		{"dark-zh", i18n.Chinese, true, 840, 630},
		{"narrow-en", i18n.English, true, 340, 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := surveyGrid(t, tc.lang, tc.dark)
			g := &f.tab.grid
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-labels-"+name+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			openSurveyBook(t, f, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.valueLabels.toggle"))
			shot("book")
			g.overview.open = false
			g.startCells(0, 2, false)
			g.showDetail()
			if err := d.Move(float32(tc.width)/2, float32(tc.height)-55); err != nil {
				t.Fatal(err)
			}
			shot("detail")
		})
	}
}
