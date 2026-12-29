package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (d *gridDrill) trail(lang i18n.Language) string {
	parts := make([]string, len(d.levels))
	for i, level := range d.levels {
		step := level.step
		switch {
		case i == 0:
			parts[i] = i18n.SharedFormat(lang, "desktop.science.grid.drill.trail", map[string]string{"row": strconv.Itoa(step.Row), "column": strconv.Itoa(step.Column)})
		case step.Index > 0:
			parts[i] = "[[" + strconv.Itoa(step.Index) + "]]"
		default:
			parts[i] = "[" + strconv.Itoa(step.Row) + ", " + strconv.Itoa(step.Column) + "]"
		}
		if level.name != "" {
			parts[i] += "  " + gridText(level.name)
		}
	}
	return strings.Join(parts, "  ›  ")
}

func (d *gridDrill) drillPage(columns bool, by int, send func(datasession.Request)) {
	if !d.open || d.serial != 0 || d.answer == nil {
		return
	}
	level := d.current()
	if columns {
		if d.answer.Table == nil || (by != d.columnLimit && by != -d.columnLimit) || level.columnOffset+by < 0 ||
			level.columnOffset+by >= d.answer.Table.TotalColumns {
			return
		}
		level.columnOffset += by
	} else {
		total := d.answer.Total
		if d.answer.Table != nil {
			total = d.answer.Table.Total
		}
		if (by != gridDrillRows && by != -gridDrillRows) || level.offset+by < 0 || level.offset+by >= total {
			return
		}
		level.offset += by
	}
	level.selected = 0
	send(d.request())
}

func (a *App) gridDrillPager(c ui.C, g *scienceGrid, data *datasession.TableDrill, columns bool, busy bool, send func(datasession.Request)) {
	d, lang := g.drill, g.language
	title := i18n.Shared(lang, "desktop.science.grid.drill.items")
	previous, next := i18n.Shared(lang, "desktop.scienceGrid.previousRows"), i18n.Shared(lang, "desktop.scienceGrid.nextRows")
	offset, count, total, step := data.Offset, len(data.Items), data.Total, gridDrillRows
	if page := data.Table; page != nil {
		if columns {
			title = i18n.Shared(lang, "desktop.science.grid.drill.columns")
			previous, next = i18n.Shared(lang, "desktop.scienceGrid.previousColumns"), i18n.Shared(lang, "desktop.scienceGrid.nextColumns")
			offset, count, total, step = page.ColumnOffset, len(page.Columns), page.TotalColumns, d.columnLimit
		} else {
			title = i18n.Shared(lang, "desktop.science.grid.drill.rows")
			offset, count, total = page.Offset, len(page.Rows), page.Total
		}
	}
	if total == 0 {
		return
	}
	ui.Row(c).Grow(1).MinWidth(0).Shrink(1).Height(26).Items(ui.Center).Gap(3).Children(func() {
		if _, clicked := a.toolIconButton(c.Part("previous"), previous, icons.ChevronLeft, false, busy || offset == 0); clicked {
			d.drillPage(columns, -step, send)
		}
		line := title + "  " + strconv.Itoa(offset+1) + "–" + strconv.Itoa(offset+count) + " / " + strconv.Itoa(total)
		ui.Text(c, line).Grow(1).MinWidth(0).Shrink(1).TextCenter().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		if _, clicked := a.toolIconButton(c.Part("next"), next, icons.ChevronRight, false, busy || offset+count >= total); clicked {
			d.drillPage(columns, step, send)
		}
	})
}

func (a *App) gridDrillListItem(c ui.C, g *scienceGrid, item datasession.DrillItem, blocked bool, send func(datasession.Request)) {
	d := g.drill
	ui.Text(c, strconv.Itoa(item.Index)).Width(42).TextEnd().Shrink(0).Color(a.colors.Subtle)
	if item.Name != "" {
		ui.Text(c, gridText(item.Name)).Bold().WidthPercent(32).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
	}
	ui.Text(c, gridText(item.Preview)).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
	if item.Kind != "" {
		label := i18n.SharedFormat(g.language, "desktop.science.grid.drill.item", map[string]string{"index": strconv.Itoa(item.Index)})
		if _, clicked := a.toolIconButton(c.Part("open"), label, icons.ChevronRight, false, blocked); clicked {
			d.enter(datasession.DrillStep{Index: item.Index}, send)
		}
	}
}

