package workbench

import (
	"runtime"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFrozenOccurrenceKeys(t *testing.T) {
	g, config := gridFindPage(t, i18n.English, false, 8, 860)
	for _, row := range []int{0, 3, 7} {
		g.page.Rows[row] = slices.Clone(g.page.Rows[1])
	}
	g.toggleFrozenRow(1)
	d, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	check := func(row, column, count int) {
		t.Helper()
		want := g.frozenCells.At(column)
		if row != 1 {
			want = g.state.Rows().At(g.tableSlot(row))
		}
		if g.currentRow() != row || g.active != column || g.selected.Len() != count || !g.selected.Has(row) || d.Snapshot().Focused != want {
			t.Fatalf("wanted row %d column %d, size %d, focus %v; got %d/%d, selected %v, focus %v", row, column, count, want, g.currentRow(), g.active, slices.Collect(g.selected.All()), d.Snapshot().Focused)
		}
	}
	selectRow := func(row int) {
		t.Helper()
		rect, ok := g.cellRect(row, 0)
		if !ok {
			t.Fatal("missing row header")
		}
		at := center(rect)
		if err := d.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.context.selectRow"))
		analysisPaint(t, d)
		check(row, 0, 1)
	}
	chord := func(mods gfx.Modifiers, key string) {
		t.Helper()
		if err := d.Chord(mods, key); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	key, next, all, undo := "j", ui.Alt, ui.Ctrl|ui.Alt|ui.Shift, ui.Alt|ui.Shift
	if runtime.GOOS == "darwin" {
		key, next, all, undo = "g", ui.Ctrl, ui.Ctrl|gfx.ModifierMeta, ui.Ctrl|ui.Shift
	}
	selectRow(1)
	chord(next, key)
	check(3, 0, 2)
	chord(undo, key)
	check(1, 0, 1)
	chord(all, key)
	check(0, 0, 4)
	if !slices.Equal(g.occurrenceRows, []int{1, 3, 7, 0}) || g.bodySelected.Len() != 3 {
		t.Fatalf("incorrect wrap through pinned seed: %v", g.occurrenceRows)
	}
	for i, row := range []int{7, 3, 1} {
		chord(undo, key)
		check(row, 0, 3-i)
	}
	// Body to pin, then undo with focus on the pin itself.
	selectRow(0)
	chord(next, key)
	check(1, 0, 2)
	chord(undo, key)
	check(0, 0, 1)
	// A data hit compares the selected field rather than the entire row.
	rect, ok := g.cellRect(1, 2)
	if !ok {
		t.Fatal("missing pinned value")
	}
	at := center(rect)
	if err := d.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	check(1, 2, 1)
	chord(next, key)
	check(3, 2, 2)
	chord(undo, key)
	check(1, 2, 1)
}

func TestScienceGridFrozenOccurrenceScope(t *testing.T) {
	f := newAnalysisGrid(gridFindData(8), datasession.Request{}, i18n.English, true)
	g := &f.tab.grid
	g.toggleFrozenRow(4)
	g.startCells(4, 2, false)
	f.driver(t)
	mods, key := gridNextOccurrenceChord()
	event := gfx.KeyEvent{Target: g.frozenCells.At(2), Modifiers: mods, Text: key}
	blocked := func(why string, e gfx.KeyEvent) {
		t.Helper()
		if f.app.scienceGridKey(e).Handled || g.selected.Len() != 1 || g.currentRow() != 4 {
			t.Fatalf("accepted %s frozen shortcut", why)
		}
	}
	f.app.project.science.busy = true
	blocked("busy", event)
	f.app.project.science.busy = false
	g.page.Stale = true
	blocked("stale", event)
	g.page.Stale = false
	g.overview.open = true
	blocked("popover", event)
	g.overview.open = false
	other := event
	other.Target = g.frozenCells.At(len(g.columns))
	blocked("out of bounds", other)
	g.hideOtherColumns([]int{1, 3})
	blocked("hidden", event)
	g.restoreColumns()
	pin := g.frozenRow
	g.frozenRow = 0
	blocked("unfrozen", event)
	g.frozenRow = pin
	page := f.tab.page
	f.tab.page = gridFindData(8)
	blocked("replaced page", event)
	f.tab.page = page
	if result := f.app.scienceGridKey(event); !result.Handled || result.Focus != g.state.Rows().At(g.tableSlot(5)) || !g.selected.Has(5) || g.selected.Len() != 2 {
		t.Fatal("valid frozen target did not move to its matching body row")
	}
}
