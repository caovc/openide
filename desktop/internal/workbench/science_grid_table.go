package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	gridWidthMin = 102
	gridWidthMax = 640
)

// Keep only the current block of columns. A row page, sort or filter doesn't
// discard the user's widths. A different schema or a column page does.
type gridPresentation struct {
	wideRows, inspecting, actionsOpen bool
	mode                              gridHeaderMode
	labelled, hideRowNames            bool
	markWhitespace                    bool
	summaryCollapsed                  bool
	headings                          []gridHeading
	clipCaptions                      [2]gridCaptionCache
	active                            int // local column, 0 for the row number
	cells                             gridCells
	status                            gridStatus
	overview                          gridOverview
	widths                            []float32
	measured, measuredSnapshot        bool
	resize                            gridResize
	pendingColumn                     int // wait for measured widths after a jump to another window
	// Pins retain their source ordinals across column windows. pinLocals
	// contains the verified pins on this page in the order they were added.
	// fixedCount excludes the index and pins that need to scroll in a narrow split.
	pins                      []gridColumnPin
	pinWarning                string
	pinLocals                 []int
	fixedCount                int
	indexWidth, indexFitWidth float32
	indexFit                  string
	// frozenRow is the 1-based absolute session row pinned under the
	// header. Zero leaves every loaded row in the scrolling body. A later
	// page of the same order keeps it while that row is still loaded.
	// A different order releases it. The index is not a record, and the
	// view does not search the new page or request the old row.
	frozenRow    int
	frozenCells  gfx.Scope
	bodySelected ui.Selection // Viva body slots while a row is pinned
	// keptColumns is the absolute columns left on screen after hiding the
	// others. Nil shows the loaded window in source order. It is display
	// only: the page, query and totals stay put, and Cell keeps loaded indexes.
	keptColumns []int
	// suppressedConstants is the absolute columns taken off this loaded
	// window because that page called them constants. Nil shows them again.
	// All-missing columns are not constants and are never listed here.
	// A different table or column window clears the list. The page, query
	// and totals stay put.
	suppressedConstants []int
	// digitFormats is a fixed decimal count, a percent preview, a DATE9
	// day-count preview, a YYMMDD10 day-count preview, an MMDDYY10 day-count
	// preview, a DDMMYY10 day-count preview, a DOLLAR picture, a DOLLARX
	// picture, a EURO picture, or a EUROX picture for one absolute column.
	// It changes only the single-line preview. Detail, copy, sort, filter and export keep the text the
	// session returned.
	digitFormats []gridDigitFormat
	scale        *gridColorScale
	scaleRead    gridColumnRange
	// transpose is a temporary swap of one short loaded rectangle.
	// It is display only: the page, query and totals stay put.
	transpose gridTranspose
	// slice is a temporary view of rows and columns already on this page.
	// The bar only stores a draft. Preview does not run an expression, and
	// the page, query and totals stay put.
	slice gridSlice
	// listDrill is one level of fields from a list cell already on this
	// page. The text is the session preview. It is not an expression, and
	// opening it does not request another window.
	listDrill          gridListDrill
	display, displayOf []int
	shown              []ui.TableColumn
	viewport           float32
	body               gfx.Rect
	detail             gridDetail
	export             gridExport
}

type gridResize struct {
	column       int
	start, width float32
}

func (g *scienceGrid) fitColumn(canvas *gfx.Canvas, font float32, column int) float32 {
	title, label := g.headerText(column)
	width := canvas.TextWidthWeight(title, font, gfx.WeightMedium) + gridHeaderInset + 24
	if label != "" {
		width = max(width, canvas.TextWidth(label, font)+gridHeaderInset)
	}
	// Sample across the loaded page. Keep shaping bounded for unusually
	// wide values and avoid filling the preview cache for offscreen rows.
	n := min(12, g.Len())
	for i := 0; i < n && width < 320; i++ {
		row := i * g.Len() / n
		if label := g.displayedValueLabel(row, column); label != "" {
			width = max(width, canvas.TextWidth(label, font)+22)
		} else if value := g.raw(row, column); value != nil {
			var shown string
			if g.markWhitespace {
				shown = g.markedGridCell(column, *value)
			} else {
				shown = gridText(*value)
			}
			width = max(width, canvas.TextWidth(shown, font)+22)
		}
	}
	return min(max(width, gridWidthMin), 320)
}

