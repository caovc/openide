//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceCatalogColumns(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, panel := range []struct{ key, tag string }{{itemSciencePackages, "packages"}, {itemScienceVariables, "objects"}} {
		for _, tc := range []struct {
			lang  i18n.Language
			theme string
			width int
		}{
			{i18n.Chinese, "dark", 655}, {i18n.English, "light", 655}, {i18n.Chinese, "light", 421}, {i18n.English, "dark", 222},
			{i18n.Chinese, "dark", 160}, {i18n.English, "light", 160},
		} {
			if tc.width == 160 && panel.key != itemSciencePackages {
				continue
			}
			name := "science-catalog-" + panel.tag + "-" + tc.theme + "-" + tc.lang.Code() + "-" + strconv.Itoa(tc.width)
			t.Run(name, func(t *testing.T) {
				_, page := scienceCatalogPage(tc.lang, tc.theme == "dark", tc.width, panel.key)
				height := 270
				if tc.width == 160 {
					height = 390
				}
				window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: height}), nil, headless.Options{})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(window.Close)
				if err := window.Driver().Pump(); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, name+".png")); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
