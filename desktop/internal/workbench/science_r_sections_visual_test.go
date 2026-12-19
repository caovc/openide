//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualScienceRSections(t *testing.T) {
	out := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if out == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR to capture R script navigation")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	const source = "# Load measurements ----\nlengths <- iris$Sepal.Length\n\n" +
		"## Center and scale ====\nstandardize <- function(x) {\n  (x - mean(x)) / sd(x)\n}\n" +
		"scaled <- standardize(lengths)\n\n# Plot distribution ####\nhist(scaled, col = 'steelblue')\n"
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.theme, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			p, d := openSyncDocumentText(t, h, h.app.project.root, "measurements.R", source)
			h.await("R section navigation", func() bool { return d.folds.sections != nil })
			at := strings.Index(source, "standardize <-")
			d.view.SetSelection(at, at)
			h.redraw()
			h.clickLabeled(h.shared("desktop.science.rSections.open"))
			if mode.theme == "dark" {
				h.popupClick(h.shared("desktop.science.rSections.collapse"))
				h.settleChain()
				if !d.view.Folded(3) {
					t.Fatal("the current section stayed expanded")
				}
				h.clickLabeled(h.shared("desktop.science.rSections.open"))
				h.popupHit(h.shared("desktop.science.rSections.expand"))
			} else {
				h.popupHit(h.shared("desktop.science.rSections.collapse"))
			}
			if p.science.client != nil || d.dirty() {
				t.Fatal("browsing headings ran the script or edited the source")
			}
			if err := window.Screenshot(filepath.Join(out, "science-r-sections-"+mode.theme+"-"+mode.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
