package workbench

import (
	"errors"
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/ui"
)

const (
	// One provider read. R rejects a page above 1000 rows; the SAS bridge
	// rejects a page above 500. A larger scope is withheld instead of being
	// estimated from the loaded window or stitched from several queries.
	gridProfileRLimit   = 1000
	gridProfileSASLimit = 500
)

type gridProfileScope uint8

const (
	gridProfileScopeLoaded gridProfileScope = iota
	gridProfileScopeMatches
	gridProfileScopeSource
)

// gridProfileRead identifies the column summary a silent read belongs to.
// A newer choice replaces the token, so a late frame cannot replace it.
type gridProfileRead struct {
	token           uint64
	scope           gridProfileScope
	column          int
	name, previewID string
}

var (
	nextProfileToken   atomic.Uint64
	errGridProfileRead = errors.New("grid column summary was not returned")
)

func gridProfileModeOf(col datasession.Column) gridProfileMode {
	switch gridKindOf(col) {
	case gridNumber:
		return gridProfileNumbers
	case gridTextual, gridBoolean, gridCategory, gridDate, gridDateTime, gridTime:
		return gridProfileValues
	default:
		return gridProfileCounts
	}
}

func (p *gridProfileView) accepts(req datasession.Request) bool {
	return p != nil && p.loading && p.read.token != 0 && p.read.token == req.ProfileToken &&
		p.read.scope == p.scope && p.read.column == p.absolute &&
		p.read.name == req.Name && p.read.previewID == req.PreviewID
}

func (p *gridProfileView) install(profile *gridColumnProfile) {
	if profile == nil {
		p.clearSummary()
		p.loading = false
		p.read = gridProfileRead{}
		return
	}
	profile.column = p.local
	p.gridColumnProfile = profile
	p.bars = ui.ListState{}
	p.span = nil
	p.preview = -1
	p.focus = len(profile.bins) > 0
	p.loading = false
	p.failed = false
	p.unavailable = false
	p.read = gridProfileRead{}
}

func (p *gridProfileView) clearSummary() {
	mode := gridProfileCounts
	if p.gridColumnProfile != nil {
		mode = p.mode
	}
	p.gridColumnProfile = &gridColumnProfile{column: p.local, mode: mode}
	p.bars = ui.ListState{}
	p.span = nil
	p.preview = -1
	p.focus = false
}

// Loaded rows are the accepted window. All matches and the source table use
// that window only when it already contains every row of the scope.
func (g *scienceGrid) localProfileColumn(scope gridProfileScope) (*datasession.Table, int, bool) {
	page, p := g.page, g.overview.profile
	if page == nil || p == nil || g.stale || page.Stale {
		return nil, 0, false
	}
	index := p.absolute - page.ColumnOffset - 1
	if p.absolute < 1 || index < 0 || index >= len(page.Columns) {
		return nil, 0, false
	}
	complete := page.Offset == 0 && page.Total >= 0 && len(page.Rows) == page.Total
	switch scope {
	case gridProfileScopeLoaded:
		return page, index, true
	case gridProfileScopeMatches:
		if complete {
			return page, index, true
		}
	case gridProfileScopeSource:
		if g.request.Query == "" && len(g.request.Filters) == 0 && complete &&
			(page.SourceTotal == nil || *page.SourceTotal == page.Total) {
			return page, index, true
		}
	}
	return nil, 0, false
}

