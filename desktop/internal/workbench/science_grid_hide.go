package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// columnShown reports whether a loaded column is on screen. The row index
// is always shown. Nil keptColumns means the whole loaded window, except a
// column this page temporarily hid as a constant.
func (g *scienceGrid) columnShown(local int) bool {
	if local <= 0 {
		return true
	}
	if g.projected(local) {
		return slices.Contains(g.pinLocals, local)
	}
	if g.find.open && g.find.gridFindSession != nil && g.find.reveal == local {
		return true
	}
	if len(g.keptColumns) == 0 || g.page == nil {
		return !g.constantSuppressed(local)
	}
	if local > len(g.page.Columns) {
		return false
	}
	if !slices.Contains(g.keptColumns, g.page.ColumnOffset+local) {
		return false
	}
	return !g.constantSuppressed(local)
}

// An explicit jump from the column or quality list should leave its
// destination visible. Restore just that field in source order, including
// when both hide mechanisms applied to it. Find uses a temporary override.
func (g *scienceGrid) selectOverviewCell(row, column int) {
	if g.page == nil || row < 0 || row >= g.Len() || column < 1 || column > len(g.page.Columns) {
		return
	}
	changed := g.revealOverviewColumn(column)
	g.startCells(row, column, !changed)
	if changed {
		// The header still describes the old layout until the next paint.
		g.pendingColumn = column
	}
}

func (g *scienceGrid) revealOverviewColumn(column int) bool {
	absolute := g.page.ColumnOffset + column
	changed := false
	// Choosing a column or its missing cells commits a new selection.
	// Discard Find's old anchor and temporary reveal only on that action.
	// The destination below might itself be the temporarily visible field.
	if g.find.open {
		changed = g.find.gridFindSession != nil && g.find.reveal != 0
		g.find = gridFind{}
	}
	if len(g.keptColumns) > 0 {
		if at, kept := slices.BinarySearch(g.keptColumns, absolute); !kept {
			g.keptColumns = slices.Insert(g.keptColumns, at, absolute)
			if len(g.keptColumns) == len(g.page.Columns) {
				g.keptColumns = nil
			}
			changed = true
		}
	}
	if at, hidden := slices.BinarySearch(g.suppressedConstants, absolute); hidden {
		g.suppressedConstants = slices.Delete(g.suppressedConstants, at, at+1)
		changed = true
	}
	return changed
}

// constantSuppressed reports a loaded column hidden by the quality panel.
// An out-of-range index is not suppressed: an empty keep-list still shows
// every loaded column, including ones past the current schema.
func (g *scienceGrid) constantSuppressed(local int) bool {
	if len(g.suppressedConstants) == 0 || g.page == nil || local < 1 || local > len(g.page.Columns) {
		return false
	}
	return slices.Contains(g.suppressedConstants, g.page.ColumnOffset+local)
}

// columnsToKeep is the loaded columns that stay. A rectangle that contains
// this column keeps that span, in source order. Otherwise only this column
// stays. The full window is not a hide.
func (g *scienceGrid) columnsToKeep(column int) []int {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return nil
	}
	if g.cells.anchorColumn > 0 && g.selected.Len() > 0 {
		first, end := g.cellColumns()
		if g.columnSelected(column) && end-first+1 < len(g.page.Columns) {
			kept := make([]int, 0, end-first+1)
			for local := first; local <= end; local++ {
				n := g.selectedColumn(local)
				if g.projected(n) {
					return nil
				}
				kept = append(kept, n)
			}
			slices.Sort(kept)
			return kept
		}
	}
	if len(g.page.Columns) < 2 {
		return nil
	}
	return []int{column}
}

func (g *scienceGrid) sameKept(locals []int) bool {
	if g.page == nil || len(g.keptColumns) != len(locals) {
		return false
	}
	for i, local := range locals {
		if g.keptColumns[i] != g.page.ColumnOffset+local {
			return false
		}
	}
	return true
}

// hideOtherColumns leaves the given loaded columns, in source order, and
// drops a pin that would otherwise point at a hidden column. It does not
// read another window or change the accepted page.
func (g *scienceGrid) hideOtherColumns(locals []int) {
	if g.page == nil || len(locals) == 0 || len(locals) >= len(g.page.Columns) {
		return
	}
	kept := make([]int, 0, len(locals))
	for _, local := range locals {
		if local < 1 || local > len(g.page.Columns) {
			return
		}
		absolute := g.page.ColumnOffset + local
		if slices.Contains(kept, absolute) {
			continue
		}
		kept = append(kept, absolute)
	}
	slices.Sort(kept)
	if len(kept) == 0 || len(kept) >= len(g.page.Columns) {
		return
	}
	g.pins = slices.DeleteFunc(g.pins, func(pin gridColumnPin) bool {
		local := pin.absolute - g.page.ColumnOffset
		return local >= 1 && local <= len(g.page.Columns) && !slices.Contains(kept, pin.absolute)
	})
	g.retainColumnPins(g.page)
	g.keptColumns = kept
}

// restoreColumns shows the loaded window again in source order. A pin that
// was cleared because its column was hidden stays cleared.
func (g *scienceGrid) restoreColumns() {
	g.keptColumns = nil
}

func (g *scienceGrid) gridHideMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	if len(g.keptColumns) > 0 {
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.restoreColumns")).Icon(icons.Undo2).Clicked() {
			g.restoreColumns()
		}
	}
	keep := g.columnsToKeep(column)
	if len(keep) == 0 || g.sameKept(keep) {
		return
	}
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.hideOthers")).Icon(icons.EyeOff).Clicked() {
		g.hideOtherColumns(keep)
	}
}
