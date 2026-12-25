package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func gridFullStatusFixture(lang i18n.Language, sas bool) *analysisGrid {
	const total = 12_345_678
	page := &datasession.Table{
		Name: "visits", QueryVersion: 1, Total: total, Offset: total - 100, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "numeric"}, {Name: "site", Type: "character"},
			{Name: "day", Type: "numeric"}, {Name: "visits", Type: "numeric"},
		},
	}
	if !sas {
		page.SourceTotal = new(987_654_321)
	}
	for row := range 100 {
		id := strconv.Itoa(page.Offset + row + 1)
		page.Rows = append(page.Rows, []*string{&id, new("A"), new("1"), new("3")})
	}
	req := datasession.Request{
		Op: "table", Name: page.Name, Query: "A", Limit: 100, Offset: page.Offset, ColumnLimit: 4,
		SortColumn: 1,
		SortKeys:   []datasession.SortKey{{Column: 2, Descending: true}, {Column: 3}, {Column: 4, Descending: true}},
		Filters: []datasession.Filter{
			{Column: 1, Op: "ge", Value: "1"}, {Column: 1, Op: "le", Value: "15000000"},
			{Column: 2, Op: "present"}, {Column: 2, Op: "eq", Value: "A"},
			{Column: 3, Op: "ge", Value: "0"}, {Column: 3, Op: "le", Value: "7"},
			{Column: 4, Op: "present"},
		},
	}
	req.FilterDraft = append(cloneQueryFilters(req.Filters), datasession.Filter{Column: 4, Op: "gt", Value: "1", Paused: true})
	f := newAnalysisGrid(page, req, lang, !sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	f.tab.grid.offerFilterUndo(datasession.Request{Op: "table", Name: page.Name, Limit: 100}, req)
	return f
}

func TestScienceGridStatusAtLastRow(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		for _, sas := range []bool{false, true} {
			f := gridFullStatusFixture(lang, sas)
			g, d := &f.tab.grid, f.driver(t)
			hit := func(id string) gfx.Hit {
				t.Helper()
				return gridScrollHit(t, d, i18n.Shared(lang, id))
			}
			for _, width := range []int{160, 191, 260, 320, 480, 500, 960} {
				if err := d.Resize(width, 390); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				for _, folded := range []bool{false, true} {
					at := center(g.body)
					if err := d.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 8000, Precise: true}); err != nil {
						t.Fatal(err)
					}
					analysisPaint(t, d)
					last, ok := g.state.CellRect(g.Len()-1, 1)
					prev := hit("desktop.scienceGrid.previousRows")
					if !ok || last.Bottom() > g.body.Bottom()+1 || prev.Disabled || prev.Bounds.Y < g.body.Bottom()-1 {
						t.Fatalf("last row or pager clipped at %d, folded=%t: cell=%+v grid=%+v prev=%+v", width, folded, last, g.body, prev.Bounds)
					}
					var rects []gfx.Rect
					control := func(id string) {
						t.Helper()
						b := hit(id)
						r := b.Bounds
						if b.Disabled || r.X < 0 || r.Width < 20 || r.Right() > float32(width) || r.Bottom() > g.body.Y {
							t.Fatalf("%s obstructed at %d: %+v", id, width, r)
						}
						for _, old := range rects {
							if old.Y < r.Bottom() && r.Y < old.Bottom() && old.X < r.Right() && r.X < old.Right() {
								t.Fatalf("%s overlaps another action at %d: %+v and %+v", id, width, old, r)
							}
						}
						rects = append(rects, r)
					}
					toggle := gridSummaryExpand
					if !folded {
						toggle = gridSummaryCollapse
						control("desktop.science.grid.undoFilter")
						control("desktop.science.grid.clearFilters")
						control("desktop.science.grid.clearSort")
						if !sas {
							control("desktop.science.grid.queryPreview.open")
							control("desktop.science.objects.copyExpression")
						}
					}
					control(toggle)
					conditions, matched := false, false
					// The last row itself has this number twice. Only painted
					// labels above the grid count as summary text.
					count := strconv.Itoa(g.page.Total)
					for _, item := range d.Snapshot().Labels {
						if item.Bounds.Bottom() <= g.body.Y {
							conditions = conditions || item.Value == g.summary.filters
							matched = matched || strings.Contains(item.Value, count)
						}
					}
					if width < 240 {
						h := gridScrollHit(t, d, g.summary.filters)
						conditions = h.Role == gfx.RoleStatus && h.Bounds.Width >= 32 && h.Bounds.Right() <= float32(width)
					}
					if !conditions || !matched || len(f.sent) != 0 || g.summaryCollapsed != folded {
						t.Fatalf("lost count at %d, folded=%t: conditions=%t matched=%t", width, folded, conditions, matched)
					}
					clickGridSummary(t, d, lang, toggle)
				}
			}
		}
	}
}
