package workbench

import (
	"math"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	gridHeaderStart = 28 // leading inset, type glyph and gap
	gridHeaderEnd   = 30 // gap, filter button and resizing grip
	gridHeaderInset = gridHeaderStart + gridHeaderEnd
)

type gridControls struct {
	snapshot                    bool
	sort, filter, width, frozen gfx.Scope
	filterLabel, resizeLabel    string
}

func (g *scienceGrid) prepareHeading(a *App, column int, snapshot bool) {
	h := &g.headings[column]
	absolute := gridFieldNumber(g.page, column)
	h.metadata = i18n.SharedFormat(g.language, "desktop.science.grid.ordinal", map[string]string{"index": strconv.Itoa(absolute)})
	field := gridField(g.page, column)
	if detail := a.scienceColumnTooltip(field); detail != "" {
		h.metadata += "\n" + detail
	}
	h.keyboardTip = gridHeadingTip{}
	if snapshot {
		// Paused frame tables are local snapshots. No interpreter is
		// available for sorting, filtering or selecting a whole column.
		h.hint, h.direction, h.rank = h.metadata, gfx.SortNone, ""
		return
	}
	if !g.projected(column) {
		if order := a.gridOrderHint(field); order != "" {
			h.metadata += "\n" + order
		}
	}
	h.hint = h.metadata
	h.direction = g.state.GetSortDirection(column)
	if g.projected(column) {
		h.hint += "\n" + g.referenceLabel(column)
		if g.request.SortColumn == gridFieldNumber(g.page, column) {
			h.direction = gfx.SortAscending
			if g.request.Descending {
				h.direction = gfx.SortDescending
			}
		}
	}
	if !g.projected(column) {
		h.hint += "\n" + i18n.Shared(g.language, "desktop.science.grid.headers.sort")
	}
	if g.Len() > 0 {
		h.hint += "\n" + g.columnSelectionHint()
	}
	h.rank = ""
	if len(g.request.SortKeys) == 0 {
		return
	}
	if g.request.SortColumn == absolute {
		h.rank = "1"
	}
	for n, key := range g.request.SortKeys {
		if key.Column == absolute {
			h.rank = strconv.Itoa(n + 2)
			h.direction = gfx.SortAscending
			if key.Descending {
				h.direction = gfx.SortDescending
			}
			break
		}
	}
	if h.rank != "" {
		h.hint += "\n" + i18n.SharedFormat(g.language, "desktop.science.grid.sortKey", map[string]string{"index": h.rank})
	}
}

func (h *gridHeading) sortWidth() float32 {
	if h.rank != "" {
		return 24
	}
	if h.direction != gfx.SortNone {
		return 16
	}
	return 0
}

// Cache line fitting on page, preference or width changes, not scroll events.
func (g *scienceGrid) fitHeaderText(canvas *gfx.Canvas, column int, h *gridHeading, width, font, small float32) {
	g.clipCaptions = [2]gridCaptionCache{}
	title, label := g.headerText(column)
	available := width - gridHeaderInset - h.sortWidth()
	h.reference, h.referenceWidth = "", 0
	if g.projected(column) {
		// An ordinal distinguishes two identically named references. Fit
		// it once per width change, reserving room for the field name.
		ref := "#" + strconv.Itoa(gridFieldNumber(g.page, column))
		if w := canvas.TextWidth(ref, small) + 6; available >= w+32 {
			h.reference, h.referenceWidth = ref, w
			available -= w
		}
	}
	h.title = canvas.FitLine(title, font, gfx.WeightMedium, available)
	h.label = canvas.FitLine(label, small, gfx.WeightRegular, width-gridHeaderInset)
}

