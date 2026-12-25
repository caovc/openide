//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceRWorkspace(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			exerciseRWorkspace(t, h, func(stage string) {
				name := "science-workspace-" + stage + "-" + tc.lang + ".png"
				if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}
