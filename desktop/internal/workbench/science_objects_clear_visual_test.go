//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceObjectsClear(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"dark", "en"}, {"light", "zh-Hans"}} {
		t.Run(tc.theme+"-"+tc.lang, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			prepareScienceObjectsClear(t, h)
			shot := func(stage string) {
				t.Helper()
				name := "science-objects-clear-" + stage + "-" + tc.theme + "-" + tc.lang + ".png"
				if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			}
			shot("filtered")
			openScienceObjectsClearPrompt(t, h)
			shot("confirm")
			h.clickLabeled(h.shared("desktop.science.objects.clearConfirm"))
			h.settleChain()
			if s := &h.app.project.science; s.client == nil || s.busy || len(s.objects) != 0 {
				t.Fatalf("expected an empty environment: %s %s", s.console, s.log)
			}
			shot("empty")
		})
	}
}
