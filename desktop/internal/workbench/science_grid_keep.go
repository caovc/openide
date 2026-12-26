package workbench

import (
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
		!g.canFilterField(m.column) || m.row < 0 || m.row >= len(p.Rows) || !g.selected.Has(m.row) {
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
	col := gridField(p, m.column)
	if col.Nested {
		return invalid(i18n.Shared(lang, "desktop.science.grid.keep.type"))
	}
	k := &gridKeepSelection{rule: datasession.Filter{Op: "in", Column: gridFieldNumber(p, m.column)}}
	missing := gridMissingFor(col, sas)
	seen := make(map[string]bool)
	count := 0
	for row := range p.Rows {
		if !g.selected.Has(row) {
			continue
		}
		count++
		raw, present := gridFieldValue(p, row, m.column)
		if !present {
			return invalid(i18n.Shared(lang, "desktop.science.grid.context.unsupported"))
		}
		if missing.matches(raw) {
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

func (k *gridKeepSelection) additions(exclude bool) []datasession.Filter {
	rule := k.rule
	if rule.Op == "missing" {
		if exclude {
			rule.Op = "present"
		}
	} else if exclude {
		// Both providers exclude missing observations from not_in.
		rule.Op = "not_in"
	} else if k.missing {
		rule.Group = 1
		return []datasession.Filter{rule, {Column: rule.Column, Op: "missing", Group: 1, Or: true}}
	}
	return []datasession.Filter{rule}
}

func (g *scienceGrid) openGridKeep(m *gridContext, exclude bool) {
	k := m.keep
	if k == nil || k.issue != "" || m.source == nil || m.source != g.page || g.cells.menu != m || !g.canFilterField(m.column) {
		return
	}
	g.openGridIntersection(k.additions(exclude)...)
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
		}
	}
	saved := gridSavedFilters(g.request)
	_, canKeep := gridIntersectFilters(saved, k.additions(false)...)
	_, canDrop := gridIntersectFilters(saved, k.additions(true)...)
	if !disabled && (!canKeep || !canDrop) {
		if len(saved)+len(k.additions(false)) > queryMaxFilters {
			menu.Label(i18n.Shared(lang, "desktop.science.grid.context.limit"))
		} else {
			menu.Label(i18n.Shared(lang, "desktop.science.grid.context.combine"))
		}
	}
	if menu.Item(keep).Icon(icons.ListFilter).Disabled(disabled || !canKeep).Clicked() {
		g.openGridKeep(m, false)
	}
	if menu.Item(drop).Icon(icons.EyeOff).Disabled(disabled || !canDrop).Clicked() {
		g.openGridKeep(m, true)
	}
}
