//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceHeaderFit(t *testing.T) {
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "en-US", 1}, {"dark", "zh-Hans", 2}} {
		t.Run(tc.lang, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			a, p := h.app, h.app.project
			openAgentContextFile(t, h, "analysis.R", "mean(1:5)\n")
			s := &p.science
			s.client = datasession.New(p.ctx, &integrations.R, p.root)
			t.Cleanup(func() { s.client.Close(); s.client = nil })
			s.activeRRecord().name = "R 1"
			s.activeRRecord().version = "4.6.2"
			a.selectScienceTool(p, itemScience)
			if err := h.driver.Resize(980, 780); err != nil {
				t.Fatal(err)
			}
			h.redraw()
			h.settleChain()
			checkScienceHeaderFit(t, h, true)
			capture := func(stage string) {
				if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					if err := window.Screenshot(filepath.Join(dir, "openide-r-header-"+stage+"-"+tc.lang+".png")); err != nil {
						t.Fatal(err)
					}
				}
			}
			capture("script")
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			a.layout.right = 430
			a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
			a.selectScienceTool(p, itemScience)
			h.redraw()
			h.settleChain()
			checkScienceHeaderFit(t, h, true)
			capture("side")
			// The active name remains a working picker after the console joins
			// Plots, Viewer and Help in their separately docked group.
			picker := scienceCompactConsolePicker(t, h, scienceConsoleHeaderHits(t, h))
			h.click(center(picker))
			h.settleChain()
			h.popupClick(a.toolTitle(catalog[catalogIndex[itemSciencePlots]]))
			h.settleChain()
			if !a.chrome.isOpen(catalogIndex[itemSciencePlots]) {
				t.Fatal("the compact panel selector did not switch to Plots")
			}
		})
	}
}