// Share the fixed column widths and snapped horizontal scroll used by Viva.
// Keep bounds even for zero-row results and off-screen selection endpoints.
func (a *App) drawGridMarks(dc *ui.DrawContext, g *scienceGrid, controls gridControls) {
	canvas := dc.Canvas
	if focus := canvas.FocusVisible(); !focus.IsZero() {
		// Wait until the pinned and scrolling header clips have both closed.
		defer a.drawFocusedGridHeader(dc, g, controls, focus)
	}
	if dc.Rect.Width != g.body.Width && (len(g.pinLocals) > 0 || g.indexWidth > dc.Rect.Width-gridWidthMin || g.columns[0].Width < g.indexWidth) {
		// Viva has just measured a resized pane. Refit its pinned prefix to
		// the actual inner width on the next frame.
		canvas.RequestFrame()
	}
	resized := dc.Rect.Width != g.body.Width || dc.Rect.Height != g.body.Height
	g.body = dc.Rect
	for i := range g.headings {
		g.headings[i].rect = gfx.Rect{}
	}
	header := dc.Rect
	header.Height = g.headerHeight()
	wash := a.colors.Hover
	wash.Alpha *= 0.52
	canvas.Fill(header, dc.Fade(wash))
	index := header
	index.Width = g.columns[0].Width
	g.headings[0].rect = index
	title := g.headings[0].title
	if g.indexWidth > index.Width {
		if index.Width != g.indexFitWidth {
			g.indexFitWidth = index.Width
			g.indexFit = canvas.FitLine(title, a.theme.Metrics.FontSizeM, gfx.WeightMedium, index.Width-8)
		}
		title = g.indexFit
	}
	canvas.LabelCenter(title, index, gfx.TextStyle{Size: a.theme.Metrics.FontSizeM, Weight: gfx.WeightMedium, Color: dc.Fade(a.colors.Subtle)})
	canvas.Fill(gfx.Rect{X: header.X, Y: header.Y + header.Height - 1, Width: header.Width, Height: 1}, dc.Fade(a.theme.Border))
	// The header and the virtual table share the same frozen prefix.
	// Draw the fixed area first so scrolling marks cannot leak underneath.
	names := g.find.open && g.find.gridFindSession != nil && g.find.key.rowNames
	if names {
		labels := dc.Rect
		labels.Width = index.Width
		a.drawGridMatches(dc, g, labels, 0, 1)
	}
	pinned := index.Width
	for slot := 1; slot <= g.fixedCount; slot++ {
		local := g.dataColumn(slot)
		rect := gfx.Rect{X: header.X + pinned, Y: header.Y, Width: g.columns[local].Width, Height: header.Height}
		g.headings[local].rect = rect
		pinned += rect.Width
		wash := a.colors.Accent
		wash.Alpha *= 0.055
		canvas.Fill(rect, dc.Fade(wash))
		canvas.Fill(gfx.Rect{X: rect.X - 1, Y: rect.Y, Width: 1, Height: rect.Height}, dc.Fade(a.theme.Border))
		a.drawColumnHeader(dc, g, local, controls, header)
		a.drawGridColumnGrip(canvas, dc, g, controls, local, rect.Right(), header.Y, header.Height)
	}
	if g.fixedCount > 0 {
		marks := dc.Rect
		marks.X += index.Width
		marks.Width = min(marks.Width, pinned) - index.Width
		if marks.Width > 0 {
			canvas.Clip(marks)
			if g.find.open && !names {
				a.drawGridMatches(dc, g, marks, 1, len(g.columns))
			}
			a.drawGridColumnMarks(dc, g, marks)
			for slot := 1; slot <= g.fixedCount; slot++ {
				a.drawGridCells(dc, g, marks, g.dataColumn(slot))
			}
			canvas.Unclip()
		}
	}
	band := dc.Rect
	band.X += pinned
	band.Width -= pinned
	if band.Width <= 0 {
		a.drawFrozenRow(dc, g, controls)
		return
	}
	if g.fixedCount == 0 {
		canvas.Fill(gfx.Rect{X: band.X - 1, Y: band.Y, Width: 1, Height: band.Height}, dc.Fade(a.theme.Border))
	}
	canvas.Clip(band)
	x := band.X - float32(math.Round(float64(g.state.Scroll.OffsetX)))
	for slot := g.fixedCount + 1; slot < g.visibleSlots(); slot++ {
		column := g.dataColumn(slot)
		rect := gfx.Rect{X: x, Y: header.Y, Width: g.columns[column].Width, Height: header.Height}
		g.headings[column].rect = rect
		x += rect.Width
		if x <= band.X || rect.X >= band.X+band.Width {
			continue
		}
		a.drawColumnHeader(dc, g, column, controls, band)
		if x > band.X+band.Width {
			continue
		}
		a.drawGridColumnGrip(canvas, dc, g, controls, column, x, header.Y, header.Height)
	}
	if g.find.open && !names {
		a.drawGridMatches(dc, g, band, 1, len(g.columns))
	}
	a.drawGridColumnMarks(dc, g, band)
	a.drawGridCells(dc, g, band, 0)
	canvas.Unclip()
	a.drawFrozenRow(dc, g, controls)
	if g.fixedCount > 0 {
		edge := a.colors.Accent
		edge.Alpha *= 0.40
		canvas.Fill(gfx.Rect{X: band.X - 1, Y: header.Y, Width: 1, Height: dc.Rect.Height}, dc.Fade(edge))
	}
	if resized && g.find.open && g.revealResizedFind() {
		canvas.RequestFrame()
	}
}

