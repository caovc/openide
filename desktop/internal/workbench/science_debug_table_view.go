package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/rdebugtable"
	"github.com/vivaui/viva/ui"
)

func (a *App) debugRTableDialog(c ui.C, p *project) {
	v := &p.debug.vars
	t := v.table
	if t == nil {
		return
	}
	if !t.open || !t.current() {
		v.closeRTable()
		return
	}
	lang := a.language()
	// The inspector and copy buttons become focusable on selection.
	// Keep the keyboard in the table when those actions first enable.
	spec := ui.ModalSpec{Width: 960, Height: 600}
	if rows := t.grid.state.Rows(); rows != 0 && t.pending == "" && t.failure == nil && t.grid.tableLen() > 0 {
		spec.InitialFocus = rows.At(0)
	}
	ui.Modal(c, &t.open, i18n.Shared(lang, "desktop.science.debug.table.modal"), spec, func() {
		ui.Container(c.Part("body")).Fill().MinHeight(0).MinWidth(0).Clip().Children(func() {
			g := &t.grid
			ready := g.page != nil && t.pending == "" && t.failure == nil
			ui.Row(c.Part("title")).FillWidth().MinWidth(0).Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(4).Children(func() {
				ui.Text(c, t.title).Bold().MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
				if !ready {
					return
				}
				_, ok, nested := g.copyableCell()
				if _, clicked := a.toolIconButton(c.Part("value"), i18n.Shared(lang, "desktop.science.debug.table.details"), icons.FileText, g.inspecting, !ok); clicked {
					if g.inspecting {
						g.inspecting = false
					} else {
						g.showDetail()
					}
				}
				label := i18n.Shared(lang, "desktop.science.grid.copySelection")
				if ok && g.selected.Len() == 1 && g.cells.anchorColumn > 0 && g.cells.anchorColumn == g.active {
					label = gridCopyCellLabel(lang, nested)
				}
				if _, clicked := a.toolIconButton(c.Part("copy"), label, icons.Copy, false, g.selected.Len() == 0); clicked {
					a.copyScienceSelection(g)
				}
				a.gridActionsMenu(c.Part("actions"), g, i18n.Shared(lang, "desktop.files.viewOptions"), func(menu *ui.MenuItems, _ float32) {
					a.gridSelectPageAction(c, menu, g)
					menu.Separator()
					a.gridDisplayActions(menu, g)
				})
			})
			ui.Divider(c)
			if !ready {
				a.panelMessage(c, t.status(lang), a.colors.Subtle)
				return
			}
			// Page changes must use the guarded frame and binding. In
			// particular a table request cannot escape into a live console.
			send := func(req datasession.Request) {
				page := g.page
				c.After(func() {
					if g.page == page {
						a.readDebugRTable(p, t, rdebugtable.Window{Name: t.binding.name, Row: req.Offset, Column: req.ColumnOffset})
					}
				})
			}
			ui.Row(c.Part("frame")).FillWidth().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().
				Draw(func(dc *ui.DrawContext) { g.viewport = dc.Rect.Width }).Children(func() {
				a.scienceGridTable(c.Part("data"), g, true, nil, nil)
			})
			if g.inspecting {
				a.debugRTableValue(c.Part("content"), t)
			}
			ui.Divider(c)
			axes := func() {
				a.scienceGridPager(c.Part("rows"), g, false, false, send)
				a.scienceGridPager(c.Part("columns"), g, true, false, send)
			}
			if c.AtLeast(ui.Width(420)) {
				ui.Row(c.Part("pages")).FillWidth().Height(panelHeaderHeight).Shrink(0).PadX(4).Items(ui.Center).Gap(8).Children(func() {
					axes()
					if c.AtLeast(ui.Width(660)) {
						ui.Spacer(c)
						ui.Text(c, i18n.Shared(lang, "desktop.science.debug.table.scope")).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().Shrink(1)
					}
				})
			} else {
				ui.Column(c.Part("pages")).FillWidth().MinWidth(0).PadY(4).Gap(2).Shrink(0).Children(axes)
			}
		})
	}, func() {
		if ui.Button(c.Part("close"), i18n.Shared(lang, "ui.close")).Outline().Clicked() {
			t.open = false
		}
	})
	if !t.open && v.table == t {
		v.closeRTable()
	}
}

func (a *App) debugRTableValue(c ui.C, t *debugRTable) {
	g := &t.grid
	value, ok, nested := g.copyableCell()
	if !ok {
		g.inspecting = false
		return
	}
	if value == "" {
		value = i18n.Shared(g.language, "desktop.scienceGrid.emptyString")
	}
	if value != t.detailValue {
		t.detailValue = value
		t.detail.load(value, 0)
	}
	ui.Divider(c)
	ui.Column(c.Part("detail")).FillWidth().Height(132).MinHeight(0).Shrink(1).PadX(6).Clip().Children(func() {
		ui.Row(c.Part("heading")).FillWidth().Height(26).Shrink(0).Items(ui.Center).Gap(6).Children(func() {
			title := g.selectionLabel()
			if nested {
				title = i18n.Shared(g.language, "desktop.science.grid.preview.summaryOnly")
			}
			ui.Text(c, title).Grow(1).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
			if _, clicked := a.toolIconButton(c.Part("hide"), i18n.Shared(g.language, "desktop.scienceGrid.close"), icons.X, false, false); clicked {
				g.inspecting = false
			}
		})
		ui.Column(c.Part("text")).FillWidth().Grow(1).MinHeight(0).Clip().Children(func() {
			a.gridPagedText(c, &t.detail, value, t.title, nil)
		})
	})
}
