package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Header gestures apply to the current loaded rows. They never issue a
// read, extend a snapshot as pages arrive, or rely on a name being unique.
func (g *scienceGrid) hasWholeColumns() bool {
	return g.cells.anchorColumn > 0 && g.Len() > 0 && g.selected.Len() == g.Len()
}

func (g *scienceGrid) selectHeaderColumns(column int, mods gfx.Modifiers) bool {
	if g.page == nil || g.stale || g.page.Stale || g.Len() == 0 || column < 1 || column >= len(g.columns) || !g.columnShown(column) || g.displaySlot(column) < 1 {
		return false
	}
	add, extend := mods&ui.Primary != 0, mods&ui.Shift != 0
	prior := add && g.hasWholeColumns()
	anchor := column
	if extend || prior {
		if g.cells.anchorColumn > 0 {
			anchor = g.cells.anchorColumn
		} else if g.active > 0 {
			anchor = g.active
		}
		if !g.columnShown(anchor) || g.displaySlot(anchor) < 1 {
			if extend {
				return false
			}
			anchor = column
		}
	}

	a, b := g.displaySlot(anchor), g.displaySlot(column)
	picked := make([]int, 0, g.visibleSlots()-1)
	for slot := 1; slot < g.visibleSlots(); slot++ {
		local := g.dataColumn(slot)
		keep := prior && g.columnSelected(local)
		if extend && slot >= min(a, b) && slot <= max(a, b) {
			keep = true
		} else if !extend && local == column {
			keep = !keep
		}
		if keep {
			picked = append(picked, local)
		}
	}
	if len(picked) == 0 {
		g.cells = gridCells{}
		g.occurrenceRows = nil
		g.selected.Clear()
		g.syncGridSelection()
		g.state.Select(-1)
		g.focusColumn(0, false)
		return true
	}
	// Both endpoints must be selected. Keeping them distinct for two or
	// more fields also preserves one-row Copy and single-field filtering.
	if !slices.Contains(picked, column) {
		column = g.active
		if !slices.Contains(picked, column) || column == anchor {
			column = picked[len(picked)-1]
		}
	}
	if !slices.Contains(picked, anchor) || anchor == column {
		anchor = picked[0]
		if anchor == column {
			anchor = picked[len(picked)-1]
		}
	}
	g.startCells(g.Len()-1, column, false)
	g.extendCells(0, column)
	g.cells.anchorColumn = anchor
	g.snapshotCellOrder(picked)
	return true
}

func (g *scienceGrid) toggleHeaderColumnMenu(c ui.C, menu *ui.MenuItems, column int) {
	if !g.hasWholeColumns() {
		return
	}
	label, icon := i18n.Shared(g.language, "desktop.science.grid.headers.add"), icons.Plus
	if g.columnSelected(column) {
		label, icon = i18n.Shared(g.language, "desktop.science.grid.headers.remove"), icons.Minus
	}
	if menu.Item(label).Icon(icon).Clicked() && g.selectHeaderColumns(column, ui.Primary) {
		g.focusLoadedRow(c.Canvas(), g.scrollTopRow()-g.page.Offset)
	}
}

func (g *scienceGrid) columnSelectionHint() string {
	primary := "Ctrl"
	if ui.Primary == gfx.ModifierMeta {
		primary = "⌘"
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.headers.hint", map[string]string{"primary": primary})
}