func (g *scienceGrid) setColumnWidth(c ui.C, column int, width float32) {
	g.columns[column].Width = width
	h := &g.headings[column]
	m := c.Theme().Metrics
	g.fitHeaderText(c.Canvas(), column, h, width, m.FontSizeM, m.FontSizeS)
}

func (a *App) fitGridColumns(c ui.C, g *scienceGrid, snapshot bool) {
	if g.measured && g.measuredSnapshot == snapshot {
		return
	}
	g.columns[0].Width = float32(max(44, len(strconv.Itoa(g.page.Total))*8+18))
	g.columns[0].Alignment = ui.TableAlignRight
	g.headings[0].title = i18n.Shared(g.language, "desktop.scienceGrid.index")
	if !g.hideRowNames && len(g.page.RowNames) > 0 {
		g.columns[0].Alignment = ui.TableAlignLeft
		g.headings[0].title = i18n.Shared(g.language, "desktop.science.grid.rowNames")
		font := c.Theme().Metrics.FontSizeM
		width := c.Canvas().TextWidth(g.headings[0].title, font) + 22
		n := min(g.Len(), 32)
		for i := 0; i < n && width < 184; i++ {
			width = max(width, c.Canvas().TextWidth(g.rowTitle(i*g.Len()/n), font)+26)
		}
		g.columns[0].Width = min(184, max(84, width))
	}
	g.indexWidth, g.indexFitWidth = g.columns[0].Width, 0
	if len(g.widths) != len(g.columns) {
		widths := make([]float32, len(g.columns))
		copy(widths, g.widths)
		g.widths = widths
	}
	for column := 1; column < len(g.columns); column++ {
		g.prepareHeading(a, column, snapshot)
		width := g.widths[column]
		if width == 0 {
			width = g.fitColumn(c.Canvas(), c.Theme().Metrics.FontSizeM, column)
		}
		g.setColumnWidth(c, column, width)
	}
	g.measured, g.measuredSnapshot = true, snapshot
}

func (g *scienceGrid) columnAt(row int, x float32) int {
	if x < g.body.X+g.columns[0].Width {
		return 0
	}
	// Check pinned slots first. A cell scrolling underneath the frozen
	// band must never win the hit. Hidden fields have no slot.
	for slot := 1; slot < g.visibleSlots(); slot++ {
		local := g.dataColumn(slot)
		rect, ok := g.headerRect(local)
		if ok && x >= rect.X && x < rect.Right() {
			return local
		}
	}
	return 0
}

func (g *scienceGrid) cellRect(row, column int) (gfx.Rect, bool) {
	if column > 0 && !g.columnShown(column) {
		return gfx.Rect{}, false
	}
	if local := g.frozenLocal(); local >= 0 && row == local {
		return g.frozenCellRect(column)
	}
	if column == 0 && len(g.columns) > 0 {
		// Viva derives each width from its neighbor's left edge. When the
		// first data column scrolls under the index, the index width can
		// vanish. Either cell gives us the row's vertical bounds.
		rect, ok := g.state.CellRect(g.tableSlot(row), 0)
		if !ok {
			rect, ok = g.state.CellRect(g.tableSlot(row), 1)
		}
		rect.X, rect.Width = g.body.X, g.columns[0].Width
		return rect, ok
	}
	slot := g.displaySlot(column)
	if slot < 0 {
		return gfx.Rect{}, false
	}
	if g.columnFrozen(column) {
		// Viva records a cell as two adjacent left edges. For the last
		// frozen field the next edge belongs to the scrolled band, which
		// can cut the width to zero. The index and header stay unscrolled.
		body, painted := g.state.CellRect(g.tableSlot(row), 0)
		header, shown := g.headerRect(column)
		body.X, body.Width = header.X, header.Width
		return body, painted && shown
	}
	return g.state.CellRect(g.tableSlot(row), slot)
}

