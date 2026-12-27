//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceGridContext(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, lang string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(style.theme+"-"+style.lang, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.lang)
			p, data := h.app.project, scienceGridMenuPage()
			h.app.showScienceTable(p, nil, data, datasession.Request{
				Op: "table", Name: data.Name, SortColumn: 1,
				Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "5"}},
			})
			h.redraw()
			h.settleChain()
			g := &p.science.tables.recent.grid
			rect, ok := g.state.CellRect(1, 2)
			if !ok {
				t.Fatal("expected a visible species cell")
			}
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-grid-context-"+name+"-"+style.theme+"-"+style.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			h.rightClickAt(g.headings[3].rect)
			h.clickNamed(h.shared("desktop.science.grid.context.decimalPlaces"))
			h.pageHit(gridDecimalPlaceLabel(g.language, 8))
			shot("decimal-places")
			h.clickNamed(gridDecimalPlaceLabel(g.language, 4))
			if g.Cell(0, 3) != "7.1000" {
				t.Fatal("decimal place menu did not update height")
			}
			h.rightClickAt(g.headings[3].rect)
			h.clickNamed(h.shared("desktop.science.grid.context.restoreDecimals"))
			h.rightClickAt(rect)
			only := h.shared("desktop.science.grid.context.only")
			h.pageHit(only)
			if !h.shows(h.shared("desktop.science.grid.context.and")) {
				t.Fatal("menu did not explain how it combines filters")
			}
			shot("cell")
			h.clickNamed(only)
			if !g.open || len(g.filters) != 2 || g.filters[0].Value != "Maple" || p.science.client != nil {
				t.Fatal("the action did not preview the new rule before execution")
			}
			shot("draft")
		})
	}
}
