package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Keep one draft across split resizing. A narrow split opens the same editor
// from a funnel button without trading a row of data for an empty field.
func (a *App) scienceGridRowFilter(c ui.C, g *scienceGrid, width float32, collapsed, busy bool, send func(datasession.Request)) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.scienceGrid.filter")
	id := ui.ID(c.Part("input"))
	g.filter.Disabled = busy
	editor := func() {
		field := ui.TextField(c, &g.filter, label, label, ui.WithID(id)).Width(228).MinWidth(0).Shrink(1)
		if width < 500 {
			field.Grow(1)
		}
		if g.filter.Text() != "" {
			field.Action(icons.X, i18n.Shared(lang, "desktop.scienceGrid.clear"))
		}
		if field.ActionClicked() && !busy {
			g.filter.SetText("")
			if g.request.Query != "" {
				g.filterPopover = false
				send(g.filtered(""))
				return
			}
		}
		dirty := !g.filter.GetEditor().CompositionActive() && g.filter.Text() != g.request.Query
		_, apply := a.toolIconButton(c.Part("apply"), i18n.Shared(lang, "desktop.scienceGrid.apply"), icons.ListFilter, g.request.Query != "", busy || !dirty)
		if !busy && dirty && (apply || field.Submitted()) {
			g.filterPopover = false
			send(g.filtered(g.filter.Text()))
		}
	}
	if !collapsed {
		g.filterPopover = false
		editor()
		return
	}
	anchor, clicked := a.toolIconButton(c.Part("open"), i18n.Shared(lang, "desktop.science.grid.filterRows"), icons.Filter, g.filterPopover || g.filter.Text() != "" || g.request.Query != "", busy)
	if clicked {
		g.filterPopover = !g.filterPopover
	}
	ui.Popover(c, anchor, &g.filterPopover, ui.PopoverSpec{Width: min(320, max(1, width-16)), Padding: 7, Align: ui.Start, InitialFocusID: id}, func() {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(4).Children(editor)
	})
}
