//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceGrid(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"light", "dark"} {
		for _, language := range []string{"en", "zh-Hans"} {
			t.Run(theme+"-"+language, func(t *testing.T) {
				h, window := scienceHarness(t, theme, language)
				page := &datasession.Table{
					Name: "measurements", Total: 24650, TotalColumns: 34, Rows: make([][]*string, 100),
					Columns: []datasession.Column{
						{Name: "id", Type: "integer"}, {Name: "station", Type: "character"}, {Name: "depth_m", Type: "numeric", Label: "Depth below surface", Length: 8, Format: "8.1"},
						{Name: "temp_c", Type: "numeric"}, {Name: "oxygen", Type: "numeric"}, {Name: "region", Type: "factor"},
						{Name: "date", Type: "Date"}, {Name: "verified", Type: "logical"}, {Name: "sensor", Type: "character"},
					},
				}
				for i := range page.Rows {
					id, station := strconv.Itoa(1001+i), "Buoy "+strconv.Itoa(i%14+1)
					depth := strconv.Itoa(5 * i)
					temp, oxygen := strconv.FormatFloat(19.4-float64(i)*0.1, 'f', 1, 64), strconv.FormatFloat(5.5+float64(i%8)*0.2, 'f', 1, 64)
					region, date, valid, sensor := "North", "2026-11-06", "TRUE", "Optical"
					page.Rows[i] = []*string{&id, &station, &depth, &temp, &oxygen, &region, &date, &valid, &sensor}
				}
				page.Rows[2][4] = nil
				s := &h.app.project.science
				req := datasession.Request{Op: "table", Name: page.Name, SortColumn: 3, ColumnLimit: len(page.Columns)}
				h.app.showScienceTable(h.app.project, nil, page, req)
				h.app.invalidator.Invalidate()
				h.settleChain()
				rect, ok := s.tables.recent.grid.state.CellRect(1, 1)
				if !ok {
					t.Fatal("second row is not visible")
				}
				h.sendClick(center(rect))
				if !s.tables.recent.grid.selected.Has(1) {
					t.Fatal("the rendered row cannot be selected")
				}
				shot := func(name string) {
					t.Helper()
					if err := window.Screenshot(filepath.Join(dir, "science-grid-"+name+theme+"-"+language+".png")); err != nil {
						t.Fatal(err)
					}
				}
				shot("")
				for _, key := range []gfx.Key{gfx.KeyRight, gfx.KeyRight, gfx.KeyDown, gfx.KeyDown, gfx.KeyDown, gfx.KeyDown} {
					if err := h.driver.Key(key, gfx.ModifierShift); err != nil {
						t.Fatal(err)
					}
				}
				h.settleChain()
				g := &s.tables.recent.grid
				if g.active != 3 || g.selected.Len() != 5 || g.cells.anchorColumn != 1 {
					t.Fatalf("range %v, column %d, rows %d", g.cells, g.active, g.selected.Len())
				}
				shot("range-")
				h.sendNamed(h.shared("desktop.science.grid.overview"))
				h.settleChain()
				if !g.overview.open || g.overview.fields.Selected() != 2 {
					t.Fatal("overview did not follow the active column")
				}
				shot("overview-")
			})
		}
	}
}
