//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVisualScienceObjects(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(tc.theme+"-"+tc.lang, func(t *testing.T) {
			h, window := scienceHarness(t, tc.theme, tc.lang)
			a, p := h.app, h.app.project
			defer a.closeScience(p)
			script := `report <- list(
  sample = iris,
  region = "North",
  rows = nrow(iris),
  trend = c(4.8, 5.1, 4.9, 5.3)
)
summary(report$sample$Sepal.Length)
`
			d := openAgentContextFile(t, h, "explore.R", script)
			a.runScience(p, d, true)
			h.settleChain()
			v := &p.science.panels.objects
			for i := range 2 {
				h.click(center(h.hit(v.tree.DisclosureID(i))))
				h.settleChain()
			}
			if len(v.rows) != 10 {
				t.Fatalf("expected nested columns, got %d: %s", len(v.rows), p.science.console)
			}
			if err := window.Screenshot(filepath.Join(dir, "science-objects-"+tc.theme+"-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
