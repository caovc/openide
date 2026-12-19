//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestVisualScienceDebugConsoleControls(t *testing.T) {
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "en-US", 1}, {"dark", "zh-Hans", 2}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			a, p := h.app, h.app.project
			capture := func(stage string) {
				t.Helper()
				if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					if err := window.Screenshot(filepath.Join(dir, "openide-r-actions-"+tc.theme+"-"+stage+".png")); err != nil {
						t.Fatal(err)
					}
				}
			}
			openAgentContextFile(t, h, "fit.R", "fit <- lm(mpg ~ wt, data = mtcars)\nsummary(fit)\n")
			h.settleChain()
			scienceConsoleActions(t, h, "run", "runFile", "debug", "start", "panelOptions")
			capture("inline")

			// Measure a dock, then maximize it without changing the window.
			a.layout.right = shellPanelMin
			a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
			a.selectScienceTool(p, itemScience)
			h.settleChain()
			scienceConsoleActions(t, h, "panelOptions")
			hits := scienceConsoleHeaderHits(t, h)
			scienceCompactConsolePicker(t, h, hits)
			if _, ok := hits[h.shared("desktop.science.debug")]; ok {
				t.Fatal("narrow console kept the inline debugger")
			}
			h.click(center(hits[h.shared("desktop.science.panelOptions")].Bounds))
			h.popupHit(h.shared("desktop.science.debug"))
			capture("menu")
			h.popupClick(h.shared("desktop.science.maximize"))
			h.settleChain()
			scienceConsoleActions(t, h, "run", "runFile", "debug", "start", "panelOptions")
			if p.science.client != nil || p.debug.activeSession() != nil {
				t.Fatal("resizing a console started a session")
			}
		})
	}
}
