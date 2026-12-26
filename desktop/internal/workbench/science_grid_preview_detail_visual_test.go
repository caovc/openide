//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridPreviewDetail(t *testing.T) {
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
	}{{"en-160", 160, i18n.English, false, 2}, {"zh-320", 320, i18n.Chinese, true, 2}, {"en-960", 960, i18n.English, false, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridPreviewFixture(24, 6, tc.lang, tc.dark)
			g := &f.tab.grid
			entry := "Observation recorded at the second visit.\n\nSite coordinator confirmed the revised dose. Keep the original appointment and call after seven days.\n"
			if tc.lang == i18n.Chinese {
				entry = "第二次随访记录\n\n研究中心已核对调整后的剂量。保留原定的复查安排，并在七天后电话回访。\n"
			}
			g.page.Rows[2][2] = new(strings.Repeat(entry+"\n", 180))
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 580}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			previewGridSlice(t, g)
			analysisPaint(t, d)
			v := g.slice.view
			v.reveal(3, g.viewport)
			analysisPaint(t, d)
			previewGridClick(t, d, v, 2, 3)
			shot := func(part string) {
				t.Helper()
				if err := win.Screenshot(filepath.Join(dir, "science-grid-preview-"+part+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("shortened")
			// Keep the pointer away from the dialog's position tooltip.
			if err := d.Move(1, 1); err != nil {
				t.Fatal(err)
			}
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.previewDetail == nil {
				t.Fatal("missing original-value dialog")
			}
			shot("original")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.nextPart"))
			if g.previewDetail.start == 0 {
				t.Fatal("could not read the next part")
			}
		})
	}
}
