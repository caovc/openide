package workbench

import (
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/ui"
)

const queryMaxValues = 100

// A new draft (even for the same column of the same page) must not inherit an
// earlier lookup. Tokens stay on the desktop and never reach the interpreter.
var scienceValueToken atomic.Uint64

type scienceQueryValues struct {
	open                                bool
	rule, column                        int
	selected, matches                   []string
	picks                               map[string]bool
	search, submitted                   string
	token                               uint64
	started, more, failed, selectedOnly bool
	list                                ui.ListState
	paste                               *queryPasteDraft
}

func (q *scienceQuery) openQueryValues(i int) {
	if !q.open || q.source == nil || i < 0 || i >= len(q.filters) {
		return
	}
	rule := q.filters[i]
	if rule.Op != "in" && rule.Op != "not_in" {
		return
	}
	q.values = &scienceQueryValues{open: true, rule: i, column: rule.Column, selected: slices.Clone(rule.Values)}
}

func (q *scienceQuery) editingValues(v *scienceQueryValues) bool {
	if v == nil || !v.open || !q.open || q.values != v || v.rule < 0 || v.rule >= len(q.filters) {
		return false
	}
	rule := q.filters[v.rule]
	return rule.Column == v.column && (rule.Op == "in" || rule.Op == "not_in")
}

func (q *scienceQuery) useQueryValues(v *scienceQueryValues) {
	if !q.editingValues(v) || len(v.selected) == 0 || len(v.selected) > queryMaxValues {
		return
	}
	rule := &q.filters[v.rule]
	rule.Value, rule.Upper, rule.Values = "", "", slices.Clone(v.selected)
	q.values = nil
}

// Search the entire column in the accepted table, ignoring all predicates on
// this column. Paging, sorting and uncommitted edits do not restrict choices.
func (g *scienceGrid) queryValuesRequest() (datasession.Request, bool) {
	v := g.values
	if g.page == nil || g.stale || g.page.Stale || g.source != g.page || !g.editingValues(v) || !validQueryText(v.search) {
		return datasession.Request{}, false
	}
	v.started, v.failed, v.more, v.selectedOnly = true, false, false, false
	v.submitted, v.token, v.matches = v.search, scienceValueToken.Add(1), nil
	v.list = ui.ListState{}
	req := datasession.Request{
		Op: "columnValues", Silent: true, ValueToken: v.token,
		Name: g.page.Name, PreviewID: g.page.PreviewID, Query: g.request.Query,
		ValueColumn: v.column, ValueSearch: v.submitted,
	}
	for _, filter := range g.request.Filters {
		if filter.Column != v.column {
			filter.Values = slices.Clone(filter.Values)
			req.Filters = append(req.Filters, filter)
		}
	}
	// Dropping this column can leave the next member's interior OR on a
	// term that is now first. Normalize before the session sees the group.
	req.Filters = datasession.NormalizeFilterGroups(req.Filters)
	return req, true
}

func (a *App) receiveScienceValues(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab || tab.page == nil || tab.page != tab.grid.page {
		return
	}
	g := &tab.grid
	v := g.values
	if req.Op != "columnValues" || !g.editingValues(v) || g.source != tab.page || req.ValueToken == 0 || v.token != req.ValueToken ||
		v.column != req.ValueColumn || v.submitted != req.ValueSearch || tab.page.Name != req.Name || tab.page.PreviewID != req.PreviewID {
		return
	}
	if g.stale || tab.page.Stale || p.selectedScienceTable(p.docs.group) != tab {
		// The lookup finished after focus moved. Returning to the table
		// should reveal the unchanged rule, never a stranded loading state.
		g.values = nil
		return
	}
	v.token = 0
	v.failed = !reply.OK || reply.Error != "" || reply.Interrupted
	if v.failed {
		return
	}
	v.acceptChoices(reply.Values, reply.MoreValues)
}

func (v *scienceQueryValues) acceptChoices(values []string, more bool) {
	v.more = more || len(values) > queryMaxValues
	values = values[:min(len(values), queryMaxValues)]
	v.matches = make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if !validQueryText(value) {
			v.more = true
			continue
		}
		if !seen[value] {
			v.matches = append(v.matches, value)
			seen[value] = true
		}
	}
}

// Preserve selection order for the filter draft. A single small selection
// needs no index, but repeated scans for every painted row can compare many
// long strings when the user selects the full list.
func (v *scienceQueryValues) picked(value string) bool {
	if v.picks == nil {
		if len(v.selected) <= 8 {
			return slices.Contains(v.selected, value)
		}
		v.picks = make(map[string]bool, min(queryMaxValues, cap(v.selected)))
		for _, selected := range v.selected {
			v.picks[selected] = true
		}
	}
	return v.picks[value]
}

func (v *scienceQueryValues) addPick(value string) {
	v.selected = append(v.selected, value)
	if v.picks != nil {
		v.picks[value] = true
	}
}

func (v *scienceQueryValues) toggle(value string) {
	if i := slices.Index(v.selected, value); i >= 0 {
		v.selected = slices.Delete(v.selected, i, i+1)
		delete(v.picks, value)
		if len(v.selected) == 0 {
			v.selectedOnly = false
		}
	} else if len(v.selected) < queryMaxValues && slices.Contains(v.matches, value) {
		v.addPick(value)
	}
}

// The bulk action always refers to this submitted result, never to the
// selections from earlier searches. At the cap a partially checked list
// can still release its checked values, without discarding hidden picks.
func (v *scienceQueryValues) shownAction() (remove, enabled bool) {
	if v.selectedOnly || v.token != 0 || v.failed || v.submitted != v.search || len(v.matches) == 0 {
		return false, false
	}
	full := len(v.selected) >= queryMaxValues
	if !full && len(v.selected) < len(v.matches) {
		return false, true
	}
	checked := 0
	for _, value := range v.matches {
		if v.picked(value) {
			checked++
		}
	}
	remove = checked > 0 && (full || checked == len(v.matches))
	return remove, remove || !full
}

func (v *scienceQueryValues) deselectShown() {
	shown := make(map[string]bool, len(v.matches))
	for _, value := range v.matches {
		shown[value] = true
	}
	v.selected = slices.DeleteFunc(v.selected, func(value string) bool { return shown[value] })
	v.picks = nil
}

func (v *scienceQueryValues) selectShown() {
	free := queryMaxValues - len(v.selected)
	if free <= 0 {
		return
	}
	v.selected = slices.Grow(v.selected, min(free, len(v.matches)))
	for _, value := range v.matches {
		if len(v.selected) == queryMaxValues {
			break
		}
		if !v.picked(value) {
			v.addPick(value)
		}
	}
}

// send schedules work via c.After, so start the lookup in the event that
// opened the picker. A subsequent paint alone must never issue a request.
func (g *scienceGrid) loadQueryValues(send func(datasession.Request)) {
	if g.values != nil && !g.values.started {
		if request, ok := g.queryValuesRequest(); ok {
			send(request)
		}
	}
}
