package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Only a currently pinned, complete reference is a filter operand.
// Removed pins can still have a slot in the immutable page.
func (g *scienceGrid) canFilterField(local int) bool {
	p := g.page
	if p == nil || p.Stale || g.stale || local < 1 || local > gridFieldCount(p) {
		return false
	}
	if !g.projected(local) {
		return true
	}
	if p.QueryVersion != 1 || !g.columnShown(local) || g.scrollPending() {
		return false
	}
	n := gridFieldNumber(p, local)
	if _, inWindow := queryPageColumn(p, n); inWindow {
		return false
	}
	field, ok := queryLoadedColumn(p, n)
	pin := gridColumnPin{absolute: n, field: field}
	return ok && slices.Contains(g.pins, pin) && gridProjectedSlot(p, pin) == local
}

// Use the original wire value, never the shortened, single-line preview.
// Missing observations have their own operators. In particular, "NA" in
// a character column is a literal and an absent field in a short row is
// insufficient evidence of a missing observation.
func (g *scienceGrid) gridValueRule(row, column int) (datasession.Filter, string) {
	return g.gridValueRuleFor(row, column, false)
}

func (g *scienceGrid) gridValueRuleFor(row, column int, sas bool) (datasession.Filter, string) {
	lang := g.language
	if !g.canFilterField(column) || gridField(g.page, column).Nested {
		return datasession.Filter{}, i18n.Shared(lang, "desktop.science.grid.context.unsupported")
	}
	raw, present := gridFieldValue(g.page, row, column)
	if !present {
		return datasession.Filter{}, i18n.Shared(lang, "desktop.science.grid.context.unsupported")
	}
	if len(gridSavedFilters(g.request)) >= queryMaxFilters {
		return datasession.Filter{}, i18n.Shared(lang, "desktop.science.grid.context.limit")
	}
	col := gridField(g.page, column)
	rule := datasession.Filter{Column: gridFieldNumber(g.page, column), Op: "missing"}
	if gridMissingFor(col, sas).matches(raw) {
		return rule, ""
	}
	if !validQueryText(*raw) {
		return datasession.Filter{}, i18n.Shared(lang, "desktop.science.grid.context.tooLong")
	}
	rule.Op, rule.Value = "eq", *raw
	kind := gridKindOf(col)
	// R may print a rounded double, or a numeric class may supply its
	// own formatter. Matching the displayed token as a one-element set
	// keeps the clicked row even when reparsing would change its value.
	// SAS may return the underlying numeric serial for a temporal field.
	if !sas && (gridRDouble(col) || col.Type == "integer64") && kind != gridBoolean && kind != gridDate && kind != gridDateTime && !queryIsDuration(col) {
		rule.Op, rule.Value, rule.Values = "in", "", []string{*raw}
	} else if col.Length > 0 && (kind == gridDate || kind == gridTime || kind == gridDateTime) {
		if _, ok := gridProfileNumber(*raw); ok {
			rule.Op, rule.Value, rule.Values = "in", "", []string{*raw}
		}
	}
	query := scienceQuery{source: g.page}
	if query.filterProblem(lang, rule) != "" {
		return datasession.Filter{}, i18n.Shared(lang, "desktop.science.grid.context.unsupported")
	}
	return rule, ""
}

// Move one key to the front, retaining all other priorities. Refuse to
// drop a fourth key implicitly when the user selects a fifth column.
func (g *scienceGrid) gridContextOrder(column int, descending, remove bool) (datasession.Request, bool) {
	if g.stale || g.page == nil || column < 1 || column > len(g.page.Columns) {
		return datasession.Request{}, false
	}
	next := g.request
	n := g.page.ColumnOffset + column
	keys := make([]datasession.SortKey, 0, queryMaxSort)
	if !remove {
		keys = append(keys, datasession.SortKey{Column: n, Descending: descending})
	}
	if next.SortColumn > 0 && next.SortColumn != n {
		keys = append(keys, datasession.SortKey{Column: next.SortColumn, Descending: next.Descending})
	}
	for _, key := range next.SortKeys {
		if key.Column != n {
			keys = append(keys, key)
		}
	}
	if len(keys) > queryMaxSort {
		return datasession.Request{}, false
	}
	next.Offset, next.SortColumn, next.Descending, next.SortKeys = 0, 0, false, nil
	if len(keys) > 0 {
		next.SortColumn, next.Descending = keys[0].Column, keys[0].Descending
		if len(keys) > 1 {
			next.SortKeys = keys[1:]
		}
	}
	return next, true
}

func (g *scienceGrid) gridSortMenu(menu *ui.MenuItems, column int, send func(datasession.Request)) {
	lang, r := g.language, g.request
	n := g.page.ColumnOffset + column
	primary := r.SortColumn == n
	sorted := primary || slices.ContainsFunc(r.SortKeys, func(key datasession.SortKey) bool { return key.Column == n })
	full := !sorted && r.SortColumn != 0 && len(r.SortKeys)+1 >= queryMaxSort
	menu.Separator()
	if full {
		menu.Label(i18n.Shared(lang, "desktop.science.grid.context.sortLimit"))
	}
	up, down := i18n.Shared(lang, "desktop.science.grid.context.sortAsc"), i18n.Shared(lang, "desktop.science.grid.context.sortDesc")
	if !primary && r.SortColumn != 0 {
		up, down = i18n.Shared(lang, "desktop.science.grid.context.primaryAsc"), i18n.Shared(lang, "desktop.science.grid.context.primaryDesc")
	}
	asc := menu.Item(up).Icon(icons.ArrowUp).Disabled(full || primary && !r.Descending).Clicked()
	desc := menu.Item(down).Icon(icons.ArrowDown).Disabled(full || primary && r.Descending).Clicked()
	remove := sorted && menu.Item(i18n.Shared(lang, "desktop.scienceQuery.dropSort")).Icon(icons.X).Clicked()
	if asc || desc || remove {
		if request, ok := g.gridContextOrder(column, desc, remove); ok {
			send(request)
		}
	}
}
