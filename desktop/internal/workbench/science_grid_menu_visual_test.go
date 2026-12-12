//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceGridMenu(t *testing.T) {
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
			p, page := h.app.project, scienceGridMenuPage()
			h.app.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name})
			h.redraw()
			h.settleChain()
			g := &p.science.tables.recent.grid
			shot := func(name string) {
				t.Helper()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-grid-menu-"+name+"-"+style.theme+"-"+style.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			rect, ok := g.state.CellRect(1, 2)
			if !ok {
				t.Fatal("grid cell not visible")
			}
			h.sendClick(center(rect))
			if err := h.driver.Key(gfx.KeyDown, gfx.ModifierShift); err != nil {
				t.Fatal(err)
			}
			h.sendNamed(h.shared("desktop.scienceGrid.actions"))
			shot("actions")
			h.sendNamed(h.shared("desktop.science.grid.headers"))
			shot("headers")
			h.sendNamed(h.shared("desktop.science.grid.headerLabels"))
			h.settleChain()
			if g.headerMode() != gridHeaderLabels || g.actionsOpen {
				t.Fatal("label choice did not update the grid")
			}
			h.sendNamed(h.shared("desktop.science.grid.overview"))
			h.settleChain()
			h.typeText("tree")
			if len(g.overview.matches) != 2 {
				t.Fatal("search did not find both labels")
			}
			shot("search")
		})
	}
}
