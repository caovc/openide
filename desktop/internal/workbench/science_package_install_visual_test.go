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
			v := &h.app.project.science.panels.installer
			v.input.SetText("dplyr, ggplot2, localOnly, tidyr")
			h.redraw()
			h.click(center(h.popupHit(h.format("desktop.science.install.selected", map[string]string{"count": "4"}))))
			h.settleChain()
			if !v.selection.shown || len(v.selection.rows) != 4 {
				t.Fatal("expected selected package list")
			}
			if err := w.Screenshot(filepath.Join(dir, "science-install-selected-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
			if err := w.Resize(320, 560); err != nil {
				t.Fatal(err)
			}
			h.redraw()
			h.settleChain()
			if err := w.Screenshot(filepath.Join(dir, "science-install-narrow-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
