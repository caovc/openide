//go:build vivahead && lithevisual

package settingswindow

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestVisualScienceSettings(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture data science preferences")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		page     pageID
		language i18n.Language
		theme    string
		windows  bool
	}{
		{"r-light", pageR, i18n.English, "light", false},
		{"r-dark", pageR, i18n.Chinese, "dark", false},
		{"sas-light", pageSAS, i18n.Chinese, "light", true},
		{"sas-platform", pageSAS, i18n.English, "dark", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := scienceSettingsWindow(tc.language, tc.theme, tc.page)
			w.science.windows = tc.windows
			session, err := headless.Open(w.config(), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(session.Close)
			d := &windowDriver{t: t, w: w, driver: session.Driver()}
			waitSettingsEffect(t, d, "launcher detection", func() bool { return w.science.draft(scienceSessionTool(tc.page)).work == nil })
			record := func(state string) {
				t.Helper()
				for _, hit := range d.driver.Snapshot().Hits {
					if !hit.IsLabel && hit.Bounds.X > sidebarWidth && hit.Bounds.X+hit.Bounds.Width > windowMinWidth+1 {
						t.Fatalf("control %q extends past minimum window width: %v", hit.Label, hit.Bounds)
					}
				}
				if err := session.Screenshot(filepath.Join(out, "science-settings-"+tc.name+"-"+state+".png")); err != nil {
					t.Fatal(err)
				}
			}
			record("default")
			if tc.page == pageR {
				start := i18n.Shared(tc.language, "desktop.science.preferences.autoStart")
				if !d.hit(start).Checked || !d.text(i18n.Shared(tc.language, "desktop.science.preferences.nextLayout")) {
					t.Fatal("automatic startup or its timing is missing at minimum width")
				}
				d.click(start)
				if err := session.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if d.hit(start).Checked {
					t.Fatal("automatic startup did not turn off")
				}
				record("manual")
				d.click(start)
				d.pump()
				d.click(i18n.Shared(tc.language, "desktop.science.preferences.rTitle"))
				d.typeText("relative/path/with spaces/Rscript")
				d.click(i18n.Shared(tc.language, "desktop.science.preferences.apply"))
				waitSettingsEffect(t, d, "invalid executable feedback", func() bool { return w.science.r.invalid })
				record("invalid")
				d.click(i18n.Shared(tc.language, "desktop.science.preferences.discard"))
				d.pump()
				label := func(key string) string { return i18n.Shared(tc.language, "desktop.science.repositories."+key) }
				d.click(label("mirror"))
				if err := session.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if !d.has(label("custom")) {
					t.Fatal("missing custom HTTPS mirror choice")
				}
				record("mirrors")
				d.click(label("tuna"))
				if err := session.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				d.click(label("extra"))
				d.typeText("https://r.example.org/analytics\nhttps://r.example.org/biology")
				d.pump()
				record("repositories")
				d.click(label("extra"))
				d.typeText("?")
				d.pump()
				record("repository-invalid")
				if err := d.driver.Scroll(gfx.ScrollEvent{X: 700, Y: 400, DeltaY: 1800, Precise: true}); err != nil {
					t.Fatal(err)
				}
				if err := session.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				d.hit(i18n.Shared(tc.language, "desktop.science.air.title"))
				record("air")
			}
		})
	}
}
