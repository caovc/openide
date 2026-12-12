//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualSciencePackageInstall(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, w := scienceHarness(t, tc.theme, tc.lang)
			prepareSciencePackageInstall(t, h)
			if err := w.Screenshot(filepath.Join(dir, "science-install-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
