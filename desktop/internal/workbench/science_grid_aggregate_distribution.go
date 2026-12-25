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

// Store only the five rendered rows at most. The temporary frequency map,
// numeric samples and full cell text must not outlive the calculation.
type gridAggregateChart struct {
	breakdown, title, note string
	items                  []gridAggregateBar
	list                   ui.ListState
}

type gridAggregateBar struct {
	name, count, percent, description string
	fraction                          float32
}

// Only the explicit Distribution tab needs a histogram. Gather references
// for the selected rows in one ordinary or projected column, then reuse the
// same interval boundaries and tie handling as the column profile.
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
	sasText := (s.sas || col.Length > 0) && gridKindOf(col) == gridTextual
	values := make([]*string, len(s.rows))
	rows := make([][]*string, len(values))
	for i, row := range s.rows {
		v, present := gridFieldValue(s.page, row, s.column)
		if !present {
			d.note = i18n.Shared(s.lang, "desktop.science.grid.profile.incomplete")
			return d
		}
		if v != nil && (!sasText || strings.Trim(*v, " ") != "") {
			values[i] = v
		}
		rows[i] = values[i : i+1]
	}
	p := profileGridColumn(&datasession.Table{Columns: []datasession.Column{col}, Rows: rows}, 0, mode)
	if p.incomplete || p.valid <= 0 || p.valid+p.missing+p.excluded != len(rows) {
		d.note = i18n.Shared(s.lang, "desktop.science.grid.profile.incomplete")
		return d
	}
	if mode == gridProfileNumbers {
		d.title = i18n.SharedFormat(s.lang, "desktop.science.grid.profile.histogram", map[string]string{"count": strconv.Itoa(p.valid)})
	} else {
		d.title = i18n.SharedFormat(s.lang, "desktop.science.grid.profile.frequencies", map[string]string{"count": strconv.Itoa(p.valid), "distinct": strconv.Itoa(p.distinct)})
	}
	d.items = make([]gridAggregateBar, len(p.bins))
	for i, bin := range p.bins {
		name := bin.label
		if bin.others != 0 {
			name = i18n.SharedFormat(s.lang, "desktop.science.grid.profile.other", map[string]string{"count": strconv.Itoa(bin.others)})
		}
		d.items[i] = gridAggregateBar{
			name: name, count: strconv.Itoa(bin.count), percent: gridProfilePercent(bin.count, p.valid),
			description: name + "  ·  " + profileShare(bin.count, p.valid), fraction: float32(bin.count) / float32(p.valid),
		}
	}
	d.list.Label = func(i int) string {
		if i < 0 || i >= len(d.items) {
			return ""
		}
		return d.items[i].description
	}
	if p.shortened {
		d.note = i18n.Shared(s.lang, "desktop.science.grid.profile.shortened")
	} else if p.excluded != 0 {
		d.note = s.note
	}
	return d
}

func (a *App) gridAggregateTabs(c ui.C, s *gridAggregate, width float32) {
	tabs := ui.Tabs(c, &s.distribution, []bool{false, true}, func(chart bool) string {
		if chart {
			return i18n.Shared(s.lang, "desktop.science.grid.aggregate.distribution")
		}
		return i18n.Shared(s.lang, "desktop.science.grid.aggregate.metrics")
	}).FillWidth().Height(30).Shrink(0).TabIcons(func(i int) gfx.Icon {
		if i == 1 {
			return icons.ChartColumn
		}
		return icons.Sigma
	})
	if width < 242 {
		tabs.TabIconOnly()
	}
}

func (a *App) gridAggregateDistribution(c ui.C, s *gridAggregate, height float32) {
	d := s.distributionChart()
	small := a.theme.Metrics.FontSizeS
	ui.Scroll(c.Part("chart")).Scrollbars().FillWidth().MaxHeight(max(64, height-178)).Gap(4).Children(func() {
		if d.breakdown != "" {
			ui.Paragraph(c, d.breakdown, 0).FillWidth().FontSize(small).PadX(5).Shrink(0)
		}
		if d.title != "" {
			ui.Paragraph(c, d.title, 0).FillWidth().Color(a.colors.Subtle).FontSize(small).PadX(5).Shrink(0)
		}
		if len(d.items) > 0 {
			const rowHeight = 34
			ui.List(c.Part("bins"), &d.list, len(d.items), func(row ui.ListRow) {
				bar := d.items[row.Index]
				box := row.Element.Column().FillWidth().Height(rowHeight).PadX(5).PadY(4).Gap(3).Radius(a.theme.Metrics.RadiusItem()).Tooltip(bar.description)
				if row.Selected() {
					box = box.Background(a.colors.Selection)
				} else {
					box = box.Hover(ui.Look{}.Background(a.colors.Hover))
				}
				box.Children(func() {
					ui.Row(row.C).FillWidth().Items(ui.Center).Gap(7).Height(18).Children(func() {
						ui.Text(row.C, bar.name).MinWidth(0).Grow(1).Shrink(1).Ellipsis()
						ui.Text(row.C, bar.count).Mono().FontSize(small).TextEnd().Shrink(0)
						ui.Text(row.C, bar.percent).Mono().FontSize(small).Width(48).TextEnd().Color(a.colors.Subtle).Shrink(0)
					})
					ui.Progress(row.C, bar.fraction).FillWidth().Height(4).Shrink(0)
				})
			}).Label(d.title).FillWidth().Height(float32(rowHeight * len(d.items))).Shrink(0)
			if i := d.list.Selected(); i >= 0 && i < len(d.items) {
				ui.Paragraph(c, d.items[i].description, 0).FillWidth().FontSize(small).PadX(5).Shrink(0)
			}
		}
		if d.note != "" {
			ui.Paragraph(c, d.note, 0).FillWidth().FontSize(small).PadX(5).Color(a.colors.Subtle).Shrink(0)
		}
	})
}
