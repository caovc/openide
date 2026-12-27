package workbench

import (
	"math"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// A session summary belongs to exactly one accepted column and scope.
// Keep the page summary independent. Switching scopes can reuse a completed
// answer, including an explicit stop, without transferring the column.
type gridMatchedProfile struct {
	gridColumnProfile
	token                                   uint64
	answered, truncated, failed             bool
	hasCounts, hasMean, hasRange, hasFences bool
	outside                                 int
	outsideRows                             []int
	returned                                []datasession.ProfileCount
}

// Column-profile replies stay on the desktop. The interpreter never sees the token.
var scienceColumnProfileToken atomic.Uint64

func columnProfileMeanText(mean float64) string {
	return strconv.FormatFloat(mean, 'g', 6, 64)
}

// When the table is unfiltered, source and matches have one identity.
// A source read on a filtered page must omit the accepted predicate.
func (g *scienceGrid) sessionProfile(scope gridProfileScope) *gridMatchedProfile {
	p := g.overview.profile
	if scope == gridProfileScopeSource && (g.request.Query != "" || len(g.request.Filters) > 0) {
		return &p.source
	}
	return &p.matched
}

func (p *gridProfileView) displaySessionProfile(m *gridMatchedProfile) {
	p.remote = m
	p.clearSummary()
	p.read = gridProfileRead{}
	p.loading = !m.answered
	p.failed = m.failed
	p.unavailable = false
	if m.answered && !m.failed && !m.truncated && (m.hasCounts || m.nested) {
		p.install(&m.gridColumnProfile)
	}
}

// Automatic comparison on the loaded tab is only needed for a partial
// window. An explicit source/matching request uses stored values, even if
// the whole column fits on the page and its display strings look identical.
func (g *scienceGrid) columnProfileRequest() (datasession.Request, bool) {
	page, p := g.page, g.overview.profile
	if page == nil || p == nil || g.stale || page.Stale || p.nested || p.absolute < 1 ||
		p.matched.token != 0 || p.source.token != 0 || p.columnRange.token != 0 {
		return datasession.Request{}, false
	}
	if p.scope == gridProfileScopeLoaded && page.Offset == 0 && page.Total >= 0 && len(page.Rows) == page.Total {
		return datasession.Request{}, false
	}
	m := g.sessionProfile(p.scope)
	if m.answered {
		return datasession.Request{}, false
	}
	m.token = scienceColumnProfileToken.Add(1)
	req := datasession.Request{
		Op: "columnProfile", Name: page.Name, PreviewID: page.PreviewID,
		ProfileColumn: p.absolute, ColumnToken: m.token,
		Environment: g.request.Environment, ObjectPath: slices.Clone(g.request.ObjectPath), ObjectMembers: slices.Clone(g.request.ObjectMembers),
		StableOnly: true, Silent: true,
	}
	if m == &p.matched {
		req.Query = g.request.Query
		req.Filters = cloneQueryFilters(g.request.Filters)
	}
	return req, true
}

func (a *App) offerColumnProfile(g *scienceGrid, busy bool, send func(datasession.Request)) {
	if send == nil || busy || g == nil || !a.gridProfileCanRead() || a.project.science.active() != &integrations.R {
		return
	}
	if req, ok := g.columnProfileRequest(); ok {
		send(req)
	}
}

// A task may reach the UI queue after a page change, a close, or an
// unrelated session command. Check ownership before using its token.
func (a *App) postGridAnalysis(p *project, tab *scienceTableTab, req datasession.Request) {
	a.post(func(a *App) {
		g := &tab.grid
		if a.project != p || a.closingProject || p.science.tables.open[tab.member] != tab ||
			g.stale || g.page == nil || g.page != tab.page || !g.overview.open {
			return
		}
		var token *uint64
		if scan := g.overview.duplicateScan; req.Op == "duplicateGroups" && scan != nil && scan.token == req.DuplicateToken {
			token = &scan.token
		} else if view := g.overview.profile; req.Op == "columnProfile" && view != nil {
			if req.ColumnToken == view.matched.token {
				token = &view.matched.token
			} else if req.ColumnToken == view.source.token {
				token = &view.source.token
			}
		}
		if token == nil || *token == 0 {
			return
		}
		if p.science.busy {
			*token = 0
			return
		}
		if p.science.client != nil && p.trust.allowed() && p.science.active() == &integrations.R {
			a.sendScienceTo(p, req, tab)
		}
		if !p.science.busy {
			// Do not spin if the source can no longer be read.
			if req.Op == "columnProfile" {
				a.receiveScienceColumnProfile(p, tab, req, datasession.Response{Interrupted: true})
			} else {
				a.receiveScienceDuplicateGroups(p, tab, req, datasession.Response{Interrupted: true})
			}
		}
	})
}

func (m *gridMatchedProfile) accept(g *scienceGrid, req datasession.Request, reply datasession.Response) {
	*m = gridMatchedProfile{answered: true}
	if reply.Interrupted {
		return
	}
	got := reply.ColumnProfile
	if !reply.OK || reply.Error != "" || got == nil || got.Column != req.ProfileColumn || got.Rows < 0 {
		m.failed = true
		return
	}
	m.rows = got.Rows
	// A truncated answer is a stop, never a partial chart.
	if got.Truncated {
		m.truncated = true
		return
	}
	if got.Nested {
		m.nested = true
		return
	}
	if got.Valid != nil && got.Missing != nil {
		m.valid, m.missing = *got.Valid, *got.Missing
		if m.valid < 0 || m.missing < 0 || m.valid > m.rows || m.missing > m.rows-m.valid {
			m.failed = true
			return
		}
		m.hasCounts = true
	} else if got.Rows == 0 {
		m.hasCounts = true
	}
	if got.Excluded != nil && *got.Excluded >= 0 {
		m.excluded = *got.Excluded
	}
	switch got.Mode {
	case "numbers":
		m.mode = gridProfileNumbers
	case "values":
		m.mode = gridProfileValues
	}
	if mean, ok := finiteColumnEndpoint(got.Mean); ok {
		m.mean, m.hasMean = mean, true
	}
	lo, loOK := finiteColumnEndpoint(got.Minimum)
	hi, hiOK := finiteColumnEndpoint(got.Maximum)
	if loOK && hiOK && lo <= hi {
		m.minimum, m.maximum, m.hasRange = lo, hi, true
	}
	q1, ok1 := finiteColumnEndpoint(got.Q1)
	q3, ok3 := finiteColumnEndpoint(got.Q3)
	lower, okLower := finiteColumnEndpoint(got.LowerFence)
	upper, okUpper := finiteColumnEndpoint(got.UpperFence)
	if m.mode == gridProfileNumbers && m.hasCounts && ok1 && ok3 && okLower && okUpper &&
		got.Outside != nil && *got.Outside >= 0 && *got.Outside <= m.valid &&
		lower <= q1 && q1 <= q3 && q3 <= upper {
		m.q1, m.q3, m.lowerFence, m.upperFence = q1, q3, lower, upper
		m.outside = *got.Outside
		m.hasFences, m.fences = true, true
		m.markSourceOutliers(g.page, got.OutsideRows)
	}
	if !m.hasCounts || m.valid == 0 {
		return
	}
	switch m.mode {
	case gridProfileNumbers:
		m.histogram(got.Histogram)
		if got.Distinct != nil && *got.Distinct == 1 {
			m.distinct = 1
		}
	case gridProfileValues:
		m.frequencies(got)
	}
}

// The session returns sorted one-based source positions. Match only rows
// in the accepted window. Numeric formatting, custom row names, sort order
// and the visible page offset are all unsuitable for this lookup.
func (m *gridMatchedProfile) markSourceOutliers(page *datasession.Table, outside []int) {
	if m.outside == 0 || len(outside) != m.outside {
		return
	}
	m.outsideRows = outside
	if len(page.SourceRows) != len(page.Rows) {
		return
	}
	for i, n := range page.SourceRows {
		if n <= 0 {
			continue
		}
		if _, ok := slices.BinarySearch(outside, n); ok {
			if m.marked == nil {
				m.marked = make([]bool, len(page.Rows))
			}
			m.marked[i] = true
		}
	}
}

func (m *gridMatchedProfile) histogram(bins []datasession.ProfileBin) {
	if !m.hasRange || len(bins) == 0 || len(bins) > gridProfileBars {
		return
	}
	remaining, edge := m.valid, m.minimum
	for _, b := range bins {
		if b.Lower != edge || b.Lower > b.Upper || b.Lower == b.Upper && len(bins) > 1 ||
			math.IsInf(b.Upper, 0) || math.IsNaN(b.Upper) || b.Count < 0 || b.Count > remaining {
			return
		}
		edge = b.Upper
		remaining -= b.Count
	}
	if remaining != 0 || edge != m.maximum {
		return
	}
	for i, b := range bins {
		m.bins = append(m.bins, gridNumericBin(b.Lower, b.Upper, b.Count, i == len(bins)-1))
	}
}

// The reading is bounded to the most frequent labels. The last bar accounts
// for every remaining valid observation, including labels outside that list.
func (m *gridMatchedProfile) frequencies(got *datasession.ColumnProfile) {
	if got.Distinct == nil || *got.Distinct < 1 || *got.Distinct > m.valid ||
		len(got.Counts) > *got.Distinct || len(got.Counts) < *got.Distinct && !got.MoreValues {
		return
	}
	shown := *got.Distinct
	if shown > gridProfileBars {
		shown = gridProfileBars - 1
	}
	if len(got.Counts) < shown {
		return
	}
	remaining := m.valid
	for _, item := range got.Counts[:shown] {
		if item.Count < 1 || item.Count > remaining {
			return
		}
		remaining -= item.Count
	}
	other := *got.Distinct - shown
	if remaining < other || other == 0 && remaining != 0 {
		return
	}
	m.distinct = *got.Distinct
	m.bins = make([]gridProfileBin, 0, min(m.distinct, gridProfileBars))
	for _, item := range got.Counts[:shown] {
		bin := gridProfileBin{label: item.Value, count: item.Count, truncated: item.Truncated}
		m.addProfileValue(bin)
	}
	if other > 0 {
		m.bins = append(m.bins, gridProfileBin{others: other, count: remaining})
		if validMoreFrequencies(got.Counts, m.distinct, m.valid) {
			m.returned = got.Counts
		}
	}
}

func (a *App) receiveScienceColumnProfile(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	profile := g.overview.profile
	if profile == nil || g.page == nil || g.page != tab.page || g.stale || g.page.Stale || g.page.Name != req.Name ||
		g.page.PreviewID != req.PreviewID || req.ProfileColumn != profile.absolute || req.Op != "columnProfile" || req.ColumnToken == 0 {
		return
	}
	m := &profile.matched
	if req.ColumnToken != m.token {
		m = &profile.source
	}
	if req.ColumnToken != m.token {
		return
	}
	m.accept(g, req, reply)
	if profile.remote == m {
		profile.displaySessionProfile(m)
	}
	if m.failed {
		a.operationFailed("grid_column_profile", errGridProfileRead)
	}
}

// Compare full R summaries only. The loaded window may be constant while
// later rows are not. Missing-only scopes have their own message. A single
// bar alone proves nothing: adjacent doubles can share one histogram bin.
func (p *gridProfileView) scopeConstantHint(lang i18n.Language) string {
	m := p.remote
	if m == nil || p.gridColumnProfile != &m.gridColumnProfile || p.scope == gridProfileScopeLoaded ||
		!m.answered || m.truncated || m.failed || m.nested || !m.hasCounts || m.excluded != 0 || m.valid < 1 || m.valid != m.rows-m.missing ||
		len(m.bins) != 1 || m.bins[0].count != m.valid || m.bins[0].truncated {
		return ""
	}
	switch m.mode {
	case gridProfileNumbers:
		if m.distinct != 1 || !m.hasRange || m.minimum != m.maximum {
			return ""
		}
	case gridProfileValues:
		// For timestamps, durations and custom classes the displayed
		// strings can coincide even when the underlying values differ.
		if m.distinct != 1 {
			return ""
		}
		switch p.field.Type {
		case "character", "logical", "factor", "ordered":
		default:
			return ""
		}
	default:
		return ""
	}
	if p.scope == gridProfileScopeMatches {
		if m.missing > 0 {
			return i18n.Shared(lang, "desktop.science.grid.profileConstant.matchesPresent")
		}
		return i18n.Shared(lang, "desktop.science.grid.profileConstant.matches")
	}
	if m.missing > 0 {
		return i18n.Shared(lang, "desktop.science.grid.profileConstant.sourcePresent")
	}
	return i18n.Shared(lang, "desktop.science.grid.profileConstant.source")
}

func (a *App) gridColumnProfileSummary(c ui.C, g *scienceGrid) {
	p := g.overview.profile
	if p == nil || p.scope != gridProfileScopeLoaded {
		return
	}
	m, lang := &p.matched, g.language
	// A request still in flight keeps the page summary. Drawing a waiting line
	// here would reflow that summary before the session has answered.
	if !m.answered || (!m.failed && !m.truncated && !m.nested && !m.hasCounts) {
		return
	}
	note := func(text string) {
		ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
	}
	ui.Column(c.Part("column-profile")).FillWidth().Gap(4).Children(func() {
		switch {
		case m.failed:
			note(i18n.Shared(lang, "desktop.science.grid.profileScope.failed"))
		case m.truncated:
			// Fence figures carried beside the stop flag stay off this line.
			note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.truncated", map[string]string{
				"rows": strconv.Itoa(m.rows),
			}))
		case m.nested:
			note(i18n.Shared(lang, "desktop.science.grid.profile.nested"))
		case m.hasCounts:
			note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.matches", map[string]string{
				"rows": strconv.Itoa(m.rows), "valid": strconv.Itoa(m.valid), "missing": strconv.Itoa(m.missing),
			}))
			if m.hasMean {
				note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.mean", map[string]string{
					"mean": columnProfileMeanText(m.mean),
				}))
			}
			if m.hasFences {
				note(i18n.SharedFormat(lang, "desktop.science.grid.columnProfile.fences", map[string]string{
					"q1": columnProfileMeanText(m.q1), "q3": columnProfileMeanText(m.q3),
					"lower": columnProfileMeanText(m.lowerFence), "upper": columnProfileMeanText(m.upperFence),
					"outside": strconv.Itoa(m.outside),
				}))
			}
		}
	})
	ui.Divider(c)
}
