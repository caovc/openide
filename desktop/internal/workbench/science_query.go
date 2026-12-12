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

func clearGridRules(req *datasession.Request) {
	req.FilterDraft = nil
	req.Filters, req.SortKeys, req.ColumnGuards = nil, nil, nil
	req.SortColumn, req.Descending = 0, false
	req.Offset, req.ColumnOffset = 0, 0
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
			Column: n, Name: col.Name, Type: col.Type, Storage: col.Storage, Format: col.Format, Nested: col.Nested,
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

func queryPageColumn(page *datasession.Table, n int) (datasession.Column, bool) {
	if page != nil {
		if i := n - page.ColumnOffset - 1; i >= 0 && i < len(page.Columns) {
			return page.Columns[i], true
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
		column, ok := queryPageColumn(page, n)
		if !ok && !differentSource {
			column, ok = queryPageColumn(g.page, n)
			if !ok {
				column, ok = g.queryMetadata[n]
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
	if column, ok := queryPageColumn(q.source, n); ok {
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

func (q *scienceQuery) applied(base datasession.Request) datasession.Request {
	base.Offset, base.Limit, base.Refresh = 0, q.limit, false
	base.Query = q.query
	base.Filters, base.FilterDraft = nil, nil
	draft := cloneQueryFilters(q.filters)
	for i := range draft {
		trimQueryFilter(&draft[i])
		if draft[i].Paused {
			base.FilterDraft = draft
		} else {
			base.Filters = append(base.Filters, draft[i])
		}
	}
	base.SortColumn, base.Descending, base.SortKeys = 0, false, nil
	if len(q.order) > 0 {
		base.SortColumn, base.Descending = q.order[0].Column, q.order[0].Descending
		base.SortKeys = slices.Clone(q.order[1:])
	}
	return base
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
