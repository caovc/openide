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

func TestVisualScienceGridPreviewAxes(t *testing.T) {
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
		dark  bool
		scale float64
	}{{"en-960", 960, i18n.English, false, 1}, {"zh-320", 320, i18n.Chinese, true, 2}} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridPreviewFixture(12, 6, tc.lang, tc.dark)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 580}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			shot := func(mode string) {
				t.Helper()
				analysisPaint(t, d)
				if err := win.Screenshot(filepath.Join(dir, "science-grid-"+mode+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			previewGridSlice(t, g)
			shot("slice")
			g.restoreSlice()
			g.slice.open = false
			g.startCells(0, 1, false)
			g.extendCells(4, 6)
			g.toggleTranspose()
			shot("transpose")
			if !g.transpose.on || len(f.sent) != 0 {
				t.Fatal("lost transposed selection")
			}
		})
	}
}