func (g *scienceGrid) profileColumnRequest(scope gridProfileScope, sas bool) (datasession.Request, bool) {
	page, p := g.page, g.overview.profile
	if page == nil || p == nil || g.stale || page.Stale || scope == gridProfileScopeLoaded ||
		p.absolute < 1 || p.absolute > page.TotalColumns {
		return datasession.Request{}, false
	}
	limit := gridProfileRLimit
	if sas {
		limit = gridProfileSASLimit
	}
	want := page.Total
	if scope == gridProfileScopeSource {
		if page.SourceTotal != nil {
			want = *page.SourceTotal
		} else if g.request.Query != "" || len(g.request.Filters) > 0 {
			want = -1
		}
	}
	if want == 0 || want > limit {
		return datasession.Request{}, false
	}
	if want > 0 {
		limit = want
	}
	base := g.request
	req := datasession.Request{
		Op: "table", Name: page.Name, PreviewID: page.PreviewID,
		Environment: base.Environment, ObjectPath: slices.Clone(base.ObjectPath), ObjectKey: base.ObjectKey,
		StableOnly: true, Silent: true, ProfileToken: nextProfileToken.Add(1),
		Offset: 0, Limit: limit, ColumnOffset: p.absolute - 1, ColumnLimit: 1,
	}
	if scope == gridProfileScopeMatches {
		req.Query = base.Query
		req.Filters = cloneQueryFilters(base.Filters)
		req.SortKeys = slices.Clone(base.SortKeys)
		req.SortColumn, req.Descending = base.SortColumn, base.Descending
	}
	return req, true
}

// chooseProfileScope installs a summary the accepted window already holds, or
// returns one silent column read. It never changes the grid page or filters.
func (g *scienceGrid) chooseProfileScope(scope gridProfileScope, sas bool) (datasession.Request, bool) {
	p := g.overview.profile
	if p == nil || g.page == nil {
		return datasession.Request{}, false
	}
	p.scope = scope
	p.remote = nil
	p.failed = false
	p.unavailable = false
	p.preview = -1
	// The open summary may already hold this scope. Reuse it instead of
	// reading the column again or replacing the accepted page.
	if scope == gridProfileScopeSource && p.whole != nil && p.wholeScope == scope &&
		!p.wholeLoading && !p.wholeFailed && !p.wholeUnavailable {
		copied := *p.whole
		p.install(&copied)
		return datasession.Request{}, false
	}
	if page, index, ok := g.localProfileColumn(scope); ok {
		p.install(profileGridColumn(page, index, gridProfileModeOf(page.Columns[index])))
		return datasession.Request{}, false
	}
	req, ok := g.profileColumnRequest(scope, sas)
	if !ok {
		p.read = gridProfileRead{}
		p.loading = false
		p.unavailable = true
		p.clearSummary()
		return datasession.Request{}, false
	}
	p.read = gridProfileRead{
		token: req.ProfileToken, scope: scope, column: p.absolute,
		name: g.page.Name, previewID: g.page.PreviewID,
	}
	p.clearSummary()
	p.loading = true
	return req, true
}

func (a *App) gridProfileCanRead() bool {
	return a != nil && a.project != nil && a.project.science.client != nil
}

// prepareWholeProfile keeps the accepted page. It installs a source-table
// summary the page already contains, or returns one silent column read.
// Filters stay on the page summary: this path is the unfiltered source table.
// A source table that does not fit in one read is withheld.
func (g *scienceGrid) prepareWholeProfile(sas bool) (datasession.Request, bool) {
	p, page := g.overview.profile, g.page
	if p == nil || page == nil || p.nested || p.incomplete || p.rows == 0 || page.Total <= 0 ||
		g.stale || page.Stale || g.request.Query != "" || len(g.request.Filters) > 0 {
		return datasession.Request{}, false
	}
	p.wholeScope = gridProfileScopeSource
	if local, index, ok := g.localProfileColumn(gridProfileScopeSource); ok {
		profile := profileGridColumn(local, index, gridProfileModeOf(local.Columns[index]))
		profile.column = p.local
		p.whole = profile
		p.wholeLoading = false
		p.wholeFailed = false
		p.wholeUnavailable = false
		p.wholeRead = gridProfileRead{}
		return datasession.Request{}, false
	}
	req, ok := g.profileColumnRequest(gridProfileScopeSource, sas)
	if !ok {
		// log-exempt: 预期的缺失：源表超过一次读取上限，不用当前页估计全表。
		p.whole = nil
		p.wholeLoading = false
		p.wholeFailed = false
		p.wholeUnavailable = true
		p.wholeRead = gridProfileRead{}
		return datasession.Request{}, false
	}
	return req, true
}

