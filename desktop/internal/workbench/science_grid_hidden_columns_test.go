package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridHiddenColumns(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		lang  i18n.Language
		sas   bool
	}{
		{"R", 920, i18n.English, false}, {"SAS", 300, i18n.Chinese, true}, {"split", 160, i18n.English, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pinAnalysisGrid(tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			before, query := g.page, gridQuerySnapshot(g.request)
			g.startCells(0, 4, false)
			g.toggleFrozenColumn(4)
			g.toggleFrozenRow(1)
			g.hideOtherColumns([]int{2, 4})
			// The two hide operations overlap on #31. A later row page
			// can have different values even while both settings persist.
			g.suppressedConstants = []int{31, 32, 34}
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 480}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			if bySelection, byConstant := g.hiddenColumns(); bySelection != 4 || byConstant != 2 || !slices.Equal(g.display, []int{0}) {
				t.Fatalf("wrong hidden fields: %d / %d, display %v", bySelection, byConstant, g.display)
			}
			title := i18n.SharedFormat(g.language, "desktop.science.grid.hidden.count", map[string]string{"count": "6"})
			hint := i18n.SharedFormat(g.language, "desktop.science.grid.hidden.hint", map[string]string{"selection": "4", "constants": "2"})
			show := i18n.Shared(g.language, "desktop.science.grid.hidden.restore")
			scope, button := gridScrollHit(t, d, title), gridScrollHit(t, d, show)
			if scope.Role != gfx.RoleStatus || scope.Hint != hint || scope.Bounds.Width <= 0 || scope.Bounds.Right() > button.Bounds.X || button.Bounds.Right() > float32(tc.width) {
				t.Fatalf("inaccessible recovery command %v %v", scope.Bounds, button.Bounds)
			}
			analysisClick(t, d, show)
			if len(g.keptColumns)+len(g.suppressedConstants) != 0 || g.page != before || !sameGridQuery(g.request, query) || len(f.sent) != 0 || g.active != 4 || g.currentRow() != 0 ||
				!slices.Equal(g.pinLocals, []int{4}) || g.frozenRow != 2 || !slices.Equal(g.display, []int{0, 4, 1, 2, 3, 5, 6}) {
				t.Fatalf("did not restore the window: %v / %v / frozen %d", g.display, g.pinLocals, g.frozenRow)
			}
			for _, hit := range d.Snapshot().Hits {
				if hit.Label == title || hit.Label == show {
					t.Fatal("stale visibility notice")
				}
			}
		})
	}
}

func TestScienceGridHiddenColumnsProjected(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.startCells(0, 3, false)
	g.hideOtherColumns([]int{1})
	g.suppressedConstants = []int{61}
	d := f.driver(t)
	if bySelection, byConstant := g.hiddenColumns(); bySelection != 1 || byConstant != 1 || !slices.Equal(g.display, []int{0, 3, 4}) {
		t.Fatal("counted references outside the current window")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.hidden.restore"))
	if !slices.Equal(g.display, []int{0, 3, 4, 1, 2}) || len(f.sent) != 0 {
		t.Fatalf("lost projected pins: %v", g.display)
	}
	if value, ok := g.currentCell(); !ok || value != "confirmed" {
		t.Fatal("lost the active reference")
	}
}

func TestScienceGridHiddenColumnsLaterPage(t *testing.T) {
	page := &datasession.Table{
		Name: "visits", QueryVersion: 1, Total: 4, TotalColumns: 2,
		Columns: []datasession.Column{{Name: "dose", Type: "integer"}, {Name: "group", Type: "character"}},
		Rows:    [][]*string{{new("3"), new("A")}, {new("3"), new("A")}},
	}
	request := datasession.Request{Op: "table", Name: page.Name, Limit: 2}
	f := newAnalysisGrid(page, request, i18n.English, false)
	g := &f.tab.grid
	g.overview.showQuality(g)
	if !g.hideLoadedConstants() {
		t.Fatal("the old page must have two constant fields")
	}
	later := *page
	later.Offset = 2
	later.Rows = [][]*string{{new("7"), new("B")}, {new("9"), new("C")}}
	request.Offset = 2
	f.tab.receivePage(&later, request)
	g.acceptArrivedPage(f.tab, g.language)
	d := f.driver(t)
	if g.page != &later || qualityHasLoadedConstant(gridQualityOf(g)) || !slices.Equal(g.display, []int{0}) {
		t.Fatal("missing the earlier page's visibility settings")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.hidden.restore"))
	if !g.columnShown(1) || !g.columnShown(2) || g.Cell(0, 1) != "7" || g.Cell(1, 2) != "C" || g.page.Offset != 2 || len(f.sent) != 0 {
		t.Fatal("showing hidden fields changed the accepted row page")
	}
}
