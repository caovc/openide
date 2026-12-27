package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// A slice and a transposed rectangle are both read-only views of accepted
// cells. Keep their scroll and keyboard state separate from the source grid.
type gridPreviewTable struct {
	state                      ui.TableState
	columns                    []ui.TableColumn
	widths, ends               []float32
	label                      string
	font, left, viewport       float32
	vertical, horizontal       string
	jumpTip, firstTip, lastTip string
	active                     int
	whitespace                 bool
	lang                       i18n.Language
}

type gridPreviewRows struct {
	grid *scienceGrid
	view *gridPreviewTable
}

// Viva asks for every column of each painted row, twice when the first
// column is frozen. Skip off-screen text work in this paint adapter only.
// Measurement, copying, the value bar and keyboard navigation always read
// the complete gridPreviewRows. Column zero supplies the accessible row name.
type gridPreviewPaintRows struct{ gridPreviewRows }

func (s gridPreviewPaintRows) Cell(row, column int) string {
	if v := s.view; v != nil && column > 0 && column < len(v.ends) {
		scroll := &v.state.Scroll
		x := v.columns[0].Width - scroll.OffsetX
		// Allow a pixel at either edge for the table's snapped scroll offset.
		if scroll.ViewportWidth > 0 && (x+v.ends[column] < -1 || x+v.ends[column-1] > scroll.ViewportWidth+1) {
			return ""
		}
	}
	return s.gridPreviewRows.Cell(row, column)
}

// A frame can outlive the request or tab that produced it. A model from a
// previous frame must never start reading a replacement page by position.
func (s gridPreviewRows) current() bool {
	g := s.grid
	return s.view != nil && g.page != nil && !g.stale && !g.page.Stale &&
		(g.slice.on && g.slice.view == s.view || g.transpose.on && g.transpose.view == s.view)
}

func (s gridPreviewRows) Len() int {
	if !s.current() {
		return 0
	}
	if s.grid.slice.on {
		return len(s.grid.slice.rows)
	}
	return len(s.grid.transpose.lines)
}

func (s gridPreviewRows) Cell(row, column int) string {
	if !s.current() {
		return ""
	}
	value, missing := s.value(row, column)
	if missing {
		return s.grid.missing
	}
	if s.grid.markWhitespace && column > 0 {
		return gridMarkedText(value, s.grid.missing)
	}
	return gridText(value)
}

func (s gridPreviewRows) value(row, column int) (string, bool) {
	g := s.grid
	if g.slice.on {
		// applyLoadedSlice verified both axes. Do not search the list
		// of named rows again for every painted cell.
		abs := g.slice.rows[row]
		if column == 0 {
			return g.sliceRowHeader(abs), false
		}
		local := g.slice.cols[column-1] - g.page.ColumnOffset
		raw := g.raw(abs-g.page.Offset-1, local)
		if raw == nil {
			return "", true
		}
		return *raw, false
	}
	line := &g.transpose.lines[row]
	if column == 0 {
		return line.title, false
	}
	return line.values[column-1], line.missing[column-1]
}

// Use the source field, not the preview column. The transposed row
// carries the original type even when a pinned field moved it to the front.
func (s gridPreviewRows) nested(row, column int) bool {
	if g := s.grid; g.slice.on {
		return g.page.Columns[g.slice.cols[column-1]-g.page.ColumnOffset-1].Nested
	}
	return s.grid.transpose.lines[row].nested
}

func (s gridPreviewRows) column(index int) ui.TableColumn {
	g := s.grid
	if index == 0 {
		return ui.TableColumn{Title: "#"}
	}
	if g.slice.on {
		abs := g.slice.cols[index-1]
		return ui.TableColumn{Title: g.sliceColumnTitle(abs), Alignment: g.columns[abs-g.page.ColumnOffset].Alignment}
	}
	return ui.TableColumn{Title: gridText(g.transpose.headers[index-1])}
}

