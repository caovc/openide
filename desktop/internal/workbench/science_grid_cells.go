package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Viva owns the row selection, Shift anchor, scrolling and focus. A nonzero
// column adds a horizontal span to the same rows. A click on a row number,
// a disjoint selection or Select All switches back to full records.
type gridCells struct {
	anchorRow, anchorColumn int
	row                     int
	dragging                bool
	menu                    *gridContext
}

func (g *scienceGrid) currentRow() int {
	if g.cells.anchorColumn != 0 {
		return g.cells.row
	}
	return g.cursorRow()
}

func (g *scienceGrid) cellColumns() (int, int) {
	if g.cells.anchorColumn == 0 {
		return 1, len(g.page.Columns)
	}
	return min(g.cells.anchorColumn, g.active), max(g.cells.anchorColumn, g.active)
}

func (g *scienceGrid) startCells(row, column int, reveal bool) {
	if row < 0 || row >= g.Len() || column < 1 || column >= len(g.columns) {
		return
	}
	g.occurrenceRows = nil
	g.cells = gridCells{anchorRow: row, anchorColumn: column, row: row}
	// Selecting the same row again would preserve Viva's old Shift anchor.
	g.state.Select(-1)
	g.state.Select(g.tableSlot(row))
	g.selected.Clear()
	g.selected.Add(row)
	g.syncGridSelection()
	g.focusColumn(column, reveal)
}

// A drag leaves the native Shift anchor at the press. On release we give
// the end row focus, so the next vertical arrow starts at that end.
func (g *scienceGrid) extendCells(row, column int) {
	s := &g.cells
	if row != s.row {
		lo, hi := min(s.anchorRow, row), max(s.anchorRow, row)
		for i := min(row, s.row); i <= max(row, s.row); i++ {
			if i < lo || i > hi {
				g.selected.Remove(i)
			} else {
				g.selected.Add(i)
			}
		}
		s.row = row
		g.syncGridSelection()
	}
	if column != g.active {
		g.focusColumn(column, true)
	}
}

// A drag in the scrolling body does not sweep across the pinned row.
func (g *scienceGrid) extendBodyCells(row, column int) {
	g.extendCells(row, column)
	if pin := g.frozenLocal(); pin >= 0 && pin != row && pin != g.cells.anchorRow {
		g.selected.Remove(pin)
	}
}

func (g *scienceGrid) selectPage() {
	g.occurrenceRows = nil
	g.cells = gridCells{}
	for i := range g.Len() {
		g.selected.Add(i)
	}
	g.syncGridSelection()
}

