//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualSciencePackageSources(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, w := scienceHarness(t, tc.theme, tc.lang)
			lock := filepath.Join(h.app.project.root, "renv.lock")
			if err := os.WriteFile(lock, []byte(packageSourceFixture), 0600); err != nil {
				t.Fatal(err)
			}
			openPackageSourceFixture(t, h)
			capture := func(name string) {
				t.Helper()
				h.redraw()
				h.settleChain()
				if err := w.Screenshot(filepath.Join(dir, "science-sources-"+name+"-"+tc.theme+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			capture("project")
			if err := w.Resize(minWindowWidth, minWindowHeight); err != nil {
				t.Fatal(err)
			}
			capture("compact")
			h.app.settings.Science.CRANMirror, h.app.settings.Science.RRepositories = "", ""
			if err := os.WriteFile(lock, []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
			h.click(center(h.popupHit(h.shared("ui.refresh"))))
			capture("session")
		})
	}
}
