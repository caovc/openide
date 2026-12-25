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

func TestVisualScienceGridProfileSelect(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		width     int
		lang      i18n.Language
		sas, dark bool
		scale     float64
	}{
		{"r-en-160", 160, i18n.English, false, false, 2},
		{"sas-zh-230", 230, i18n.Chinese, true, true, 2},
		{"sas-en-320", 320, i18n.English, true, false, 1.5},
		{"r-zh-860", 860, i18n.Chinese, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridProfileRangeFixture(tc.lang, tc.sas, tc.dark)
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 590}), nil, headless.Options{Scale: tc.scale})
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
				if err := win.Screenshot(filepath.Join(dir, "science-grid-profile-select-"+tc.name+suffix+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			f.inspectColumn(t, d, "#32")
			g := &f.tab.grid
			p := g.overview.profile
			dragProfileEdge(t, d, p, true, 3)
			dragProfileEdge(t, d, p, false, 1)
			shot("")
			analysisClick(t, d, gridProfileSelectLabel(g.language, 3))
			shot("-selected")
			if g.overview.open || g.selected.Len() != 3 || g.active != 2 || len(f.sent) != 0 {
				t.Fatal("missing local selection")
			}
		})
	}
}
