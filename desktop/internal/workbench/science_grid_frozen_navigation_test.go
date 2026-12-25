package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridFrozenVerticalFocus(t *testing.T) {
	for _, tc := range []struct {
		name        string
		pin, column int
	}{
		{"first cell", 0, 2},
		{"middle cell", 5, 2},
		{"last row number", 63, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, cfg := gridFindPage(t, i18n.English, false, 64, 860)
			g.toggleFrozenRow(tc.pin)
			d, err := app.NewDriver(cfg, nil)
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
			pin := func() {
				t.Helper()
				rect, ok := g.frozenCellRect(tc.column)
				if !ok {
					t.Fatal("pinned cell is unavailable")
				}
				p := center(rect)
				paint(d.Click(p.X, p.Y))
			}
			check := func(row int) {
				t.Helper()
				if g.active != tc.column || g.cells.anchorColumn != tc.column || g.currentRow() != row ||
					g.selected.Len() != 1 || !g.selected.Has(row) || d.Snapshot().Focused != g.loadedRowFocus(row) {
					t.Fatalf("wanted %d/%d, got %d/%d with selection %v, focus %v", row, tc.column, g.currentRow(), g.active, g.selectedFields().rows, d.Snapshot().Focused)
				}
			}
			pin()
			check(tc.pin)
			first := g.dataRow(0)
			paint(d.Key(gfx.KeyDown, 0))
			check(first)
			paint(d.Key(gfx.KeyUp, 0))
			check(tc.pin)
			paint(d.Key(gfx.KeyEnd, 0))
			check(g.dataRow(g.tableLen() - 1))
			pin()
			top := g.scrollTopRow() - g.page.Offset
			if top == first {
				t.Fatal("End did not scroll the table")
			}
			paint(d.Key(gfx.KeyDown, 0))
			check(top)
			pin()
			paint(d.Key(gfx.KeyHome, 0))
			check(first)
			paint(d.Key(gfx.KeyDown, 0))
			check(g.dataRow(1))
		})
	}
}

func TestScienceGridFrozenSparseFocus(t *testing.T) {
	g, cfg := gridFindPage(t, i18n.English, true, 8, 860)
	g.toggleFrozenRow(0)
	d, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	if err := d.Type("East"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.selectColumn"))
	for _, tc := range []struct {
		key  gfx.Key
		mods gfx.Modifiers
		row  int
	}{
		{gfx.KeyDown, ui.Shift, 0},
		{gfx.KeyDown, ui.Primary, 1},
		{gfx.KeyUp, ui.Primary, 0},
		{gfx.KeyEnd, ui.Primary, 7},
		{gfx.KeyHome, ui.Primary, 1},
		{gfx.KeyUp, ui.Primary, 0},
	} {
		if err := d.Key(tc.key, tc.mods); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		fields := g.selectedFields()
		if d.Snapshot().Focused != g.loadedRowFocus(tc.row) || fields.first != 2 || fields.end != 3 ||
			!slices.Equal(fields.rows, []int{0, 1, 4, 5}) || g.bodySelected.Len() != 3 {
			t.Fatalf("key %v with %v lost the search selection or focus: %+v, %v", tc.key, tc.mods, fields, d.Snapshot().Focused)
		}
	}
}
