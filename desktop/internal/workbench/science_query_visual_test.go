//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
)

func TestVisualScienceQuery(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct{ theme, language string }{{"dark", "en"}, {"light", "zh-Hans"}} {
		t.Run(variant.theme+"-"+variant.language, func(t *testing.T) {
			h, window := scienceHarness(t, variant.theme, variant.language)
			city, year, value := "Beijing", "2025", "19.3"
			s := &h.app.project.science
			page := &datasession.Table{
				Name: "climate", Total: 1, TotalColumns: 3,
				Columns: []datasession.Column{{Name: "station", Type: "character"}, {Name: "year", Type: "integer"}, {Name: "mean_temperature", Type: "numeric"}},
				Rows:    [][]*string{{&city, &year, &value}},
			}
			req := datasession.Request{
				Op: "table", Name: page.Name, Limit: 250, SortColumn: 2, Descending: true, SortKeys: []datasession.SortKey{{Column: 1}},
				Filters: []datasession.Filter{{Column: 1, Op: "contains", Value: "Bei"}, {Column: 3, Op: "ge", Value: "15.0"}},
			}
			h.app.showScienceTable(h.app.project, nil, page, req)
			h.app.invalidator.Invalidate()
			h.settleChain()
			h.clickLabeled(h.shared("desktop.scienceQuery.title"))
			h.settleChain()
			if !s.tables.recent.grid.scienceQuery.open {
				t.Fatal("query button did not open its dialog")
			}
			if err := window.Screenshot(filepath.Join(dir, "science-query-"+variant.theme+"-"+variant.language+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
