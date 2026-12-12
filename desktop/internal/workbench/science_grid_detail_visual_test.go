//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
)

func TestVisualScienceGridDetail(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language string }{{"dark", "zh-Hans"}, {"light", "en"}} {
		t.Run(style.theme+"-"+style.language, func(t *testing.T) {
			h, window := scienceHarness(t, style.theme, style.language)
			table := &datasession.Table{
				Name: "water_quality", Total: 10000, Rows: make([][]*string, 100),
				Columns: []datasession.Column{
					{Name: "sample", Type: "character"}, {Name: "pH", Type: "numeric"}, {Name: "temp_c", Type: "numeric"},
					{Name: "region", Type: "factor"}, {Name: "date", Type: "Date"}, {Name: "verified", Type: "logical"},
				},
			}
			table.TotalColumns = len(table.Columns)
			for i := range table.Rows {
				note := "QC-" + strconv.Itoa(100+i)
				pH, temp := strconv.FormatFloat(7.0+float64(i%4)*0.1, 'f', 1, 64), strconv.FormatFloat(19.8-float64(i%5)*0.5, 'f', 1, 64)
				region, date, flag := "North", "2026-11-06", "TRUE"
				if i == 2 {
					note += "\nRecheck at noon"
					flag = "FALSE"
				}
				table.Rows[i] = []*string{&note, &pH, &temp, &region, &date, &flag}
			}
			table.Rows[2][2] = nil
			p := h.app.project
			p.science.table = table
			p.science.tableRequest = datasession.Request{Op: "table", Name: table.Name}
			h.app.openScienceTable(p)
			h.app.invalidator.Invalidate()
			h.settleChain()
			grid := &p.science.grid
			cell, ok := grid.state.CellRect(2, 1)
			if !ok {
				t.Fatal("third row not visible")
			}
			h.sendClick(center(cell))
			h.sendNamed(i18n.Shared(h.app.language(), "desktop.scienceGrid.details"))
			h.settleChain()
			if !grid.inspecting || len(grid.detail.lines) != 2 {
				t.Fatal("details did not show both lines of the selected field")
			}
			if err := window.Screenshot(filepath.Join(dir, "science-grid-detail-"+style.theme+"-"+style.language+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
