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
		// A short result row or an absent pinned value cannot establish
		// equality, including equality with an actual missing observation.
		left, haveLeft := gridFieldValue(g.page, a, local)
		right, haveRight := gridFieldValue(g.page, b, local)
		if !haveLeft || !haveRight || !sameReturnedCell(left, right) {
			return false
		}
	}
	return true
}

// Validate the existing selection once and visit each other loaded row at
// most once, starting after the last addition and wrapping within this page.
// Adding matches while walking is safe because no row is visited twice.
func (g *scienceGrid) walkEqualRows(visit func(int) bool) {
	if g.stale || g.page == nil || g.page.Stale || g.selected.Len() == 0 || g.selected.Len() >= g.Len() {
		return
	}
	first, end, ok := g.occurrenceColumnSpan()
	if !ok {
		return
	}
	seed, start := -1, -1
	if g.occurrenceRowsMatch() {
		seed = g.occurrenceRows[0]
		start = g.occurrenceRows[len(g.occurrenceRows)-1]
		for _, row := range g.occurrenceRows[1:] {
			if !g.loadedCellsEqual(seed, row, first, end) {
				return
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
				return
			}
			start = row
		}
	}
	if seed < 0 || start < 0 {
		return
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
		if g.loadedCellsEqual(seed, row, first, end) && !visit(row) {
			return
		}
	}
}

func (g *scienceGrid) nextEqualRow() (int, bool) {
	next, ok := 0, false
	g.walkEqualRows(func(row int) bool {
		next, ok = row, true
		return false
	})
	return next, ok
}

func (g *scienceGrid) hasNextEqualRow() bool {
	_, ok := g.nextEqualRow()
	return ok
}

// canUnselectOccurrence is true when add-next has appended at least one row
// and that stack still is the selection. The original rows stay.
func (g *scienceGrid) canUnselectOccurrence() bool {
	return !g.stale && g.page != nil && !g.page.Stale && g.occurrenceBase > 0 &&
		len(g.occurrenceRows) > g.occurrenceBase && g.occurrenceRowsMatch()
}

// Snapshot the initial selection only if the first match actually exists.
// Keep its focused endpoint last, including a rectangle dragged upward. A
// final undo can then restore that endpoint without removing original rows.
func (g *scienceGrid) beginOccurrences(all bool) {
	focus := g.currentRow()
	g.occurrenceRows = g.occurrenceRows[:0]
	if all && cap(g.occurrenceRows) < g.Len() {
		g.occurrenceRows = make([]int, 0, g.Len())
	}
	for i := 0; i < g.Len(); i++ {
		if i != focus && g.selected.Has(i) {
			g.occurrenceRows = append(g.occurrenceRows, i)
		}
	}
	if g.selected.Has(focus) {
		g.occurrenceRows = append(g.occurrenceRows, focus)
	}
	g.occurrenceBase = len(g.occurrenceRows)
}

// Adding all equal records has the same order as repeated add-next. Only
// synchronize the pinned and scrolling selection and reveal the cursor once.
func (g *scienceGrid) addOccurrences(all bool) bool {
	last := -1
	g.walkEqualRows(func(row int) bool {
		if last < 0 && !g.occurrenceRowsMatch() {
			g.beginOccurrences(all)
		}
		g.occurrenceRows = append(g.occurrenceRows, row)
		g.selected.Add(row)
		last = row
		return all
	})
	if last < 0 {
		return false
	}
	g.syncGridSelection()
	if g.cells.anchorColumn > 0 {
		g.cells.row = last
	}
	g.state.Select(g.tableSlot(last))
	g.revealLoadedRow(last)
	return true
}

func (g *scienceGrid) selectNextOccurrence() bool { return g.addOccurrences(false) }

func (g *scienceGrid) selectAllOccurrences() bool { return g.addOccurrences(true) }

// unselectOccurrence drops the row added last and returns focus to the
// previous equal row. It does not filter, sort, or replace the page, and it
// will not remove the rows that were selected before the first add.
func (g *scienceGrid) unselectOccurrence() bool {
	if !g.canUnselectOccurrence() {
		return false
	}
	last := len(g.occurrenceRows) - 1
	row := g.occurrenceRows[last]
	g.occurrenceRows = g.occurrenceRows[:last]
	g.selected.Remove(row)
	g.syncGridSelection()
	focus := g.occurrenceRows[len(g.occurrenceRows)-1]
	if len(g.occurrenceRows) == g.occurrenceBase {
		g.occurrenceRows, g.occurrenceBase = nil, 0
	}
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
