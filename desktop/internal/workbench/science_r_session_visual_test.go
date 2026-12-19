//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceRSessions(t *testing.T) {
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
			first := filepath.VolumeName(p.root) + filepath.FromSlash("/opt/R/4.4.3/bin/Rscript")
			second := filepath.VolumeName(p.root) + filepath.FromSlash("/opt/R/4.5.2/bin/Rscript")
			s.provider, s.launcher = &integrations.R, first
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			s.console = "R version 4.4.3\n> mean(iris$Sepal.Length)\n[1] 5.843333\n"
			s.activeRRecord().version = "4.4.3"
			if !a.addScienceRSession(p, second) {
				t.Fatal("failed to open the second console")
			}
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			s.console = "R version 4.5.2\n> flowers <- iris\n> nrow(flowers)\n[1] 150\n"
			s.activeRRecord().version = "4.5.2"
			s.objects = []datasession.Object{{Name: "flowers", Type: "data.frame", Summary: "150 × 5", Table: true, Rows: 150, Columns: 5}}
			s.rDiscovery = &scienceRDiscovery{choices: []scienceRChoice{
				{launcher: second, version: "4.5.2"}, {launcher: first, version: "4.4.3"},
			}}
			a.openToolWindow(itemScience)
			h.settleChain()
			// The standard layout has three identically labelled options
			// buttons. Open the console's menu while retaining all panes.
			p.scienceLayout.menu = itemScience
			h.redraw()
			h.popupClick(h.shared("desktop.science.session.new"))
			h.settleChain()
			h.popupHit("R 4.5.2")
			if err := window.Screenshot(filepath.Join(dir, "science-r-sessions-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
