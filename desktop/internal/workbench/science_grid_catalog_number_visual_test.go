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

func TestVisualScienceGridCatalogNumber(t *testing.T) {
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
		sas           bool
		width, height int
	}{
		{"R", i18n.English, false, 780, 500},
		{"SAS", i18n.Chinese, true, 260, 460},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := wideOrdinalGrid(tc.lang, tc.sas)
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.overview"))
			if err := w.Screenshot(filepath.Join(dir, "science-grid-catalog-hint-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
			recordSearchKey(t, d, gfx.KeyEscape)
			label := searchWideOrdinal(t, d, f, tc.width)
			if hit := gridScrollHit(t, d, label); hit.Bounds.Bottom() > float32(tc.height) {
				t.Fatalf("jump below visible window: %+v", hit.Bounds)
			}
			if err := w.Screenshot(filepath.Join(dir, "science-grid-catalog-number-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
