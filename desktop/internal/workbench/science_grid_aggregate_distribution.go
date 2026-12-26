package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep up to five bins. Exact category keys borrow the accepted page's
// immutable strings. No samples, frequency map or new cell text is retained.
type gridAggregateChart struct {
	breakdown, title, note string
	items                  []gridAggregateBar
	bins                   []gridProfileBin
	list                   ui.ListState
}

type gridAggregateBar struct {
	name, count, percent, description string
	fraction                          float32
}

// Use only the selected cells of the current column, including a projected
// pin. The ordinary selection summary never builds a histogram.
func (s *gridAggregate) distributionChart() *gridAggregateChart {
	if s.chart != nil {
		return s.chart
	}
	d := &gridAggregateChart{}
	s.chart = d
	if s.values[metricValid] == "" {
		d.note = s.note
		return d
	}
	excluded := s.values[metricExcluded]
	if excluded == "" {
		excluded = "0"
	}
	d.breakdown = i18n.SharedFormat(s.lang, "desktop.science.grid.aggregate.breakdown", map[string]string{
		"valid": s.values[metricValid], "missing": s.values[metricMissing], "excluded": excluded,
	})
	col := gridField(s.page, s.column)
	mode := gridProfileModeOf(col)
	if mode == gridProfileCounts {
		d.note = s.note
		return d
	}
	if s.values[metricValid] == "0" {
		d.note = i18n.Shared(s.lang, "desktop.science.grid.aggregate.noValid")
		if s.values[metricExcluded] != "" {
			d.note += "\n" + s.note
		}
		return d
	}
	p := profileGridRows(s.page, s.column-1, mode, s.sas, s.rows)
	if p.incomplete || p.valid <= 0 || p.valid+p.missing+p.excluded != len(s.rows) {
		d.note = i18n.Shared(s.lang, "desktop.science.grid.profile.incomplete")
		return d
	}
	d.setBars(p, s.lang)
	d.bins = p.bins
	if p.shortened {
		d.note = i18n.Shared(s.lang, "desktop.science.grid.profile.shortened")
	} else if p.excluded != 0 {
		d.note = s.note
	}
	return d
}

// The selection summary and the column profile use the same captions,
// denominators and accessible descriptions, each from its own distribution.
func (d *gridAggregateChart) setBars(p *gridColumnProfile, lang i18n.Language) {
	if p.mode == gridProfileNumbers {
		d.title = i18n.SharedFormat(lang, "desktop.science.grid.profile.histogram", map[string]string{"count": strconv.Itoa(p.valid)})
	} else {
		d.title = i18n.SharedFormat(lang, "desktop.science.grid.profile.frequencies", map[string]string{"count": strconv.Itoa(p.valid), "distinct": strconv.Itoa(p.distinct)})
	}
	d.items = make([]gridAggregateBar, len(p.bins))
	for i, bin := range p.bins {
		name := bin.label
		if bin.others != 0 {
			name = i18n.SharedFormat(lang, "desktop.science.grid.profile.other", map[string]string{"count": strconv.Itoa(bin.others)})
		}
		d.items[i] = gridAggregateBar{
			name: name, count: strconv.Itoa(bin.count), percent: gridProfilePercent(bin.count, p.valid),
			description: name + "  ·  " + profileShare(bin.count, p.valid), fraction: float32(bin.count) / float32(p.valid),
		}
		if bin.compact != "" {
			d.items[i].name = bin.compact
		}
	}
	d.list.Label = func(i int) string {
		if i < 0 || i >= len(d.items) {
			return ""
		}
		return d.items[i].description
	}
}

func (s *gridAggregate) paneLabel(pane gridAggregatePane) string {
	switch pane {
	case gridSelectionScatter:
		return i18n.Shared(s.lang, "desktop.science.grid.scatter.open")
	case gridSelectionBars:
		return i18n.Shared(s.lang, "desktop.science.grid.aggregate.distribution")
	}
	return i18n.Shared(s.lang, "desktop.science.grid.aggregate.metrics")
}

func (a *App) gridAggregateTabs(c ui.C, s *gridAggregate, width float32, pairs bool) {
	choices := []gridAggregatePane{gridSelectionSummary, gridSelectionBars}
	if pairs {
		choices = append(choices, gridSelectionScatter)
	}
	tabs := ui.Tabs(c, &s.pane, choices, s.paneLabel).FillWidth().Height(30).Shrink(0).TabIcons(func(i int) gfx.Icon {
		switch gridAggregatePane(i) {
		case gridSelectionScatter:
			return icons.ChartScatter
		case gridSelectionBars:
			return icons.ChartColumn
		}
		return icons.Sigma
	})
	if width < 242 || pairs && width < 382 {
		tabs.TabIconOnly()
	}
}

const gridCompactBarHeight = 34

func (a *App) gridCompactBar(row ui.ListRow, bar gridAggregateBar, selected bool) {
	small := a.theme.Metrics.FontSizeS
	box := row.Element.Column().FillWidth().Height(gridCompactBarHeight).PadX(3).PadY(4).Gap(3).Radius(a.theme.Metrics.RadiusItem()).Tooltip(bar.description)
	if selected {
		box = box.Background(a.colors.Selection)
	} else {
		box = box.Hover(ui.Look{}.Background(a.colors.Hover))
	}
	box.Children(func() {
		ui.Row(row.C).FillWidth().Items(ui.Center).Gap(4).Height(18).Children(func() {
			ui.Text(row.C, bar.name).FontSize(small).MinWidth(0).Grow(1).Shrink(1).Ellipsis()
			ui.Text(row.C, bar.count).Mono().FontSize(small).TextEnd().Shrink(0)
			ui.Text(row.C, bar.percent).Mono().FontSize(small).MinWidth(38).TextEnd().Color(a.colors.Subtle).Shrink(0)
		})
		ui.Progress(row.C, bar.fraction).FillWidth().Height(4).Shrink(0)
	})
}

func (a *App) gridAggregateDistribution(c ui.C, g *scienceGrid, height float32) {
	s := &g.aggregate
	d := s.distributionChart()
	if len(d.items) > 0 {
		height -= 28
	}
	small := a.theme.Metrics.FontSizeS
	ui.Scroll(c.Part("chart")).Scrollbars().FillWidth().MaxHeight(max(64, height-178)).Gap(4).Children(func() {
		if d.breakdown != "" {
			ui.Paragraph(c, d.breakdown, 0).FillWidth().FontSize(small).PadX(5).Shrink(0)
		}
		if d.title != "" {
			ui.Paragraph(c, d.title, 0).FillWidth().Color(a.colors.Subtle).FontSize(small).PadX(5).Shrink(0)
		}
		if len(d.items) > 0 {
			ui.List(c.Part("bins"), &d.list, len(d.items), func(row ui.ListRow) {
				a.gridCompactBar(row, d.items[row.Index], row.Selected())
			}).Label(d.title).FillWidth().Height(float32(gridCompactBarHeight * len(d.items))).Shrink(0)
			if d.list.Selected() < 0 {
				d.list.Select(0)
			}
			if i := d.list.Selected(); i >= 0 && i < len(d.items) {
				ui.Paragraph(c, d.items[i].description, 0).FillWidth().FontSize(small).PadX(5).Shrink(0)
			}
		}
		if d.note != "" {
			ui.Paragraph(c, d.note, 0).FillWidth().FontSize(small).PadX(5).Color(a.colors.Subtle).Shrink(0)
		}
	})
	if len(d.items) > 0 {
		a.gridAggregateBarAction(c.Part("bar-selection"), g, d)
	}
}
