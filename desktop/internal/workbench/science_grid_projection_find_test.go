package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridProjectionEndFind(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start int
	}{{"window", 1}, {"pin", 4}} {
		t.Run(tc.name, func(t *testing.T) {
			field := datasession.Column{Name: "id", Type: "integer"}
			original := gridQualityPage([]datasession.Column{field}, [][]*string{{new("1")}, {new("2")}, {new("3")}})
			original.PinVersion, original.TotalColumns = 1, 67
			req := datasession.Request{Op: "table", Name: original.Name, ColumnLimit: 3, Limit: 100}
			f := newAnalysisGrid(original, req, i18n.English, false)
			g := &f.tab.grid
			g.toggleFrozenColumn(1)
			page := *original
			page.ColumnOffset = 64
			page.Columns = []datasession.Column{{Name: "city", Type: "character"}, {Name: "note", Type: "character"}, {Name: "n", Type: "integer"}}
			page.Rows = [][]*string{{new("Lyon"), nil, new("8")}, {new("Oslo"), new("hidden"), new("7")}, {new("Lyon"), nil, new("6")}}
			page.PinColumns = []datasession.PinValues{{Column: 1, Field: field, Values: []*string{new("1"), new("2"), new("3")}}}
			req.ColumnOffset = 64
			f.tab.receivePage(&page, req)
			g.acceptArrivedPage(f.tab, i18n.English)
			g.hideOtherColumns([]int{1, 3})
			config := ui.Configure(f.page, app.Config{Width: 920, Height: 750})
			route := func(next func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
				return func(e gfx.KeyEvent) gfx.EventResult {
					if result := f.app.scienceGridKey(e); result.Handled {
						return result
					}
					return next(e)
				}
			}
			config.OnShortcut, config.OnKey = route(config.OnShortcut), route(config.OnKey)
			d, err := app.NewDriver(config, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			g.startCells(0, tc.start, false)
			if tc.start == 1 && !g.selectAllOccurrences() {
				t.Fatal("no equal rows")
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
			if err := d.Type("hidden"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if !g.find.open || g.find.reveal != 2 || g.active != 2 || !g.columnShown(2) {
				t.Fatal("did not reveal column 66")
			}
			header, ok := g.headerRect(4)
			if !ok {
				t.Fatal("missing projected header")
			}
			if err := d.ClickButton(header.X+18, center(header).Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.context.unfreezeColumn"))
			analysisPaint(t, d)
			if g.find.open || g.find.gridFindSession != nil || g.columnShown(4) || g.columnShown(2) || !slices.Equal(g.keptColumns, []int{65, 67}) || len(f.sent) != 0 {
				t.Fatalf("unpin changed hidden settings or retained search: display %v, sent %d", g.display, len(f.sent))
			}
			if tc.start == 4 {
				if g.active != 0 || g.selected.Len() != 0 || g.cells.anchorColumn != 0 || len(g.occurrenceRows) != 0 || g.pendingColumn != 0 {
					t.Fatal("selection still uses a removed projection")
				}
				return
			}
			save, copied := treeCopyText, ""
			t.Cleanup(func() { treeCopyText = save })
			treeCopyText = func(value string) error { copied = value; return nil }
			if err := d.Chord(ui.Primary, "c"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if copied != "Lyon\nLyon" || g.active != 1 || g.currentRow() != 2 || d.Snapshot().Focused != g.state.Rows().At(2) {
				t.Fatalf("copy lost the original selection: %q, active %d, focus %v", copied, g.active, d.Snapshot().Focused)
			}
			if err := d.Chord(gridUnselectOccurrenceChord()); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.selected.Len() != 1 || g.currentRow() != 0 || !g.selected.Has(0) {
				t.Fatal("unpinning lost the original add-match history")
			}
		})
	}
}
