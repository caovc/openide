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

func TestVisualScienceGridDrill(t *testing.T) {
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
		{"light-en", i18n.English, false, 960, 700},
		{"dark-zh", i18n.Chinese, true, 860, 640},
		{"narrow-en", i18n.English, true, 340, 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedAnalysisGrid(t, tc.lang, tc.dark)
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-drill-"+name+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.drill.open"))
			gridDrillReply(t, f, d, gridDrillDirectory())
			shot("directory")
			analysisClick(t, d, i18n.SharedFormat(tc.lang, "desktop.science.grid.drill.item", map[string]string{"index": "1"}))
			gridDrillReply(t, f, d, namedGridDrillFrame(0))
			shot("table")
			analysisClick(t, d, i18n.SharedFormat(tc.lang, "desktop.science.grid.drill.cell", map[string]string{"row": "1", "column": "2"}))
			f.reply(t, d, `{"ok":false,"error":"unsupported"}`)
			shot("unavailable")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.drill.back"))
			gridDrillReply(t, f, d, namedGridDrillFrame(0))
		})
	}
}
