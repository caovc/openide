package workbench

import (
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	gridWidthMin = 88
	gridWidthMax = 640
)

// Keep only the current block of columns. A row page, sort or filter doesn't
// discard the user's widths. A different schema or a column page does.
type gridPresentation struct {
	wideRows, inspecting, actionsOpen bool
	active                            int // local column, 0 for the row number
	widths                            []float32
	measured                          bool
	resize                            gridResize
	viewport                          float32
	body                              gfx.Rect
	detail                            gridDetail
	export                            gridExport
}

type gridResize struct {
	column       int
	start, width float32
}

func (g *scienceGrid) fitColumn(canvas *gfx.Canvas, font float32, column int) float32 {
	// Reserve the native sort arrow and filter affordance, even when idle.
	width := canvas.TextWidthWeight(g.titles[column], font, gfx.WeightMedium) + 60
	// Sample across the loaded page. Keep shaping bounded for unusually
	// wide values and avoid filling the preview cache for offscreen rows.
	n := min(12, g.Len())
	for i := 0; i < n && width < 320; i++ {
		if value := g.raw(i*g.Len()/n, column); value != nil {
			width = max(width, canvas.TextWidth(gridText(*value), font)+22)
		}
	}
	return min(max(width, gridWidthMin), 320)
}

// Viva aligns headers and cells together but overlays the filter button on
// the right. Reserve two ems in numeric headers to keep values right aligned.
func (g *scienceGrid) setColumnWidth(c ui.C, column int, width float32) {
	col := &g.columns[column]
	col.Width = width
	font := c.Theme().Metrics.FontSizeM
	col.Title = c.Canvas().FitLine(g.titles[column], font, gfx.WeightMedium, width-56)
	if col.Alignment == ui.TableAlignRight {
		col.Title += "\u2003\u2003"
	}
}

func (g *scienceGrid) fitColumns(c ui.C) {
	if g.measured {
		return
	}
	if len(g.widths) != len(g.columns) {
		g.widths = make([]float32, len(g.columns))
	}
	for column := 1; column < len(g.columns); column++ {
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
	for column := 1; column < len(g.columns); column++ {
		rect, ok := g.state.CellRect(row, column)
		if ok && x >= rect.X && x < rect.X+rect.Width {
			return column
		}
	}
	return 0
}

func (g *scienceGrid) focusColumn(column int, reveal bool) {
	if column < 0 || column >= len(g.columns) {
		return
	}
	g.active = column
	if column == 0 {
		return
	}
	g.detail.fields.Select(column - 1)
	g.detail.fields.ScrollIntoView(column - 1)
	if !reveal {
		return
	}
	rect, ok := g.state.HeaderRect(column)
	if !ok {
		return
	}
	start, end := g.body.X+g.columns[0].Width, g.body.X+g.body.Width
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

// Use Viva's painted geometry for the handles and active-cell outline. No
// per-cell hits are needed and the frozen row-number strip stays untouched.
func (a *App) drawGridMarks(dc *ui.DrawContext, g *scienceGrid, scope gfx.Scope, resizeLabel string) {
	g.body = dc.Rect
	canvas := dc.Canvas
	band := dc.Rect
	band.X += g.columns[0].Width
	band.Width -= g.columns[0].Width
	if band.Width <= 0 {
		return
	}
	canvas.Clip(band)
	defer canvas.Unclip()
	for column := 1; column < len(g.columns); column++ {
		header, ok := g.state.HeaderRect(column)
		if !ok {
			continue
		}
		right := header.X + header.Width
		if right <= band.X || right > band.X+band.Width {
			continue
		}
		id := scope.At(column)
		canvas.HitWithOptions(id, gfx.Rect{X: right - 3, Y: header.Y, Width: 6, Height: header.Height}, resizeLabel, gfx.HitOptions{
			Role: gfx.RoleSeparator, Cursor: gfx.PointerCursorResizeHorizontal, SkipFocus: true,
			Description: g.titles[column],
		})
		line := a.colors.Line
		if canvas.StateOf(id).Hovered || g.resize.column == column {
			line = a.colors.Accent
		}
		canvas.Fill(gfx.Rect{X: right - 1, Y: header.Y, Width: 1, Height: dc.Rect.Height}, dc.Fade(line))
	}
	if row := g.state.Selected(); g.active > 0 && g.selected.Has(row) {
		rect, ok := g.state.CellRect(row, g.active)
		header, hasHeader := g.state.HeaderRect(g.active)
		if ok && hasHeader {
			body := band
			body.Y += header.Height
			body.Height -= header.Height
			if body.Height > 0 {
				canvas.Clip(body)
				canvas.RoundedOutline(rect, 0, 1.5, dc.Fade(a.colors.Accent))
				canvas.Unclip()
			}
		}
	}
}

func (a *App) scienceGridTable(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	g.fitColumns(c)
	handle := ui.ID(c.Part("width-handles"))
	scope := c.Canvas().Tree().Sub(handle.Scope(), handle.Name())
	g.resizeColumns(c, scope)
	height := float32(24)
	if g.wideRows {
		height = 32
	}
	resizeLabel := i18n.Shared(lang, "desktop.scienceGrid.resize")
	table := ui.Table(c, &g.state, ui.TableSpec{
		Source: g, Columns: g.columns, FrozenColumns: 1, RowHeight: height,
		Scrollbar: ui.ID(c.Part("grid-rows")), HorizontalScrollbar: ui.ID(c.Part("grid-columns")),
		ScrollbarLabel:           i18n.Shared(lang, "desktop.scienceGrid.rowsBar"),
		HorizontalScrollbarLabel: i18n.Shared(lang, "desktop.scienceGrid.columnsBar"),
		FilterLabel:              i18n.Shared(lang, "desktop.scienceGrid.columnFilter"),
	}).Label(g.page.Name).FillHeight().MinWidth(0).MinHeight(0).Grow(1).Shrink(1).EllipsisTooltip(true).
		DrawOver(func(dc *ui.DrawContext) { a.drawGridMarks(dc, g, scope, resizeLabel) })
	if column, clicked := table.FilterClicked(); clicked && !busy {
		g.openColumnQuery(column)
	} else if column, clicked := table.HeaderClicked(); clicked && !busy {
		send(g.sorted(column))
	}
	if row, event, ok := c.Canvas().PointerIn(g.state.Rows()); ok && event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
		g.focusColumn(g.columnAt(row, event.X), false)
	}
	if _, clicked := table.RowClicked(); clicked {
		if info, ok := c.Canvas().ClickInfo(); ok && info.DoubleClick() {
			g.showDetail()
		}
	}
	if _, focused := c.Canvas().Focused().In(g.state.Rows()); focused {
		if ui.Shortcut(c, ui.Primary, "c") {
			a.copyScienceRows(g)
		}
		if ui.Shortcut(c, ui.Primary|ui.Shift, "c") {
			a.copyScienceCell(g)
		}
		if ui.Shortcut(c, 0, "left") {
			g.focusColumn(max(1, g.active-1), true)
		}
		if ui.Shortcut(c, 0, "right") {
			g.focusColumn(g.active+1, true)
		}
		if ui.Shortcut(c, 0, "enter") {
			g.showDetail()
		}
	}
}
