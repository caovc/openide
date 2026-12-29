package workbench

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

type gridDetail struct {
	gridTextPage
	structures    map[[2]int]string
	drillKinds    map[[2]int]string
	fields        ui.ListState
	index         gridRecordIndex
	search        ui.Field
	catalogHint   string
	hintColumns   int
	hintLanguage  i18n.Language
	row, column   int
	originRow     int
	originColumn  int
	outside       bool
	outsideNumber int
	read          *gridRecordRead
	step          *gridRecordPage
	pageFailed    bool
}

// The inspector and cell menu share a sparse index of previews and drill
// targets. Build it on first use and invalidate it with the loaded window.
func (g *scienceGrid) structure(row, column int) string {
	if len(g.page.CellDetails) == 0 {
		return ""
	}
	if g.detail.structures == nil {
		g.detail.structures = make(map[[2]int]string, len(g.page.CellDetails))
		for _, v := range g.page.CellDetails {
			if v.Row >= 1 && v.Row <= g.Len() && v.Column >= 1 && v.Column < len(g.columns) {
				key := [2]int{v.Row - 1, v.Column}
				g.detail.structures[key] = v.Text
				if gridDrillKind(v.DrillKind) || v.DrillKind == gridDrillUnverified {
					if g.detail.drillKinds == nil {
						g.detail.drillKinds = make(map[[2]int]string)
					}
					g.detail.drillKinds[key] = v.DrillKind
				}
			}
		}
	}
	return g.detail.structures[[2]int{row, column}]
}

func (a *App) gridDrillUnavailable(c ui.C, lang i18n.Language) {
	ui.Wrap(c, i18n.Shared(lang, "desktop.science.grid.drill.unverified")).PadX(8).FillWidth().Shrink(0).
		FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
}

func (g *scienceGrid) showDetail() {
	if g.Len() == 0 || len(g.page.Columns) == 0 {
		return
	}
	if g.currentRow() < 0 {
		g.state.Select(g.tableSlot(0))
		g.selected.Add(0)
		g.syncGridSelection()
		g.state.Scroll.ScrollTo(0)
	}
	if !g.inspecting {
		column := g.active
		if column < 1 || column >= len(g.columns) {
			column = 1
		}
		g.detail.originRow = g.currentRow()
		g.detail.originColumn = column
	}
	g.inspecting = true
	g.focusColumn(max(1, g.active), true)
}

func (g *scienceGrid) currentCell() (string, bool) {
	row := g.currentRow()
	if row < 0 || row >= g.Len() || g.active < 1 || g.active > gridFieldCount(g.page) {
		return "", false
	}
	value, present := gridFieldValue(g.page, row, g.active)
	if !present {
		return "", false
	}
	if value == nil {
		return g.missing, true
	}
	return *value, true
}

func gridCopyCellLabel(lang i18n.Language, nested bool) string {
	if nested {
		return i18n.Shared(lang, "desktop.science.grid.preview.copySummary")
	}
	return i18n.Shared(lang, "desktop.scienceGrid.copyCell")
}

func (g *scienceGrid) copyableCell() (value string, ok, nested bool) {
	if g.page == nil || g.stale || g.page.Stale {
		return "", false, false
	}
	if !g.slice.on && !g.transpose.on {
		value, ok = g.currentCell()
		return value, ok, ok && gridField(g.page, g.active).Nested
	}
	v := g.transpose.view
	if g.slice.on {
		v = g.slice.view
	}
	if v == nil || v.active < 1 || v.active >= len(v.columns) {
		return "", false, false
	}
	s := gridPreviewRows{g, v}
	row := v.state.Selected()
	if row < 0 || row >= s.Len() {
		return "", false, false
	}
	value, missing := s.value(row, v.active)
	return value, !missing, s.nested(row, v.active)
}

