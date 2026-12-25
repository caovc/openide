package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFrozenCellShortcuts(t *testing.T) {
	g, config := gridFindPage(t, i18n.English, false, 8, 860)
	// Row 5 is distinct from both a field index and its scrolling slot.
	g.toggleFrozenRow(5)
	d, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	paint := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	analysisPaint(t, d)
	focused := func(column int) {
		t.Helper()
		if g.currentRow() != 5 || g.active != column || d.Snapshot().Focused != g.frozenCells.At(column) {
			t.Fatalf("wanted pinned row 5 / column %d, got %d / %d with focus %v", column, g.currentRow(), g.active, d.Snapshot().Focused)
		}
	}
	r, ok := g.cellRect(5, 2)
	if !ok {
		t.Fatal("pinned cell not visible")
	}
	p := center(r)
	paint(d.Click(p.X, p.Y))
	focused(2)
	paint(d.Chord(ui.Primary, "f"))
	if !g.find.open {
		t.Fatal("find shortcut missed the pin")
	}
	paint(d.Type("310"))
	if g.currentRow() != 0 || g.active != 1 {
		t.Fatal("Find did not reach the scrolling body")
	}
	paint(d.Key(gfx.KeyEscape, 0))
	focused(2)
	paint(d.Key(gfx.KeyRight, 0))
	focused(3)
	for _, tc := range []struct {
		mods        gfx.Modifiers
		row, column int
	}{{ui.Shift, 5, 3}, {ui.Shift | ui.Alt, 5, 0}, {ui.Shift | ui.Ctrl, -1, 3}} {
		paint(d.Key(gfx.KeyF10, tc.mods))
		m := g.cells.menu
		if m == nil || !m.open || m.row != tc.row || m.column != tc.column {
			t.Fatalf("modifier %v targets the wrong menu: %+v", tc.mods, m)
		}
		paint(d.Key(gfx.KeyEscape, 0))
		analysisPaint(t, d)
		focused(3)
	}
	paint(d.Chord(ui.Primary, "a"))
	if g.selected.Len() != 8 || g.bodySelected.Len() != 7 || !g.selected.Has(5) || g.cells.anchorColumn != 0 {
		t.Fatal("select all omitted pinned or scrolling rows")
	}
}
