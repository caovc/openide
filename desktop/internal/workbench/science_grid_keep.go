package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A menu captures one immutable window. Scan it once in display order,
// regardless of which end anchored the selection. A shortened cell label
// is never a filter operand.
type gridKeepSelection struct {
	rule    datasession.Filter
	missing bool
	issue   string
}

func (a *App) gridUsingSAS() bool {
	// SAS can fall back to metadata with Length == 0. Its blank character
	// values still represent missing observations in that case.
	return a.project != nil && a.project.science.active() == &integrations.SAS
}

func (g *scienceGrid) gridKeepRule(m *gridContext, sas bool) *gridKeepSelection {
	p, lang := g.page, g.language
	invalid := func(reason string) *gridKeepSelection { return &gridKeepSelection{issue: reason} }
	if g.stale || p == nil || p != m.source || p.Stale || g.request.Name != p.Name ||
		g.request.PreviewID != p.PreviewID || g.request.Offset != p.Offset || g.request.ColumnOffset != p.ColumnOffset ||
		m.column < 1 || m.column > len(p.Columns) || m.row < 0 || m.row >= len(p.Rows) || !g.selected.Has(m.row) {
		return invalid(i18n.Shared(lang, "desktop.science.grid.context.unsupported"))
	}
	if g.cells.anchorColumn != m.column || g.active != m.column || g.selected.Len() < 2 {
		return invalid(i18n.Shared(lang, "desktop.science.grid.keep.column"))
	}
	if p.QueryVersion != 1 {
		return invalid(i18n.Shared(lang, "desktop.science.grid.keep.bridge"))
	}
	if len(gridSavedFilters(g.request)) >= queryMaxFilters {
		return invalid(i18n.Shared(lang, "desktop.science.grid.context.limit"))
	}
	col := p.Columns[m.column-1]
	if col.Nested {
		return invalid(i18n.Shared(lang, "desktop.science.grid.keep.type"))
	}
	k := &gridKeepSelection{rule: datasession.Filter{Op: "in", Column: p.ColumnOffset + m.column}}
	seen := make(map[string]bool)
	count := 0
	for row, record := range p.Rows {
		if !g.selected.Has(row) {
			continue
		}
		count++
		if m.column > len(record) {
			return invalid(i18n.Shared(lang, "desktop.science.grid.context.unsupported"))
		}
		raw := record[m.column-1]
		if gridFilterMissing(col, raw, sas) {
			k.missing = true
			continue
		}
		if !validQueryText(*raw) {
			return invalid(i18n.Shared(lang, "desktop.science.grid.context.tooLong"))
		}
		if seen[*raw] {
			continue
		}
		// SAS compares numeric literals, accepting calendar text for
		// formatted columns and raw serials for fractional or unusual values.
		if (sas || col.Length > 0) && col.Type == "numeric" {
			if _, numeric := gridProfileNumber(*raw); !numeric {
				if _, problem := queryBound(lang, col, *raw); problem != "" {
					return invalid(i18n.Shared(lang, "desktop.science.grid.context.unsupported"))
				}
			}
		}
		if len(k.rule.Values) == queryMaxValues {
			return invalid(i18n.SharedFormat(lang, "desktop.science.grid.keep.limit", map[string]string{"count": strconv.Itoa(queryMaxValues)}))
		}
		seen[*raw] = true
		k.rule.Values = append(k.rule.Values, *raw)
	}
	if count != g.selected.Len() {
		return invalid(i18n.Shared(lang, "desktop.science.grid.context.unsupported"))
	}
	if len(k.rule.Values) == 0 {
		k.rule.Op = "missing"
	}
	q := scienceQuery{source: p}
	if q.filterProblem(lang, k.rule) != "" {
		return invalid(i18n.Shared(lang, "desktop.science.grid.keep.type"))
	}
	return k
}

func (g *scienceGrid) openGridKeep(m *gridContext, exclude bool) {
	k := m.keep
	if g.open || g.stale || k == nil || k.issue != "" || m.source == nil || m.source != g.page ||
		m.source.Stale || g.cells.menu != m || len(gridSavedFilters(g.request)) >= queryMaxFilters {
		return
	}
	rule := k.rule
	if rule.Op == "missing" {
		if exclude {
			rule.Op = "present"
		}
	} else if exclude {
		// Both providers implement not_in as present AND not in the set.
		rule.Op = "not_in"
	} else if k.missing {
		// One column cannot be in the set and missing at once. Parentheses
		// keep that OR together so a later condition still intersects it.
		// Two new rules need two free slots; excluding the same selection
		// still adds only one not_in rule.
		if len(gridSavedFilters(g.request))+2 > queryMaxFilters {
			return
		}
		g.openColumnQuery(0)
		if !g.open {
			return
		}
		id := nextFilterGroup(g.filters)
		if id < 1 || id > 8 {
			g.scienceQuery = scienceQuery{}
			return
		}
		value := rule
		value.Values = slices.Clone(rule.Values)
		value.Group = id
		missing := datasession.Filter{Column: rule.Column, Op: "missing", Group: id, Or: true}
		g.filters = slices.Insert(g.filters, 0, value, missing)
		return
	}
	rule.Values = slices.Clone(rule.Values)
	g.openColumnQuery(0)
	if g.open {
		g.filters = slices.Insert(g.filters, 0, rule)
	}
}

func nextFilterGroup(filters []datasession.Filter) int {
	id := 1
	for _, rule := range filters {
		if rule.Group >= id {
			id = rule.Group + 1
		}
	}
	return id
}

func (a *App) gridKeepMenu(c ui.C, menu *ui.MenuItems, g *scienceGrid, m *gridContext, width float32) {
	k, lang := m.keep, g.language
	keep, drop := i18n.Shared(lang, "desktop.science.grid.keep.only"), i18n.Shared(lang, "desktop.science.grid.keep.exclude")
	disabled := k.issue != ""
	switch {
	case disabled:
		menu.Label(k.issue)
	case k.rule.Op == "missing":
		menu.Label(i18n.Shared(lang, "desktop.science.grid.keep.missing"))
		drop = i18n.Shared(lang, "desktop.science.grid.keep.dropMissing")
	default:
		values := k.rule.Values
		menu.Label(i18n.SharedFormat(lang, "desktop.science.grid.keep.scope", map[string]string{"count": strconv.Itoa(len(values))}))
		parts := make([]string, 0, 4)
		for _, value := range values[:min(3, len(values))] {
			parts = append(parts, strconv.Quote(gridShortLabel(value, 14)))
		}
		if len(values) > 3 {
			parts = append(parts, "+"+strconv.Itoa(len(values)-3))
		}
		menu.Label(c.Canvas().FitLine(strings.Join(parts, ", "), a.theme.Metrics.FontSizeM, gfx.WeightMedium, width-40))
		if k.missing {
			menu.Label(i18n.Shared(lang, "desktop.science.grid.keep.mixed"))
			if len(gridSavedFilters(g.request))+2 > queryMaxFilters {
				menu.Label(i18n.Shared(lang, "desktop.science.grid.context.limit"))
			}
		}
	}
	keepFull := k.missing && k.rule.Op != "missing" && len(gridSavedFilters(g.request))+2 > queryMaxFilters
	if menu.Item(keep).Icon(icons.ListFilter).Disabled(disabled || keepFull).Clicked() {
		g.openGridKeep(m, false)
	}
	if menu.Item(drop).Icon(icons.EyeOff).Disabled(disabled).Clicked() {
		g.openGridKeep(m, true)
	}
}
