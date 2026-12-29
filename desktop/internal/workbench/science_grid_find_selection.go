package workbench

import (
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

var gridFindColumnKeys = shortcuts.Keycaps(keymap.Chord{Modifiers: gfx.ModifierAlt, Key: gfx.KeyEnter})

func (g *scienceGrid) canSelectFindColumn() bool {
	f := &g.find
	if !f.open || f.gridFindSession == nil || g.page == nil || f.page != g.page || g.stale || g.page.Stale ||
		f.pending || f.total == 0 || f.cell < 0 || f.field.Invalid || g.gridInteractionBlocked() {
		return false
	}
	return !f.field.GetEditor().CompositionActive() && f.key.query == f.field.Text() && f.key.gridFindOptions == f.options
}

// Keep the active match as the cursor. The completed bitmap already
// represents the exact raw values, including content beyond the preview.
// Cell hits create a single-field selection. A label identifies a whole
// record and is never projected as a synthetic data column.
func (g *scienceGrid) selectFindColumn() bool {
	if !g.canSelectFindColumn() {
		return false
	}
	f := g.find.gridFindSession
	row, column := f.position()
	projected := g.projected(column)
	if projected && !g.columnShown(column) {
		return false
	}
	if hit, _ := g.findHit(row, column); !hit {
		return false
	}
	// This command commits a selection. Esc and Close still restore the
	// previous anchor. Make a temporary reveal permanent for this field only.
	g.find = gridFind{restoreFocus: true}
	if f.key.rowNames {
		g.selectGridRow(row)
	} else if projected {
		g.startCells(row, column, true)
	} else {
		g.selectOverviewCell(row, column)
	}
	// Starting a fresh selection clears the live keys. Saved exports and Find anchors
	// keep independent row lists, so the grid can reuse its key storage.
	for r := range g.page.Rows {
		bit := f.resultBit(r, column)
		if f.matches[bit/64]&(uint64(1)<<uint(bit%64)) != 0 {
			g.selected.Add(r)
		}
	}
	g.syncGridSelection()
	g.revealLoadedRow(row)
	return true
}
