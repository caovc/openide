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

func TestScienceGridFrozenContextFocus(t *testing.T) {
	for _, tc := range []struct {
		name           string
		anchor, active int
	}{{"range", 2, 3}, {"whole row", 0, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			g, config := gridFindPage(t, i18n.English, false, 8, 860)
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
			cell := func(col int) gfx.Point {
				t.Helper()
				r, ok := g.cellRect(5, col)
				if !ok {
					t.Fatalf("missing pinned field %d", col)
				}
				return center(r)
			}
			analysisPaint(t, d)
			p := cell(tc.anchor)
			paint(d.Click(p.X, p.Y))
			if tc.anchor != 0 {
				paint(d.Key(gfx.KeyRight, ui.Shift))
			}
			before, err := g.selectionTSV()
			if err != nil || before == "" || !g.columnSelected(2) {
				t.Fatalf("missing original range %q: %v", before, err)
			}
			checkMenu := func(row, col int) {
				t.Helper()
				m := g.cells.menu
				if m == nil || !m.open || m.row != row || m.column != col || m.focus != g.frozenCells.At(2) {
					t.Fatalf("want menu %d/%d on field 2, got %+v", row, col, m)
				}
				paint(d.Key(gfx.KeyEscape, 0))
				analysisPaint(t, d)
				after, err := g.selectionTSV()
				if err != nil || after != before || g.active != tc.active || g.cells.anchorColumn != tc.anchor ||
					g.selected.Len() != 1 || !g.selected.Has(5) || d.Snapshot().Focused != g.frozenCells.At(2) {
					t.Fatalf("menu changed range or focus: anchor %d, active %d, text %q, focus %v", g.cells.anchorColumn, g.active, after, d.Snapshot().Focused)
				}
			}
			p = cell(2)
			paint(d.ClickButton(p.X, p.Y, gfx.PointerButtonSecondary))
			checkMenu(5, 2)
			paint(d.Key(gfx.KeyF10, ui.Shift))
			checkMenu(5, 2)
			paint(d.Key(gfx.KeyF10, ui.Ctrl|ui.Shift))
			checkMenu(-1, 2)
			paint(d.Key(gfx.KeyF10, ui.Alt|ui.Shift))
			checkMenu(5, 0)
		})
	}
}

func TestScienceGridFirstVisibleContext(t *testing.T) {
	for _, tc := range []struct {
		name          string
		frozen        bool
		pin, expected int
		scroll        float32
	}{
		{"body", false, 0, 2, 0},
		{"frozen", true, 0, 2, 0},
		{"pinned field", true, 4, 4, 0},
		{"scrolled", true, 0, 3, 225},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, config := gridFindPage(t, i18n.English, false, 8, 460)
			g.widths = []float32{0, 200, 200, 200, 200, 200}
			g.hideOtherColumns([]int{2, 3, 4, 5})
			if tc.frozen {
				g.toggleFrozenRow(5)
			}
			if tc.pin > 0 {
				g.toggleFrozenColumn(tc.pin)
			}
			d, err := app.NewDriver(config, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			g.state.Scroll.ScrollToX(tc.scroll)
			analysisPaint(t, d)
			index, ok := g.cellRect(5, 0)
			if !ok || g.columnShown(1) {
				t.Fatal("expected a visible row number with hidden first field")
			}
			pt := center(index)
			if err := d.Click(pt.X, pt.Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if err := d.Key(gfx.KeyF10, ui.Ctrl|ui.Shift); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			m := g.cells.menu
			if m == nil || !m.open || m.row != -1 || m.column != tc.expected || g.active != 0 || g.cells.anchorColumn != 0 || !g.selected.Has(5) {
				t.Fatalf("want header %d while retaining whole row 5, got %+v, active %d", tc.expected, m, g.active)
			}
		})
	}
}

func TestScienceGridScrolledRowNameBounds(t *testing.T) {
	g, config := gridFindPage(t, i18n.English, false, 8, 460)
	g.widths = []float32{0, 200, 200, 200, 200, 200}
	g.page.RowNames = []string{"patient-3", "day-2", "patient-3", "day-4", "day-5", "day-6", "day-7", "day-8"}
	d, err := app.NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	for _, offset := range []float32{0, 25, 255} {
		g.state.Scroll.ScrollToX(offset)
		analysisPaint(t, d)
		if g.state.Scroll.OffsetX != offset {
			t.Fatal("horizontal scroll did not reach the target")
		}
		rect, ok := g.cellRect(2, 0)
		if !ok || rect.X != g.body.X || rect.Width != g.columns[0].Width || rect.Height <= 0 {
			t.Fatalf("label bounds moved at %v: %+v", offset, rect)
		}
	}
}
