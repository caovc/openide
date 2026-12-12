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

func TestVisualScienceObjectPicker(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, environment string
		lang              i18n.Language
		dark              bool
		width             int
	}{
		{"global-light-en", "", i18n.English, false, 460},
		{"package-dark-zh", "package:stats", i18n.Chinese, true, 510},
		{"package-narrow-en", "package:stats", i18n.English, true, 222},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, page := scienceObjectPickerPage(tc.lang, tc.dark, tc.width, tc.environment)
			window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: 370}), nil, headless.Options{})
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
			shot := func(suffix string) {
				t.Helper()
				must(driver.Advance(180 * time.Millisecond))
				must(window.Screenshot(filepath.Join(dir, "science-env-"+tc.name+suffix+".png")))
			}
			shot("")
			at := center(scienceObjectPickerHit(t, driver, tc.lang).Bounds)
			must(driver.Click(at.X, at.Y))
			must(driver.Pump())
			if !page.Overlay() {
				t.Fatal("expected a searchable list")
			}
			shot("-open")
			if a.project.science.client != nil || a.project.science.panels.objects.environment != tc.environment {
				t.Fatal("opening the picker changed the workspace")
			}
		})
	}
}
