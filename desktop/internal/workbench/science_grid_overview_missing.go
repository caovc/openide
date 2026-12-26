package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The catalog may contain thousands of columns, but only the current
// column window has cells. Retain counts and ordinals for that window,
// never labels or source values for individual rows.
type gridOverviewRates struct {
	page        *datasession.Table
	rows, base  int
	sas         bool
	items       []gridOverviewRate
	ranked      []int
	unavailable string
}

type gridOverviewRate struct {
	percent, label string
	ratio          float32
}

func (g *scienceGrid) canOrderMissing() bool {
	return g != nil && g.page != nil && !g.stale && !g.page.Stale && len(g.page.Rows) > 0 && len(g.page.Columns) > 0
}

func (r *gridOverviewRates) current(g *scienceGrid) bool {
	if r == nil || !g.canOrderMissing() || r.page != g.page || r.sas != g.overview.sas || r.rows != len(g.page.Rows) {
		return false
	}
	_, offset := g.overviewColumns()
	return r.base == g.page.ColumnOffset-offset
}

func (o *gridOverview) updateRates(g *scienceGrid) {
	if !g.canOrderMissing() {
		o.rates, o.order = nil, gridOverviewSchema
		return
	}
	_, offset := g.overviewColumns()
	q := gridQualityOf(g)
	r := &gridOverviewRates{
		page: q.page, rows: q.rows, base: g.page.ColumnOffset - offset, sas: o.sas,
		items: make([]gridOverviewRate, len(q.columns)), ranked: make([]int, 0, len(q.columns)),
		unavailable: i18n.Shared(g.language, "desktop.science.grid.quality.unavailable"),
	}
	name := i18n.Shared(g.language, "desktop.science.grid.profile.missing")
	for _, item := range q.columns {
		if item.defined {
			percent := gridProfilePercent(item.missing, item.rows)
			r.items[item.index] = gridOverviewRate{
				percent: percent, ratio: float32(item.missing) / float32(item.rows),
				label: name + " " + item.share + " (" + percent + ")",
			}
			r.ranked = append(r.ranked, r.base+item.index)
		}
	}
	o.rates = r
}

func (r *gridOverviewRates) rate(index int) gridOverviewRate {
	if local := index - r.base; local >= 0 && local < len(r.items) {
		return r.items[local]
	}
	return gridOverviewRate{}
}

func (r *gridOverviewRates) label(index int, name string) string {
	if r == nil {
		return name
	}
	label := r.rate(index).label
	if label == "" {
		label = r.unavailable
	}
	return name + "  ·  " + label
}

// The quality scan already ranked every measured field. Intersect it
// with the search, then keep all unmeasured fields in catalog order.
func (r *gridOverviewRates) arrange(dst, matches []int) []int {
	if r == nil {
		return dst
	}
	if cap(dst) < len(matches) {
		dst = make([]int, 0, len(matches))
	}
	for _, index := range r.ranked {
		if _, found := slices.BinarySearch(matches, index); found {
			dst = append(dst, index)
		}
	}
	for _, index := range matches {
		if r.rate(index).percent == "" {
			dst = append(dst, index)
		}
	}
	return dst
}

func (a *App) gridOverviewRateScope(c ui.C, g *scienceGrid) float32 {
	label := i18n.Shared(g.language, "desktop.science.grid.catalog.orderMissingScope")
	ui.Paragraph(c, label, 2).FillWidth().PadX(6).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
	if c.Bounds().Width < 260 {
		return 42
	}
	return 24
}

func (a *App) gridOverviewRateRow(c ui.C, g *scienceGrid, index int, col datasession.Column, absolute int, detail gfx.Color, width float32) {
	rate := g.overview.rates.rate(index)
	if width >= 242 {
		icon, color := a.scienceColumnIcon(col)
		ui.Icon(c, icon).Size(16, 16).Shrink(0).Color(color)
	}
	ui.Text(c, g.overviewTitle(col, absolute)).MinWidth(0).Shrink(1).Grow(1).Ellipsis()
	if rate.percent == "" {
		rate.percent = "—"
	} else if width >= 282 {
		ui.Progress(c, rate.ratio).Width(42).Height(4).Shrink(0)
	}
	ui.Text(c, rate.percent).FontSize(a.theme.Metrics.FontSizeS).Color(detail).Shrink(0)
	ui.Text(c, "#"+strconv.Itoa(absolute)).Color(detail).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
}