// Names may repeat or coincide with numbers. Keep the child's source
// position visible and use it alone when opening the next level.
func (g *scienceGrid) drillRowTitle(page *datasession.Table, row int) string {
	if row < 0 {
		if !g.hideRowNames && len(page.RowNames) > 0 {
			return i18n.Shared(g.language, "desktop.science.grid.rowNames")
		}
		return i18n.Shared(g.language, "desktop.scienceGrid.index")
	}
	number := strconv.Itoa(page.SourceRows[row])
	if !g.hideRowNames && row < len(page.RowNames) && page.RowNames[row] != "" {
		return number + "  " + gridText(page.RowNames[row])
	}
	return number
}

// Keep absolute positions in the tooltip and show them inline if two
// visible fields share a title. A child page has at most four columns.
func (a *App) gridDrillHeading(c ui.C, cell ui.Box, g *scienceGrid, page *datasession.Table, index int) {
	col := page.Columns[index]
	number := strconv.Itoa(page.ColumnOffset + index + 1)
	title, label := g.columnHeading(gridText(col.Name), col)
	if title == "" {
		title = "#" + number
	} else {
		for i, other := range page.Columns {
			if candidate, _ := g.columnHeading(gridText(other.Name), other); i != index && title == candidate {
				title = "#" + number + "  " + title
				break
			}
		}
	}
	hint := i18n.SharedFormat(g.language, "desktop.science.grid.ordinal", map[string]string{"index": number})
	if detail := a.scienceColumnTooltip(col); detail != "" {
		hint += "\n" + detail
	}
	cell.HitWith(ui.ID(c.Part("heading")), title, gfx.HitOptions{Role: gfx.RoleColumnHeader, Description: hint, SkipFocus: true}).
		Tooltip(hint).Children(func() {
		icon, color := a.scienceColumnIcon(col)
		ui.Icon(c, icon).Size(14, 14).Shrink(0).Color(color)
		ui.Column(c).Grow(1).MinWidth(0).Shrink(1).Gap(1).Children(func() {
			ui.Text(c, title).FillWidth().MinWidth(0).Bold().Ellipsis()
			if label != "" {
				ui.Text(c, label).FillWidth().MinWidth(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis()
			}
		})
	})
}

// Use equal-width columns for header and body.
func (a *App) gridDrillTableRow(c ui.C, g *scienceGrid, page *datasession.Table, row int, blocked bool, send func(datasession.Request)) {
	d, lang := g.drill, g.language
	label := ui.Text(c, g.drillRowTitle(page, row)).Shrink(0).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
	if !g.hideRowNames && len(page.RowNames) > 0 {
		label.WidthPercent(24).MinWidth(72).MaxWidth(164)
	} else {
		label.Width(42).TextEnd()
	}
	for i := range page.Columns {
		local := c.Key("column-" + strconv.Itoa(i))
		absolute := page.ColumnOffset + i + 1
		width := float32(100) / float32(len(page.Columns))
		cell := ui.Row(local).WidthPercent(width).MinWidth(0).Shrink(1).Items(ui.Center).Gap(3)
		if row < 0 {
			a.gridDrillHeading(local, cell, g, page, i)
			continue
		}
		cell.Children(func() {
			value := page.Rows[row][i]
			text := g.missing
			color := a.colors.Subtle
			if value != nil {
				text, color = gridText(*value), a.colors.Text
			}
			kind := d.targets[[2]int{row, i}]
			if kind != "" {
				color = a.colors.Accent
			}
			ui.Text(c, text).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true).Color(color)
			if kind != "" {
				position := page.SourceRows[row]
				label := i18n.SharedFormat(lang, "desktop.science.grid.drill.cell", map[string]string{"row": strconv.Itoa(position), "column": strconv.Itoa(absolute)})
				if _, clicked := a.toolIconButton(local.Part("open"), label, icons.ChevronRight, false, blocked); clicked {
					d.enter(datasession.DrillStep{Row: position, Column: absolute}, send)
				}
			}
		})
	}
}

