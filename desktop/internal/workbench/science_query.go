package workbench

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

const (
	queryMaxFilters = 8
	queryMaxSort    = 4 // one primary and up to three secondary keys
)

var queryLimits = []int{50, 100, 250, 500}
var queryOperators = []string{"contains", "eq", "ne", "gt", "ge", "lt", "le", "missing", "present"}

// Retain metadata only for the absolute columns in the accepted request.
// An unrelated horizontal page must not turn dates or booleans into text.
type gridQueryMetadata map[int]datasession.Column

// The dialog keeps paused rules in their original positions. Only active
// predicates are sent to value pickers, live table queries and the agent.
func gridSavedFilters(req datasession.Request) []datasession.Filter {
	if req.FilterDraft != nil {
		return req.FilterDraft
	}
	return req.Filters
}

func gridActiveColumn(req datasession.Request, column int) bool {
	return req.SortColumn == column ||
		slices.ContainsFunc(req.SortKeys, func(k datasession.SortKey) bool { return k.Column == column }) ||
		slices.ContainsFunc(req.Filters, func(f datasession.Filter) bool { return f.Column == column })
}

// A refresh may re-read a different object under the same name. Verify every
// saved ordinal, including keys from column pages no longer on screen.
func gridRuleColumns(req datasession.Request) []int {
	var columns []int
	add := func(column int) {
		if !slices.Contains(columns, column) {
			columns = append(columns, column)
		}
	}
	for _, rule := range gridSavedFilters(req) {
		add(rule.Column)
	}
	if req.SortColumn != 0 {
		add(req.SortColumn)
	}
	for _, key := range req.SortKeys {
		add(key.Column)
	}
	return columns
}

// followRemappedColumns retargets saved rules to ordinals already named
// on a loaded refresh page. It does not request another page. A list that
// repeats an ordinal, points a field at itself, or names a loaded column
// differently is ignored, so one bad entry cannot move part of a compound
// condition. Rejected columns are not followed: that page dropped every rule.
func followRemappedColumns(req datasession.Request, page *datasession.Table) (datasession.Request, map[int]int, bool) {
	if page == nil || len(page.RemappedColumns) == 0 || len(page.RejectedColumns) > 0 {
		return req, nil, false
	}
	from := make(map[int]int, len(page.RemappedColumns))
	index := make(map[int]int, len(page.RemappedColumns))
	for _, item := range page.RemappedColumns {
		if item.Column < 1 || item.To < 1 || item.Column == item.To {
			return req, nil, false
		}
		if _, ok := index[item.Column]; ok {
			return req, nil, false
		}
		if _, ok := from[item.To]; ok {
			return req, nil, false
		}
		if column, ok := queryPageColumn(page, item.To); ok && item.Name != "" && column.Name != item.Name {
			return req, nil, false
		}
		index[item.Column] = item.To
		from[item.To] = item.Column
	}
	shift := func(n int) int {
		if to, ok := index[n]; ok {
			return to
		}
		return n
	}
	req.Filters = shiftQueryFilters(req.Filters, shift)
	req.FilterDraft = shiftQueryFilters(req.FilterDraft, shift)
	req.SortColumn = shift(req.SortColumn)
	if req.SortKeys != nil {
		keys := slices.Clone(req.SortKeys)
		for i := range keys {
			keys[i].Column = shift(keys[i].Column)
		}
		req.SortKeys = keys
	}
	return req, from, true
}

func shiftQueryFilters(in []datasession.Filter, shift func(int) int) []datasession.Filter {
	if in == nil {
		return nil
	}
	out := make([]datasession.Filter, len(in))
	for i, rule := range in {
		rule.Column = shift(rule.Column)
		out[i] = rule
	}
	return out
}

func clearGridRules(req *datasession.Request) {
	req.FilterDraft = nil
	req.Filters, req.SortKeys, req.ColumnGuards = nil, nil, nil
	req.SortColumn, req.Descending = 0, false
	req.Offset, req.ColumnOffset = 0, 0
}

// Page navigation keeps the accepted query, including paused rules. A
// bridge requires either all column identities or none. Preserve ordinal
// paging for legacy results and fields without a unique name.
func (g *scienceGrid) pagingRequest() datasession.Request {
	req := g.request
	req.ColumnGuards = nil
	if g.page != nil && g.page.QueryVersion == 1 && req.PreviewID == "" {
		if guards, rejected := g.refreshColumns(); len(rejected) == 0 {
			req.ColumnGuards = guards
		}
	}
	return req
}

