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

func TestVisualScienceGridFindRowNames(t *testing.T) {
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

		scale float64
	}{{"r-en", i18n.English, 900, 1}, {"r-zh", i18n.Chinese, 320, 2}, {"r-compact", i18n.English, 160, 2}, {"r-split", i18n.English, 550, 1.5}} {
		t.Run(tc.name, func(t *testing.T) {
			f := rowFindFixture(tc.lang)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 500}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.toggle"))
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.rowNames"))
			if err := d.Move(1, 1); err != nil {
				t.Fatal(err)
			}
			if err := d.Type("患者-甲"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 3 || g.active != 0 || len(f.sent) != 0 {
				t.Fatal("incorrect search scope")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-find-rows-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