// A row selection cannot distinguish Select All from extending a single
// column to the last row. Handle the explicit chord before Viva's table.
func (a *App) scienceGridKey(event gfx.KeyEvent) gfx.EventResult {
	all := event.Modifiers == ui.Primary && strings.EqualFold(event.Text, "a")
	find := event.Modifiers == ui.Primary && strings.EqualFold(event.Text, "f")
	next := gridNextOccurrenceKey(event)
	undo := gridUnselectOccurrenceKey(event)
	matches := gridSelectAllOccurrencesKey(event)
	if event.Release || event.Target.IsZero() || a.project == nil || !all && !find && !next && !undo && !matches && event.Modifiers != ui.Shift {
		return gfx.EventResult{}
	}
	for _, tab := range a.project.science.tables.open {
		g := &tab.grid
		if g.page == nil || g.page != tab.page || g.stale || g.gridInteractionBlocked() {
			continue
		}
		if row, ok := event.Target.In(g.state.Rows()); !ok || row < 0 || row >= g.tableLen() {
			continue
		}
		if undo {
			g.unselectOccurrence()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if next {
			g.selectNextOccurrence()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if matches {
			g.selectAllOccurrences()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if find {
			g.toggleFind()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if all {
			g.selectPage()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		// macOS preserves rows outside Viva's last Shift range. A drag or
		// a column chosen from the menu also selected rows outside it.
		// Let Viva move focus, then contract the entire cell rectangle.
		switch event.Key {
		case gfx.KeyUp, gfx.KeyDown, gfx.KeyPageUp, gfx.KeyPageDown, gfx.KeyHome, gfx.KeyEnd:
			if g.cells.anchorColumn != 0 {
				result := g.state.Key(event)
				if result.Handled {
					g.extendBodyCells(g.cursorRow(), g.active)
				}
				return result
			}
		}
	}
	return gfx.EventResult{}
}

func (g *scienceGrid) gridCellPointer(canvas *gfx.Canvas) {
	row, event, ok := canvas.PointerIn(g.state.Rows())
	if !ok || row < 0 || row >= g.tableLen() {
		return
	}
	source := g.dataRow(row)
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return
		}
		column := g.columnAt(row, event.X)
		switch {
		case column == 0 || event.Modifiers&ui.Primary != 0:
			g.cells = gridCells{}
			g.focusColumn(column, false)
		case event.Modifiers&ui.Shift != 0 && g.state.Selected() >= 0:
			g.focusColumn(column, false)
		default:
			g.startCells(source, column, false)
		}
	case gfx.PointerMove, gfx.PointerUp:
		if g.cells.anchorColumn == 0 || event.Modifiers&(ui.Primary|ui.Shift) != 0 {
			return
		}
		start, visible := g.cellRect(source, g.cells.anchorColumn)
		if !visible {
			return
		}
		// Pointer capture stays on the pressed row. Use its painted origin
		// and the fixed row height, including partially scrolled rows.
		y := max(g.body.Y+g.headerHeight()+g.frozenBand(), min(event.Y, g.body.Y+g.body.Height-1))
		end := g.dataRow(min(max(int((y-start.Y)/start.Height+float32(row)), 0), g.tableLen()-1))
		x := max(g.body.X+g.columns[0].Width, min(event.X, g.body.X+g.body.Width-1))
		column := g.columnAt(row, x)
		if column == 0 {
			column = len(g.page.Columns)
		}
		if !g.cells.dragging && (event.Kind == gfx.PointerUp || end == source && column == g.active) {
			return
		}
		g.cells.dragging = event.Kind == gfx.PointerMove
		g.extendBodyCells(end, column)
		if !g.cells.dragging {
			g.focusLoadedRow(canvas, end)
		}
		canvas.Consume()
	}
}

// Shift ranges span scrolling slots. A pinned row between two loaded
// coordinates is in that range only when it was explicitly selected.
func (g *scienceGrid) cellSpanRows(first, last int) int {
	lo, hi := min(first, last), max(first, last)
	n := hi - lo + 1
	if pin := g.frozenLocal(); pin > lo && pin < hi && !g.selected.Has(pin) {
		n--
	}
	return n
}

// Navigation keys on the vertical axis are handled before page shortcuts by
// ui.Table. Preserve a horizontal span through a Shift range, including a
// contraction back to the anchor. A native toggle or Select All chooses rows.
func (g *scienceGrid) followTableRows() {
	s := &g.cells
	row := g.cursorRow()
	if len(g.occurrenceRows) > 0 && !g.occurrenceRowsMatch() {
		g.occurrenceRows = nil
	}
	if s.anchorColumn == 0 || !g.state.Changed() {
		return
	}
	// Equal-row adds are not one filled rectangle. Keep the column span
	// until the user actually changes which rows are selected.
	if g.occurrenceRowsMatch() {
		return
	}
	// Primary+vertical navigation moves the native focus without changing
	// the selected rows. Keep both axes of the rectangle, even when that
	// focus leaves the rectangle or returns to its endpoint.
	lo, hi := min(s.anchorRow, s.row), max(s.anchorRow, s.row)
	if g.selected.Len() == g.cellSpanRows(lo, hi) {
		i := lo
		for i <= hi && (g.selected.Has(i) || g.rowFrozen(i)) {
			i++
		}
		if i > hi {
			return
		}
	}
	if row == s.row || !g.selected.Has(row) {
		g.cells = gridCells{}
		return
	}
	if g.selected.Len() == 1 && row != s.anchorRow {
		s.anchorRow, s.anchorColumn = row, g.active
	} else if g.selected.Len() != g.cellSpanRows(row, s.anchorRow) {
		g.cells = gridCells{}
		return
	}
	s.row = row
}

func (a *App) gridSelectionInput(c ui.C, g *scienceGrid, table ui.Box, frozen gfx.Scope) {
	if g.stale {
		// Viva can change row selection during its own keyboard pass.
		g.selected.Clear()
		g.syncGridSelection()
		g.state.Select(-1)
		return
	}
	if g.cells.menu != nil {
		return
	}
	canvas := c.Canvas()
	if delta := g.focusShift; delta != 0 {
		g.focusShift = 0
		// A row identity in Viva is local to the loaded window. Move only
		// focus already owned by this table, never a sibling or search field.
		if row, focused := canvas.Focused().In(g.state.Rows()); focused {
			row += delta
			if row < 0 || row >= g.tableLen() {
				g.focusLoadedRow(canvas, g.scrollTopRow()-g.page.Offset)
			} else {
				canvas.RequestFocusOnce(g.state.Rows().At(row))
			}
		}
	}
	g.readGridSelection()
	if column, clicked := canvas.ClickedIn(frozen); clicked && g.frozenLocal() >= 0 {
		if column == 0 {
			g.selectGridRow(g.frozenLocal())
		} else {
			g.startCells(g.frozenLocal(), column, false)
		}
		if info, ok := canvas.ClickInfo(); ok && info.DoubleClick() {
			g.showDetail()
		}
	}
	g.gridCellPointer(canvas)
	if row, clicked := table.RowClicked(); clicked {
		row = g.dataRow(row)
		if g.cells.anchorColumn != 0 {
			g.cells.row = row
		}
		if info, ok := canvas.ClickInfo(); ok && info.DoubleClick() {
			g.showDetail()
		}
	} else {
		g.followTableRows()
	}
	if g.selected.Len() != 0 {
		g.selectionDropped = false
	}
	at, focused := canvas.Focused().In(g.state.Rows())
	if focused && at >= 0 && at < g.tableLen() {
		at = g.dataRow(at)
	} else if _, onPin := canvas.Focused().In(frozen); onPin && g.frozenLocal() >= 0 {
		at = g.frozenLocal()
	} else {
		return
	}
	if ui.Shortcut(c, ui.Primary, "c") {
		a.copyScienceSelection(g)
	}
	if ui.Shortcut(c, ui.Primary|ui.Shift, "c") {
		a.copyScienceCell(g)
	}
	if ui.Shortcut(c, 0, "enter") {
		g.showDetail()
	}
	for i, key := range [...]string{"left", "right"} {
		delta := 2*i - 1
		if ui.Shortcut(c, 0, key) {
			g.startCells(at, min(max(1, g.active+delta), len(g.page.Columns)), true)
		}
		if ui.Shortcut(c, ui.Shift, key) {
			if g.cells.anchorColumn == 0 {
				g.startCells(at, max(1, g.active), true)
			}
			g.focusColumn(min(max(1, g.active+delta), len(g.page.Columns)), true)
		}
	}
}

type gridStatus struct {
	row, column, rows, columns int
	compact                    bool
	label                      string
}

func (g *scienceGrid) selectionLabel() string {
	left, right := g.cellColumns()
	key := gridStatus{rows: g.selected.Len(), compact: g.viewport < 480}
	if g.cells.anchorColumn > 0 {
		key.columns = right - left + 1
		if key.columns == 1 && key.rows == 1 {
			key.row, key.column = g.currentRow(), left
		}
	}
	key.label = g.status.label
	if key != g.status || key.label == "" {
		key.label = g.formatSelectionLabel()
		g.status = key
	}
	return key.label
}

func (g *scienceGrid) formatSelectionLabel() string {
	if g.cells.anchorColumn == 0 {
		return i18n.SharedFormat(g.language, "desktop.scienceGrid.selected", map[string]string{"count": strconv.Itoa(g.selected.Len())})
	}
	left, right := g.cellColumns()
	rows, columns := strconv.Itoa(g.selected.Len()), strconv.Itoa(right-left+1)
	if g.viewport < 480 {
		return i18n.SharedFormat(g.language, "desktop.science.grid.size", map[string]string{"rows": rows, "columns": columns})
	}
	if left == right && g.selected.Len() == 1 {
		return i18n.SharedFormat(g.language, "desktop.science.grid.cell", map[string]string{"row": strconv.Itoa(g.page.Offset + g.currentRow() + 1), "column": strconv.Itoa(g.page.ColumnOffset + left)})
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.selection", map[string]string{"rows": rows, "columns": columns})
}

// A filled rectangle paints as one block. Equal-row adds can leave holes,
// and those holes must not be tinted as if they were selected.
func (g *scienceGrid) contiguousCellRows() bool {
	if g.selected.Len() == 0 {
		return true
	}
	lo, hi := min(g.cells.anchorRow, g.cells.row), max(g.cells.anchorRow, g.cells.row)
	if hi < lo || hi-lo+1 != g.selected.Len() {
		return false
	}
	for row := lo; row <= hi; row++ {
		if !g.selected.Has(row) {
			return false
		}
	}
	return true
}

// A pinned data column is displayed separately before the other columns.
// Use one clipped horizontal span in each band. The selection itself stays
// in source-column coordinates, including columns the view has hidden.
func (g *scienceGrid) selectionBand(pin int) (gfx.Rect, bool) {
	if g.cells.anchorColumn == 0 || g.active == 0 {
		return gfx.Rect{}, false
	}
	left, right := g.cellColumns()
	if pin > 0 {
		if pin < left || pin > right {
			return gfx.Rect{}, false
		}
		return g.headerRect(pin)
	}
	for left <= right && (g.columnFrozen(left) || !g.columnShown(left)) {
		left++
	}
	for right >= left && (g.columnFrozen(right) || !g.columnShown(right)) {
		right--
	}
	if left > right {
		return gfx.Rect{}, false
	}
	first, ok := g.headerRect(left)
	last, endOK := g.headerRect(right)
	first.Width = last.Right() - first.X
	return first, ok && endOK && first.Width > 0
}

func (a *App) gridSelectionColors(dc *ui.DrawContext, g *scienceGrid) (gfx.Color, gfx.Color) {
	line := a.colors.Accent
	if _, focused := dc.Canvas.Focused().In(g.state.Rows()); !focused || a.windowInactive {
		line = a.colors.Subtle
	}
	ink := dc.Fade(line)
	tint := ink
	tint.Alpha *= 0.12
	return ink, tint
}

func (a *App) drawGridCells(dc *ui.DrawContext, g *scienceGrid, band gfx.Rect, pin int) {
	header, ok := g.selectionBand(pin)
	if !ok || band.Height <= header.Height {
		return
	}
	canvas := dc.Canvas
	ink, tint := a.gridSelectionColors(dc, g)
	canvas.Fill(header, tint)
	band.Y += header.Height + g.frozenBand()
	band.Height -= header.Height + g.frozenBand()
	if band.Height <= 0 {
		return
	}
	canvas.Clip(band)
	defer canvas.Unclip()

	// Group consecutive visible slots. Including one slot beyond either
	// edge keeps the outline clipped correctly for a larger selection.
	height := g.rowHeight()
	first := max(0, int(g.state.Scroll.Offset/height)-1)
	end := min(g.tableLen(), first+int(band.Height/height)+4)
	for slot := first; slot < end; {
		if !g.selected.Has(g.dataRow(slot)) {
			slot++
			continue
		}
		start := slot
		for slot < end && g.selected.Has(g.dataRow(slot)) {
			slot++
		}
		rect := gfx.Rect{X: header.X, Y: band.Y + float32(start)*height - g.state.Scroll.Offset,
			Width: header.Width, Height: float32(slot-start) * height}
		canvas.Fill(rect, tint)
		canvas.RoundedOutline(rect, 0, 1.5, ink)
	}
	if (g.cells.anchorColumn != g.active || g.selected.Len() > 1) && !g.rowFrozen(g.cells.row) &&
		(pin > 0) == g.columnFrozen(g.active) {
		if cell, visible := g.cellRect(g.cells.row, g.active); visible {
			canvas.RoundedOutline(cell, 0, 1.5, ink)
		}
	}
}
