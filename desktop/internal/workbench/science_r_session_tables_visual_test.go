//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceRSessionTables(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.theme+"-"+mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			a, p := h.app, h.app.project
			s := &p.science
			t.Cleanup(func() { a.closeScience(p) })
			s.provider = &integrations.R
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			s.activeRRecord().version = "4.5.0"
			s.console = "R version 4.5.0\n> View(stations)\n"
			a.openToolWindow(itemScience)
			tab := sessionTable(t, a, "stations")
			h.redraw()
			if !a.addScienceRSession(p, "") {
				t.Fatal("second session rejected")
			}
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			s.activeRRecord().version = "4.2.2"
			s.console = "R version 4.2.2\n> View(stations)\n"
			sessionTable(t, a, "stations")
			if !a.selectScienceTable(p, tab) {
				t.Fatal("missing parked table")
			}
			snap := func(state string) {
				t.Helper()
				h.redraw()
				if err := window.Screenshot(filepath.Join(dir, "science-session-table-"+state+"-"+mode.theme+"-"+mode.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			snap("parked")
			h.clickLabeled(i18n.SharedFormat(a.language(), "desktop.science.session.switchTable", map[string]string{"name": s.rSessions[0].name}))
			if s.rActive != 0 || p.selectedScienceTable(p.docs.group) != tab {
				t.Fatal("table did not resume")
			}
			snap("resumed")
		})
	}
}