// Measure a bounded sample once per view or font change. The header and
// every row use the same column widths, even after horizontal scrolling.
func (v *gridPreviewTable) measure(c ui.C, s gridPreviewRows) {
	const minFieldWidth = 88
	font := c.Theme().Metrics.FontSizeM
	g := s.grid
	width := g.viewport
	if width <= 0 {
		width = c.Bounds().Width
	}
	remeasure := v.columns == nil || v.font != font || v.whitespace != g.markWhitespace
	if !remeasure && v.viewport == width {
		return
	}
	// Only carry the cursor across a relayout if it was in the visible
	// band. A deliberate sideways scroll away from it must stay put.
	header, ok := v.state.HeaderRect(v.active)
	visible := ok && v.active > 0 && v.active < len(v.columns) &&
		header.X < v.left+v.viewport && header.Right() > v.left+v.columns[0].Width
	if remeasure {
		v.font, v.whitespace = font, g.markWhitespace
		count := len(g.transpose.headers)
		if g.slice.on {
			count = len(g.slice.cols)
		}
		v.columns = make([]ui.TableColumn, count+1)
		v.widths = make([]float32, len(v.columns))
		v.ends = make([]float32, len(v.columns))
		for i := range v.columns {
			v.columns[i] = s.column(i)
			width := c.Canvas().TextWidth(v.columns[i].Title, font)
			for row := 0; row < min(12, s.Len()) && width < 300; row++ {
				width = max(width, c.Canvas().TextWidth(s.Cell(row, i), font))
			}
			v.widths[i] = min(320, max(minFieldWidth, width+24))
			if i == 0 {
				v.widths[i] = min(168, max(44, width+24))
			}
		}
	}
	v.viewport = width
	v.columns[0].Width = min(v.widths[0], max(44, width*.33))
	// The vertical scroll thumb is an overlay. Reserving a second gutter
	// here leaves a sliver of the previous field beside a wide focused cell.
	room := max(72, width-v.columns[0].Width)
	for i := 1; i < len(v.columns); i++ {
		v.columns[i].Width = min(v.widths[i], room)
		// When only one field fits, give it the entire band. Otherwise
		// revealing a small value can leave the previous field's suffix
		// next to it without its header, as if part of the selected value.
		if room < 2*minFieldWidth {
			v.columns[i].Width = room
		}
		v.ends[i] = v.ends[i-1] + v.columns[i].Width
	}
	if visible {
		v.reveal(v.active, width)
	}
}

func (a *App) gridPreviewCells(c ui.C, g *scienceGrid) {
	fromSlice := g.slice.on
	view := &g.transpose.view
	if fromSlice {
		view = &g.slice.view
	}
	if *view == nil || (*view).lang != g.language {
		*view = &gridPreviewTable{
			lang:       g.language,
			active:     1,
			vertical:   i18n.Shared(g.language, "desktop.scienceGrid.rowsBar"),
			horizontal: i18n.Shared(g.language, "desktop.scienceGrid.columnsBar"),
		}
		if fromSlice {
			(*view).label = g.sliceRangeLabel()
		} else {
			(*view).label = g.transposeRangeLabel()
		}
	}
	v := *view
	source := gridPreviewRows{g, v}
	v.measure(c, source)
	back := i18n.Shared(g.language, "desktop.science.grid.transpose.restore")
	if fromSlice {
		back = i18n.Shared(g.language, "desktop.science.grid.slice.back")
	}
	ui.Column(c).FillHeight().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
		closeView := false
		ui.Row(c.Part("preview-header")).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(6).Gap(6).Shrink(0).Children(func() {
			button := ui.Button(c.Part("preview-back"), back).Small().Ghost().Shrink(0).Icon(icons.ChevronLeft)
			if g.viewport > 0 && g.viewport < 440 {
				button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(back)
			}
			closeView = button.Clicked()
			ui.Text(c, v.label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
			a.gridPreviewEdges(c.Part("preview-edges"), v, g.viewport)
		})
		table := ui.Table(c.Part("preview"), &v.state, ui.TableSpec{
			Source: gridPreviewPaintRows{source}, Columns: v.columns, FrozenColumns: 1, RowHeight: g.rowHeight(), Striped: true,
			Scrollbar: ui.ID(c.Part("preview-rows")), HorizontalScrollbar: ui.ID(c.Part("preview-columns")),
			ScrollbarLabel: v.vertical, HorizontalScrollbarLabel: v.horizontal,
		}).Label(v.label).FillWidth().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).EllipsisTooltip(true)
		if g.previewDetail == nil && v.navigate(c, g, source) {
			closeView = true
		}
		if !closeView {
			table.DrawOver(func(dc *ui.DrawContext) { a.drawPreviewCells(dc, v, source) })
			a.gridPreviewValue(c, v, source)
			return
		}
		// Keep the source in place through this frame's final table paint.
		c.After(func() {
			if *view != v {
				return
			}
			if fromSlice {
				a.performed("science.grid.slice.back", surfaceButton)
				g.restoreSlice()
			} else {
				g.toggleTranspose()
			}
		})
	})
}

