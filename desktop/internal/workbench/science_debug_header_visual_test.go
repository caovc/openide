//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugConsoleControls(t *testing.T) {
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "en-US", 1}, {"dark", "zh-Hans", 2}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			p := h.app.project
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
			dockNarrowScienceConsole(t, h)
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
			session := pausedConsoleDebugger(t, h)
			name := h.shared("desktop.science.debug.showPaused")
			hint := h.app.debugFrameLabel(session, 1, "fit()")
			actions := scienceConsoleHeaderHits(t, h)
			if paused := actions[name]; paused.Disabled || !paused.Focusable || paused.Role != gfx.RoleButton || paused.Hint != hint {
				t.Fatalf("the paused session is not an accessible button: %+v", paused)
			}
			if _, launch := actions[h.shared("desktop.science.debug")]; launch {
				t.Fatal("a paused session also offered to launch the file")
			}
			capture("paused")
			h.click(center(actions[h.shared("desktop.science.restorePane")].Bounds))
			h.settleChain()
			actions = scienceConsoleHeaderHits(t, h)
			scienceCompactConsolePicker(t, h, actions)
			h.click(center(actions[h.shared("desktop.science.panelOptions")].Bounds))
			h.popupHit(name)
			if !h.showsFitted(hint) {
				t.Fatal("the narrow console menu omitted the separate R frame")
			}
			capture("paused-menu")
			h.popupClick(name)
			h.settleChain()
			if p.debug.activeSession() != session || p.debug.vars.frame != 1 || p.debug.section != debugSectionThreads ||
				!h.app.chrome.isOpen(catalogIndex[itemDebug]) || p.science.client != nil {
				t.Fatal("the menu did not return to the existing frame")
			}
		})
	}
}
