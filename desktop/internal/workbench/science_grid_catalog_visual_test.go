//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/headless"
)

func TestVisualScienceGridCatalog(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		dark  bool
		width int
	}{
		{"light-zh-Hans", i18n.Chinese, false, 980},
		{"dark-en", i18n.English, true, 840},
		{"narrow-light-en", i18n.English, false, 310},
		{"narrow-dark-zh-Hans", i18n.Chinese, true, 280},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab, cols := gridCatalogFixture(tc.lang)
			g := &tab.grid
			tab.receiveCatalog(g.catalogRequest(), datasession.Response{OK: true, Schema: cols})
			cfg := gridCatalogPage(tab, tc.dark, tc.width, func(r datasession.Request) { t.Fatalf("local search requested %q", r.Op) })
			window, err := headless.Open(cfg, nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			if err := d.Pump(); err != nil {
				t.Fatal(err)
			}
			gridFindClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.overview"))
			if err := d.Type("score"); err != nil {
				t.Fatal(err)
			}
			if err := d.Pump(); err != nil {
				t.Fatal(err)
			}
			gridCatalogSelectFollowup(t, d, g, tc.width)
			if err := window.Screenshot(filepath.Join(dir, "science-grid-catalog-"+tc.name+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