// The table reports full cell geometry, even when the scrolling band clips
// a column against its frozen row names. Move by a visible boundary so a
// click on a partly visible value always reveals that whole field.
func (v *gridPreviewTable) reveal(column int, width float32) {
	v.active = column
	start, end := v.ends[column-1], v.ends[column]
	room := max(1, width-v.columns[0].Width)
	x := v.state.Scroll.OffsetX
	if start < x {
		v.state.Scroll.ScrollToX(start)
	} else if end > x+room {
		v.state.Scroll.ScrollToX(end - room)
	}
}

func (v *gridPreviewTable) clippedColumns(width float32) (previous, next int) {
	if width <= v.columns[0].Width {
		return 0, 0
	}
	left := v.state.Scroll.OffsetX
	right := left + width - v.columns[0].Width
	for i := 1; i < len(v.ends); i++ {
		if v.ends[i-1] < left-.5 {
			previous = i
		}
		if v.ends[i] > right+.5 {
			return previous, i
		}
	}
	return previous, 0
}

func (a *App) gridPreviewEdges(c ui.C, v *gridPreviewTable, width float32) {
	previous, next := v.clippedColumns(width)
	box := func(k ui.C, column int, name string, icon gfx.Icon, tip *string, edge string, key gfx.Key) {
		if *tip == "" {
			*tip = name + "\n" + edge + "  " + shortcuts.Keycaps(keymap.Chord{Modifiers: ui.Primary, Key: key})
		}
		if _, click := a.iconButtonWithTooltip(k, name, *tip, icon, false, false); click {
			v.reveal(column, width)
			c.Canvas().RequestFrame()
		}
	}
	if previous > 0 {
		box(c.Part("left"), previous, i18n.Shared(v.lang, "desktop.science.grid.profile.previous"), icons.ChevronLeft, &v.firstTip, i18n.Shared(v.lang, "desktop.science.grid.preview.firstColumn"), gfx.KeyLeft)
	}
	if next > 0 {
		box(c.Part("right"), next, i18n.Shared(v.lang, "desktop.science.grid.profile.next"), icons.ChevronRight, &v.lastTip, i18n.Shared(v.lang, "desktop.science.grid.preview.lastColumn"), gfx.KeyRight)
	} else if previous > 0 {
		// Keep the left action in place when the right one disappears.
		ui.Spacer(c).Size(shellHideSize, shellHideSize).Grow(0).Shrink(0)
	}
}

func (v *gridPreviewTable) navigate(c ui.C, g *scienceGrid, source gridPreviewRows) bool {
	canvas := c.Canvas()
	if _, event, ok := canvas.PointerIn(v.state.Rows()); ok && event.Kind == gfx.PointerDown && event.X >= v.left+v.columns[0].Width {
		for i := 1; i < len(v.columns); i++ {
			if r, ok := v.state.HeaderRect(i); ok && event.X >= r.X && event.X < r.Right() {
				v.reveal(i, g.viewport)
				canvas.RequestFrame()
				break
			}
		}
	}
	row, focused := canvas.Focused().In(v.state.Rows())
	if !focused || row < 0 || row >= source.Len() {
		return false
	}
	if ui.Shortcut(c, 0, "escape") {
		return true
	}
	target := v.active
	switch {
	case ui.Shortcut(c, ui.Primary, "left"):
		target = 1
	case ui.Shortcut(c, ui.Primary, "right"):
		target = len(v.columns) - 1
	case ui.Shortcut(c, 0, "left"):
		target = max(1, v.active-1)
	case ui.Shortcut(c, 0, "right"):
		target = min(len(v.columns)-1, v.active+1)
	default:
		return false
	}
	v.reveal(target, g.viewport)
	canvas.RequestFrame()
	return false
}

