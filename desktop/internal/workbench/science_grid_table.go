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
	headings                          []gridHeading
	active                            int // local column, 0 for the row number
	cells                             gridCells
	status                            gridStatus
	overview                          gridOverview
	widths                            []float32
	measured                          bool
	resize                            gridResize
	// frozenColumn is the absolute session column pinned after the row
	// index. Zero leaves business columns in source order. A later row
	// page of the same columns keeps it; a different table does not.
	frozenColumn int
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
			width = max(width, canvas.TextWidth(gridText(*value), font)+22)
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

func (a *App) fitGridColumns(c ui.C, g *scienceGrid) {
	if g.measured {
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
	if len(g.widths) != len(g.columns) {
		g.widths = make([]float32, len(g.columns))
	}
	for column := 1; column < len(g.columns); column++ {
		g.prepareHeading(a, column)
		width := g.widths[column]
		if width == 0 {
			width = g.fitColumn(c.Canvas(), c.Theme().Metrics.FontSizeM, column)
		}
		g.setColumnWidth(c, column, width)
	}
	g.measured = true
}

func (g *scienceGrid) columnAt(row int, x float32) int {
	if x < g.body.X+g.columns[0].Width {
		return 0
	}
	// Slot 1 is the pinned business column when one is frozen, so a cell
	// scrolling underneath that band does not win the hit. A hidden column
	// is not a slot, so the hit stops at the visible prefix.
	for slot := 1; slot < g.visibleSlots(); slot++ {
		rect, ok := g.state.CellRect(row, slot)
		if ok && x >= rect.X && x < rect.X+rect.Width {
			return g.dataColumn(slot)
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
	slot := g.displaySlot(column)
	if slot < 0 {
		return gfx.Rect{}, false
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

// A loaded row is either a scrolling slot or the independent row of cells
// under the header. Hand focus back to the same record after a menu closes.
func (g *scienceGrid) focusLoadedRow(canvas *gfx.Canvas, row int) {
	if row < 0 || row >= g.Len() {
		return
	}
	if slot := g.tableSlot(row); slot >= 0 {
		canvas.RequestFocusOnce(g.state.Rows().At(slot))
	} else if !g.frozenCells.IsZero() {
		canvas.RequestFocusOnce(g.frozenCells.At(g.active))
	}
}

func (g *scienceGrid) focusColumn(column int, reveal bool) {
	if column < 0 || column >= len(g.columns) {
		return
	}
	g.active = column
	if column == 0 {
		return
	}
	if !g.detail.outside {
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

// The body retains Viva's virtualized rows, the frozen row index, at most
// one pinned business column, and the scrollbars.
// An independent header can grow a label line without making every row taller.
func (a *App) scienceGridTable(c ui.C, g *scienceGrid, busy bool, send, prefetch func(datasession.Request)) {
	a.fitGridColumns(c, g)
	scope := func(id gfx.ID) gfx.Scope { return c.Canvas().Tree().Sub(id.Scope(), id.Name()) }
	controls := gridControls{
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
	if column, clicked := c.Canvas().ClickedIn(controls.filter); clicked && !busy {
		g.openColumnQuery(column)
	} else if column, clicked := c.Canvas().ClickedIn(controls.sort); clicked && !busy && column > 0 && column < len(g.columns) {
		send(g.sorted(column))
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
		table := ui.Table(c, &g.state, ui.TableSpec{
			Source: gridTableSource{grid: g}, Columns: columns, FrozenColumns: frozenCount, RowHeight: g.rowHeight(),
			Scrollbar: ui.ID(c.Part("grid-rows")), HorizontalScrollbar: ui.ID(c.Part("grid-columns")),
			ScrollbarLabel:           i18n.Shared(g.language, "desktop.scienceGrid.rowsBar"),
			HorizontalScrollbarLabel: i18n.Shared(g.language, "desktop.scienceGrid.columnsBar"),
		}).Label(g.page.Name).FillWidth().MinWidth(0).MinHeight(0).Grow(1).Shrink(1).EllipsisTooltip(true)
		a.gridSelectionInput(c, g, table, controls.frozen)
	})
	// Table owns individual row hits. Only its container supports LabelFor,
	// which links the menu to the invoking row or column header.
	a.gridContextMenu(c, g, grid, controls, busy, send)
}
