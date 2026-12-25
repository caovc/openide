//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridWhitespace(t *testing.T) {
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
		sas   bool
		scale float64
	}{
		{"r-en", i18n.English, false, 2},
		{"sas-zh", i18n.Chinese, true, 1.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := gridWhitespaceFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: 320, Height: 500}), nil, headless.Options{Scale: tc.scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			g.showGridWhitespace(true)
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.find.toggle"))
			if err := d.Type("East West"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			for _, width := range []int{320, 500, 960} {
				if err := d.Resize(width, 500); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				analysisPaint(t, d)
				if g.find.total != 1 || g.currentRow() != 5 || g.active != 1 || len(f.sent) != 0 {
					t.Fatal("bad highlight after resize")
				}
				if err := win.Screenshot(filepath.Join(dir, "science-grid-whitespace-"+tc.name+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
