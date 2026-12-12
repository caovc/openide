//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceGridStatus(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, style := range []struct{ theme, language string }{{"light", "zh-Hans"}, {"dark", "en"}} {
		t.Run(style.theme, func(t *testing.T) {
			h, w := scienceHarness(t, style.theme, style.language)
			p, page := h.app.project, scienceGridMenuPage()
			page.Total, page.SourceTotal = 30, new(120)
			conditions := []datasession.Filter{{Column: 3, Op: "present"}, {Column: 2, Op: "in", Values: []string{"Maple"}, Paused: true}}
			req := datasession.Request{Op: "table", Name: page.Name, Filters: conditions[:1], FilterDraft: conditions, SortColumn: 3, Descending: true, SortKeys: []datasession.SortKey{{Column: 1}}}
			shot := func(id string) {
				h.redraw()
				h.settleChain()
				if err := w.Screenshot(filepath.Join(dir, "science-grid-"+id+"-"+style.theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
			h.app.showScienceTable(p, nil, page, req)
			shot("status")
			h.clickLabeled(h.shared("desktop.scienceQuery.title"))
			shot("paused")
			g := &p.science.tables.recent.grid
			h.clickLabeled(h.shared("desktop.science.grid.resume"))
			h.settleChain()
			if g.filters[1].Paused || !g.request.FilterDraft[1].Paused {
				t.Fatal("resume did not remain a draft")
			}
			h.clickLabeled(h.shared("desktop.science.grid.pause"))
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.grid.clearColumns"))
			h.settleChain()
			if len(g.filters) != 0 || len(g.order) != 2 {
				t.Fatal("clearing columns discarded sort")
			}
			h.clickLabeled(h.shared("ui.cancel"))
			h.settleChain()
			if g.scienceQuery.open || len(g.request.Filters) != 1 {
				t.Fatal("cancel changed the query")
			}
			empty := *page
			empty.Total, empty.Rows, empty.RowNames = 0, nil, nil
			h.app.showScienceTable(p, nil, &empty, req)
			shot("no-matches")
		})
	}
}
