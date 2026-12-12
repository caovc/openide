package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The profile lives in the same popover as the column search. Accepting a
// different table page discards the entire overview, including these counts.
type gridProfileView struct {
	*gridColumnProfile
	bars  ui.ListState
	focus bool
}

func (o *gridOverview) showProfile(g *scienceGrid, index int) {
	mode := gridProfileCounts
	switch gridKindOf(g.page.Columns[index]) {
	case gridNumber:
		mode = gridProfileNumbers
	case gridTextual, gridBoolean, gridCategory, gridDate, gridDateTime, gridTime:
		// Formatted SAS dates may look like ordinary serial numbers.
		// Compare their displayed values without interpreting their units.
		mode = gridProfileValues
	}
	o.profile = &gridProfileView{gridColumnProfile: profileGridColumn(g.page, index, mode), focus: true}
}

func (a *App) scienceGridProfile(c ui.C, g *scienceGrid, height float32) {
	o, lang := &g.overview, g.language
	p := o.profile
	ui.Column(c.Part("profile")).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
			back, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.profile, o.refocus = nil, true
			}
			if p.focus && len(p.bins) == 0 {
				c.Canvas().RequestFocusOnce(back.N().ID)
				p.focus = false
			}
			ui.Text(c, g.profileLabel()).Bold().Shrink(0)
			name := strconv.Itoa(g.page.ColumnOffset+p.column+1) + "  " + g.titles[p.column+1]
			ui.Text(c, name).Grow(1).MinWidth(0).Shrink(1).TextEnd().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		})
		ui.Divider(c)
		ui.Scroll(c.Part("statistics")).Scrollbars().FillWidth().MaxHeight(max(88, height-112)).PadX(6).PadY(4).Gap(7).Children(func() {
			note := func(text string) {
				ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			}
			if g.continuous {
				if p.rows == 0 {
					note(i18n.Shared(lang, "desktop.science.grid.scroll.empty"))
					return
				}
				note(i18n.SharedFormat(lang, "desktop.science.grid.scroll.scope", map[string]string{
					"first": strconv.Itoa(g.page.Offset + 1), "last": strconv.Itoa(g.page.Offset + p.rows),
				}))
			} else {
				note(i18n.SharedFormat(lang, "desktop.science.grid.profile.scope", map[string]string{"rows": strconv.Itoa(p.rows)}))
			}
			switch {
			case p.rows == 0:
				note(i18n.Shared(lang, "desktop.science.grid.profile.empty"))
				return
			case p.nested:
				note(i18n.Shared(lang, "desktop.science.grid.profile.nested"))
				return
			case p.incomplete:
				note(i18n.Shared(lang, "desktop.science.grid.profile.incomplete"))
				return
			}
			count := func(k ui.C, label, value string) {
				ui.Row(k).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
					ui.Text(k, label).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
					ui.Text(k, value).Mono().Shrink(0)
				})
			}
			valid := i18n.Shared(lang, "desktop.science.grid.profile.valid")
			if p.mode == gridProfileCounts {
				valid = i18n.Shared(lang, "desktop.science.grid.profile.present")
			}
			count(c.Part("valid"), valid, strconv.Itoa(p.valid))
			count(c.Part("missing"), i18n.Shared(lang, "desktop.science.grid.profile.missing"), profileShare(p.missing, p.rows))
			if p.excluded > 0 {
				note(i18n.SharedFormat(lang, "desktop.science.grid.profile.excluded", map[string]string{"count": strconv.Itoa(p.excluded)}))
			}
			switch {
			case p.missing == p.rows && g.continuous:
				note(i18n.Shared(lang, "desktop.science.grid.scroll.none"))
			case p.missing == p.rows:
				note(i18n.Shared(lang, "desktop.science.grid.profile.none"))
			case p.mode == gridProfileCounts:
				note(i18n.Shared(lang, "desktop.science.grid.profile.countsOnly"))
			case p.valid > 0:
				if p.mode == gridProfileNumbers {
					a.gridProfileMetrics(c, p, lang)
				}
				a.gridProfileDistribution(c, p, lang)
				if p.shortened {
					note(i18n.Shared(lang, "desktop.science.grid.profile.shortened"))
				}
			}
		})
	})
}

