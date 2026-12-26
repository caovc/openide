package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// A session returns up to 32 ranked values. Validate the omitted tail of the
// compact chart too. A shortened value cannot identify a category by prefix.
func validMoreFrequencies(items []datasession.ProfileCount, distinct, valid int) bool {
	if len(items) <= gridProfileBars || len(items) > 32 || distinct < len(items) {
		return false
	}
	remaining, previous := valid, valid
	seen := make(map[string]bool, len(items))
	for _, v := range items {
		if v.Count < 1 || v.Count > remaining || v.Count > previous || !v.Truncated && seen[v.Value] {
			return false
		}
		if !v.Truncated {
			seen[v.Value] = true
		}
		remaining -= v.Count
		previous = v.Count
	}
	omitted := distinct - len(items)
	if omitted == 0 {
		return remaining == 0
	}
	// No omitted value can outrank the last returned category.
	// Compare the ceiling of the mean without an overflowing product.
	return remaining >= omitted && (remaining-1)/omitted < previous
}

type gridFrequencyList struct {
	profile       *gridColumnProfile
	scope         gridProfileScope
	all, shown    []gridProfileBin
	returned      []datasession.ProfileCount
	bars          []gridAggregateBar
	order         []int
	search        ui.Field
	list          ui.ListState
	last, caption string
	focus         bool
}

func (p *gridProfileView) choiceBins() ([]gridProfileBin, int) {
	if f := p.frequencies; f != nil {
		if f.profile != p.gridColumnProfile || f.scope != p.scope {
			return nil, -1
		}
		return f.shown, f.list.Selected()
	}
	return p.bins, p.bars.Selected()
}

// The compact distribution stays untouched. Sort and prepare accessible
// labels only when the user asks to see the remaining categories.
func (p *gridProfileView) openFrequencyList(lang i18n.Language) {
	if p.loading || p.failed || p.incomplete || p.mode != gridProfileValues || p.distinct <= gridProfileBars {
		return
	}
	full := gridColumnProfile{mode: gridProfileValues, distinct: p.distinct, valid: p.valid}
	if p.remote != nil {
		for _, item := range p.remote.returned {
			full.addProfileValue(gridProfileBin{label: item.Value, count: item.Count, truncated: item.Truncated})
		}
	} else {
		ranks := slices.Clone(p.ranks)
		slices.SortStableFunc(ranks, func(a, b gridProfileFrequency) int { return b.count - a.count })
		for _, item := range ranks {
			full.addProfileValue(gridProfileBin{label: item.text, count: item.count})
		}
	}
	if len(full.bins) <= gridProfileBars {
		return
	}
	var chart gridAggregateChart
	chart.setBars(&full, lang)
	p.frequencies = &gridFrequencyList{
		profile: p.gridColumnProfile, scope: p.scope, all: full.bins, bars: chart.items, focus: true,
		caption: gridProfileScopeLabel(lang, p.scope) + " · " + i18n.SharedFormat(lang, "desktop.science.grid.frequency.scope", map[string]string{
			"shown": strconv.Itoa(len(full.bins)), "total": strconv.Itoa(p.distinct), "valid": strconv.Itoa(p.valid),
		}),
	}
	if p.remote != nil {
		p.frequencies.returned = p.remote.returned
	}
	p.preview = -1
}

func (f *gridFrequencyList) filter() bool {
	query := f.search.Text()
	if f.list.Label != nil && query == f.last {
		return false
	}
	f.last = query
	f.order = f.order[:0]
	f.shown = f.shown[:0]
	for i, b := range f.all {
		value := b.value
		if b.truncated {
			// Search the entire returned prefix. The display label is
			// shorter and adds quotation marks and an ellipsis. Keep
			// b.value empty so a prefix can never enter a filter.
			value = f.returned[i].Value
		}
		if strings.Contains(value, query) {
			f.order = append(f.order, i)
			f.shown = append(f.shown, b)
		}
	}
	f.list = ui.ListState{}
	f.list.Label = func(i int) string {
		if i < 0 || i >= len(f.order) {
			return ""
		}
		return f.bars[f.order[i]].description
	}
	return true
}

func (a *App) gridFrequencyBrowser(c ui.C, g *scienceGrid, p *gridProfileView, height float32, busy bool) {
	f, lang := p.frequencies, g.language
	if f.profile != p.gridColumnProfile || f.scope != p.scope || g.stale || g.page == nil || g.page.Stale ||
		p.loadedPage != g.page || p.loadedSAS != g.overview.sas || p.local < 0 || p.local >= len(g.page.Columns) ||
		p.field != g.page.Columns[p.local] || p.absolute != g.page.ColumnOffset+p.local+1 {
		p.frequencies = nil
		return
	}
	ui.Row(c.Part("heading")).FillWidth().Gap(4).Items(ui.Center).Children(func() {
		if _, click := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.analysis.backToProfile"), icons.ChevronLeft, false, false); click {
			p.frequencies = nil
			p.focus = true
			c.Canvas().RequestFrame()
		}
		a.gridProfileField(c, g, p)
	})
	if p.frequencies == nil {
		return
	}
	small := a.theme.Metrics.FontSizeS
	ui.Paragraph(c, f.caption, 3).FillWidth().Shrink(0).FontSize(small).Color(a.colors.Subtle)
	label := i18n.Shared(lang, "desktop.science.grid.frequency.search")
	field := ui.TextField(c.Part("search"), &f.search, label, label).FillWidth().MinWidth(0).Icon(icons.Search)
	if f.focus {
		c.Canvas().RequestFocusOnce(field.N().ID)
		f.focus = false
	}
	if f.search.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
		f.search.SetText("")
	}
	changed := f.filter()
	if len(f.order) == 0 {
		ui.Text(c, i18n.Shared(lang, "native.noMatches")).FillWidth().Ellipsis().Color(a.colors.Subtle)
		return
	}
	rows := min(len(f.order), 9, max(1, int((height-286)/gridCompactBarHeight)))
	ui.List(c.Part("values"), &f.list, len(f.order), func(row ui.ListRow) {
		a.gridCompactBar(row, f.bars[f.order[row.Index]], row.Selected())
	}).Label(f.caption).FillWidth().Height(float32(rows * gridCompactBarHeight)).Scrollbars()
	if changed {
		f.list.Select(0)
	}
	if field.Submitted() {
		c.Canvas().RequestFocusOnce(f.list.RowID(0))
	}
	i := f.list.Selected()
	if i < 0 || i >= len(f.shown) {
		return
	}
	ui.Paragraph(c, f.list.Label(i), 3).FillWidth().Shrink(0).FontSize(small)
	if f.shown[i].truncated {
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.frequency.prefix"), 3).FillWidth().FontSize(small).Color(a.colors.Subtle)
		return
	}
	a.gridDistributionFilter(c.Part("filter"), g, busy)
	a.gridProfileSelectLoaded(c.Part("select"), g, busy)
}
