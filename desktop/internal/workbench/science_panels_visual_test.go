//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
)

func TestVisualSciencePanels(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"dark", "light"} {
		for _, lang := range []string{"en", "zh-Hans"} {
			t.Run(theme+"-"+lang, func(t *testing.T) {
				h, window := scienceHarness(t, theme, lang)
				s := &h.app.project.science
				s.console = "> data <- iris\n> fit <- lm(Sepal.Width ~ Sepal.Length, data)\n> coef(fit)\n (Intercept) Sepal.Length\n  3.4189468   -0.0618848\n> print(y)\n! object 'y' not found\n"
				s.panels.remember("coef(fit)")
				s.log = "R version 4.5.1\nLoading required package: htmlwidgets\nAttaching package: dplyr\n"
				s.objects = []datasession.Object{
					{Name: "data", Type: "data.frame", Summary: "150 × 5", Table: true, Rows: 150, Columns: 5},
					{Name: "fit", Type: "lm", Summary: "List of 12"},
					{Name: "points", Type: "plotly", Summary: "List of 8", Widget: true},
					{Name: "species", Type: "factor", Summary: "setosa versicolor virginica"},
				}
				s.packages = []datasession.Package{
					{Name: "base", Version: "4.5.1", Description: "The R Base Package", Loaded: true},
					{Name: "dplyr", Version: "1.1.4", Description: "A Grammar of Data Manipulation", Loaded: true},
					{Name: "ggplot2", Version: "4.0.1", Description: "Create Elegant Data Visualisations Using the Grammar of Graphics"},
					{Name: "htmlwidgets", Version: "1.6.4", Description: "HTML Widgets for R"},
					{Name: "renv", Version: "1.1.5", Description: "Project Environments"},
				}
				s.panels.topic = "linear"
				s.help = "stats::lm\tFitting Linear Models\nstats::glm\tFitting Generalized Linear Models\nstats::nls\tNonlinear Least Squares\n"
				for _, tab := range []string{"console", "log", "variables", "packages", "help"} {
					h.app.openToolWindow(map[string]string{"console": itemScience, "log": itemScienceLog, "variables": itemScienceVariables, "packages": itemSciencePackages, "help": itemScienceHelp}[tab])
					h.app.invalidator.Invalidate()
					h.settleChain()
					if err := window.Screenshot(filepath.Join(dir, "science-panels-"+tab+"-"+theme+"-"+lang+".png")); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
