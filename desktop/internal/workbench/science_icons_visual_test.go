//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceTypeIcons(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lang  i18n.Language
		theme string
	}{
		{i18n.Chinese, "light"}, {i18n.English, "dark"},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			a, page := scienceCatalogPage(tc.lang, tc.theme == "dark", 655, itemScienceVariables)
			a.project.science.objects = []datasession.Object{
				{Name: "patients", Type: "tbl_df", Table: true, ChildCount: 5, Summary: "150 × 5"},
				{Name: "analysis", Type: "data.table", Table: true, ChildCount: 9, Summary: "120 × 9"},
				{Name: "covariance", Type: "matrix", Table: true, Summary: "4 × 4"},
				{Name: "cube", Type: "array", Summary: "[24]"},
				{Name: "visit", Type: "ordered", Summary: "baseline, week 1, week 2"},
				{Name: "arm", Type: "haven_labelled", Summary: "1, 1, 2, 2"},
				{Name: "enrolled", Type: "Date", Summary: "2026-09-01"},
				{Name: "elapsed", Type: "difftime", Summary: "[150]"},
				{Name: "fit", Type: "glm", Kind: "lm", Summary: "[30]", ChildCount: 30},
				{Name: "test", Type: "htest", Summary: "[10]", ChildCount: 10},
				{Name: "model", Type: "formula"},
				{Name: "daily", Type: "ts", Summary: "[365]"},
				{Name: "predictor", Type: "function", Summary: "(data, ...)"},
				{Name: "plot", Type: "ggplot", Summary: "[12]"},
				{Name: "interactive", Type: "plotly", Widget: true, Summary: "[8]"},
				{Name: "cache", Type: "environment"},
				{Name: "workflow", Type: "Pipeline", Kind: "r6"},
				{Name: "sparse", Type: "dgCMatrix", Kind: "s4"},
				{Name: "payload", Type: "raw", Summary: "af, 10, 09"},
				{Name: "optional", Type: "NULL", Summary: "NULL"},
			}
			window, err := headless.Open(ui.Configure(page, app.Config{Width: 655, Height: 650}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			if err := window.Driver().Pump(); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "science-types-"+tc.theme+"-"+tc.lang.Code()+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
