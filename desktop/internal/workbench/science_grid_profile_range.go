package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The handles snap to bin boundaries, never to rounded data values.
// [first, end) indexes whole bins. Their last upper edge is inclusive only
// when the selection reaches the end of the distribution.
type gridProfileRange struct {
	slider            ui.RangeSliderState
	first, end        int
	lang              i18n.Language
	interval, summary string
}

func (p *gridProfileView) syncProfileRange(lang i18n.Language) bool {
	if p.loading || p.failed || p.unavailable || p.incomplete || p.nested || p.mode != gridProfileNumbers || len(p.bins) < 2 || p.valid == 0 {
		p.span = nil
		return false
	}
	if p.span == nil {
		p.span = &gridProfileRange{}
		p.setProfileRange(0, 1, lang)
		return false
	}
	s := p.span
	lo, hi := int(s.slider.Low), int(s.slider.High)
	if lo == s.first && hi == s.end && s.lang == lang {
		return false
	}
	// The shared control allows its handles to touch. Keep a full bin on
	// the stationary side, so touching never produces an empty interval.
	if lo != s.first {
		lo = min(lo, hi-1)
	} else {
		hi = max(hi, lo+1)
	}
	moved := lo != s.first || hi != s.end
	p.setProfileRange(lo, hi, lang)
	// A click on any row, even the one used to start a range, returns
	// to a single bin. Do not keep a second, hidden row selection.
	if hi == lo+1 {
		p.bars.Select(lo)
	} else {
		p.bars.Select(-1)
	}
	return moved
}

func (p *gridProfileView) chooseProfileBin(index int, lang i18n.Language) {
	if p.span != nil && index >= 0 && index < len(p.bins) {
		p.setProfileRange(index, index+1, lang)
		return
	}
	p.armCategory(index)
}

func (p *gridProfileView) setProfileRange(first, end int, lang i18n.Language) {
	s := p.span
	s.first, s.end, s.lang = first, end, lang
	count := 0
	for _, bin := range p.bins[first:end] {
		count += bin.count
	}
	last := end == len(p.bins)
	interval := gridNumericBin(p.bins[first].lower, p.bins[end-1].upper, count, last)
	s.interval = interval.label
	share := profileShare(count, p.valid)
	if p.remote == nil {
		// With no draft action the entire line is available. Keep the
		// same interval and share together as on the focused bar.
		share = s.interval + "  ·  " + share
	}
	s.summary = i18n.SharedFormat(lang, "desktop.science.grid.profileRange.selection", map[string]string{
		"scope": gridProfileScopeLabel(lang, p.scope), "share": share,
	})
	slider := &s.slider
	slider.Min, slider.Max, slider.Step = 0, float32(len(p.bins)), 1
	slider.Low, slider.High = float32(first), float32(end)
	slider.LowLabel = i18n.Shared(lang, "desktop.science.grid.profileRange.lower")
	slider.HighLabel = i18n.Shared(lang, "desktop.science.grid.profileRange.upper")
	if last {
		slider.HighLabel = i18n.Shared(lang, "desktop.science.grid.profileRange.last")
	}
	slider.LowValueText, slider.HighValueText = profileNumberText(interval.lower), profileNumberText(interval.upper)
}

func (a *App) gridProfileRangeBar(c ui.C, g *scienceGrid, busy bool) {
	p, lang := g.overview.profile, g.language
	s := p.span
	hint := i18n.Shared(lang, "desktop.science.grid.profileRange.hint")
	if p.remote == nil {
		hint = i18n.Shared(lang, "desktop.science.grid.profileRange.local")
	}
	ui.Divider(c)
	ui.RangeSlider(c.Part("handles"), &s.slider).FillWidth().Height(22).Shrink(0).Tooltip(hint)
	if p.remote == nil {
		if c.Bounds().Width < 245 {
			ui.Column(c).FillWidth().Shrink(0).
				HitWith(ui.ID(c.Part("range-summary")), s.summary, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).
				Tooltip(s.summary).Children(func() {
				ui.Paragraph(c, s.summary, 3).FillWidth().PadX(4).Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
			})
			return
		}
		ui.Text(c, s.summary).FillWidth().PadX(4).Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().EllipsisTooltip(true)
		return
	}
	ui.Row(c.Part("bounds")).FillWidth().Shrink(0).Items(ui.Center).Gap(5).PadX(4).Children(func() {
		ui.Column(c.Part("selection")).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, s.interval).FillWidth().Mono().Ellipsis().EllipsisTooltip(true)
			ui.Text(c, s.summary).FillWidth().FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
		})
		a.gridDistributionFilter(c, g, busy)
	})
}
