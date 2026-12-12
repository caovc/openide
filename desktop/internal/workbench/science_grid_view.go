package workbench

import (
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) drawScienceGrid(c ui.C, p *project) {
	s := &p.science
	g := &s.grid
	lang := a.language()
	g.accept(s.table, s.tableRequest, lang)
	if g.page == nil {
		label := i18n.Shared(lang, "desktop.scienceGrid.choose")
		if s.busy {
			label = i18n.Shared(lang, "native.loading")
		}
		a.panelMessage(c, label, a.colors.Subtle)
		return
	}
	a.scienceGridPage(c, g, s.busy, func(request datasession.Request) { a.sendScience(p, request) })
}

func (a *App) scienceGridPage(c ui.C, g *scienceGrid, busy bool, dispatch func(datasession.Request)) {
	lang := a.language()
	send := func(request datasession.Request) {
		c.After(func() { dispatch(request) })
	}
	ui.Column(c).Fill().Clip().Background(a.colors.Editor).Children(func() {
		a.scienceGridToolbar(c, g, busy, send)
		ui.Divider(c)
		// The native table owns the viewport, both scrollbars, column-header
		// actions, row selection, keyboard navigation and accessible labels.
		table := ui.Table(c, &g.state, ui.TableSpec{
			Source: g, Columns: g.columns, FrozenColumns: 1, FitHeadings: true, RowHeight: 24,
			Scrollbar: ui.ID(c.Part("grid-rows")), HorizontalScrollbar: ui.ID(c.Part("grid-columns")),
			ScrollbarLabel:           i18n.Shared(lang, "desktop.scienceGrid.rowsBar"),
			HorizontalScrollbarLabel: i18n.Shared(lang, "desktop.scienceGrid.columnsBar"),
		}).Label(g.page.Name).FillWidth().MinWidth(0).MinHeight(0).Grow(1).Shrink(1).EllipsisTooltip(true)
		if column, clicked := table.HeaderClicked(); clicked && !busy {
			send(g.sorted(column))
		}
		if _, focused := c.Canvas().Focused().In(g.state.Rows()); focused && ui.Shortcut(c, ui.Primary, "c") {
			a.copyScienceRows(g)
		}
		if g.Len() == 0 {
			label := i18n.Shared(lang, "desktop.scienceGrid.empty")
			if g.request.Query != "" {
				label = i18n.Shared(lang, "native.noMatches")
			}
			ui.Text(c, label).FillWidth().TextCenter().PadY(6).Color(a.colors.Subtle)
		}
		ui.Divider(c)
		ui.Row(c).FillWidth().Height(panelHeaderHeight).PadX(6).Gap(4).Items(ui.Center).Shrink(0).Children(func() {
			a.scienceGridPager(c.Part("rows"), g, false, busy, send)
			ui.Divider(c).Height(16)
			a.scienceGridPager(c.Part("columns"), g, true, busy, send)
			ui.Spacer(c)
			if g.selected.Len() > 0 {
				label := i18n.SharedFormat(lang, "desktop.scienceGrid.selected", map[string]string{"count": strconv.Itoa(g.selected.Len())})
				ui.Text(c, label).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(1).Ellipsis().EllipsisTooltip(true)
			}
		})
	})
}

func (a *App) copyScienceRows(g *scienceGrid) {
	if g.selected.Len() == 0 {
		return
	}
	value, err := g.selectionTSV()
	if err != nil {
		a.operationFailed("clipboard_copy", err)
		a.notifyError(i18n.SharedFormat(a.language(), "desktop.files.copyFailed", map[string]string{"reason": treeErrorReason(err)}))
		return
	}
	a.copyMenuText(value)
}

func (a *App) scienceGridToolbar(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := a.language()
	ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(4).Shrink(0).Children(func() {
		ui.Text(c, g.page.Name).Bold().MaxWidthPercent(30).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		ui.Spacer(c)
		if busy {
			ui.Spinner(c).Size(14, 14)
		}
		label := i18n.Shared(lang, "desktop.scienceGrid.filter")
		g.filter.Disabled = busy
		field := ui.TextField(c.Part("filter"), &g.filter, label, label).Icon(icons.Search).
			Action(icons.X, i18n.Shared(lang, "desktop.scienceGrid.clear")).Width(228).MinWidth(0).Shrink(1)
		if field.ActionClicked() && !busy {
			g.filter.SetText("")
			if g.request.Query != "" {
				send(g.filtered(""))
			}
		}
		_, apply := a.toolIconButton(c.Part("apply"), i18n.Shared(lang, "desktop.scienceGrid.apply"), icons.ListFilter, g.request.Query != "", busy || g.filter.Text() == g.request.Query)
		if !busy && (apply || field.Submitted()) {
			send(g.filtered(g.filter.Text()))
		}
		if g.request.SortColumn != 0 {
			label := i18n.SharedFormat(lang, "desktop.scienceGrid.clearSort", map[string]string{"index": strconv.Itoa(g.request.SortColumn)})
			if _, clicked := a.toolIconButton(c.Part("clear-sort"), label, icons.ArrowUpDown, true, busy); clicked {
				next := g.request
				next.SortColumn, next.Descending, next.Offset = 0, false, 0
				send(next)
			}
		}
		if _, clicked := a.toolIconButton(c.Part("copy"), i18n.Shared(lang, "desktop.scienceGrid.copy"), icons.Copy, false, g.selected.Len() == 0); clicked {
			a.copyScienceRows(g)
		}
		if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "ui.refresh"), icons.RefreshCw, false, busy); clicked {
			send(g.request)
		}
	})
}

