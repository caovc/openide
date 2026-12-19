//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridAutoRefresh(t *testing.T) {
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
		dark          bool
		width, height int
	}{
		{"light-en", i18n.English, false, 960, 700},
		{"dark-zh", i18n.Chinese, true, 860, 640},
		{"narrow-en", i18n.English, true, 340, 480},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scoreAnalysisGrid(tc.lang, tc.dark)
			g := &f.tab.grid
			g.page.Refreshable = true
			window, err := headless.Open(ui.Configure(f.page, app.Config{Width: tc.width, Height: tc.height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			shot := func(name string) {
				t.Helper()
				if err := d.Move(1, 1); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := window.Screenshot(filepath.Join(dir, "science-grid-auto-refresh-"+name+"-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.actions"))
			shot("choice")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.refresh.enable"))
			if !g.auto.enabled || len(f.sent) != 0 {
				t.Fatal("could not enable without a read")
			}
			f.tab.markStale()
			g.auto.last = time.Date(2026, 10, 4, 12, 53, 47, 0, time.UTC)
			g.auto.pending = &gridRefreshRead{sent: true}
			s := &f.app.project.science
			g.readInterrupt = new(datasession.Interrupt)
			s.busy, s.interrupt = true, g.readInterrupt
			shot("updating")
			s.busy, s.interrupt, g.readInterrupt = false, nil, nil
			g.auto.cancel()
			g.refreshFailed, g.auto.failed = true, true
			shot("failed")
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.refresh.stop"))
			if g.auto.enabled || len(f.sent) != 0 || !g.stale {
				t.Fatal("pausing did not leave a stale page")
			}
		})
	}
}