// Choosing a dictionary match intentionally leaves the grid's selection
// in place. The record list and the toolbar's single-value action must
// follow the displayed field, including a separately verified value.
func (a *App) gridFieldCopy(g *scienceGrid) (value, label string, ok bool) {
	if !g.inspecting || g.slice.on || g.transpose.on || g.listDrill.on {
		text, ready, nested := g.copyableCell()
		return text, gridCopyCellLabel(g.language, nested), ready
	}
	d := &g.detail
	label = gridCopyCellLabel(g.language, false)
	if g.page == nil || g.stale || g.page.Stale || d.index.query != strings.TrimSpace(d.search.Text()) {
		return "", label, false
	}
	if d.outside {
		r := d.read
		if !g.recordReadCurrent(r) || !r.verified || a.project == nil || r.client != a.project.science.client {
			return "", label, false
		}
		label = r.copyLabel(g.language)
		text := r.displayText()
		if text == nil {
			return "", label, false
		}
		return *text, label, true
	}
	text, ready, nested := g.copyableCell()
	if !ready || d.index.query != "" && d.index.position(gridFieldNumber(g.page, g.active)) < 0 {
		return "", label, false
	}
	if nested {
		if structure := g.structure(g.currentRow(), g.active); structure != "" {
			return structure, i18n.Shared(g.language, "desktop.science.grid.copyStructure"), true
		}
	}
	return text, gridCopyCellLabel(g.language, nested), true
}

func (a *App) copyScienceCell(g *scienceGrid) {
	if value, ok, _ := g.copyableCell(); ok {
		a.copyMenuText(value)
	}
}

// Wrapping a multi-megabyte field or millions of embedded blank lines in
// one pass would stall the window. The view steps through contiguous UTF-8
// slices; the copy action always uses the original, complete value.
const gridDetailBytes = 16 << 10

type gridTextPage struct {
	view        textview.View
	lines       textview.Strings
	start, end  int
	resetScroll bool
}

func (d *gridTextPage) load(value string, index int) {
	boundary := func(offset int) int {
		offset = min(max(offset, 0), len(value))
		for offset > 0 && offset < len(value) && !utf8.RuneStart(value[offset]) {
			offset--
		}
		return offset
	}
	d.start = boundary(index * gridDetailBytes)
	d.end = boundary((index + 1) * gridDetailBytes)
	d.lines = strings.Split(value[d.start:d.end], "\n")
	d.view = textview.View{}
	d.resetScroll = true
}