// The pinned row is one record under the header. Pinned columns stay in
// the unscrolled prefix; the rest use the same horizontal offset as the body.
func (a *App) drawFrozenRow(dc *ui.DrawContext, g *scienceGrid, controls gridControls) {
	local := g.frozenLocal()
	if local < 0 {
		return
	}
	canvas := dc.Canvas
	row, ok := g.frozenCellRect(0)
	if !ok {
		return
	}
	row.X, row.Width = dc.Rect.X, dc.Rect.Width
	canvas.Fill(row, dc.Fade(a.colors.Editor))
	for column := range g.headings {
		if !g.columnStays(column) {
			continue
		}
		rect, shown := g.frozenCellRect(column)
		if shown {
			a.paintFrozenCell(dc, g, controls, local, column, rect, rect)
		}
	}
	band := row
	band.X = dc.Rect.X + g.pinnedWidth()
	band.Width = row.Right() - band.X
	if band.Width > 0 {
		canvas.Clip(band)
		for column := range g.headings {
			if g.columnStays(column) {
				continue
			}
			rect, shown := g.frozenCellRect(column)
			if !shown || rect.Right() <= band.X || rect.X >= band.Right() {
				continue
			}
			hit := rect
			if hit.X < band.X {
				hit.Width -= band.X - hit.X
				hit.X = band.X
			}
			if hit.Right() > band.Right() {
				hit.Width = band.Right() - hit.X
			}
			if hit.Width > 0 {
				a.paintFrozenCell(dc, g, controls, local, column, rect, hit)
			}
		}
		canvas.Unclip()
	}
	canvas.Fill(gfx.Rect{X: row.X, Y: row.Y + row.Height - 1, Width: row.Width, Height: 1}, dc.Fade(a.theme.Border))
}

func (g *scienceGrid) columnStays(column int) bool {
	return column == 0 || g.columnFrozen(column)
}

func (a *App) paintFrozenCell(dc *ui.DrawContext, g *scienceGrid, controls gridControls, row, column int, cell, hit gfx.Rect) {
	canvas := dc.Canvas
	text := g.Cell(row, column)
	canvas.Clip(hit)
	if g.outlierCell(row, column) {
		canvas.Fill(cell, a.gridOutlierColor(dc))
	} else if tint, ok := a.gridScaleCell(g, row, column); ok {
		canvas.Fill(cell, dc.Fade(tint))
	}
	if found, active := g.findHit(row, column); found {
		a.drawGridMatch(dc, cell, active)
	}
	if g.selected.Has(row) {
		if g.cells.anchorColumn == 0 {
			canvas.Fill(cell, dc.Fade(a.colors.Selection))
		} else if g.columnSelected(column) {
			ink, tint := a.gridSelectionColors(dc, g)
			canvas.Fill(cell, tint)
			canvas.RoundedOutline(cell, 0, 1.5, ink)
		}
	}
	box := cell
	metrics := a.theme.Metrics
	box.X += metrics.GapItem
	box.Width = max(cell.Width-2*metrics.GapItem, 0)
	if g.columns[column].Alignment == ui.TableAlignRight {
		if width := canvas.TextWidth(text, metrics.FontSizeM); width < box.Width {
			box.X += box.Width - width
			box.Width = width
		}
	}
	canvas.Label(text, box, gfx.TextStyle{Size: metrics.FontSizeM, Color: dc.Fade(a.colors.Text)})
	canvas.Unclip()
	canvas.HitWithOptions(controls.frozen.At(column), hit, text, gfx.HitOptions{Role: gfx.RoleGridCell})
}

// Clip to one band of the visible body. Only a row-name search
// highlights the pinned index, and never the adjacent data cells.
func (a *App) drawGridMatches(dc *ui.DrawContext, g *scienceGrid, band gfx.Rect, firstColumn, endColumn int) {
	band.Y += g.headerHeight() + g.frozenBand()
	band.Height -= g.headerHeight() + g.frozenBand()
	if band.Height <= 0 || g.tableLen() == 0 {
		return
	}
	canvas := dc.Canvas
	canvas.Clip(band)
	defer canvas.Unclip()
	first := max(0, int(g.state.Scroll.Offset/g.rowHeight()))
	end := min(g.tableLen(), first+int(band.Height/g.rowHeight())+2)
	for col := firstColumn; col < endColumn; col++ {
		if !g.columnShown(col) {
			continue
		}
		rect := g.headings[col].rect
		if rect.Right() <= band.X || rect.X >= band.Right() {
			continue
		}
		for row := first; row < end; row++ {
			source := g.dataRow(row)
			found, active := g.findHit(source, col)
			if !found {
				continue
			}
			cell, ok := g.cellRect(source, col)
			if !ok {
				continue
			}
			a.drawGridMatch(dc, cell, active)
		}
	}
}

