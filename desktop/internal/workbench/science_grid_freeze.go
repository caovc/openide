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
	for i := 1; i <= g.fixedCount && i < len(g.display); i++ {
		width += g.columns[g.display[i]].Width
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
	slot := g.displaySlot(column)
	return slot > 0 && slot <= g.fixedCount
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

type gridColumnPin struct {
	absolute int
	field    datasession.Column
}

// An unloaded pin remains inactive. Before showing it again, verify the
// absolute position and metadata against the newly accepted column window.
func (g *scienceGrid) retainColumnPins(page *datasession.Table) {
	g.pinLocals = g.pinLocals[:0]
	g.pinWarning = ""
	if len(g.pins) == 0 {
		return
	}
	kept := g.pins[:0]
	for _, pin := range g.pins {
		if page.TotalColumns > 0 && pin.absolute > page.TotalColumns {
			continue
		}
		local := pin.absolute - page.ColumnOffset
		if local >= 1 && local <= len(page.Columns) {
			if page.Columns[local-1] != pin.field {
				continue
			}
			g.pinLocals = append(g.pinLocals, local)
		} else if projected := gridProjectedSlot(page, pin); projected > 0 {
			g.pinLocals = append(g.pinLocals, projected)
		}
		kept = append(kept, pin)
	}
	clear(g.pins[len(kept):])
	g.pins = kept
	g.pinWarning = g.missingPins(page)
}

func (g *scienceGrid) pinIndex(column int) int {
	if g.page == nil || column < 1 || column > gridFieldCount(g.page) {
		return -1
	}
	absolute := gridFieldNumber(g.page, column)
	for i, pin := range g.pins {
		if pin.absolute == absolute {
			return i
		}
	}
	return -1
}

func (g *scienceGrid) toggleFrozenColumn(column int) {
	if g.page == nil || column < 1 || column > gridFieldCount(g.page) {
		return
	}
	if index := g.pinIndex(column); index >= 0 {
		g.pins = slices.Delete(g.pins, index, index+1)
		g.retainColumnPins(g.page)
		g.dropProjectedSelection(false)
		return
	}
	if g.projected(column) {
		return
	}
	g.pins = append(g.pins, gridColumnPin{absolute: g.page.ColumnOffset + column, field: g.page.Columns[column-1]})
	g.retainColumnPins(g.page)
}

// Narrow splits temporarily allow trailing pins to scroll. Their slot order
// is retained, so resizing never changes an existing horizontal selection.
func (g *scienceGrid) fitFrozenColumns(visible int) int {
	width := g.body.Width
	if width <= 0 {
		width = g.viewport
	}
	if width <= 0 {
		return visible
	}
	left := width - g.columns[0].Width
	for i := 0; i < visible; i++ {
		local := g.display[i+1]
		remaining := left - g.columns[local].Width
		if remaining < 0 || (i+2 < len(g.display) && remaining < gridWidthMin) {
			return i
		}
		left = remaining
	}
	return visible
}

// Viva freezes a prefix. Selected pins lead the display in click order.
// Only loaded fields are included, and no cell values are copied or read.
func (g *scienceGrid) syncFrozenColumns() ([]ui.TableColumn, int) {
	n := len(g.columns)
	g.fixedCount = 0
	if n == 0 {
		return g.columns, 1
	}
	width := g.body.Width
	if width <= 0 {
		width = g.viewport
	}
	if g.indexWidth > 0 {
		g.columns[0].Width = g.indexWidth
		if width > 0 {
			g.columns[0].Width = min(g.indexWidth, max(44, width-gridWidthMin))
		}
	}
	if len(g.pinLocals) == 0 && len(g.keptColumns) == 0 && len(g.suppressedConstants) == 0 && (g.page == nil || len(g.page.PinColumns) == 0) {
		g.display = g.display[:0]
		g.displayOf = g.displayOf[:0]
		return g.columns, 1
	}
	if cap(g.display) < n || cap(g.displayOf) < n || cap(g.shown) < n {
		g.display = make([]int, 0, n)
		g.displayOf = make([]int, n)
		g.shown = make([]ui.TableColumn, n)
	}
	g.display = append(g.display[:0], 0)
	g.displayOf = g.displayOf[:n]
	g.displayOf[0] = 0
	for i := 1; i < n; i++ {
		g.displayOf[i] = -1
	}
	for _, local := range g.pinLocals {
		if local < n && g.columnShown(local) {
			g.displayOf[local] = len(g.display)
			g.display = append(g.display, local)
		}
	}
	pins := len(g.display) - 1
	for local := 1; local < n; local++ {
		if g.displayOf[local] >= 0 || !g.columnShown(local) {
			continue
		}
		g.displayOf[local] = len(g.display)
		g.display = append(g.display, local)
	}
	g.shown = g.shown[:len(g.display)]
	for i, local := range g.display {
		g.shown[i] = g.columns[local]
	}
	g.fixedCount = g.fitFrozenColumns(pins)
	return g.shown, g.fixedCount + 1
}

func (g *scienceGrid) gridFreezeMenu(menu *ui.MenuItems, column int) {
	if g.page == nil || column < 1 || column > gridFieldCount(g.page) {
		return
	}
	label := i18n.Shared(g.language, "desktop.science.grid.context.freezeColumn")
	pinned := g.pinIndex(column) >= 0
	if pinned {
		label = i18n.Shared(g.language, "desktop.science.grid.context.unfreezeColumn")
	}
	row := menu.Item(label).Icon(icons.Pin)
	if pinned && !g.columnFrozen(column) {
		row = row.Description(i18n.Shared(g.language, "desktop.science.grid.context.freezeOverflow"))
	}
	if row.Clicked() {
		g.toggleFrozenColumn(column)
	}
	if len(g.pins) > 1 || len(g.pins) == 1 && !pinned {
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.unfreezeAllColumns")).Icon(icons.Undo2).Clicked() {
			g.removeAllPins()
		}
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
