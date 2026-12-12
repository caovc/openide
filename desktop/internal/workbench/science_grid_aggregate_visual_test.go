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

func TestVisualScienceGridAggregate(t *testing.T) {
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
		dark, mixed   bool
	}{
		{"light-en", i18n.English, 1160, 580, false, false},
		{"dark-zh", i18n.Chinese, 1020, 520, true, true},
		{"narrow-en", i18n.English, 315, 458, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, page := gridAggregatePage(t, tc.lang, tc.dark, tc.mixed)
			if tc.width < 400 {
				g.state.Scroll.ScrollToX(300)
			}
			window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(d.Pump())
			anchor := center(gridScrollHit(t, d, i18n.Shared(tc.lang, "desktop.science.grid.aggregate.open")).Bounds)
			must(d.Click(anchor.X, anchor.Y))
			must(d.Pump())
			if !g.aggregate.open || g.aggregate.values[metricMean] != "2.5" {
				t.Fatal("missing score summary")
			}
			copyLabel := i18n.SharedFormat(tc.lang, "desktop.science.grid.aggregate.copy", map[string]string{"metric": metricMedian.label(tc.lang)})
			gridScrollHit(t, d, copyLabel)
			must(window.Screenshot(filepath.Join(dir, "science-grid-aggregate-"+tc.name+".png")))
		})
	}
}
