package workbench

import (
	"maps"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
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

func queryPageColumn(page *datasession.Table, n int) (datasession.Column, bool) {
	if page != nil {
		if i := n - page.ColumnOffset - 1; i >= 0 && i < len(page.Columns) {
			return page.Columns[i], true
		}
	}
	return datasession.Column{}, false
}

func (g *scienceGrid) acceptQueryMetadata(page *datasession.Table, request datasession.Request, differentSource bool) gridQueryMetadata {
	if len(request.Filters) == 0 && request.SortColumn == 0 {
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
	for _, rule := range request.Filters {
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
	if page == nil || column < 0 || column > len(page.Columns) {
		return
	}
	r, q := g.request, &g.scienceQuery
	*q = scienceQuery{open: true, source: page, metadata: maps.Clone(g.queryMetadata), limit: r.Limit, filters: cloneQueryFilters(r.Filters)}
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
	if column > 0 && !g.columnFiltered(column) && len(q.filters) < queryMaxFilters {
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
	base.Filters = cloneQueryFilters(q.filters)
	for i := range base.Filters {
		trimQueryFilter(&base.Filters[i])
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
	active := len(g.request.Filters) > 0 || g.request.SortColumn > 0 || g.request.Limit != 100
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