func (g *scienceGrid) refreshRequest() datasession.Request {
	req := g.request
	req.Refresh, req.ColumnGuards = true, nil
	if req.PreviewID != "" {
		return req
	}
	if g.stale {
		// Both axes can shrink independently after code runs.
		req.Offset, req.ColumnOffset = 0, 0
	}
	guards, rejected := g.refreshColumns()
	if len(rejected) > 0 {
		// An unidentified key cannot be sent even as part of a larger
		// query. Keep only the table-wide text search and page sizes.
		clearGridRules(&req)
	} else {
		req.ColumnGuards = guards
	}
	return req
}

func (g *scienceGrid) refreshColumns() (guards []datasession.ColumnGuard, rejected []int) {
	q := scienceQuery{source: g.page, metadata: g.queryMetadata}
	for _, n := range gridRuleColumns(g.request) {
		col := q.queryColumn(n)
		if n < 1 || col.Name == "" || col.Type == "" || col.Ambiguous {
			rejected = append(rejected, n)
			continue
		}
		guards = append(guards, datasession.ColumnGuard{
			Paused: !gridActiveColumn(g.request, n),
			Column: n, Name: col.Name, Type: col.Type, Storage: col.Storage, Format: col.Format, TimeZone: col.TimeZone, Nested: col.Nested,
		})
	}
	return guards, rejected
}

func (g *scienceGrid) rejectedNames(ordinals []int) string {
	q := scienceQuery{source: g.page, metadata: g.queryMetadata}
	names := make([]string, 0, len(ordinals))
	for _, n := range ordinals {
		label := "#" + strconv.Itoa(n)
		if name := q.queryColumn(n).Name; name != "" {
			label += " " + gridText(name)
		}
		names = append(names, label)
	}
	return strings.Join(names, ", ")
}

func (g *scienceGrid) remappedSource(page *datasession.Table, to int) (int, bool) {
	if g == nil || g.remapPage != page || to < 1 {
		return 0, false
	}
	from, ok := g.remapFrom[to]
	return from, ok && from >= 1 && from != to
}

func queryPageColumn(page *datasession.Table, n int) (datasession.Column, bool) {
	if page != nil {
		if i := n - page.ColumnOffset - 1; i >= 0 && i < len(page.Columns) {
			return page.Columns[i], true
		}
	}
	return datasession.Column{}, false
}

// A projected pin can contribute to a filter without becoming part of the
// ordinary column window. Preserve its type when an applied filter outlives
// the pin, just as when the user pages past an ordinary filtered field.
func queryLoadedColumn(page *datasession.Table, n int) (datasession.Column, bool) {
	if col, ok := queryPageColumn(page, n); ok {
		return col, true
	}
	if page != nil && page.PinVersion == 1 && n > 0 && n <= page.TotalColumns {
		for _, pin := range page.PinColumns {
			if pin.Column == n && !pin.Field.Nested && len(pin.Values) == len(page.Rows) {
				return pin.Field, true
			}
		}
	}
	return datasession.Column{}, false
}

func (g *scienceGrid) acceptQueryMetadata(page *datasession.Table, request datasession.Request, differentSource bool) gridQueryMetadata {
	if len(gridSavedFilters(request)) == 0 && request.SortColumn == 0 {
		return nil
	}
	next := make(gridQueryMetadata)
	keep := func(n int) {
		if n < 1 || n > max(page.TotalColumns, page.ColumnOffset+len(page.Columns)) {
			return
		}
		column, ok := queryLoadedColumn(page, n)
		if !ok && !differentSource {
			// A field that left this window keeps the identity it had at
			// the ordinal named in the loaded remap, not whatever now
			// sits at the new ordinal on the previous page.
			if from, moved := g.remappedSource(page, n); moved {
				column, ok = g.queryMetadata[from]
				if !ok {
					column, ok = queryLoadedColumn(g.page, from)
				}
			} else {
				column, ok = queryLoadedColumn(g.page, n)
				if !ok {
					column, ok = g.queryMetadata[n]
				}
			}
		}
		if ok {
			next[n] = column
		}
	}
	for _, rule := range gridSavedFilters(request) {
		keep(rule.Column)
	}
	keep(request.SortColumn)
	for _, key := range request.SortKeys {
		keep(key.Column)
	}
	return next
}

