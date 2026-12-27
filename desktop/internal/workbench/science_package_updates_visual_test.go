//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualSciencePackageUpdates(t *testing.T) {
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
			u := prepareSciencePackageUpdates(t, h)
			h.app.project.science.packages[1].NamespaceOnly = true
			u.reconcile(h.app.project.science.packages)
			h.redraw()
			h.settleChain()
			if err := w.Screenshot(filepath.Join(dir, "science-packages-namespace-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
			h.clickLabeled(h.shared("desktop.science.updates.review"))
			d := u.dialog
			if d == nil {
				t.Fatal("missing update dialog")
			}
			capture := func(step string) {
				t.Helper()
				h.redraw()
				h.settleChain()
				if err := w.Screenshot(filepath.Join(dir, "science-updates-"+step+"-"+tc.theme+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			h.clickLabeled(h.shared("desktop.science.updates.selectVisible"))
			capture("selection")
			for _, item := range u.index {
				status := "planned"
				if item.Loaded || item.NamespaceOnly {
					status = "restart"
				}
				d.plan = append(d.plan, datasession.PackageUpgrade{Name: item.Name, Version: item.Version, Available: item.Available, Status: status, Repository: "https://cloud.r-project.org/src/contrib", Library: "/Users/research/R/library"})
			}
			d.step, d.approval = upgradeReview, 1
			capture("plan")
			if err := w.Resize(minWindowWidth, minWindowHeight); err != nil {
				t.Fatal(err)
			}
			d.plan[0].Status = "unsupported-renv"
			d.plan[1].Status = "unsupported-source"
			capture("compact")
		})
	}
}
