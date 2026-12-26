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

func TestVisualScienceGridFindStartingColumn(t *testing.T) {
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
	}{{"r-en", i18n.English, 900, false, 1}, {"sas-zh", i18n.Chinese, 320, true, 2}, {"r-compact", i18n.English, 160, false, 2}, {"sas-split", i18n.English, 520, true, 1.5}} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridFindColumnFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 500}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.toggle"))
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.startOnly"))
			if err := d.Move(1, 1); err != nil {
				t.Fatal(err)
			}
			if err := d.Type("east"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 4 || g.active != 3 || len(f.sent) != 0 {
				t.Fatal("incorrect search scope")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-find-start-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