func (a *App) scienceGridDetail(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	d := &g.detail
	if g.currentRow() < 0 || g.active < 1 {
		g.showDetail()
	}
	right := ui.Column(c).FillHeight().Shrink(0).Clip().Background(a.colors.Panel)
	if g.viewport >= gridDetailSplitWidth {
		right = right.Width(min(max(g.viewport*0.3, 280), 440))
	} else {
		right = right.FillWidth()
	}
	right.Children(func() {
		ui.Row(c).FillWidth().Height(28).Shrink(0).PadX(8).Gap(4).Items(ui.Center).Background(a.colors.Hover).Children(func() {
			a.recordStepButton(c.Part("record-previous"), g, -1, busy, send)
			a.recordStepButton(c.Part("record-next"), g, 1, busy, send)
			rowNow := g.currentRow()
			title := i18n.SharedFormat(lang, "desktop.scienceGrid.row", map[string]string{"row": strconv.Itoa(g.page.Offset + rowNow + 1)})
			if name := g.rowName(rowNow); name != "" {
				title += "  " + gridText(name)
			}
			ui.Text(c, title).Bold().Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if _, clicked := a.toolIconButton(c.Part("close"), i18n.Shared(lang, "desktop.scienceGrid.close"), icons.X, false, false); clicked {
				g.closeDetail()
			}
		})
		if !g.inspecting {
			return
		}
		if d.pageFailed {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.record.pageFailed"), 2).PadX(8).FillWidth().Color(a.colors.Warning)
		}
		chooseMatch := a.recordSearch(c.Part("record-search"), g, busy, send)
		row := g.currentRow()
		if d.read != nil && (!g.recordReadCurrent(d.read) || a.project == nil || d.read.client != a.project.science.client) {
			d.read = nil
		}
		fields := g.recordMatches()
		position := g.recordPosition()
		if len(fields) == 0 {
			d.fields.Select(-1)
			d.fields.Label = nil
			ui.Text(c, i18n.Shared(lang, "native.noMatches")).Pad(8).FillWidth().Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			return
		}
		const fieldHeight = 24
		share := float32(36)
		reveal := false
		if d.outside && position >= 0 && g.recordField(fields[position]).Column.Nested {
			// Reserve room for the structure before the user starts a read.
			share = 20
			reveal = d.read != nil && d.read.verified && d.read.resetScroll
		}
		if d.index.resync {
			d.fields.ScrollIntoView(max(position, 0))
		}
		d.fields.Label = g.recordMatchLabel
		list := ui.List(c.Part("fields"), &d.fields, len(fields), func(line ui.ListRow) {
			field := g.recordField(fields[line.Index])
			chosen := d.outside && field.Number == d.outsideNumber || !d.outside && field.Local > 0 && field.Local == g.active
			box := line.Element.FillWidth().Height(fieldHeight).PadX(8).Items(ui.Center).Gap(8)
			if chosen {
				box = box.Background(a.colors.Selection)
			} else {
				box = box.Hover(ui.Look{}.Background(a.colors.Hover))
			}
			box.Children(func() {
				icon, ink := a.scienceColumnIcon(field.Column)
				ui.Icon(line.C, icon).Size(14, 14).Color(ink).Shrink(0)
				ui.Text(line.C, strconv.Itoa(field.Number)).Shrink(0).Color(a.colors.Subtle)
				name := ui.Text(line.C, recordColumnName(lang, field.Column, field.Number)).Shrink(1).Ellipsis().EllipsisTooltip(true)
				shownField := field
				if r := d.read; field.Local == 0 && r != nil && r.verified && r.number == field.Number {
					shownField.Loaded, shownField.Missing = true, r.value == nil
					if r.value != nil {
						shownField.Value = *r.value
					}
				}
				shown, subtle := recordFieldShown(lang, shownField)
				if !shownField.Loaded && field.Local == 0 && g.viewport > 0 && g.viewport < 245 {
					name.MinWidth(0).Grow(1)
					box.Tooltip(shown)
					ui.Icon(line.C, icons.Info).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
					return
				}
				name.WidthPercent(40)
				if g.markWhitespace && !subtle {
					shown = gridMarkedText(shownField.Value, g.missing)
				}
				if field.Loaded && !g.projected(field.Local) && g.showingValueLabels(field.Local) {
					if display := g.Cell(row, field.Local); display != "" && display != g.missing {
						shown, subtle = display, false
					}
				}
				text := ui.Text(line.C, shown).MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
				if subtle {
					text.Color(a.colors.Subtle)
				}
			})
		}).Scrollbars().Label(i18n.Shared(lang, "desktop.scienceGrid.fields")).FillWidth().HeightPercent(share).MaxHeight(float32(fieldHeight * len(fields))).Shrink(1).MinHeight(0)
		if reveal {
			// Use the actual list viewport after the surrounding labels
			// have wrapped. A pre-layout scroll can use the previous size.
			state, top := list.ScrollState(), float32(position*fieldHeight)
			list.DrawOver(func(dc *ui.DrawContext) {
				bottom := top + fieldHeight
				if top < state.Offset || bottom > state.Offset+dc.Rect.Height {
					state.ScrollTo(max(0, min(top, bottom-dc.Rect.Height)))
					dc.Canvas.RequestFrame()
				}
			})
		}
		// List.Select clamps to the count from the most recent declaration.
		// Reconcile positions only after a new query or dictionary arrives.
		if d.index.resync {
			d.fields.Select(position)
			d.index.resync = false
		}
		if chooseMatch {
			position = max(0, position)
			d.fields.Select(position)
			d.fields.ScrollIntoView(position)
			c.Canvas().RequestFocusOnce(d.fields.RowID(position))
		}
		submitted, enter := d.fields.Submitted()
		if selected := d.fields.Selected(); (chooseMatch || d.fields.Changed() || enter && selected == submitted) && selected >= 0 && selected < len(fields) {
			position = selected
			field := g.recordField(fields[selected])
			if field.Local > 0 || d.outsideNumber != field.Number {
				d.read = nil
			}
			if field.Local > 0 {
				d.outside = false
				d.outsideNumber = 0
				g.startCells(g.currentRow(), field.Local, true)
			} else {
				d.outside = true
				d.outsideNumber = field.Number
			}
		}
		ui.Divider(c)
		if position < 0 && d.index.query != "" {
			ui.Wrap(c, i18n.Shared(lang, "desktop.science.grid.record.pickMatch")).Pad(8).FillWidth().Color(a.colors.Subtle)
			return
		}
		copyValue := list.Shortcut(ui.Primary, "c")
		copyCell := list.Shortcut(ui.Primary|ui.Shift, "c")
		if copyValue || copyCell {
			if text, _, ok := a.gridFieldCopy(g); ok {
				a.copyMenuText(text)
			}
		}
		if d.outside && position >= 0 {
			a.gridRecordValue(c.Part("external"), g, g.recordField(fields[position]), !chooseMatch && enter && submitted == position, busy, send)
			return
		}
		value, ok := g.currentCell()
		if !ok {
			if g.currentRow() >= 0 && g.active > 0 && g.active <= gridFieldCount(g.page) {
				a.recordFieldHeading(c, gridField(g.page, g.active), gridFieldNumber(g.page, g.active), nil)
				ui.Wrap(c, i18n.Shared(lang, "desktop.science.grid.cell.incomplete")).FillWidth().PadX(8).Color(a.colors.Subtle)
			}
			return
		}
		row = g.currentRow()
		structure := g.structure(row, g.active)
		if structure != "" {
			value = structure
		}
		if d.lines == nil || d.column != g.active || d.row != row {
			d.row, d.column = row, g.active
			d.load(value, 0)
		}
		col := gridField(g.page, g.active)
		a.recordFieldHeading(c, col, gridFieldNumber(g.page, g.active), func() {
			if structure != "" {
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.structure")).Color(a.colors.Subtle).Shrink(0)
				if _, clicked := a.toolIconButton(c.Part("copy-structure"), i18n.Shared(lang, "desktop.science.grid.copyStructure"), icons.Copy, false, false); clicked {
					a.copyMenuText(value)
				}
				return
			}
			if _, clicked := a.toolIconButton(c.Part("copy-cell"), gridCopyCellLabel(lang, col.Nested), icons.Copy, false, false); clicked {
				a.copyScienceCell(g)
			}
		})
		if level, ok := a.gridDrillTarget(g, row, g.active); ok {
			label := i18n.Shared(lang, "desktop.science.grid.drill.open")
			if a.gridOverviewAction(c.Part("open-source"), label, icons.ListTree, icons.ChevronRight, busy || g.scrollPending()) {
				a.openGridDrill(g, level, send)
			}
		} else if g.drillUnverified(row, g.active) {
			a.gridDrillUnavailable(c, lang)
		}
		if !g.projected(g.active) && a.gridValueLabelDetail(c, g, row, g.active) {
			return
		}
		if value == "" || structure == "" && g.raw(row, g.active) == nil {
			message := i18n.Shared(lang, "desktop.scienceGrid.emptyString")
			if value != "" {
				message = i18n.Shared(lang, "desktop.scienceGrid.missingValue")
			}
			ui.Text(c, message).PadX(8).FillWidth().Color(a.colors.Subtle).Ellipsis()
			return
		}
		label := recordColumnName(lang, col, gridFieldNumber(g.page, g.active))
		a.gridPagedText(c, &d.gridTextPage, value, label, nil)
	})
}

