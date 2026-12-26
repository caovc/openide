//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridPreviewNested(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		width      int
		lang       i18n.Language
		swap, dark bool
	}{
		{"slice-en", 160, i18n.English, false, false},
		{"transpose-zh", 320, i18n.Chinese, true, true},
		{"transpose-en", 900, i18n.English, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedAnalysisGrid(t, tc.lang, tc.dark)
			g := &f.tab.grid
			win, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: 580}), nil, headless.Options{Scale: 2})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(win.Close)
			d := win.Driver()
			previewNestedField(t, g, d, tc.swap)
			// Keep the pointer away from the dialog's position tooltip.
			if err := d.Move(1, 1); err != nil {
				t.Fatal(err)
			}
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.previewDetail == nil || len(f.sent) != 0 {
				t.Fatal("missing local summary")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-preview-summary-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
