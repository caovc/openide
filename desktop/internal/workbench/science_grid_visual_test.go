//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
						{Name: "id", Type: "integer"}, {Name: "station", Type: "character"}, {Name: "depth_m", Type: "numeric"},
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
				s.table = page
				h.app.openScienceTable(h.app.project)
				s.tableRequest = datasession.Request{Op: "table", Name: page.Name, SortColumn: 3, ColumnLimit: len(page.Columns)}
				h.app.invalidator.Invalidate()
				h.settleChain()
				rect, ok := s.grid.state.CellRect(1, 1)
				if !ok {
					t.Fatal("second row is not visible")
				}
				h.sendClick(center(rect))
				if !s.grid.selected.Has(1) {
					t.Fatal("the rendered row cannot be selected")
				}
				if err := window.Screenshot(filepath.Join(dir, "science-grid-"+theme+"-"+language+".png")); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