func (a *App) gridPagedText(c ui.C, d *gridTextPage, value, label string, spans func(int, string, []textview.Span) []textview.Span) {
	lang := a.language()
	if len(value) > gridDetailBytes {
		part := (d.start + gridDetailBytes - 1) / gridDetailBytes
		ui.Row(c).FillWidth().Height(24).PadX(4).Shrink(0).Items(ui.Center).Children(func() {
			if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.scienceGrid.previousPart"), icons.ChevronLeft, false, d.start == 0); clicked {
				d.load(value, part-1)
			}
			index, total := strconv.Itoa(part+1), strconv.Itoa((len(value)+gridDetailBytes-1)/gridDetailBytes)
			status := i18n.SharedFormat(lang, "desktop.scienceGrid.part", map[string]string{"part": index, "total": total})
			caption := status
			if c.Bounds().Width < 245 {
				caption = i18n.SharedFormat(lang, "desktop.science.grid.detail.partCompact", map[string]string{"part": index, "total": total})
			}
			ui.Text(c, caption).MinWidth(0).Grow(1).TextCenter().Ellipsis().Color(a.colors.Subtle).
				HitWith(ui.ID(c.Part("part-status")), status, gfx.HitOptions{Role: gfx.RoleStatus, Value: caption, SkipFocus: true, Live: gfx.LivePolite}).Tooltip(status)
			if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.scienceGrid.nextPart"), icons.ChevronRight, false, d.end == len(value)); clicked {
				d.load(value, part+1)
			}
		})
	}
	font := a.outputFont()
	spec := textview.Spec{
		Label: label, Source: d.lines, Revision: 1, Scroll: true, Wrap: true,
		Font: font.textStyle(), LineHeight: font.lineHeight(c.Canvas()), PadX: 8, PadY: 4,
		Selection: a.colors.Selection, Copy: a.copyMenuText, Spans: spans,
	}
	spec.Font.Color = a.colors.Text
	box := d.view.Declare(c.Part("value"), spec).FillWidth().Grow(1).Shrink(1).MinHeight(0)
	if d.resetScroll {
		d.resetScroll = false
		// View.ScrollTo centers a line, clipping half the first line when
		// the viewport has not been measured yet. Reset the pixel offset.
		if state := box.ScrollState(); state.Offset != 0 {
			state.ScrollTo(0)
			c.Canvas().RequestFrame()
		}
	}
}