func (a *App) drawPreviewCells(dc *ui.DrawContext, v *gridPreviewTable, source gridPreviewRows) {
	if !source.current() {
		return
	}
	height := source.grid.rowHeight()
	v.left = dc.Rect.X
	clip := dc.Rect
	clip.X += v.columns[0].Width
	clip.Width = max(0, clip.Width-v.columns[0].Width)
	clip.Y += height
	clip.Height = max(0, clip.Height-height)
	dc.Canvas.Clip(clip)
	wash := dc.Fade(a.colors.Subtle)
	wash.Alpha *= 0.10
	first := max(0, int(v.state.Scroll.Offset/height))
	end := min(source.Len(), first+int(clip.Height/height)+2)
	for col := 1; col < len(v.columns); col++ {
		h, ok := v.state.HeaderRect(col)
		if !ok || h.X >= clip.Right() || h.Right() <= clip.X {
			continue
		}
		for row := first; row < end; row++ {
			cell, ok := v.state.CellRect(row, col)
			if !ok {
				continue
			}
			if _, missing := source.value(row, col); missing {
				dc.Canvas.Fill(cell, wash)
			}
			if row == v.state.Selected() && col == v.active {
				dc.Canvas.RoundedOutline(cell, 0, 1.5, dc.Fade(a.colors.Subtle))
			}
		}
	}
	dc.Canvas.Unclip()
}

// A click or arrow moves within the preview, not the accepted selection.
// The explicit cell command copies the full returned text, even when a
// preview had to shorten it. A missing value is never an empty string.
func (a *App) gridPreviewValue(c ui.C, v *gridPreviewTable, s gridPreviewRows) {
	row := v.state.Selected()
	if row < 0 || row >= s.Len() {
		return
	}
	value, missing := s.value(row, v.active)
	shown := s.Cell(row, v.active)
	if !missing && value == "" && !s.grid.markWhitespace {
		shown = strconv.Quote(value)
	}
	nested := s.nested(row, v.active)
	label := gridCopyCellLabel(v.lang, nested)
	copyCell, inspect, jump := false, false, false
	if _, focused := c.Canvas().Focused().In(v.state.Rows()); focused && s.grid.previewDetail == nil {
		jump = ui.Shortcut(c, ui.Shift, "enter")
		inspect = !jump && ui.Shortcut(c, 0, "enter")
		copyCell = ui.Shortcut(c, ui.Primary|ui.Shift, "c")
		if ui.Shortcut(c, ui.Primary, "c") {
			if s.grid.transpose.on {
				a.copyScienceSelection(s.grid)
			} else {
				copyCell = true
			}
		}
	}
	ui.Row(c.Part("preview-value")).FillWidth().Height(logToolbarHeight).Items(ui.Center).Gap(6).PadX(6).Shrink(0).Background(a.colors.Panel).Children(func() {
		if s.grid.viewport >= 240 {
			ui.Text(c, v.columns[v.active].Title).MaxWidthPercent(32).Shrink(1).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		ui.Text(c, shown).MinWidth(0).Grow(1).Shrink(1).Mono().Ellipsis().EllipsisTooltip(true).
			HitWith(ui.ID(c.Part("value")), shown, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
		open := i18n.Shared(v.lang, "desktop.science.grid.preview.openValue")
		tip := open
		if nested {
			open = i18n.Shared(v.lang, "desktop.science.grid.preview.openSummary")
			tip = i18n.Shared(v.lang, "desktop.science.grid.preview.summaryOnly")
		} else if len(value) > gridTextPreviewBytes {
			tip = i18n.Shared(v.lang, "desktop.science.grid.preview.shortened")
		}
		if tip != open {
			ui.Icon(c, icons.Info).Size(15, 15).Shrink(0).Color(a.colors.Accent).
				HitWith(ui.ID(c.Part("preview-notice")), tip, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(tip)
		}
		if _, click := a.iconButtonWithTooltip(c.Part("inspect"), open, tip, icons.Eye, false, false); (inspect || click) && s.grid.previewDetail == nil && s.current() {
			s.openDetail(row, v.active)
			c.Canvas().RequestFrame()
		}
		if s.grid.previewDetail == nil {
			a.previewJump(c.Part("locate"), s, row, v.active, jump)
		}
		if _, click := a.toolIconButton(c.Part("copy"), label, icons.Copy, false, missing); !missing && (click || copyCell) && s.current() {
			a.copyScienceCell(s.grid)
		}
	})
}
