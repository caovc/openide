package workbench

import (
	"runtime"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The chord matches the editor's add-next-occurrence default: Control+G on
// macOS, Alt+J elsewhere. It adds one loaded row; it does not find text.
func gridNextOccurrenceChord() (gfx.Modifiers, string) {
	if runtime.GOOS == "darwin" {
		return ui.Ctrl, "g"
	}
	return ui.Alt, "j"
}

func gridNextOccurrenceKey(event gfx.KeyEvent) bool {
	if event.Release || event.Text == "" {
		return false
	}
	modifiers, key := gridNextOccurrenceChord()
	return event.Modifiers == modifiers && strings.EqualFold(event.Text, key)
}

// The chord matches the editor's unselect-occurrence default: Control+Shift+G
// on macOS, Alt+Shift+J elsewhere. It drops the row added last.
func gridUnselectOccurrenceChord() (gfx.Modifiers, string) {
	if runtime.GOOS == "darwin" {
		return ui.Ctrl | ui.Shift, "g"
	}
	return ui.Alt | ui.Shift, "j"
}

func gridUnselectOccurrenceKey(event gfx.KeyEvent) bool {
	if event.Release || event.Text == "" {
		return false
	}
	modifiers, key := gridUnselectOccurrenceChord()
	return event.Modifiers == modifiers && strings.EqualFold(event.Text, key)
}

// The chord matches the editor's select-all-occurrences default:
// Control+Command+G on macOS, Control+Alt+Shift+J elsewhere. It adds every
// remaining loaded equal row; it does not find text.
func gridSelectAllOccurrencesChord() (gfx.Modifiers, string) {
	if runtime.GOOS == "darwin" {
		return ui.Ctrl | gfx.ModifierMeta, "g"
	}
	return ui.Ctrl | ui.Alt | ui.Shift, "j"
}

func gridSelectAllOccurrencesKey(event gfx.KeyEvent) bool {
	if event.Release || event.Text == "" {
		return false
	}
	modifiers, key := gridSelectAllOccurrencesChord()
	return event.Modifiers == modifiers && strings.EqualFold(event.Text, key)
}

// Compare the session's returned text. A missing cell is a nil pointer, not
// the placeholder drawn in the grid, and an empty string is a different value.
func sameReturnedCell(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// occurrenceColumnSpan is the selected data columns, 1-based and end-exclusive.
// A whole-row selection compares every loaded column. The row-index gutter is
// not a value.
func (g *scienceGrid) occurrenceColumnSpan() (first, end int, ok bool) {
	if g.page == nil || len(g.page.Columns) == 0 {
		return 0, 0, false
	}
	if g.cells.anchorColumn <= 0 {
		return 1, len(g.page.Columns) + 1, true
	}
	left, right := g.cellColumns()
	if left < 1 {
		left = 1
	}
	if right > gridFieldCount(g.page) {
		right = gridFieldCount(g.page)
	}
	if right < left {
		return 0, 0, false
	}
	return left, right + 1, true
}

func (g *scienceGrid) occurrenceRowsMatch() bool {
	if len(g.occurrenceRows) == 0 || len(g.occurrenceRows) != g.selected.Len() {
		return false
	}
	for _, row := range g.occurrenceRows {
		if row < 0 || row >= g.Len() || !g.selected.Has(row) {
			return false
		}
	}
	return true
}

func (g *scienceGrid) loadedCellsEqual(a, b, first, end int) bool {
	for col := first; col < end; col++ {
		local := g.selectedColumn(col)
		if !sameReturnedCell(g.raw(a, local), g.raw(b, local)) {
			return false
		}
	}
	return true
}

// nextEqualRow is the next loaded row, after the latest added row and
// wrapping within this window, whose selected columns equal the selection.
// Rows already selected are skipped. Nothing outside len(page.Rows) is read.
func (g *scienceGrid) nextEqualRow() (int, bool) {
	if g.stale || g.page == nil || g.Len() < 2 || g.selected.Len() == 0 {
		return 0, false
	}
	first, end, ok := g.occurrenceColumnSpan()
	if !ok {
		return 0, false
	}
	seed, start := -1, -1
	if g.occurrenceRowsMatch() {
		seed = g.occurrenceRows[0]
		start = g.occurrenceRows[len(g.occurrenceRows)-1]
		for _, row := range g.occurrenceRows[1:] {
			if !g.loadedCellsEqual(seed, row, first, end) {
				return 0, false
			}
		}
	} else {
		for row := 0; row < g.Len(); row++ {
			if !g.selected.Has(row) {
				continue
			}
			if seed < 0 {
				seed = row
			} else if !g.loadedCellsEqual(seed, row, first, end) {
				return 0, false
			}
			start = row
		}
	}
	if seed < 0 || start < 0 {
		return 0, false
	}
	n := g.Len()
	for step := 1; step < n; step++ {
		row := start + step
		if row >= n {
			row -= n
		}
		if g.selected.Has(row) {
			continue
		}
		if g.loadedCellsEqual(seed, row, first, end) {
			return row, true
		}
	}
	return 0, false
}

func (g *scienceGrid) hasNextEqualRow() bool {
	_, ok := g.nextEqualRow()
	return ok
}

// canUnselectOccurrence is true when add-next has appended at least one row
// and that stack still is the selection. The original rows stay.
func (g *scienceGrid) canUnselectOccurrence() bool {
	return len(g.occurrenceRows) >= 2 && g.occurrenceRowsMatch()
}

// selectNextOccurrence adds that row to the current column span. It does not
// filter, sort, or replace the page. The stack remembers the wrap position
// so a later add continues forward instead of restarting at the last row.
func (g *scienceGrid) selectNextOccurrence() bool {
	row, ok := g.nextEqualRow()
	if !ok {
		return false
	}
	if !g.occurrenceRowsMatch() {
		g.occurrenceRows = g.occurrenceRows[:0]
		for i := 0; i < g.Len(); i++ {
			if g.selected.Has(i) {
				g.occurrenceRows = append(g.occurrenceRows, i)
			}
		}
	}
	g.occurrenceRows = append(g.occurrenceRows, row)
	g.selected.Add(row)
	g.syncGridSelection()
	if g.cells.anchorColumn > 0 {
		g.cells.row = row
	}
	g.state.Select(g.tableSlot(row))
	g.revealLoadedRow(row)
	return true
}

// selectAllOccurrences adds every remaining loaded equal row in the same
// order as repeated add-next, so a later unselect still drops the wrap
// first. It does not filter, sort, replace the page, or read past this window.
func (g *scienceGrid) selectAllOccurrences() bool {
	added := false
	for range g.Len() {
		if !g.selectNextOccurrence() {
			break
		}
		added = true
	}
	return added
}

// unselectOccurrence drops the row added last and returns focus to the
// previous equal row. It does not filter, sort, or replace the page, and it
// will not remove the rows that were selected before the first add.
func (g *scienceGrid) unselectOccurrence() bool {
	if g.stale || g.page == nil || !g.canUnselectOccurrence() {
		return false
	}
	last := len(g.occurrenceRows) - 1
	row := g.occurrenceRows[last]
	g.occurrenceRows = g.occurrenceRows[:last]
	g.selected.Remove(row)
	g.syncGridSelection()
	focus := g.occurrenceRows[len(g.occurrenceRows)-1]
	if g.cells.anchorColumn > 0 {
		g.cells.row = focus
	}
	g.state.Select(g.tableSlot(focus))
	g.revealLoadedRow(focus)
	return true
}

func (g *scienceGrid) shiftOccurrenceRows(delta int) {
	if delta == 0 || len(g.occurrenceRows) == 0 {
		return
	}
	for _, row := range g.occurrenceRows {
		if next := row + delta; next < 0 || next >= g.Len() {
			g.occurrenceRows = nil
			return
		}
	}
	for i := range g.occurrenceRows {
		g.occurrenceRows[i] += delta
	}
}

func (g *scienceGrid) revealLoadedRow(row int) {
	scroll := &g.state.Scroll
	slot := g.tableSlot(row)
	if slot < 0 || scroll.Viewport <= 0 {
		return
	}
	h := g.rowHeight()
	top := float32(slot) * h
	if top < scroll.Offset || top+h > scroll.Offset+scroll.Viewport {
		scroll.ScrollTo(max(0, top-max(0, scroll.Viewport-h)/2))
	}
}
