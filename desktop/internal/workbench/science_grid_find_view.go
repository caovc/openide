package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceGridFindButton(c ui.C, g *scienceGrid) {
	lang := a.language()
	disabled := g.findDisabled()
	label := i18n.Shared(lang, "desktop.science.grid.find.toggle")
	hint := i18n.Shared(lang, "desktop.science.grid.find.hint")
	if _, clicked := a.iconButtonWithTooltip(c, label, hint, icons.Search, g.find.open, disabled); clicked {
		g.toggleFind()
	}
	if g.find.restoreFocus {
		g.find.restoreFocus = false
		if row := g.currentRow(); !disabled && row >= 0 && row < g.Len() && (!g.inspecting || g.viewport >= 580) {
			c.Canvas().RequestFocusOnce(g.state.Rows().At(row))
		}
	}
}

func (g *scienceGrid) findKey(event gfx.KeyEvent) gfx.EventResult {
	f := &g.find
	if event.Release || !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return gfx.EventResult{}
	}
	if editor := f.field.GetEditor(); editor != nil && editor.CompositionActive() {
		return gfx.EventResult{}
	}
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		g.toggleFind()
	case event.Key == gfx.KeyEnter && event.Modifiers == ui.Shift, event.Key == gfx.KeyUp && event.Modifiers == 0:
		g.moveFind(true)
	case (event.Key == gfx.KeyEnter || event.Key == gfx.KeyDown) && event.Modifiers == 0:
		g.moveFind(false)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) scienceGridFindBar(c ui.C, g *scienceGrid) {
	f, lang := &g.find, a.language()
	if !f.open || f.gridFindSession == nil || f.page != g.page || g.stale {
		return
	}
	ui.Container(c).FillWidth().Shrink(0).MinWidth(0).Background(a.colors.Panel).Children(func() {
		id := ui.ID(c.Part("find-cell"))
		stacked := !c.AtLeast(ui.Width(420))
		field := func() {
			label := i18n.Shared(lang, "desktop.science.grid.find.input")
			entry := ui.TextField(c, &f.field, label, label, ui.WithID(id)).MinWidth(0).Grow(1).Basis(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.find.hint")).OnKey(g.findKey)
			if f.field.Text() != "" && entry.Action(icons.X, i18n.Shared(lang, "desktop.science.grid.find.clear")).ActionClicked() {
				f.field.SetText("")
				f.focus = true
			}
			if f.focus {
				c.Canvas().RequestFocusOnce(id)
				f.focus = false
			}
			g.updateFind()
		}
		controls := func() {
			if c.AtLeast(ui.Width(480)) || stacked {
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.find.scope")).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
					Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				if stacked {
					ui.Spacer(c)
				}
			}
			if f.location != "" && c.AtLeast(ui.Width(730)) {
				ui.Divider(c).Height(14)
				ui.Text(c, f.location).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				ui.Divider(c).Height(14)
			}
			if f.count != "" {
				color := a.colors.Text
				if f.total == 0 {
					color = a.colors.Warning
				}
				ui.Text(c, f.count).Color(color).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).MaxWidth(108).Shrink(1).Ellipsis().EllipsisTooltip(true)
			}
			if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.science.grid.find.previous"), icons.ChevronUp, false, f.total == 0); clicked {
				g.moveFind(true)
				c.Canvas().RequestFocusOnce(id)
			}
			if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.grid.find.next"), icons.ChevronDown, false, f.total == 0); clicked {
				g.moveFind(false)
				c.Canvas().RequestFocusOnce(id)
			}
			if _, clicked := a.toolIconButton(c.Part("close"), i18n.Shared(lang, "desktop.science.grid.find.close"), icons.X, false, false); clicked {
				g.toggleFind()
			}
		}
		line := func() ui.Box {
			return ui.Row(c).FillWidth().Height(logToolbarHeight).PadX(6).Gap(4).Items(ui.Center).Shrink(0)
		}
		if stacked {
			line().Children(field)
			line().Height(shellHideSize + 3).Justify(ui.End).Children(controls)
		} else {
			line().Children(func() { field(); controls() })
		}
	})
}
