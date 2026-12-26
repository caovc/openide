package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// A cell, selection or histogram bin narrows the entire accepted query.
// Prepending C to A OR B without parentheses would also retain every B.
// Preserve the original draft, including paused rules, until Apply.
func gridIntersectFilters(existing []datasession.Filter, additions ...datasession.Filter) ([]datasession.Filter, bool) {
	if len(additions) == 0 || len(existing)+len(additions) > queryMaxFilters || datasession.ValidateFilterGroups(existing) != nil {
		return nil, false
	}
	// The caller supplies one term: one or more bounds joined by AND,
	// or an OR group such as "selected values or missing".
	if datasession.ValidateFilterGroups(additions) != nil {
		return nil, false
	}
	group := additions[0].Group
	for _, f := range additions {
		if f.Paused || f.Group != group || (group == 0 && f.Or) {
			return nil, false
		}
	}
	var boundaries []int
	allOr := true
	for i := 1; i < len(existing); i++ {
		if !filterJoinsWithOr(existing, i) {
			allOr = false
			continue
		}
		if existing[i].Group == 0 || existing[i].Group != existing[i-1].Group {
			boundaries = append(boundaries, i)
		}
	}
	saved := cloneQueryFilters(existing)
	if len(boundaries) > 0 && allOr {
		// An OR chain fits in a single pair of parentheses, even when
		// some choices are temporarily paused. Do not duplicate any rule.
		for i := range saved {
			saved[i].Group, saved[i].GroupOr, saved[i].Or = 1, false, i > 0
		}
		boundaries = nil
	}
	if len(saved)+(len(boundaries)+1)*len(additions) > queryMaxFilters {
		return nil, false
	}
	if len(boundaries) > 0 && !slices.ContainsFunc(saved[:boundaries[0]], func(f datasession.Filter) bool { return !f.Paused }) {
		// A standalone new term before an entirely paused first branch
		// would allow rows that match none of the remaining branches.
		return nil, false
	}
	used := [queryMaxFilters + 1]bool{}
	for _, f := range saved {
		used[f.Group] = true
	}
	result := make([]datasession.Filter, 0, len(saved)+(len(boundaries)+1)*len(additions))
	add := func() {
		next := cloneQueryFilters(additions)
		if group != 0 {
			// There are at most eight leaves. Every extra group therefore
			// has a free ID, even when saved IDs are sparse or include 8.
			id := 1 + slices.Index(used[1:], false)
			used[id] = true
			for i := range next {
				next[i].Group = id
			}
		}
		result = append(result, next...)
	}
	add()
	// For a disjunction of conjunctions distribute the intersection.
	// Place the copies at branch ends so a paused OR leader remains
	// paused and no new connector is introduced when that leaf is dropped.
	for i, f := range saved {
		result = append(result, f)
		if len(boundaries) > 0 && (i+1 == len(saved) || slices.Contains(boundaries[1:], i+1)) {
			add()
		}
	}
	return result, true
}

func (g *scienceGrid) openGridIntersection(additions ...datasession.Filter) bool {
	if g.stale || g.page == nil || g.page.Stale || g.open {
		return false
	}
	draft, ok := gridIntersectFilters(gridSavedFilters(g.request), additions...)
	if !ok {
		return false
	}
	g.openColumnQuery(0)
	if !g.open {
		return false
	}
	// A freshly filtered reference is neither in the ordinary window
	// nor among the previously accepted filter and sort columns.
	for _, addition := range additions {
		n := addition.Column
		if _, ok := queryLoadedColumn(g.page, n); ok && !slices.Contains(g.scienceQuery.columns, n) {
			g.scienceQuery.columns = append(g.scienceQuery.columns, n)
		}
	}
	g.filters = draft
	return true
}