func (a *App) drawGridMatch(dc *ui.DrawContext, cell gfx.Rect, active bool) {
	canvas := dc.Canvas
	wash := dc.Fade(a.colors.Warning)
	// Body highlights cover already-rendered glyphs. Keep the wash
	// light and mark the current match by its outline as well as color.
	if active {
		wash.Alpha *= 0.18
	} else {
		wash.Alpha *= 0.13
	}
	canvas.Fill(cell, wash)
	if active {
		canvas.RoundedOutline(cell, 0, 2, dc.Fade(a.colors.Accent))
	}
}

func (a *App) gridOutlierColor(dc *ui.DrawContext) gfx.Color {
	wash := dc.Fade(a.colors.Deleted)
	wash.Alpha *= 0.22
	return wash
}

// A finite value on the fence is not in the summary's marked rows, so this
// wash never covers that boundary. The tint follows the selected summary
// only, and it skips the row index and columns that are not on screen.
func (a *App) drawGridColumnMarks(dc *ui.DrawContext, g *scienceGrid, band gfx.Rect) {
	if column := g.scaleColumn(); column > 0 {
		a.drawGridTint(dc, g, band, column, true)
	}
	if column, ok := g.outlierColumn(); ok {
		a.drawGridTint(dc, g, band, column, false)
	}
}

func (a *App) drawGridTint(dc *ui.DrawContext, g *scienceGrid, band gfx.Rect, column int, scale bool) {
	if column >= len(g.headings) {
		return
	}
	rect := g.headings[column].rect
	band.Y += g.headerHeight() + g.frozenBand()
	band.Height -= g.headerHeight() + g.frozenBand()
	if band.Height <= 0 || rect.Width <= 0 || rect.Right() <= band.X || rect.X >= band.Right() {
		return
	}
	canvas := dc.Canvas
	canvas.Clip(band)
	defer canvas.Unclip()
	first := max(0, int(g.state.Scroll.Offset/g.rowHeight()))
	end := min(g.tableLen(), first+int(band.Height/g.rowHeight())+2)
	wash := a.gridOutlierColor(dc)
	for row := first; row < end; row++ {
		source := g.dataRow(row)
		if scale {
			tint, valid := a.gridScaleCell(g, source, column)
			if !valid {
				continue
			}
			wash = dc.Fade(tint)
		} else if !g.outlierCell(source, column) {
			continue
		}
		cell, ok := g.cellRect(source, column)
		if !ok {
			continue
		}
		canvas.Fill(cell, wash)
	}
}

func (a *App) drawGridColumnGrip(canvas *gfx.Canvas, dc *ui.DrawContext, g *scienceGrid, controls gridControls, column int, edge, y, height float32) {
	id := controls.width.At(column)
	canvas.HitWithOptions(id, gfx.Rect{X: edge - 3, Y: y, Width: 6, Height: height}, controls.resizeLabel, gfx.HitOptions{
		Role: gfx.RoleSeparator, Cursor: gfx.PointerCursorResizeHorizontal, SkipFocus: true, Description: g.titles[column],
	})
	line := a.theme.Border
	if canvas.StateOf(id).Hovered || g.resize.column == column {
		line = a.colors.Accent
	}
	canvas.Fill(gfx.Rect{X: edge - 1, Y: y, Width: 1, Height: dc.Rect.Height}, dc.Fade(line))
}