// frozenCellRect is the pinned row's cell, directly under that column's header.
func (g *scienceGrid) frozenCellRect(column int) (gfx.Rect, bool) {
	if column < 0 || column >= len(g.headings) {
		return gfx.Rect{}, false
	}
	header := g.headings[column].rect
	if header.Width <= 0 || header.Height <= 0 {
		return gfx.Rect{}, false
	}
	return gfx.Rect{X: header.X, Y: header.Y + header.Height, Width: header.Width, Height: g.rowHeight()}, true
}

// Share the target between keyboard navigation and menu dismissal. A
// pinned row has individual cell hits instead of a scrolling row slot.
func (g *scienceGrid) loadedRowFocus(row int) gfx.ID {
	if row < 0 || row >= g.Len() {
		return gfx.ID{}
	}
	if slot := g.tableSlot(row); slot >= 0 {
		return g.state.Rows().At(slot)
	}
	if !g.frozenCells.IsZero() {
		return g.frozenCells.At(g.active)
	}
	return gfx.ID{}
}

func (g *scienceGrid) focusLoadedRow(canvas *gfx.Canvas, row int) {
	if target := g.loadedRowFocus(row); !target.IsZero() {
		canvas.RequestFocusOnce(target)
	}
}

func (g *scienceGrid) focusColumn(column int, reveal bool) {
	if column < 0 || column >= len(g.columns) {
		return
	}
	// A selection can outlive hiding a constant column. Without two
	// visible endpoints there is no display interval to extend across.
	// Keep the old selection until a fresh press establishes an anchor.
	if anchor := g.cells.anchorColumn; anchor > 0 && anchor != column &&
		(column == 0 || g.displaySlot(anchor) < 1 || g.displaySlot(column) < 1) {
		return
	}
	if g.active != column {
		g.captureCellOrder(column)
		g.active = column
	}
	g.pendingColumn = 0
	if column == 0 {
		return
	}
	if g.inspecting && !g.detail.outside {
		if index := g.recordListIndex(column); index >= 0 {
			g.detail.fields.Select(index)
			g.detail.fields.ScrollIntoView(index)
		}
	}
	if !reveal || g.columnFrozen(column) {
		return
	}
	rect, ok := g.headerRect(column)
	if !ok {
		if !g.measured {
			g.pendingColumn = column
		}
		return
	}
	start, end := g.body.X+g.pinnedWidth(), g.body.X+g.body.Width
	offset := g.state.Scroll.OffsetX
	if rect.X < start || rect.Width > end-start {
		g.state.Scroll.ScrollToX(offset + rect.X - start)
	} else if rect.X+rect.Width > end {
		g.state.Scroll.ScrollToX(offset + rect.X + rect.Width - end)
	}
}

func (g *scienceGrid) resizeColumns(c ui.C, scope gfx.Scope) {
	column, event, ok := c.Canvas().PointerIn(scope)
	if !ok || column < 1 || column >= len(g.columns) {
		return
	}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return
		}
		if event.DoubleClick() {
			g.widths[column] = 0
			g.setColumnWidth(c, column, g.fitColumn(c.Canvas(), c.Theme().Metrics.FontSizeM, column))
			g.resize = gridResize{}
		} else {
			g.resize = gridResize{column, event.X, g.columns[column].Width}
		}
	case gfx.PointerMove, gfx.PointerUp:
		if g.resize.column != column {
			return
		}
		width := min(max(g.resize.width+event.X-g.resize.start, gridWidthMin), gridWidthMax)
		g.widths[column] = width
		g.setColumnWidth(c, column, width)
		if event.Kind == gfx.PointerUp {
			g.resize = gridResize{}
		}
	default:
		return
	}
	c.Canvas().Consume()
}

