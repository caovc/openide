//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceGridCompare(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(style.theme+"-"+style.language, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.language)
			p, page := h.app.project, gridComparisonPage()
			h.app.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name, Offset: 100, ColumnOffset: 30})
			h.redraw()
			h.settleChain()
			g := &p.science.tables.recent.grid
			cell, ok := g.state.CellRect(0, 1)
			if !ok {
				t.Fatal("notes column not visible")
			}
			h.sendClick(center(cell))
			for range 2 {
				if err := h.driver.Key(gfx.KeyDown, gfx.ModifierShift); err != nil {
					t.Fatal(err)
				}
			}
			h.sendNamed(h.shared("desktop.scienceGrid.actions"))
			h.sendNamed(h.shared("desktop.science.grid.compare.title"))
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if !g.compare.open || len(g.compare.cells) != 3 {
					t.Fatalf("comparison not open for three cells, selected rows %d", g.selected.Len())
				}
				if err := window.Screenshot(filepath.Join(dir, "science-grid-compare-"+name+"-"+style.theme+"-"+style.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			shot("wide")
			if err := h.driver.Resize(660, 520); err != nil {
				t.Fatal(err)
			}
			shot("narrow")
			if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if g.compare.open || g.selected.Len() != 3 {
				t.Fatal("closing comparison changed grid selection")
			}
		})
	}
}
