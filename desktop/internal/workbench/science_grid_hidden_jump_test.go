package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Both the quality panel and a full column selection can target a field
// hidden by the user's keep-list, by loaded constants, or by both.
func TestScienceGridHiddenQualityJump(t *testing.T) {
	for _, width := range []int{320, 960} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			page := gridQualityPage([]datasession.Column{
				{Name: "id", Type: "integer"}, {Name: "fixed", Type: "integer"}, {Name: "arm", Type: "character"}, {Name: "score", Type: "integer"}, {Name: "other", Type: "character"},
			}, [][]*string{
				{new("1"), new("7"), new("a"), new("3"), new("first")},
				{new("2"), new("7"), new("b"), nil, new("second")},
				{new("3"), new("7"), new("a"), new("3"), new("third")},
			})
			page.ColumnOffset, page.TotalColumns = 30, 35
			f := newAnalysisGrid(page, datasession.Request{Query: "East", SortColumn: 31}, i18n.English, width < 400)
			g := &f.tab.grid
			g.toggleFrozenColumn(1)
			g.hideOtherColumns([]int{1, 3})
			g.widths = []float32{0, 95, 95, 145, 145, 95}
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 590}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(g.language, id)) }
			click("desktop.science.grid.overview")
			click("desktop.science.grid.quality.open")
			click("desktop.science.grid.quality.hideConstants")
			if !slices.Equal(g.suppressedConstants, []int{32, 34}) || g.columnShown(4) {
				t.Fatal("quality setup did not hide both fields")
			}
			analysisClick(t, d, "1/3")
			analysisPaint(t, d)
			check := func(row, col int) {
				t.Helper()
				rect, ok := g.cellRect(row, col)
				if g.overview.open || !ok || g.currentRow() != row || g.active != col || rect.Right() <= g.body.X+g.pinnedWidth() || rect.X >= g.body.Right() ||
					g.columnShown(5) || !g.columnFrozen(1) || g.request.Query != "East" || g.request.SortColumn != 31 || len(f.sent) != 0 {
					t.Fatalf("invisible jump at %d/%d: rect %v, body %v, order %v, active %d, focused row %d", row, col, rect, g.body, g.display, g.active, g.currentRow())
				}
			}
			check(1, 4)
			if !slices.Equal(g.keptColumns, []int{31, 33, 34}) || !slices.Equal(g.suppressedConstants, []int{32}) || g.raw(1, 4) != nil {
				t.Fatal("jump revealed another constant or changed the source row")
			}
			click("desktop.science.grid.overview")
			if err := d.Type("#32"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			check(0, 2)
			if !slices.Equal(g.keptColumns, []int{31, 32, 33, 34}) || len(g.suppressedConstants) != 0 || g.selected.Len() != 3 {
				t.Fatal("Enter lost the selected column or revealed unrelated data")
			}
		})
	}
}

func TestScienceGridHiddenFindRestoresSelection(t *testing.T) {
	g, config := gridFindPage(t, i18n.English, false, 8, 340)
	g.hideOtherColumns([]int{2, 4})
	g.suppressedConstants = []int{5}
	g.toggleFrozenColumn(2)
	g.startCells(4, 2, false)
	if !g.selectAllOccurrences() {
		t.Fatal("missing initial matches")
	}
	d, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	original := slices.Clone(g.display)
	gridFindClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	find := func(query string, column int, order ...int) {
		t.Helper()
		g.find.field.SetText(query)
		analysisPaint(t, d)
		rect, ok := g.cellRect(g.currentRow(), column)
		if !ok || g.active != column || !slices.Equal(g.display, order) || rect.Right() <= g.body.X+g.pinnedWidth() || rect.X >= g.body.Right() {
			t.Fatalf("find %q, active %d, rect %v, body %v, display %v", query, g.active, rect, g.body, g.display)
		}
	}
	find("pending", 5, 0, 2, 4, 5)
	find("north", 3, 0, 2, 3, 4)
	find("310", 1, 0, 2, 1, 4)
	if err := d.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if g.find.open || !slices.Equal(g.display, original) || !slices.Equal(g.keptColumns, []int{2, 4}) || !slices.Equal(g.suppressedConstants, []int{5}) ||
		g.selected.Len() != 2 || !g.unselectOccurrence() || g.currentRow() != 4 || g.active != 2 || g.selected.Len() != 1 {
		t.Fatal("Escape lost hidden columns, focus, or the pending add-match undo")
	}
}