func (g *scienceGrid) armWholeProfile(req datasession.Request) {
	p := g.overview.profile
	if p == nil || g.page == nil || req.ProfileToken == 0 {
		return
	}
	p.wholeScope = gridProfileScopeSource
	p.whole = nil
	p.wholeFailed = false
	p.wholeUnavailable = false
	p.wholeLoading = true
	p.wholeRead = gridProfileRead{
		token: req.ProfileToken, scope: gridProfileScopeSource, column: p.absolute,
		name: g.page.Name, previewID: g.page.PreviewID,
	}
}

func (p *gridProfileView) acceptsWhole(req datasession.Request) bool {
	return p != nil && p.wholeLoading && p.wholeRead.token != 0 && p.wholeRead.token == req.ProfileToken &&
		p.wholeRead.scope == gridProfileScopeSource && p.wholeRead.column == p.absolute &&
		p.wholeRead.name == req.Name && p.wholeRead.previewID == req.PreviewID
}

func (p *gridProfileView) wholePending() bool {
	return p != nil && (p.whole != nil || p.wholeLoading || p.wholeFailed || p.wholeUnavailable)
}

func (g *scienceGrid) finishWholeProfile(req datasession.Request, r datasession.Response) error {
	p := g.overview.profile
	if r.Interrupted {
		p.wholeRead = gridProfileRead{}
		p.wholeLoading = false
		return nil
	}
	if !r.OK || r.Error != "" || r.Table == nil {
		p.wholeRead = gridProfileRead{}
		p.wholeLoading = false
		p.wholeFailed = true
		p.whole = nil
		return errGridProfileRead
	}
	scope := p.wholeRead.scope
	if !gridProfileReadComplete(g, req, r.Table, scope) {
		p.wholeRead = gridProfileRead{}
		p.wholeLoading = false
		p.wholeUnavailable = true
		p.whole = nil
		return nil
	}
	profile := profileGridColumn(r.Table, 0, gridProfileModeOf(r.Table.Columns[0]))
	profile.column = p.local
	p.whole = profile
	p.wholeScope = scope
	p.wholeLoading = false
	p.wholeFailed = false
	p.wholeUnavailable = false
	p.wholeRead = gridProfileRead{}
	return nil
}

func gridProfileReadComplete(g *scienceGrid, req datasession.Request, table *datasession.Table, scope gridProfileScope) bool {
	page, p := g.page, g.overview.profile
	if table == nil || page == nil || p == nil || table.Stale || len(table.RejectedColumns) != 0 ||
		table.Name != req.Name || table.PreviewID != req.PreviewID || table.Offset != 0 ||
		table.ColumnOffset != p.absolute-1 || len(table.Columns) != 1 || table.Total < 0 ||
		len(table.Rows) != table.Total || req.Limit < table.Total {
		return false
	}
	for _, row := range table.Rows {
		if len(row) != 1 {
			return false
		}
	}
	local, inWindow := queryPageColumn(page, p.absolute)
	got := table.Columns[0]
	if !inWindow || got.Name != local.Name || got.Type != local.Type || got.Storage != local.Storage ||
		got.Format != local.Format || got.TimeZone != local.TimeZone || got.Label != local.Label || got.Nested != local.Nested {
		return false
	}
	switch scope {
	case gridProfileScopeMatches:
		return table.Total == page.Total
	case gridProfileScopeSource:
		if len(req.Filters) != 0 || req.Query != "" {
			return false
		}
		if table.SourceTotal != nil && *table.SourceTotal != table.Total {
			return false
		}
		return page.SourceTotal == nil || table.Total == *page.SourceTotal
	default:
		return false
	}
}

// receiveProfile applies a column summary only when it is still the one on
// screen. A closed profile, a different column, or a newer scope ignores it.
func (tab *scienceTableTab) receiveProfile(req datasession.Request, r datasession.Response) error {
	g := &tab.grid
	p := g.overview.profile
	if p == nil || tab.page == nil || g.page != tab.page || g.stale || g.page.Stale ||
		g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return nil
	}
	if p.acceptsWhole(req) {
		return g.finishWholeProfile(req, r)
	}
	if !p.accepts(req) {
		return nil
	}
	if r.Interrupted {
		p.read = gridProfileRead{}
		p.loading = false
		if page, index, ok := g.localProfileColumn(gridProfileScopeLoaded); ok {
			p.scope = gridProfileScopeLoaded
			p.install(profileGridColumn(page, index, gridProfileModeOf(page.Columns[index])))
		} else {
			p.clearSummary()
		}
		return nil
	}
	if !r.OK || r.Error != "" || r.Table == nil {
		p.read = gridProfileRead{}
		p.loading = false
		p.failed = true
		p.clearSummary()
		return errGridProfileRead
	}
	if !gridProfileReadComplete(g, req, r.Table, p.scope) {
		p.read = gridProfileRead{}
		p.loading = false
		p.unavailable = true
		p.clearSummary()
		return nil
	}
	p.install(profileGridColumn(r.Table, 0, gridProfileModeOf(r.Table.Columns[0])))
	return nil
}

