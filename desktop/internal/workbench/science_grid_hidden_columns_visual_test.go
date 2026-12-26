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

func TestVisualScienceGridHiddenColumns(t *testing.T) {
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
		dark  bool
		width int
	}{
		{"en", i18n.English, false, 720}, {"zh", i18n.Chinese, true, 300}, {"split", i18n.English, true, 160},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pinAnalysisGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			g.hideOtherColumns([]int{1, 2, 4, 6})
			g.suppressedConstants = []int{32, 33}
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 440}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			analysisPaint(t, d)
			gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.hidden.restore"))
			if err := w.Screenshot(filepath.Join(dir, "science-grid-hidden-columns-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