func (a *App) drawColumnHeader(dc *ui.DrawContext, g *scienceGrid, column int, controls gridControls, clip gfx.Rect) {
	h := &g.headings[column]
	canvas := dc.Canvas
	rect := h.rect
	m := a.theme.Metrics
	center := rect.Y + rect.Height/2
	if rect.Height > 32 {
		center = rect.Y + 14
	}
	right := rect.X + rect.Width
	sort := controls.sort.At(column)
	target := gfx.Rect{X: rect.X + 3, Y: rect.Y, Width: rect.Width - gridHeaderEnd, Height: rect.Height - 1}
	if controls.snapshot {
		target.Width = rect.Width - 8
	}
	canvas.HitWithOptions(sort, target, g.titles[column], gfx.HitOptions{Role: gfx.RoleColumnHeader, Description: h.hint, Sort: h.direction})
	canvas.HoverHint(0, target, h.hint, sort)
	if g.hasWholeColumns() && g.columnSelected(column) {
		wash := a.colors.Accent
		wash.Alpha *= 0.12
		canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y, Width: rect.Width - 1, Height: rect.Height - 1}, dc.Fade(wash))
	}
	if canvas.Hovered() == sort {
		canvas.Fill(target, dc.Fade(a.colors.Hover))
	}
	caption := a.gridHeaderCaption(canvas, g, column, target, clip)
	if caption.icon {
		icon, color := a.scienceColumnIcon(gridField(g.page, column))
		if g.columnFrozen(column) {
			icon, color = icons.Pin, a.colors.Accent
		}
		canvas.DrawIcon(icon, gfx.Rect{X: caption.start - 20, Y: center - 7, Width: 14, Height: 14}, dc.Fade(color))
	}
	if column == g.scaleColumn() {
		canvas.Fill(gfx.Rect{X: rect.X + 2, Y: rect.Y + rect.Height - 2, Width: rect.Width - 4, Height: 2}, dc.Fade(a.colors.Accent))
	}
	text := gfx.Rect{X: caption.start, Y: center - 10, Width: caption.end - caption.start - caption.sortWidth, Height: 20}
	if caption.referenceWidth > 0 {
		text.Width -= h.referenceWidth
		canvas.Label(h.reference, gfx.Rect{X: text.Right() + 6, Y: text.Y, Width: h.referenceWidth - 5, Height: text.Height}, gfx.TextStyle{Size: m.FontSizeS, Color: dc.Fade(a.colors.Subtle)})
	}
	canvas.Label(caption.title, text, gfx.TextStyle{Color: dc.Fade(a.colors.Text), Size: caption.font, Weight: gfx.WeightMedium})
	if caption.label != "" {
		canvas.Label(caption.label, gfx.Rect{X: text.X, Y: rect.Y + 23, Width: caption.end - caption.start, Height: 18}, gfx.TextStyle{Size: m.FontSizeS, Color: dc.Fade(a.colors.Subtle)})
	}
	if caption.sortWidth > 0 {
		arrow := icons.ArrowUp
		if h.direction == gfx.SortDescending {
			arrow = icons.ArrowDown
		}
		x := caption.end - caption.sortWidth + 2
		canvas.DrawIcon(arrow, gfx.Rect{X: x, Y: center - 6, Width: 12, Height: 12}, dc.Fade(a.colors.Accent))
		if h.rank != "" && caption.sortWidth == h.sortWidth() {
			canvas.LabelCenter(h.rank, gfx.Rect{X: x + 12, Y: center - 8, Width: 9, Height: 16}, gfx.TextStyle{Color: dc.Fade(a.colors.Accent), Size: m.FontSizeS, Weight: gfx.WeightMedium})
		}
	}
	if controls.snapshot {
		return
	}
	filter := controls.filter.At(column)
	filtered := g.columns[column].Filtered
	button := gfx.Rect{X: right - 26, Y: center - 11, Width: 22, Height: 22}
	if g.projected(column) {
		canvas.HitWithOptions(filter, button, h.hint, gfx.HitOptions{Role: gfx.RoleButton, Description: g.titles[column]})
		canvas.HoverHint(0, button, h.hint, filter)
		if canvas.Hovered() == filter {
			canvas.Rounded(button, 4, dc.Fade(a.colors.Active))
		}
		canvas.DrawIcon(icons.CornerDownRight, gfx.Rect{X: button.X + 4, Y: center - 7, Width: 14, Height: 14}, dc.Fade(a.colors.Subtle))
		return
	}
	canvas.HitWithOptions(filter, button, controls.filterLabel, gfx.HitOptions{Role: gfx.RoleButton, Description: h.metadata, Selected: filtered})
	canvas.HoverHint(0, button, controls.filterLabel, filter)
	ink := a.colors.Subtle
	if filtered || canvas.Hovered() == filter {
		tint := a.colors.Active
		if filtered {
			ink = a.colors.Accent
			tint = a.colors.Selection
		}
		canvas.Rounded(button, 4, dc.Fade(tint))
	}
	canvas.DrawIcon(icons.Filter, gfx.Rect{X: button.X + 5, Y: center - 6, Width: 12, Height: 12}, dc.Fade(ink))
}