func profileShare(n, total int) string {
	return strconv.Itoa(n) + " / " + strconv.Itoa(total) + "  (" + gridProfilePercent(n, total) + ")"
}

func (a *App) gridProfileMetrics(c ui.C, p *gridProfileView, lang i18n.Language) {
	ui.Row(c.Part("summary")).FillWidth().Height(48).Shrink(0).Gap(4).Children(func() {
		metric := func(k ui.C, label string, value float64) {
			ui.Column(k).Grow(1).Basis(0).MinWidth(0).FillHeight().Center().PadX(2).Gap(3).
				Radius(a.theme.Metrics.RadiusItem()).Background(a.colors.Hover).Children(func() {
				ui.Text(k, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth().TextCenter().Ellipsis()
				short, full := strconv.FormatFloat(value, 'g', 6, 64), profileNumberText(value)
				text := ui.Text(k, short).FillWidth().TextCenter().Mono().Ellipsis().EllipsisTooltip(true)
				if short != full {
					text.OverflowTooltip(full)
				}
			})
		}
		metric(c.Part("min"), i18n.Shared(lang, "desktop.science.grid.profile.minimum"), p.minimum)
		metric(c.Part("mean"), i18n.Shared(lang, "desktop.science.grid.profile.mean"), p.mean)
		metric(c.Part("max"), i18n.Shared(lang, "desktop.science.grid.profile.maximum"), p.maximum)
	})
}

func (a *App) gridProfileDistribution(c ui.C, p *gridProfileView, lang i18n.Language) {
	title := i18n.SharedFormat(lang, "desktop.science.grid.profile.histogram", map[string]string{"count": strconv.Itoa(p.valid)})
	if p.mode == gridProfileValues {
		title = i18n.SharedFormat(lang, "desktop.science.grid.profile.frequencies", map[string]string{"count": strconv.Itoa(p.valid), "distinct": strconv.Itoa(p.distinct)})
	}
	ui.Divider(c)
	ui.Paragraph(c, title, 2).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth().Shrink(0)
	label := func(i int) string {
		bin := p.bins[i]
		if bin.others != 0 {
			return i18n.SharedFormat(lang, "desktop.science.grid.profile.other", map[string]string{"count": strconv.Itoa(bin.others)})
		}
		return bin.label
	}
	p.bars.Label = func(i int) string {
		return label(i) + "  ·  " + profileShare(p.bins[i].count, p.valid)
	}
	ui.List(c.Part("distribution"), &p.bars, len(p.bins), func(row ui.ListRow) {
		bin := p.bins[row.Index]
		box := row.Element.FillWidth().Height(27).Items(ui.Center).PadX(5).Gap(5).Radius(a.theme.Metrics.RadiusItem()).Tooltip(p.bars.Label(row.Index))
		if row.Selected() {
			box = box.Background(a.colors.Selection)
		} else {
			box = box.Hover(ui.Look{}.Background(a.colors.Hover))
		}
		box.Children(func() {
			ui.Text(row.C, label(row.Index)).WidthPercent(39).MinWidth(0).Shrink(1).Ellipsis()
			ui.Progress(row.C, float32(bin.count)/float32(p.valid)).Grow(1).Basis(0).MinWidth(0).Height(5)
			ui.Text(row.C, strconv.Itoa(bin.count)).Mono().Width(27).Shrink(0).TextEnd()
			ui.Text(row.C, gridProfilePercent(bin.count, p.valid)).Mono().Width(48).Shrink(0).TextEnd()
		})
	}).FillWidth().Height(float32(27 * len(p.bins))).Shrink(0).Label(title)
	if p.focus {
		p.bars.Select(0)
		c.Canvas().RequestFocusOnce(p.bars.RowID(0))
		p.focus = false
	}
	if i := p.bars.Selected(); i >= 0 && i < len(p.bins) {
		// Keyboard users get the same bounds, denominator and percentage as
		// the hover tooltip even when a narrow row elides its label.
		ui.Paragraph(c, p.bars.Label(i), 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
	}
}
