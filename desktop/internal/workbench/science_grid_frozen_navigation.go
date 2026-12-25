package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The pinned band is outside Viva's scrolling row scope. Cross that
// boundary explicitly, leaving body navigation and Shift ranges to Viva.
func (g *scienceGrid) moveFrozenFocus(event gfx.KeyEvent, slot int, body bool) gfx.EventResult {
	row, column := g.frozenLocal(), g.active
	if row < 0 || g.tableLen() == 0 || g.frozenCells.IsZero() {
		return gfx.EventResult{}
	}
	if body {
		if slot != 0 || event.Key != gfx.KeyUp {
			return gfx.EventResult{}
		}
		if !g.columnShown(column) {
			column = 0
		}
	} else {
		column, _ = event.Target.In(g.frozenCells)
		switch event.Key {
		case gfx.KeyDown:
			row = g.scrollTopRow() - g.page.Offset
		case gfx.KeyHome:
			row = g.dataRow(0)
		case gfx.KeyEnd:
			row = g.dataRow(g.tableLen() - 1)
		default:
			return gfx.EventResult{}
		}
	}
	if event.Modifiers != ui.Primary {
		if column == 0 {
			g.selectGridRow(row)
		} else {
			g.startCells(row, column, true)
		}
	}
	g.revealLoadedRow(row)
	focus := g.loadedRowFocus(row)
	if body {
		focus = g.frozenCells.At(column)
	}
	return gfx.EventResult{Handled: true, Repaint: true, Focus: focus, FocusVisible: true}
}