// The dialog is a draft. Its indices are absolute, including rules for
// columns on a different page. Only scienceGrid.accept changes the grid.
type scienceQuery struct {
	open     bool
	source   *datasession.Table
	metadata gridQueryMetadata
	columns  []int
	filters  []datasession.Filter
	legacy   []datasession.Filter
	values   *scienceQueryValues
	order    []datasession.SortKey
	limit    int
	query    string
	// groupPreview is a remove-group or and/or switch shown before it
	// changes the draft. The draft itself stays in place until confirm.
	groupPreview *queryGroupPreview
}

type queryGroupPreview struct {
	action string
	index  int
	group  int
}

func (g *scienceGrid) columnFiltered(column int) bool {
	if g.page == nil || column < 1 || column > len(g.page.Columns) {
		return false
	}
	for _, rule := range g.request.Filters {
		if rule.Column == g.page.ColumnOffset+column {
			return true
		}
	}
	return false
}

// Column zero opens the toolbar dialog without inserting a condition.
func (g *scienceGrid) openColumnQuery(column int) {
	page := g.page
	if g.stale || page == nil || column < 0 || column > len(page.Columns) {
		return
	}
	r, q := g.request, &g.scienceQuery
	*q = scienceQuery{open: true, source: page, metadata: maps.Clone(g.queryMetadata), limit: r.Limit, filters: cloneQueryFilters(gridSavedFilters(r))}
	q.query = r.Query
	if !slices.Contains(queryLimits, q.limit) {
		q.limit = 100
	}
	if r.SortColumn > 0 {
		q.order = append(q.order, datasession.SortKey{Column: r.SortColumn, Descending: r.Descending})
		q.order = append(q.order, r.SortKeys...)
	}
	for i := range page.Columns {
		q.columns = append(q.columns, page.ColumnOffset+i+1)
	}
	addSaved := func(n int) {
		if !slices.Contains(q.columns, n) {
			q.columns = append(q.columns, n)
		}
	}
	for _, rule := range q.filters {
		addSaved(rule.Column)
		// An older query may have matched a formatted number as text.
		// Preserve its operator without offering it on new conditions.
		if slices.Contains(queryOperators, rule.Op) && !slices.Contains(queryOpsFor(q.kind(rule.Column)), rule.Op) {
			q.legacy = append(q.legacy, datasession.Filter{Column: rule.Column, Op: rule.Op})
		}
	}
	for _, key := range q.order {
		addSaved(key.Column)
	}
	if column > 0 && len(q.filters) < queryMaxFilters && !slices.ContainsFunc(q.filters, func(f datasession.Filter) bool {
		return f.Column == page.ColumnOffset+column
	}) {
		q.filters = append(q.filters, q.newFilter(page.ColumnOffset+column))
	}
}

func (q *scienceQuery) queryColumn(n int) datasession.Column {
	if column, ok := queryLoadedColumn(q.source, n); ok {
		return column
	}
	return q.metadata[n]
}

func (q *scienceQuery) columnName(lang i18n.Language, n int) string {
	if name := q.queryColumn(n).Name; name != "" {
		// Ordinals distinguish duplicate names and remain stable across pages.
		return strconv.Itoa(n) + "  " + gridText(name)
	}
	return i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(n)})
}

func (q *scienceQuery) nextSortColumn() int {
	for _, column := range q.columns {
		if !slices.ContainsFunc(q.order, func(key datasession.SortKey) bool { return key.Column == column }) {
			return column
		}
	}
	return 0
}

func queryHasValue(op string) bool { return op != "present" && op != "missing" }

