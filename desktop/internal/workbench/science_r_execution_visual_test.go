//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualScienceRExecution(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		theme, lang string
		width       int
	}{{"light", "en", 1440}, {"dark", "zh-Hans", minWindowWidth}} {
		t.Run(test.theme, func(t *testing.T) {
			h, window := scienceHarness(t, test.theme, test.lang)
			_, d := openSyncDocumentText(t, h, h.app.project.root, "score.R", rScoreScript)
			caret := strings.Index(rScoreScript, "score()")
			d.view.SetSelection(caret, caret)
			if err := h.driver.Resize(test.width, 720); err != nil {
				t.Fatal(err)
			}
			h.redraw()
			h.settleChain()
			var end float32
			for _, key := range []string{"runExpression", "runCell", "runAbove", "runNext"} {
				hit := h.pageHit(h.shared("desktop.science.rExecution." + key))
				if hit.Disabled || hit.Bounds.Width < 20 || hit.Bounds.X < end || hit.Bounds.Right() > float32(test.width) {
					t.Fatalf("unreachable R action %s at %+v", key, hit.Bounds)
				}
				end = hit.Bounds.Right()
			}
			if err := window.Screenshot(filepath.Join(out, "science-r-execution-"+test.theme+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
