//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceDebugRGutterDraft(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "en-US"}, {"dark", "zh-Hans"}} {
		t.Run(tc.language, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.language, 1)
			a := h.app
			doc := openDebugRLocalScript(t, h, "score.R", "score <- function(x) {\n   round(x)\n}\n")
			openDebugRGutter(t, h, doc, 2)
			add := h.shared("desktop.science.debug.addPoint")
			if !h.showsFitted(add) {
				t.Fatal("the R breakpoint action was clipped")
			}
			h.popupClick(add)
			h.settleChain()
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-draft-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			if !h.showsWrapped(h.shared("desktop.science.debug.addPointHint")) || !h.pageHit(a.text.Debug.Breakpoint.Save).Disabled {
				t.Fatal("missing draft instructions or enabled empty save")
			}
		})
	}
}
