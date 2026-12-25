package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// gridFilterUndo remembers the accepted search, filters and sort from before
// the last Apply. The loaded page stays in place until a later reply; this
// record has no row count.
type gridFilterUndo struct {
	before, after datasession.Request
}

func gridQuerySnapshot(req datasession.Request) datasession.Request {
	return datasession.Request{
		Query:       req.Query,
		Limit:       req.Limit,
		Filters:     cloneQueryFilters(req.Filters),
		FilterDraft: cloneQueryFilters(req.FilterDraft),
		SortColumn:  req.SortColumn,
		Descending:  req.Descending,
		SortKeys:    slices.Clone(req.SortKeys),
	}
}

func sameGridQuery(a, b datasession.Request) bool {
	return a.Query == b.Query && a.Limit == b.Limit && a.SortColumn == b.SortColumn && a.Descending == b.Descending &&
		slices.Equal(a.SortKeys, b.SortKeys) && sameGridFilters(a.Filters, b.Filters) && sameGridFilters(a.FilterDraft, b.FilterDraft)
}

func sameGridFilters(a, b []datasession.Filter) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Paused != b[i].Paused || a[i].Column != b[i].Column || a[i].Op != b[i].Op || a[i].Value != b[i].Value ||
			a[i].Upper != b[i].Upper || a[i].Group != b[i].Group || a[i].Or != b[i].Or || a[i].GroupOr != b[i].GroupOr ||
			!slices.Equal(a[i].Values, b[i].Values) {
			return false
		}
	}
	return true
}

// offerFilterUndo arms one undo when Apply changes the accepted query.
// Applying the same query again drops the previous step.
func (g *scienceGrid) offerFilterUndo(before, after datasession.Request) {
	if g == nil || sameGridQuery(before, after) {
		if g != nil {
			g.filterUndo = nil
		}
		return
	}
	g.filterUndo = &gridFilterUndo{before: gridQuerySnapshot(before), after: gridQuerySnapshot(after)}
}

// noteFilterUndo keeps the step only when this page is still the query Apply
// sent. A different table, or a later sort or filter, drops it.
func (g *scienceGrid) noteFilterUndo(differentSource bool) {
	if g.filterUndo == nil {
		return
	}
	if differentSource || !sameGridQuery(g.request, g.filterUndo.after) {
		g.filterUndo = nil
	}
}

// A paint only needs to know whether Undo is available. Copy the saved
// filter and sort operands only when the user actually invokes it.
func (g *scienceGrid) canUndoGridFilter() bool {
	return g != nil && g.filterUndo != nil && g.page != nil && !g.stale && !g.page.Stale && sameGridQuery(g.request, g.filterUndo.after)
}

// undoFilterRequest repeats the query from before Apply on the current column
// window, starting at the first row. It does not change the loaded page.
func (g *scienceGrid) undoFilterRequest() (datasession.Request, bool) {
	if !g.canUndoGridFilter() {
		return datasession.Request{}, false
	}
	u := g.filterUndo
	next := g.request
	next.Op = "table"
	next.Offset = 0
	next.Refresh = false
	next.ColumnGuards = nil
	next.ScrollRows = false
	next.ScrollKey = 0
	next.AgentCall = ""
	next.FlowStep = ""
	next.Silent = false
	next.Code = ""
	next.Query = u.before.Query
	next.Limit = u.before.Limit
	if next.Limit <= 0 {
		next.Limit = g.request.Limit
	}
	next.Filters = cloneQueryFilters(u.before.Filters)
	next.FilterDraft = cloneQueryFilters(u.before.FilterDraft)
	next.SortColumn = u.before.SortColumn
	next.Descending = u.before.Descending
	next.SortKeys = slices.Clone(u.before.SortKeys)
	return next, true
}