func (a *App) gridDrillBody(c ui.C, g *scienceGrid, height float32, busy bool, send func(datasession.Request)) {
	d, lang := g.drill, g.language
	data := d.answer
	count := len(data.Items)
	if page := data.Table; page != nil {
		count = len(page.Rows)
		headHeight := float32(28)
		for _, col := range page.Columns {
			if _, label := g.columnHeading(col.Name, col); label != "" {
				headHeight = 44
				break
			}
		}
		height -= headHeight - 28
		ui.Row(c.Part("head")).FillWidth().Height(headHeight).PadX(6).Gap(8).Items(ui.Center).Background(a.colors.Panel).Children(func() {
			a.gridDrillTableRow(c, g, page, -1, true, send)
		})
	}
	if count == 0 {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.drill.empty")).Color(a.colors.Subtle).Pad(12)
		return
	}
	blocked := busy || len(d.levels) >= gridDrillDepth
	if len(d.levels) >= gridDrillDepth {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.drill.depth")).Color(a.colors.Subtle).FillWidth().Ellipsis().EllipsisTooltip(true)
	}
	d.rows.Label = func(i int) string {
		if i < 0 || i >= count {
			return ""
		}
		if data.Table != nil {
			return g.drillRowTitle(data.Table, i)
		}
		item := data.Items[i]
		return strconv.Itoa(item.Index) + "  " + item.Name + "  " + item.Preview
	}
	visible := min(12, count, max(2, int((height-282)/30)))
	ui.List(c.Part("entries"), &d.rows, count, func(line ui.ListRow) {
		box := line.Element.FillWidth().Height(30).PadX(6).Gap(8).Items(ui.Center).Radius(a.theme.Metrics.RadiusItem())
		if line.Index == d.rows.Selected() {
			box = box.Background(a.theme.Selection)
		} else {
			box = box.Hover(ui.Look{}.Background(a.colors.Hover))
		}
		box.Children(func() {
			if data.Table != nil {
				a.gridDrillTableRow(line.C, g, data.Table, line.Index, blocked, send)
			} else {
				a.gridDrillListItem(line.C, g, data.Items[line.Index], blocked, send)
			}
		})
	}).Label(i18n.Shared(lang, "desktop.science.grid.drill.title")).FillWidth().Height(float32(visible * 30)).Scrollbars()
	if d.refocus {
		row := min(count-1, d.current().selected)
		d.rows.Select(row)
		d.rows.ScrollIntoView(row)
		d.refocus = false
	}
	if index, submitted := d.rows.Submitted(); submitted && !blocked && index >= 0 && index < count {
		if data.Table == nil {
			d.enter(datasession.DrillStep{Index: data.Items[index].Index}, send)
			return
		}
		// Enter follows the only expandable cell in a row. With several
		// choices, leave the individual field buttons available instead.
		absolute := 0
		for i := range data.Table.Columns {
			if d.targets[[2]int{index, i}] != "" {
				if absolute != 0 {
					return
				}
				absolute = data.Table.ColumnOffset + i + 1
			}
		}
		if absolute != 0 {
			d.enter(datasession.DrillStep{Row: data.Table.SourceRows[index], Column: absolute}, send)
		}
	}
}

func (a *App) scienceGridDrill(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	d, lang := g.drill, g.language
	if d == nil {
		return
	}
	if !d.open || !d.session(a.project) || !d.sourceCurrent(g) {
		g.drill = nil
		return
	}
	bounds := c.Bounds()
	title := i18n.Shared(lang, "desktop.science.grid.drill.title")
	ui.Modal(c, &d.open, title, ui.ModalSpec{Width: 736}, func() {
		ui.Row(c.Part("path")).FillWidth().Height(26).Items(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, icons.ListTree).Size(16, 16).Color(a.colors.Accent).Shrink(0)
			ui.Text(c, d.trail(lang)).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			ui.Button(c.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(20, 20).Shrink(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.drill.help"))
		})
		switch {
		case d.failed:
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.drill.error"), 0).FillWidth().Color(a.colors.Warning)
		case d.serial != 0 || d.answer == nil:
			ui.Text(c, i18n.Shared(lang, "native.loading")).Pad(8).Color(a.colors.Subtle)
		default:
			data := d.answer
			a.gridDrillBody(c, g, bounds.Height, busy, send)
			ui.Divider(c)
			layout := ui.Row
			if bounds.Width < 520 {
				layout = ui.Column
			}
			layout(c.Part("pages")).FillWidth().Gap(8).Children(func() {
				a.gridDrillPager(c.Part("rows"), g, data, false, busy, send)
				if data.Table != nil {
					a.gridDrillPager(c.Part("columns"), g, data, true, busy, send)
				}
			})
		}
	}, func() {
		if len(d.levels) > 1 && ui.Button(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.drill.back")).Icon(icons.ChevronLeft).Disabled(d.serial != 0 || busy).Clicked() {
			d.back(send)
		}
		if ui.Button(c.Part("close"), i18n.Shared(lang, "ui.close")).Clicked() {
			d.open = false
		}
	})
	if !d.open {
		g.drill = nil
	}
}
