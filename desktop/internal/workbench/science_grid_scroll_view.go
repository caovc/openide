package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Keep the page controls available in both modes. A narrow editor needs
// separate rows for the two axes so each range remains a usable jump target.
func (a *App) scienceGridFooter(c ui.C, g *scienceGrid, locked bool, send func(datasession.Request)) {
	ui.Container(c).FillWidth().Shrink(0).MinWidth(0).Children(func() {
		stacked := !c.AtLeast(ui.Width(352))
		line := func(content func()) {
			ui.Row(c).FillWidth().Height(panelHeaderHeight).Items(ui.Center).PadX(6).Gap(4).Shrink(0).Children(content)
		}
		rows := func() {
			a.scienceGridScrollToggle(c, g, locked, send)
			a.scienceGridPager(c.Part("rows"), g, false, locked, send)
		}
		columns := func() {
			a.scienceGridPager(c.Part("columns"), g, true, locked, send)
			ui.Spacer(c)
			label, color := "", a.colors.Subtle
			if g.selected.Len() > 0 {
				label = g.selectionLabel()
			} else if g.continuous && g.selectionDropped {
				label, color = i18n.Shared(a.language(), "desktop.science.grid.scroll.selectionCleared"), a.colors.Warning
			}
			if label != "" {
				maxWidth := float32(35)
				if stacked && c.AtLeast(ui.Width(250)) {
					maxWidth = 55
				} else if g.continuous && g.selectionDropped && c.AtLeast(ui.Width(540)) {
					maxWidth = 43
				}
				ui.Text(c, label).Color(color).FontSize(a.theme.Metrics.FontSizeS).
					MinWidth(0).MaxWidthPercent(maxWidth).Shrink(1).Ellipsis().EllipsisTooltip(true)
			}
			a.scienceGridAggregate(c, g)
		}
		if stacked {
			line(rows)
			line(columns)
			return
		}
		line(func() {
			rows()
			ui.Divider(c).Height(16)
			columns()
		})
	})
}

func (a *App) scienceGridScrollToggle(c ui.C, g *scienceGrid, locked bool, send func(datasession.Request)) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.science.grid.scroll.toggle")
	hint := i18n.Shared(lang, "desktop.science.grid.scroll.off")
	if g.continuous {
		hint = i18n.Shared(lang, "desktop.science.grid.scroll.on")
	}
	// Bind the control separately so setContinuous sees the previous mode.
	enabled := ui.State[bool](c, "continuous-rows")
	*enabled = g.continuous
	button := ui.Toggle(c.Part("continuous"), enabled, label).Small().Tooltip(hint).Disabled(locked).Shrink(0)
	wide := c.AtLeast(ui.Width(720))
	if !wide {
		button.Size(shellHideSize, shellHideSize).Pad(0)
	}
	button.Children(func() {
		ui.Row(c).Items(ui.Center).Gap(4).Children(func() {
			ui.Icon(c, icons.ChevronsUpDown).Size(15, 15)
			if wide {
				ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS)
			}
		})
	})
	if !button.Changed() || locked {
		return
	}
	g.setContinuous(*enabled)
	if !*enabled && g.Len() > g.request.Limit {
		// Return from a merged window to an ordinary page without losing
		// the record that was at the top of the viewport.
		request := g.pagingRequest()
		request.Offset = g.scrollTopRow()
		send(request)
	}
}

func (a *App) scienceGridScrollNotice(c ui.C, g *scienceGrid, busy bool) {
	lang := a.language()
	message := g.scrollError
	retry := i18n.Shared(lang, "desktop.science.grid.scroll.retry")
	ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(6).Shrink(0).Background(a.colors.Panel).Children(func() {
		ui.Icon(c, icons.CircleAlert).Size(15, 15).Color(a.colors.Warning).Shrink(0)
		ui.Text(c, message).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if ui.Button(c.Part("retry"), retry).Icon(icons.RefreshCw).Ghost().Small().Shrink(0).Disabled(busy).Clicked() && !busy {
			g.retryScroll()
		}
	})
}
