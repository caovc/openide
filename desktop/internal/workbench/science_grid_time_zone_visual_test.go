//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceGridTimeZone(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(tc.lang, func(t *testing.T) {
			h, win := scienceHarness(t, tc.theme, tc.lang)
			a, p := h.app, h.app.project
			seen, emitted := "2024-02-29 00:00:00", "2024-02-28 16:03:14"
			page := &datasession.Table{Name: "visits", Total: 1, TotalColumns: 2, Columns: []datasession.Column{
				{Name: "visit_time", Type: "POSIXct", Storage: "double", TimeZone: "Asia/Shanghai"},
				{Name: "transmitted", Type: "POSIXct", Storage: "double", TimeZone: "UTC"},
			}, Rows: [][]*string{{&seen, &emitted}}}
			req := datasession.Request{Op: "table", Name: page.Name, Limit: 100, Filters: []datasession.Filter{
				{Column: 1, Op: "between", Value: seen, Upper: "2024-02-29 23:59:59"},
				{Column: 2, Op: "ge", Value: "2024-02-28 16:00:00"},
			}}
			a.showScienceTable(p, nil, page, req)
			a.invalidator.Invalidate()
			h.settleChain()
			h.clickShared("desktop.scienceQuery.title")
			h.settleChain()
			if !p.science.tables.recent.grid.scienceQuery.open {
				t.Fatal("time-zone query not visible")
			}
			if err := win.Screenshot(filepath.Join(dir, "science-grid-time-zone-"+tc.lang+".png")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
