//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceBuild(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(tc.theme+"-"+tc.lang, func(t *testing.T) {
			scienceBuildTestCache(t)
			h, window := scienceHarness(t, tc.theme, tc.lang)
			scienceBuildFixture(t, h.app.project.root)
			showScienceBuild(t, h)
			runScienceBuildFromPanel(t, h)
			if err := window.Screenshot(filepath.Join(dir, "science-build-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