func (p *gridProfileView) armCategory(index int) bool {
	if p == nil {
		return false
	}
	p.preview = -1
	if p.loading || p.failed || p.unavailable || p.mode != gridProfileValues || index < 0 || index >= len(p.bins) {
		return false
	}
	bin := p.bins[index]
	if bin.others != 0 || bin.truncated || !validQueryText(bin.value) {
		return false
	}
	p.preview = index
	return true
}

func (p *gridProfileView) categoryRule() (datasession.Filter, bool) {
	if p == nil || p.preview < 0 || p.preview >= len(p.bins) || p.mode != gridProfileValues {
		return datasession.Filter{}, false
	}
	bin := p.bins[p.preview]
	if bin.others != 0 || bin.truncated || !validQueryText(bin.value) {
		return datasession.Filter{}, false
	}
	return datasession.Filter{Column: p.absolute, Op: "in", Values: []string{bin.value}}, true
}

func (p *gridProfileView) cancelCategoryPreview() {
	if p != nil {
		p.preview = -1
	}
}

// A numeric histogram is half-open except for its final interval. Two
// explicit conditions preserve the exclusive endpoint in the query editor;
// a closed interval uses the editor's ordinary between control.
func (g *scienceGrid) profileBinRules(index int) []datasession.Filter {
	return g.profileRangeRules(index, index+1)
}

func (g *scienceGrid) profileRangeRules(first, end int) []datasession.Filter {
	p := g.overview.profile
	if p == nil || p.loading || p.failed || p.unavailable || p.incomplete || p.nested ||
		first < 0 || first >= end || end > len(p.bins) || g.stale || g.page == nil || g.page.Stale ||
		p.local < 0 || p.local >= len(g.page.Columns) || p.absolute != g.page.ColumnOffset+p.local+1 ||
		p.field != g.page.Columns[p.local] {
		return nil
	}
	bin := p.bins[first]
	if bin.truncated || bin.others != 0 {
		return nil
	}
	column := g.page.Columns[p.local]
	rule := datasession.Filter{Column: p.absolute}
	switch p.mode {
	case gridProfileNumbers:
		// Returned cell strings may be rounded. Only a complete stored-value
		// histogram for this field and scope can furnish filter endpoints.
		if p.remote == nil || p.scope == gridProfileScopeLoaded || p.remote != g.sessionProfile(p.scope) ||
			p.gridColumnProfile != &p.remote.gridColumnProfile || !p.remote.hasRange || gridKindOf(column) != gridNumber {
			return nil
		}
		bin.upper = p.bins[end-1].upper
		rule.Value = profileNumberText(bin.lower)
		switch {
		case bin.lower == bin.upper:
			rule.Op = "eq"
		case end == len(p.bins):
			rule.Op, rule.Upper = "between", profileNumberText(bin.upper)
		default:
			rule.Op = "ge"
			return []datasession.Filter{rule, {Column: p.absolute, Op: "lt", Value: profileNumberText(bin.upper)}}
		}
	case gridProfileValues:
		if end != first+1 || !validQueryText(bin.value) {
			return nil
		}
		if gridKindOf(column) == gridBoolean {
			if !slices.Contains(queryBooleans, bin.value) {
				return nil
			}
			rule.Op, rule.Value = "eq", bin.value
		} else {
			rule.Op, rule.Values = "in", []string{bin.value}
		}
	default:
		return nil
	}
	return []datasession.Filter{rule}
}
