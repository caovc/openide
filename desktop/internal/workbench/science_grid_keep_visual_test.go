//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceGridKeep(t *testing.T) {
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
			data.QueryVersion = 1
			data.Rows[2][1] = data.Rows[0][1]
			h.app.showScienceTable(p, nil, data, datasession.Request{Op: "table", Name: data.Name, SortColumn: 1,
				Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "5"}}})
			h.redraw()
			h.settleChain()
			g := &p.science.tables.recent.grid
			rect, ok := g.state.CellRect(0, 2)
			if !ok {
				t.Fatal("expected a visible species cell")
			}
			h.click(center(rect))
			for range 2 {
				if err := h.driver.Key(gfx.KeyDown, ui.Shift); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
			}
			h.rightClickAt(rect)
			exclude := h.shared("desktop.science.grid.keep.exclude")
			if g.selected.Len() != 3 || h.pageHit(exclude).Disabled || !h.shows("Aspen") || !h.shows("Maple") {
				t.Fatal("missing multiple-cell selection or its actions")
			}
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-grid-keep-"+name+"-"+style.theme+"-"+style.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("selection")
			h.clickNamed(exclude)
			if !g.open || len(g.filters) != 2 || g.filters[0].Op != "not_in" || !slices.Equal(g.filters[0].Values, []string{"Aspen", "Maple"}) || p.science.client != nil {
				t.Fatalf("expected a deduplicated exclusion draft: %+v", g.filters)
			}
			shot("draft")
		})
	}
}
