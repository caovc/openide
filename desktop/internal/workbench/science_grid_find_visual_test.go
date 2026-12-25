//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func TestVisualScienceGridFind(t *testing.T) {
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
		{"light-en", i18n.English, false, 840},
		{"dark-zh", i18n.Chinese, true, 640},
		{"narrow-en", i18n.English, true, 260},
		{"compact-zh", i18n.Chinese, false, 160},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, config := gridFindPage(t, tc.lang, tc.dark, 8, tc.width)
			scale := 1.0
			if tc.width == 160 {
				scale = 2
			}
			window, err := headless.Open(config, nil, headless.Options{Scale: scale})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			d := window.Driver()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			click := func(key string) { t.Helper(); gridFindClick(t, d, i18n.Shared(tc.lang, key)) }
			must(d.Pump())
			if tc.width < 360 {
				click("desktop.science.grid.filterRows")
				must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+"-filter.png")))
				must(d.Key(gfx.KeyEscape, 0))
				must(d.Pump())
			}
			click("desktop.science.grid.find.toggle")
			must(d.Type("上海"))
			must(d.Pump())
			if g.find.total != 2 || g.currentRow() != 4 || g.Len() != 8 {
				t.Fatal("expected two matching cells in an unchanged eight-row table")
			}
			click("desktop.science.grid.find.next")
			if g.currentRow() != 5 || g.active != 2 || g.request.Query != "" {
				t.Fatal("next match changed the filter or the wrong cell")
			}
			must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+".png")))
			must(d.Type("x"))
			must(d.Pump())
			if g.find.total != 0 || g.Len() != 8 {
				t.Fatal("empty search results changed the table")
			}
			must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+"-empty.png")))
			click("desktop.science.grid.find.clear")
			click("desktop.editorFind.case")
			click("desktop.science.grid.find.whole")
			click("desktop.editorFind.regex")
			must(d.Type("E[ae]st"))
			awaitGridFind(t, d, g)
			if g.find.total != 4 || g.currentRow() != 0 || g.active != 3 {
				t.Fatal("expected four matching region codes")
			}
			must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+"-modes.png")))
			must(d.Type("["))
			awaitGridFind(t, d, g)
			if !g.find.field.Invalid || g.find.problem.at != 8 || g.find.total != 0 {
				t.Fatal("missing diagnostic for unclosed character class")
			}
			must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+"-error.png")))
			click("desktop.science.grid.find.clear")
			must(d.Type("E[ae]st"))
			awaitGridFind(t, d, g)
			click("desktop.science.grid.find.selectColumn")
			analysisPaint(t, d)
			if g.find.open || g.selected.Len() != 4 || g.active != 3 || !g.selected.Has(5) {
				t.Fatal("column matches were not selected")
			}
			must(window.Screenshot(filepath.Join(dir, "science-grid-find-"+tc.name+"-selected.png")))
		})
	}
}