// Each axis has its own page and can jump directly to a one-based position.
// A column change keeps the same records, filter and absolute sort key.
func (a *App) scienceGridPager(c ui.C, g *scienceGrid, columns, busy bool, send func(datasession.Request)) {
	lang := a.language()
	jump := &g.rowJump
	offset, count, total, step := g.page.Offset, g.Len(), g.page.Total, g.request.Limit
	previous, next := i18n.Shared(lang, "desktop.scienceGrid.previousRows"), i18n.Shared(lang, "desktop.scienceGrid.nextRows")
	prompt := i18n.Shared(lang, "desktop.scienceGrid.jumpRow")
	if columns {
		jump = &g.columnJump
		offset, count, total, step = g.page.ColumnOffset, len(g.page.Columns), g.page.TotalColumns, g.request.ColumnLimit
		previous, next = i18n.Shared(lang, "desktop.scienceGrid.previousColumns"), i18n.Shared(lang, "desktop.scienceGrid.nextColumns")
		prompt = i18n.Shared(lang, "desktop.scienceGrid.jumpColumn")
	}
	first, last := offset+1, offset+count
	if count == 0 {
		first, last = 0, 0
	}
	var label string
	if columns {
		label = i18n.SharedFormat(lang, "desktop.scienceGrid.columns", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last), "total": strconv.Itoa(total)})
	} else {
		label = i18n.SharedFormat(lang, "desktop.scienceGrid.rows", map[string]string{"first": strconv.Itoa(first), "last": strconv.Itoa(last), "total": strconv.Itoa(total)})
	}
	change := func(start int) {
		request := g.request
		if columns {
			request.ColumnOffset = start
		} else {
			request.Offset = start
		}
		send(request)
	}
	ui.Row(c).Items(ui.Center).MinWidth(0).Shrink(1).Children(func() {
		if offset == 0 && total <= count {
			ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).PadX(4).Shrink(1).Ellipsis().EllipsisTooltip(true)
			return
		}
		if _, clicked := a.toolIconButton(c.Part("previous"), previous, icons.ChevronLeft, false, busy || offset == 0); clicked {
			change(max(0, offset-step))
		}
		key := c.Part("range")
		anchor := ui.Row(key).Height(24).Shrink(1).MinWidth(0).PadX(4).Items(ui.Center).
			Radius(a.theme.Metrics.RadiusItem()).
			HitWith(ui.ID(key), label, gfx.HitOptions{
				Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand,
				Expandable: true, Expanded: jump.open,
			}).Tooltip(prompt).Disabled(busy).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active))
		anchor.Children(func() {
			ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
		if anchor.Clicked() {
			jump.open = !jump.open
			jump.input = ""
		}
		if _, clicked := a.toolIconButton(c.Part("next"), next, icons.ChevronRight, false, busy || count == 0 || last >= total); clicked {
			change(last)
		}
		ui.Popover(c, anchor, &jump.open, ui.PopoverSpec{Width: 220, Align: ui.Start}, func() {
			ui.Column(c).FillWidth().Gap(6).Pad(8).Children(func() {
				ui.Text(c, prompt).Bold()
				ui.Row(c).FillWidth().Gap(4).Items(ui.Center).Children(func() {
					field := ui.TextField(c, &jump.input, prompt, strconv.Itoa(first)).Grow(1).MinWidth(0).AutoFocus()
					position, err := strconv.Atoi(jump.input)
					valid := err == nil && position >= 1 && position <= total && !busy
					_, clicked := a.toolIconButton(c.Part("go"), prompt, icons.ArrowRight, false, !valid)
					if valid && (clicked || field.Submitted()) {
						jump.open = false
						change(position - 1)
					}
				})
			})
		})
	})
}