func recordColumnName(lang i18n.Language, col datasession.Column, number int) string {
	if col.Name != "" {
		return col.Name
	}
	return i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(number)})
}

func recordFieldShown(lang i18n.Language, field gridRecordField) (string, bool) {
	if !field.Loaded {
		if field.Local > 0 {
			return i18n.Shared(lang, "desktop.science.grid.cell.unavailable"), true
		}
		return i18n.Shared(lang, "desktop.science.grid.record.unloaded"), true
	}
	if field.Missing {
		return i18n.Shared(lang, "desktop.scienceGrid.missingValue"), true
	}
	if field.Value == "" {
		return i18n.Shared(lang, "desktop.scienceGrid.emptyString"), true
	}
	return gridText(field.Value), false
}

// Name, label and type stay on separate lines. The trailing actions sit on
// the name line; an unread catalog column has none.
func (a *App) recordFieldHeading(c ui.C, col datasession.Column, number int, trailing func()) {
	lang := a.language()
	ui.Row(c).FillWidth().Height(28).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
		ui.Text(c, strconv.Itoa(number)).Color(a.colors.Subtle).Shrink(0)
		ui.Text(c, recordColumnName(lang, col, number)).Bold().MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
		if trailing != nil {
			trailing()
		}
	})
	if label := strings.TrimSpace(col.Label); label != "" {
		ui.Text(c, label).PadX(8).FillWidth().Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
	}
	if col.Type != "" {
		ui.Text(c, col.Type).PadX(8).FillWidth().Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
	}
}
