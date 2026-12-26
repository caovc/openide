package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep the original range label and both page controls. In a narrow group
// the sigma button still exposes the full summary as a tooltip.
func (a *App) scienceGridAggregate(c ui.C, g *scienceGrid) {
	s := &g.aggregate
	if sas := a.gridUsingSAS(); sas != s.sas {
		s.reset()
		s.sas = sas
	}
	if !s.sync(g) {
		return
	}
	title := i18n.Shared(s.lang, "desktop.science.grid.aggregate.open")
	var trigger ui.Box
	if c.AtLeast(ui.Width(920)) {
		trigger = ui.ButtonBase(c.Part("aggregate"), title).Height(shellHideSize).MaxWidthPercent(31).MinWidth(shellHideSize).Shrink(1).
			PadX(5).Items(ui.Center).Gap(5).Radius(a.theme.Metrics.RadiusItem()).
			Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active)).Tooltip(s.hint)
		if s.open {
			trigger.Background(a.colors.Active)
		}
		trigger.Children(func() {
			ui.Icon(c, icons.Sigma).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
			ui.Text(c, s.summary).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Shrink(1).Ellipsis()
		})
		if trigger.Clicked() {
			s.open = !s.open
		}
	} else {
		var clicked bool
		trigger, clicked = a.iconButtonWithTooltip(c.Part("aggregate"), title, s.hint, icons.Sigma, s.open, false)
		if clicked {
			s.open = !s.open
		}
	}
	if !s.open {
		s.pane, s.chart, s.scatter = gridSelectionSummary, nil, nil
		return
	}
	pairs := s.canScatter(g)
	if !pairs && s.pane == gridSelectionScatter {
		s.pane, s.scatter = gridSelectionSummary, nil
	}
	bounds := c.Bounds()
	width := float32(344)
	if pairs {
		width = 392
	}
	spec := ui.PopoverSpec{Side: components.PopoverTop, Align: ui.End, Offset: 4, Padding: 7, Width: min(width, max(1, bounds.Width-16)), ConsumeOutsidePress: true}
	ui.Popover(c.Part("details"), trigger, &s.open, spec, func() {
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Row(c).FillWidth().Items(ui.Center).PadX(5).Gap(6).Height(24).Children(func() {
				ui.Icon(c, icons.Sigma).Size(16, 16).Color(a.colors.Subtle).Shrink(0)
				heading := title
				if spec.Width < 220 && s.pane == gridSelectionScatter {
					heading = i18n.Shared(s.lang, "desktop.science.grid.scatter.open")
				}
				ui.Text(c, heading).Bold().MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				if _, click := a.toolIconButton(c.Part("close"), i18n.Shared(s.lang, "desktop.science.grid.aggregate.close"), icons.X, false, false); click {
					s.open = false
				}
			})
			if !s.open {
				return
			}
			scope, source := s.scope, i18n.Shared(s.lang, "desktop.science.grid.aggregate.source")
			if s.pane == gridSelectionScatter {
				scope = i18n.SharedFormat(s.lang, "desktop.science.grid.scatter.scope", map[string]string{"count": s.values[metricCount]})
				source = i18n.Shared(s.lang, "desktop.science.grid.scatter.hint")
			}
			ui.Text(c, scope).PadX(5).FillWidth().FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().
				HitWith(ui.ID(c.Part("scope")), scope, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Description: source}).
				Tooltip(scope + "\n" + source)
			if s.pane == gridSelectionScatter {
				a.gridScatterAxes(c.Part("axes"), s)
			} else {
				a.gridAggregateColumn(c.Part("column"), s)
			}
			a.gridAggregateTabs(c.Part("views"), s, spec.Width, pairs)
			if s.pane == gridSelectionScatter {
				s.chart = nil
				a.gridScatterView(c.Part("scatter"), g, bounds.Height, spec.Width)
				return
			}
			s.scatter = nil
			if s.pane == gridSelectionBars {
				a.gridAggregateDistribution(c.Part("distribution"), s, bounds.Height)
				return
			}
			s.chart = nil
			ui.Scroll(c.Part("values")).Scrollbars().FillWidth().MaxHeight(max(64, bounds.Height-178)).Gap(1).Children(func() {
				for id := metricCount; id < metricEnd; id++ {
					if s.values[id] != "" {
						a.gridAggregateMetric(c.KeyInt(int(id)), s, id)
					}
				}
				if s.note != "" {
					ui.Paragraph(c, s.note, 0).FillWidth().Shrink(0).Pad(5).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
				}
			})
		})
	})
	if !s.open {
		s.pane, s.chart, s.scatter = gridSelectionSummary, nil, nil
	}
}

func (a *App) gridAggregateColumn(c ui.C, s *gridAggregate) {
	ui.Row(c).FillWidth().Height(30).PadX(4).Items(ui.Center).Gap(4).Children(func() {
		icon, color := a.scienceColumnIcon(gridField(s.page, s.column))
		ui.Icon(c, icon).Size(16, 16).Color(color).Shrink(0)
		if len(s.columns) == 1 {
			ui.Text(c, s.names[0]).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			return
		}
		from := s.column
		ui.Select(c.Part("choose"), &s.column, s.columns, func(column int) string { return s.names[slices.Index(s.columns, column)] }).
			Label(i18n.Shared(s.lang, "desktop.scienceQuery.column")).Grow(1).MinWidth(0).Shrink(1).Changed()
		position := slices.Index(s.columns, s.column)
		if _, click := a.toolIconButton(c.Part("previous"), i18n.Shared(s.lang, "desktop.science.grid.aggregate.previous"), icons.ChevronLeft, false, position <= 0); click {
			s.column = s.columns[position-1]
		}
		if _, click := a.toolIconButton(c.Part("next"), i18n.Shared(s.lang, "desktop.science.grid.aggregate.next"), icons.ChevronRight, false, position < 0 || position+1 >= len(s.columns)); click {
			s.column = s.columns[position+1]
		}
		if from != s.column {
			s.calculate()
		}
	})
}

func (a *App) gridAggregateMetric(c ui.C, s *gridAggregate, id gridMetric) {
	label, value := id.label(s.lang), s.values[id]
	copyLabel := i18n.SharedFormat(s.lang, "desktop.science.grid.aggregate.copy", map[string]string{"metric": label})
	pin := i18n.SharedFormat(s.lang, "desktop.science.grid.aggregate.pin", map[string]string{"metric": label})
	active := s.pinned == id
	if active {
		pin = i18n.Shared(s.lang, "desktop.science.grid.aggregate.unpin")
	}
	ui.Row(c).FillWidth().Height(27).Shrink(0).Items(ui.Center).Gap(3).Children(func() {
		button := ui.ButtonBase(c.Part("copy"), copyLabel).Grow(1).MinWidth(0).FillHeight().PadX(6).Items(ui.Center).Gap(7).
			Radius(a.theme.Metrics.RadiusItem()).Tooltip(copyLabel).
			Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active))
		button.Children(func() {
			ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
			ui.Text(c, value).MinWidth(0).Grow(1).TextEnd().Mono().Ellipsis().EllipsisTooltip(true)
			ui.Icon(c, icons.Copy).Size(14, 14).Color(a.colors.Subtle).Shrink(0)
		})
		if button.Clicked() {
			a.copyMenuText(value)
		}
		if _, clicked := a.toolIconButton(c.Part("pin"), pin, icons.Pin, active, false); clicked {
			if active {
				s.pinned = metricDefault
			} else {
				s.pinned = id
			}
			s.describe()
		}
	})
}
