//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestVisualStatusBarFitsWindow(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, look := range []struct{ theme, language string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(look.language, func(t *testing.T) {
			h, session := scienceHarness(t, look.theme, look.language)
			openSyncDocumentText(t, h, h.app.project.root, "analysis.R", "mean(1:10)\n")
			for _, width := range []int{640, 1200} {
				if err := h.driver.Resize(width, 520); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				if err := session.Screenshot(filepath.Join(out, "status-bar-"+look.language+"-"+strconv.Itoa(width)+".png")); err != nil {
					t.Fatal(err)
				}
				checkStatusBarFits(t, h, width)
			}
		})
	}
}