// The body retains Viva's virtualized rows, the frozen prefix and scrollbars.
// An independent header can grow a label line without making every row taller.
func (a *App) scienceGridTable(c ui.C, g *scienceGrid, busy bool, send, prefetch func(datasession.Request)) {
	// A local snapshot cannot send sort, filter or export requests. Keep
	// selection, resizing and the standard row and column rendering.
	snapshot := send == nil
	busy = busy || snapshot
	a.fitGridColumns(c, g, snapshot)
	scope := func(id gfx.ID) gfx.Scope { return c.Canvas().Tree().Sub(id.Scope(), id.Name()) }
	controls := gridControls{
		snapshot:    snapshot,
		width:       scope(ui.ID(c.Part("width-handles"))),
		sort:        scope(ui.ID(c.Part("sort-column"))),
		filter:      scope(ui.ID(c.Part("filter-column"))),
		frozen:      scope(ui.ID(c.Part("frozen-cells"))),
		resizeLabel: i18n.Shared(g.language, "desktop.scienceGrid.resize"),
		filterLabel: i18n.Shared(g.language, "desktop.scienceGrid.columnFilter"),
	}
	g.frozenCells = controls.frozen
	g.resizeColumns(c, controls.width)
	columns, frozenCount := g.syncFrozenColumns()
	if target := g.pendingColumn; target > 0 {
		// Newly accepted columns have no header bounds until paint. A jump
		// can land behind pins that temporarily scroll in a narrow pane.
		g.pendingColumn = 0
		if slot := g.displaySlot(target); slot >= frozenCount && slot < len(columns) {
			var offset float32
			for _, field := range columns[frozenCount:slot] {
				offset += field.Width
			}
			g.state.Scroll.ScrollToX(offset)
		}
	}
	if column, clicked := c.Canvas().ClickedIn(controls.filter); clicked && !busy {
		if g.projected(column) {
			g.goToPinnedField(column, send)
		} else {
			g.openColumnQuery(column)
		}
	} else if column, clicked := c.Canvas().ClickedIn(controls.sort); clicked && !busy && column > 0 && column < len(g.columns) {
		if info, ok := c.Canvas().ClickInfo(); ok && info.Modifiers&(ui.Primary|ui.Shift) != 0 {
			if g.selectHeaderColumns(column, info.Modifiers) {
				g.focusLoadedRow(c.Canvas(), g.scrollTopRow()-g.page.Offset)
			}
		} else if g.projected(column) {
			g.goToPinnedField(column, send)
		} else {
			send(g.sorted(column))
		}
	}
	grid := ui.Column(c.Part("grid")).FillHeight().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip()
	if !busy && g.continuous && g.scrollError == "" {
		// A viewport can approach a boundary without a click. Dispatch
		// directly so the paint callback never retains the event handler.
		grid.DrawOver(func(dc *ui.DrawContext) {
			a.drawGridMarks(dc, g, controls)
			if req, ok := g.nextScrollRows(); ok {
				prefetch(req)
			} else if g.scrollError != "" {
				dc.Canvas.RequestFrame()
			}
		})
	} else {
		grid.DrawOver(func(dc *ui.DrawContext) { a.drawGridMarks(dc, g, controls) })
	}
	grid.Children(func() {
		ui.Row(c.Part("header")).FillWidth().Height(g.headerHeight()).Shrink(0)
		// The pinned record sits with the header. The virtualized body
		// below it is what vertical scroll moves.
		if g.frozenLocal() >= 0 {
			ui.Row(c.Part("frozen-row")).FillWidth().Height(g.rowHeight()).Shrink(0)
		}
		// A modal owns the keyboard. Its row IDs must be descendants
		// of this named container for the local shortcuts to see them.
		var rows gfx.Scope
		if snapshot {
			rows = scope(ui.ID(c.Part("preview-rows")))
		}
		table := ui.Table(c, &g.state, ui.TableSpec{
			Rows:   rows,
			Source: gridTableSource{grid: g}, Columns: columns, FrozenColumns: frozenCount, RowHeight: g.rowHeight(),
			Scrollbar: ui.ID(c.Part("grid-rows")), HorizontalScrollbar: ui.ID(c.Part("grid-columns")),
			ScrollbarLabel:           i18n.Shared(g.language, "desktop.scienceGrid.rowsBar"),
			HorizontalScrollbarLabel: i18n.Shared(g.language, "desktop.scienceGrid.columnsBar"),
		}).Label(g.page.Name).FillWidth().MinWidth(0).MinHeight(0).Grow(1).Shrink(1).EllipsisTooltip(true)
		a.gridSelectionInput(c, g, grid, table, controls.frozen, snapshot)
	})
	// Table owns individual row hits. Only its container supports LabelFor,
	// which links the menu to the invoking row or column header.
	if !snapshot {
		a.gridContextMenu(c, g, grid, controls, busy, send)
	}
}
