//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
)

// Capture the integrated native layout from a real interpreter, including
// the query result, editor tab, console history and graphics device.
func TestVisualScienceWorkspace(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ theme, language string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(v.theme+"-"+v.language, func(t *testing.T) {
			h, window := scienceHarness(t, v.theme, v.language)
			a, p := h.app, h.app.project
			defer a.closeScience(p)
			const script = `flowers <- iris
species <- levels(flowers$Species)
model <- lm(Petal.Length ~ Sepal.Length, flowers)
palette <- c("#4578D4", "#E88E36", "#159A82")
par(mar = c(4.4, 4.3, 1.2, 1.2), las = 1, bty = "l")
with(flowers, plot(Sepal.Length, Petal.Length, pch = 19,
     col = palette[Species], cex = 1.35,
     xlab = "Sepal length (cm)", ylab = "Petal length (cm)"))
legend("topleft", species, col = palette, pch = 19, bty = "n")
aggregate(Petal.Length ~ Species, flowers, mean)
`
			d := openAgentContextFile(t, h, "explore.R", script)
			a.runScience(p, d, true)
			h.settleChain()
			if p.science.plotCanvas == nil || p.science.plotCanvas.state != canvasReady {
				t.Fatalf("plot missing: %s", p.science.console)
			}
			a.sendScience(p, datasession.Request{Op: "table", Name: "flowers", SortColumn: 1, Descending: true})
			h.settleChain()
			if !p.scienceTableOpen() || p.science.tables.recent.page.Total != 150 || !a.chrome.isOpen(catalogIndex[itemScienceVariables]) {
				t.Fatal("expected variables and the table together")
			}
			write := func(name string) {
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "openide-"+name+"-"+v.theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
			write("workspace")
			a.selectDocument(p, d.id)
			write("script")
		})
	}
}
