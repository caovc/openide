package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// A pin is tied to an accepted result position. The same sort can
// produce a different record after a search, filter, or source change.
func (g *scienceGrid) retainsFrozenRow(page *datasession.Table, req datasession.Request) bool {
	before, previous := g.page, g.request
	local := g.frozenLocal()
	if local < 0 || req.Refresh || !frozenRowOnPage(page, g.frozenRow) ||
		previous.Query != req.Query || !sameGridFilters(previous.Filters, req.Filters) ||
		previous.SortColumn != req.SortColumn || previous.Descending != req.Descending ||
		!slices.Equal(previous.SortKeys, req.SortKeys) || !gridSourceRowShape(before, page) {
		return false
	}
	next := g.frozenRow - 1 - page.Offset
	if len(before.SourceRows) != 0 {
		return before.SourceRows[local] > 0 && before.SourceRows[local] == page.SourceRows[next]
	}
	return len(before.RowNames) == 0 && len(page.RowNames) == 0 ||
		local < len(before.RowNames) && next < len(page.RowNames) && before.RowNames[local] == page.RowNames[next]
}

// gridTableSource serves Viva in display order. Callers of scienceGrid.Cell
// keep using loaded rows and columns, so a pin does not renumber copy, sort
// or filters.
type gridTableSource struct {
	grid *scienceGrid
}

func (s gridTableSource) Len() int {
	if s.grid == nil {
		return 0
	}
	return s.grid.tableLen()
}

func (s gridTableSource) Cell(row, column int) string {
	return s.grid.Cell(s.grid.dataRow(row), s.grid.dataColumn(column))
}

func (g *scienceGrid) dataColumn(slot int) int {
	if slot < 0 || slot >= len(g.display) {
		return slot
	}
	return g.display[slot]
}

func (g *scienceGrid) displaySlot(column int) int {
	if column < 0 || column >= len(g.displayOf) {
		return column
	}
	return g.displayOf[column]
}

func (g *scienceGrid) pinnedWidth() float32 {
	if len(g.columns) == 0 {
		return 0
	}
	width := g.columns[0].Width
	if len(g.display) > 1 {
		data := g.display[1]
		if data > 0 && data < len(g.columns) && g.columnFrozen(data) {
			width += g.columns[data].Width
		}
	}
	return width
}

// visibleSlots is the row index plus the columns Viva is showing. Hidden
// columns stay in the loaded page and are not slots.
func (g *scienceGrid) visibleSlots() int {
	if len(g.display) > 0 {
		return len(g.display)
	}
	return len(g.columns)
}

func (g *scienceGrid) columnFrozen(column int) bool {
	return g.page != nil && column >= 1 && column <= len(g.page.Columns) && g.frozenColumn == g.page.ColumnOffset+column
}

// frozenRowOnPage reports whether the 1-based absolute row is loaded.
func frozenRowOnPage(page *datasession.Table, absolute int) bool {
	if page == nil || absolute < 1 {
		return false
	}
	local := absolute - 1 - page.Offset
	return local >= 0 && local < len(page.Rows)
}

// frozenLocal is the loaded row pinned under the header, or -1.
func (g *scienceGrid) frozenLocal() int {
	if g.page == nil || g.frozenRow < 1 {
		return -1
	}
	local := g.frozenRow - 1 - g.page.Offset
	if local < 0 || local >= len(g.page.Rows) {
		return -1
	}
	return local
}

func (g *scienceGrid) frozenBand() float32 {
	if g.frozenLocal() < 0 {
		return 0
	}
	return g.rowHeight()
}

// tableLen is the scrolling body. The pinned row is drawn with the header,
// so vertical scroll cannot move it and the body does not keep a hole.
func (g *scienceGrid) tableLen() int {
	n := g.Len()
	if n == 0 || g.frozenLocal() < 0 {
		return n
	}
	return n - 1
}

// dataRow maps a scrolling-body slot to the loaded row. Slots below the
// pin skip it; scienceGrid.Cell keeps the loaded index.
func (g *scienceGrid) dataRow(slot int) int {
	local := g.frozenLocal()
	if local < 0 || slot < local {
		return slot
	}
	return slot + 1
}

// tableSlot maps a loaded row back to the scrolling body. The pinned row
// has no body slot.
func (g *scienceGrid) tableSlot(row int) int {
	local := g.frozenLocal()
	if local < 0 || row < local {
		return row
	}
	if row == local {
		return -1
	}
	return row - 1
}

// Viva indexes its selection by scrolling slot. The grid indexes records
// by loaded row for copying, exporting, and following source identities.
// Without a pin the two share one selection. With a pin, translate only
// after a selection or window change, never as part of painting the cells.
func (g *scienceGrid) syncGridSelection() {
	if g.frozenLocal() < 0 {
		g.state.Selection = &g.selected
		return
	}
	g.bodySelected.Clear()
	for row := range g.selected.All() {
		if slot := g.tableSlot(row); slot >= 0 {
			g.bodySelected.Add(slot)
		}
	}
	g.state.Selection = &g.bodySelected
}

