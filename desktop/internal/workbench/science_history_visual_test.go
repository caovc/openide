//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceHistory(t *testing.T) {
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
			p := h.app.project
			for _, code := range []string{"flowers <- iris", "summary(flowers)", "plot(flowers$Sepal.Length)", "means <- aggregate(Sepal.Length ~ Species, flowers, mean)\nprint(means)"} {
				p.science.panels.remember(code)
			}
			h.app.selectScienceTool(p, itemScienceHistory)
			h.redraw()
			h.settleChain()
			if err := window.Screenshot(filepath.Join(dir, "science-history-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.app.layout.right = shellPanelMin
			h.app.reduceChrome(core.MoveChrome(itemScienceHistory, core.ZoneRightBottom, ""))
			h.app.selectScienceTool(p, itemScienceHistory)
			h.redraw()
			h.settleChain()
			if err := window.Screenshot(filepath.Join(dir, "science-history-narrow-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.clickShared("desktop.science.console.historySearch")
			h.typeText("iris")
			h.settleChain()
			if err := window.Screenshot(filepath.Join(dir, "science-history-search-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.app.layout.rightLower = shellPanelHeightMin
			h.redraw()
			h.settleChain()
			h.redraw()
			h.clickShared("desktop.science.history.details")
			h.settleChain()
			if err := window.Screenshot(filepath.Join(dir, "science-history-short-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.key(gfx.KeyEscape)
			h.app.layout.rightLower = shellColumnLowerDefault
			h.redraw()
			h.settleChain()
			h.redraw()
			h.clickShared("desktop.science.history.clearSearch")
			h.settleChain()
			path := filepath.Join(p.root, ".Rhistory")
			if err := os.WriteFile(path, []byte("z <- 18\nsummary(z)\n"), 0600); err != nil {
				t.Fatal(err)
			}
			historyQuestion(t, h, false, path)
			h.redraw()
			if err := window.Screenshot(filepath.Join(dir, "science-history-load-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.app.answerPrompt(nil)
			h.redraw()
			historyQuestion(t, h, true, path)
			h.redraw()
			if err := window.Screenshot(filepath.Join(dir, "science-history-replace-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.app.answerPrompt(nil)
			h.redraw()
			p.science.panels.topic = "lm"
			h.app.selectScienceTool(p, itemScienceHelp)
			h.settleChain()
			if err := window.Screenshot(filepath.Join(dir, "science-help-narrow-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
