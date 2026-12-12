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

func TestVisualScienceGridScroll(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		lang         i18n.Language
		width        int
		dark, failed bool
	}{
		{"light-en", i18n.English, 870, false, false},
		{"dark-zh", i18n.Chinese, 570, true, true},
		{"narrow-en", i18n.English, 310, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scienceGridScrollPage(tc.lang, tc.dark, 200)
			g := &f.grid
			g.setContinuous(true)
			if tc.failed {
				g.scrollFailed()
			}
			g.selectionDropped = tc.failed
			if !tc.failed {
				g.selected.Add(2)
			}
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 405}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			if err := d.Pump(); err != nil {
				t.Fatal(err)
			}
			if !gridScrollHit(t, d, i18n.Shared(tc.lang, "desktop.science.grid.scroll.toggle")).Checked {
				t.Fatal("scroll mode indicator missing")
			}
			if err := window.Screenshot(filepath.Join(dir, "science-grid-scroll-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