func (g *scienceGrid) readGridSelection() {
	if !g.state.Changed() || g.state.Selection != &g.bodySelected {
		return
	}
	g.selected.Clear()
	for slot := range g.bodySelected.All() {
		g.selected.Add(g.dataRow(slot))
	}
}

func (g *scienceGrid) cursorRow() int {
	if slot := g.state.Selected(); slot >= 0 {
		return g.dataRow(slot)
	}
	if pin := g.frozenLocal(); pin >= 0 && g.selected.Has(pin) {
		return pin
	}
	return -1
}

func (g *scienceGrid) rowFrozen(row int) bool {
	return g.frozenLocal() == row
}

// toggleFrozenRow pins one loaded row under the header, or releases it.
// A second pin replaces the first. The pin is display-only. A later page
// with a different order releases it without a table request.
func (g *scienceGrid) toggleFrozenRow(row int) {
	if g.page == nil || row < 0 || row >= g.Len() {
		return
	}
	cursor := g.cursorRow()
	absolute := g.page.Offset + row + 1
	if g.frozenRow == absolute {
		g.frozenRow = 0
	} else {
		g.frozenRow = absolute
	}
	g.syncGridSelection()
	g.state.Select(-1)
	g.state.Select(g.tableSlot(cursor))
}

// toggleFrozenColumn pins one business column after the row index, or
// releases it. A second pin replaces the first, which returns to source order.
func (g *scienceGrid) toggleFrozenColumn(column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	absolute := g.page.ColumnOffset + column
	if g.frozenColumn == absolute {
		g.frozenColumn = 0
		return
	}
	g.frozenColumn = absolute
}

// syncFrozenColumns builds the prefix Viva can pin: the row index, then the
// chosen business column when it is still visible, then the remaining shown
// columns in source order. Hidden columns stay loaded and are omitted here.
// The returned slice is reused across frames.
func (g *scienceGrid) syncFrozenColumns() ([]ui.TableColumn, int) {
	n := len(g.columns)
	if n == 0 {
		return g.columns, 1
	}
	pinned := 0
	if g.frozenColumn > 0 && g.page != nil {
		local := g.frozenColumn - g.page.ColumnOffset
		if local >= 1 && local <= len(g.page.Columns) && g.columnShown(local) {
			pinned = local
		}
	}
	count := 1
	for data := 1; data < n; data++ {
		if g.columnShown(data) {
			count++
		}
	}
	if pinned == 0 && count == n {
		if len(g.display) > 0 {
			g.display = g.display[:0]
			g.displayOf = g.displayOf[:0]
		}
		return g.columns, 1
	}
	if cap(g.display) < count || cap(g.displayOf) < n || cap(g.shown) < count {
		g.display = make([]int, count)
		g.displayOf = make([]int, n)
		g.shown = make([]ui.TableColumn, count)
	}
	g.display = g.display[:count]
	g.displayOf = g.displayOf[:n]
	g.shown = g.shown[:count]
	for i := range n {
		g.displayOf[i] = -1
	}
	g.display[0] = 0
	g.displayOf[0] = 0
	slot := 1
	frozenCount := 1
	if pinned != 0 {
		g.display[slot] = pinned
		g.displayOf[pinned] = slot
		slot++
		frozenCount = 2
	}
	for data := 1; data < n; data++ {
		if data == pinned || !g.columnShown(data) {
			continue
		}
		g.display[slot] = data
		g.displayOf[data] = slot
		slot++
	}
	for i := range count {
		g.shown[i] = g.columns[g.display[i]]
	}
	return g.shown, frozenCount
}

func (g *scienceGrid) gridFreezeMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return
	}
	label := i18n.Shared(g.language, "desktop.science.grid.context.freezeColumn")
	if g.columnFrozen(column) {
		label = i18n.Shared(g.language, "desktop.science.grid.context.unfreezeColumn")
	}
	if menu.Item(label).Icon(icons.Pin).Clicked() {
		g.toggleFrozenColumn(column)
	}
}

func (g *scienceGrid) gridFreezeRowMenu(menu *ui.MenuItems, row int) {
	if g.page == nil || row < 0 || row >= g.Len() {
		return
	}
	label := i18n.Shared(g.language, "desktop.science.grid.context.freezeRow")
	if g.rowFrozen(row) {
		label = i18n.Shared(g.language, "desktop.science.grid.context.unfreezeRow")
	}
	if menu.Item(label).Icon(icons.Pin).Clicked() {
		g.toggleFrozenRow(row)
	}
}