func validQueryText(value string) bool {
	if len(value) > 3*512 || !utf8.ValidString(value) {
		return false
	}
	units := 0
	for _, r := range value {
		units += utf16.RuneLen(r)
		if units > 512 || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (q *scienceQuery) problem(lang i18n.Language) string {
	if q.source == nil || len(q.order) > queryMaxSort || len(q.filters) > queryMaxFilters {
		return i18n.Shared(lang, "desktop.scienceQuery.invalidColumn")
	}
	valid := func(n int) bool {
		return n > 0 && n <= max(q.source.TotalColumns, q.source.ColumnOffset+len(q.source.Columns))
	}
	for i, rule := range q.filters {
		if !valid(rule.Column) {
			return i18n.Shared(lang, "desktop.scienceQuery.invalidColumn")
		}
		if rule.Paused {
			continue
		}
		if problem := q.filterProblem(lang, rule); problem != "" {
			return i18n.SharedFormat(lang, "desktop.scienceQuery.issue", map[string]string{
				"index": strconv.Itoa(i + 1), "message": problem,
			})
		}
	}
	if _, active := q.preparedFilters(); datasession.ValidateFilterGroups(active) != nil {
		return i18n.Shared(lang, "desktop.scienceQuery.invalidGroup")
	}
	for i, key := range q.order {
		if !valid(key.Column) {
			return i18n.Shared(lang, "desktop.scienceQuery.invalidColumn")
		}
		for _, prior := range q.order[:i] {
			if prior.Column == key.Column {
				return i18n.Shared(lang, "desktop.scienceQuery.duplicate")
			}
		}
	}
	return ""
}

func (q *scienceQuery) preparedFilters() (draft, active []datasession.Filter) {
	draft = cloneQueryFilters(q.filters)
	for i := range draft {
		trimQueryFilter(&draft[i])
	}
	var kept []datasession.Filter
	for _, rule := range draft {
		if !rule.Paused {
			kept = append(kept, rule)
		}
	}
	return draft, datasession.NormalizeFilterGroups(kept)
}

func (q *scienceQuery) applied(base datasession.Request) datasession.Request {
	base.Offset, base.Limit, base.Refresh = 0, q.limit, false
	base.Query = q.query
	base.Filters, base.FilterDraft = nil, nil
	draft, active := q.preparedFilters()
	for _, rule := range draft {
		if rule.Paused {
			base.FilterDraft = draft
			break
		}
	}
	base.Filters = active
	base.SortColumn, base.Descending, base.SortKeys = 0, false, nil
	if len(q.order) > 0 {
		base.SortColumn, base.Descending = q.order[0].Column, q.order[0].Descending
		base.SortKeys = slices.Clone(q.order[1:])
	}
	return base
}

func filterGroupEdge(filters []datasession.Filter, i int) (open, close bool) {
	if i < 0 || i >= len(filters) || filters[i].Group == 0 {
		return false, false
	}
	group := filters[i].Group
	open = i == 0 || filters[i-1].Group != group
	close = i+1 == len(filters) || filters[i+1].Group != group
	return open, close
}

func filterJoinsWithOr(filters []datasession.Filter, i int) bool {
	if i <= 0 || i >= len(filters) {
		return false
	}
	if filters[i].Group > 0 && filters[i].Group == filters[i-1].Group {
		return filters[i].Or
	}
	if filters[i].Group > 0 {
		return filters[i].GroupOr
	}
	return filters[i].Or
}

func canJoinFilterGroup(filters []datasession.Filter, i int) bool {
	if i < 0 || i+1 >= len(filters) {
		return false
	}
	left, right := filters[i].Group, filters[i+1].Group
	if left > 0 && right == left {
		return false
	}
	return left == 0 || right == 0
}

// connectorSwitch reports the connector in front of filter i and whether the
// user can flip it. The first term has nothing to join, so it stays AND.
func connectorSwitch(filters []datasession.Filter, i int) (or bool, ok bool) {
	if i <= 0 || i >= len(filters) {
		return false, false
	}
	if filters[i].Group > 0 && filters[i].Group == filters[i-1].Group {
		return filters[i].Or, true
	}
	start := i
	if filters[i].Group > 0 {
		for start > 0 && filters[start-1].Group == filters[i].Group {
			start--
		}
	}
	if start == 0 {
		return false, false
	}
	return filterJoinsWithOr(filters, i), true
}

func joinFilterWithNext(filters []datasession.Filter, index int) []datasession.Filter {
	if !canJoinFilterGroup(filters, index) {
		return cloneQueryFilters(filters)
	}
	next := cloneQueryFilters(filters)
	left, right := next[index].Group, next[index+1].Group
	id := left
	if id == 0 {
		id = right
	}
	if id == 0 {
		id = 1
		for _, rule := range next {
			if rule.Group >= id {
				id = rule.Group + 1
			}
		}
	}
	if next[index].Group == 0 {
		next[index].GroupOr = next[index].Or
		next[index].Or = false
	}
	interior := true
	if left > 0 || right > 0 {
		existing := left
		if existing == 0 {
			existing = right
		}
		members := 0
		interior = false
		for _, rule := range filters {
			if rule.Group != existing {
				continue
			}
			members++
			if rule.Or {
				interior = true
			}
		}
		if members < 2 {
			interior = true
		}
	}
	next[index].Group = id
	next[index+1].Group = id
	next[index+1].GroupOr = next[index].GroupOr
	next[index+1].Or = interior
	if right > 0 {
		for j := index + 2; j < len(next); j++ {
			if next[j].Group != right {
				break
			}
			next[j].Group = id
			next[j].GroupOr = next[index].GroupOr
		}
	}
	return datasession.NormalizeFilterGroups(next)
}

func releaseFilterGroup(filters []datasession.Filter, group int) []datasession.Filter {
	if group <= 0 {
		return cloneQueryFilters(filters)
	}
	next := cloneQueryFilters(filters)
	first := true
	for i := range next {
		if next[i].Group != group {
			continue
		}
		if first {
			next[i].Or = next[i].GroupOr
			first = false
		}
		next[i].Group = 0
		next[i].GroupOr = false
	}
	return datasession.NormalizeFilterGroups(next)
}

func toggleFilterConnector(filters []datasession.Filter, index int) []datasession.Filter {
	if _, ok := connectorSwitch(filters, index); !ok {
		return cloneQueryFilters(filters)
	}
	next := cloneQueryFilters(filters)
	if next[index].Group > 0 && next[index].Group == next[index-1].Group {
		want := !next[index].Or
		group := next[index].Group
		seen := false
		for j := range next {
			if next[j].Group != group {
				continue
			}
			if !seen {
				seen = true
				next[j].Or = false
				continue
			}
			next[j].Or = want
		}
		return datasession.NormalizeFilterGroups(next)
	}
	if next[index].Group > 0 {
		want := !next[index].GroupOr
		group := next[index].Group
		for j := range next {
			if next[j].Group == group {
				next[j].GroupOr = want
			}
		}
		return datasession.NormalizeFilterGroups(next)
	}
	next[index].Or = !next[index].Or
	return datasession.NormalizeFilterGroups(next)
}

func (q *scienceQuery) joinWithNext(index int) {
	q.filters = joinFilterWithNext(q.filters, index)
	q.groupPreview = nil
}

func (q *scienceQuery) stageRelease(group int) {
	q.groupPreview = &queryGroupPreview{action: "release", group: group}
}

func (q *scienceQuery) stageConnector(index int) {
	q.groupPreview = &queryGroupPreview{action: "connector", index: index}
}

func (q *scienceQuery) previewFilters() []datasession.Filter {
	preview := q.groupPreview
	if preview == nil {
		return nil
	}
	switch preview.action {
	case "release":
		if !slices.ContainsFunc(q.filters, func(rule datasession.Filter) bool { return rule.Group == preview.group }) {
			return nil
		}
		return releaseFilterGroup(q.filters, preview.group)
	case "connector":
		if _, ok := connectorSwitch(q.filters, preview.index); !ok {
			return nil
		}
		return toggleFilterConnector(q.filters, preview.index)
	default:
		return nil
	}
}

func (q *scienceQuery) confirmGroupPreview() {
	if next := q.previewFilters(); next != nil {
		q.filters = next
	}
	q.groupPreview = nil
}

func filterJoinWord(lang i18n.Language, or bool) string {
	if or {
		return i18n.Shared(lang, "desktop.scienceQuery.or")
	}
	return i18n.Shared(lang, "desktop.scienceQuery.and")
}

func (q *scienceQuery) filterFormula(lang i18n.Language, filters []datasession.Filter) string {
	var b strings.Builder
	for i, rule := range filters {
		if i > 0 {
			b.WriteByte(' ')
			b.WriteString(filterJoinWord(lang, filterJoinsWithOr(filters, i)))
			b.WriteByte(' ')
		}
		open, close := filterGroupEdge(filters, i)
		if open {
			b.WriteByte('(')
		}
		b.WriteString(q.columnName(lang, rule.Column))
		b.WriteByte(' ')
		b.WriteString(gridRuleLabel(lang, rule))
		if close {
			b.WriteByte(')')
		}
	}
	return b.String()
}

func (a *App) scienceQueryButton(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	q := &g.scienceQuery
	title := i18n.Shared(a.language(), "desktop.scienceQuery.title")
	active := len(gridSavedFilters(g.request)) > 0 || g.request.SortColumn > 0 || g.request.Limit != 100
	if _, clicked := a.toolIconButton(c.Part("advanced"), title, icons.ArrowDownAZ, active || q.open, busy); clicked {
		g.openColumnQuery(0)
	}
	if !q.open {
		return
	}
	if q.source != g.page {
		*q = scienceQuery{}
		return
	}
	a.scienceQueryDialog(c.Part("dialog"), g, title, busy, send)
}
