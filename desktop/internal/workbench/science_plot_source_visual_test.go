//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualSciencePlotSource(t *testing.T) {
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
		width, height int
	}{
		{"narrow-en", i18n.English, 212, 350},
		{"narrow-zh", i18n.Chinese, 226, 350},
		{"medium-zh", i18n.Chinese, 352, 350},
		{"wide-en", i18n.English, 480, 52},
		{"wide-zh", i18n.Chinese, 380, 52},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, page := sciencePlotSourcePage(tc.lang, tc.width)
			window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			driver := window.Driver()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(driver.Pump())
			if tc.width < 380 {
				at := center(sciencePlotSourceToolbarHit(t, driver, i18n.Shared(a.language(), "desktop.science.viewer.more")).Bounds)
				must(driver.Click(at.X, at.Y))
				must(driver.Pump())
			}
			must(driver.Advance(180 * time.Millisecond))
			hit := sciencePlotSourceToolbarHit(t, driver, i18n.Shared(a.language(), "desktop.science.plotSource.open"))
			must(window.Screenshot(filepath.Join(dir, "science-plot-source-"+tc.name+".png")))
			if hit.Disabled || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) {
				t.Fatalf("clipped source action: %+v", hit)
			}
		})
	}
}
