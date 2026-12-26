//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridProjectionFilter(t *testing.T) {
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
		{"R", i18n.English, false, 820, 760},
		{"SAS", i18n.Chinese, true, 320, 520},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := projectedPinGrid(tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			w, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(w.Close)
			d := w.Driver()
			analysisPaint(t, d)
			g.startCells(1, 3, false)
			g.extendCells(0, 3)
			analysisPaint(t, d)
			r, ok := g.cellRect(0, 3)
			if !ok {
				t.Fatal("missing pinned cell")
			}
			point := center(r)
			if err := d.ClickButton(point.X, point.Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			for _, key := range []string{"desktop.science.grid.keep.only", "desktop.science.grid.keep.exclude"} {
				hit := gridScrollHit(t, d, i18n.Shared(tc.lang, key))
				if hit.Disabled || hit.Role != gfx.RoleMenuItem || hit.Bounds.Width <= 0 || hit.Bounds.Right() > float32(tc.width) || hit.Bounds.Bottom() > float32(tc.height) {
					t.Fatalf("unreachable pin command %s: %v", key, hit.Bounds)
				}
			}
			if err := w.Screenshot(filepath.Join(dir, "science-grid-projection-filter-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
