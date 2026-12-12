package workbench

import (
	"slices"
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceQueryDialog(c ui.C, g *scienceGrid, title string, busy bool, send func(datasession.Request)) {
	q, lang := &g.scienceQuery, a.language()
	submit, problem := false, ""
	columnLabel := func(n int) string { return q.columnName(lang, n) }
	ui.Modal(c, &q.open, title, ui.ModalSpec{Width: 624, Height: 456}, func() {
		ui.Column(c.Part("body")).Fill().Gap(8).Children(func() {
			ui.Row(c.Part("page")).FillWidth().Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				ui.Paragraph(c, i18n.Shared(lang, "desktop.scienceQuery.scope"), 2).Color(a.colors.Subtle).Grow(1).MinWidth(0)
				label := i18n.Shared(lang, "desktop.scienceQuery.limit")
				ui.Text(c, label).Shrink(0)
				ui.Select(c.Part("limit"), &q.limit, queryLimits, strconv.Itoa).Label(label).Width(84).Shrink(0)
			})
			ui.Divider(c)
			ui.Scroll(c.Part("rules")).Scrollbars().FillWidth().Grow(1).MinHeight(0).Pad(3).Gap(8).Children(func() {
				button := func(k ui.C, heading, action string, off bool, add func()) {
					ui.Row(k).FillWidth().Shrink(0).Items(ui.Center).Children(func() {
						ui.Text(k, heading).Bold()
						ui.Spacer(k)
						if ui.Button(k.Part("add"), action).Ghost().Small().Icon(icons.Plus).Disabled(off).Clicked() {
							add()
						}
					})
				}
				button(c.Part("filter-heading"), i18n.Shared(lang, "desktop.scienceQuery.filters"), i18n.Shared(lang, "desktop.scienceQuery.addFilter"),
					len(q.filters) >= queryMaxFilters || len(g.page.Columns) == 0, func() {
						local := min(max(1, g.active), len(g.page.Columns))
						q.filters = append(q.filters, datasession.Filter{Column: g.page.ColumnOffset + local, Op: "contains"})
					})
				for i := range q.filters {
					row := c.Key("condition-" + strconv.Itoa(i))
					if a.scienceConditionRow(row, q, i, columnLabel) {
						submit = true
					}
				}
				ui.Divider(c)
				column := q.nextSortColumn()
				button(c.Part("order-heading"), i18n.Shared(lang, "desktop.scienceQuery.sorting"), i18n.Shared(lang, "desktop.scienceQuery.addSort"),
					len(q.order) >= queryMaxSort || column == 0, func() { q.order = append(q.order, datasession.SortKey{Column: column}) })
				for i := range q.order {
					a.scienceOrderRow(c.Key("sort-"+strconv.Itoa(i)), q, i, columnLabel)
				}
			})
			problem = q.problem(lang)
			if problem != "" {
				ui.Paragraph(c, problem, 2).FillWidth().Shrink(0).Color(a.theme.Danger)
			}
		})
	}, func() {
		if ui.Button(c.Part("clear"), i18n.Shared(lang, "ui.clear")).Ghost().Clicked() {
			q.filters, q.order = nil, nil
		}
		ui.Spacer(c)
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			q.open = false
		}
		if ui.Button(c.Part("apply"), i18n.Shared(lang, "desktop.scienceQuery.apply")).Disabled(busy || problem != "").Clicked() {
			submit = true
		}
	})
	if q.open && submit && !busy && problem == "" {
		q.open = false
		send(q.applied(g.request))
	}
	if !q.open {
		*q = scienceQuery{}
	}
}

func (a *App) scienceConditionRow(c ui.C, q *scienceQuery, i int, columnLabel func(int) string) bool {
	lang, rule := a.language(), &q.filters[i]
	submit := false
	ui.Row(c).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Select(c.Part("column"), &rule.Column, q.columns, columnLabel).Label(i18n.Shared(lang, "desktop.scienceQuery.column")).Width(200).MinWidth(80).Shrink(1)
		ui.Select(c.Part("operator"), &rule.Op, queryOperators, func(op string) string { return scienceOperatorLabel(lang, op) }).
			Label(i18n.Shared(lang, "desktop.scienceQuery.operator")).Width(152).MinWidth(96).Shrink(1)
		if queryHasValue(rule.Op) {
			label := i18n.Shared(lang, "desktop.scienceQuery.value")
			submit = ui.TextField(c.Part("value"), &rule.Value, label, label).Grow(1).MinWidth(64).Submitted()
		} else {
			ui.Spacer(c)
		}
		if _, clicked := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.scienceQuery.dropFilter"), icons.X, false, false); clicked {
			c.After(func() { q.filters = slices.Delete(q.filters, i, i+1) })
		}
	})
	return submit
}

func (a *App) scienceOrderRow(c ui.C, q *scienceQuery, i int, columnLabel func(int) string) {
	lang, key := a.language(), &q.order[i]
	ui.Row(c).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Text(c, strconv.Itoa(i+1)).Mono().Color(a.colors.Subtle).Width(18)
		ui.Select(c.Part("column"), &key.Column, q.columns, columnLabel).Label(i18n.Shared(lang, "desktop.scienceQuery.column")).Grow(1).MinWidth(72)
		ui.Select(c.Part("direction"), &key.Descending, []bool{false, true}, func(desc bool) string {
			if desc {
				return i18n.Shared(lang, "desktop.scienceQuery.descending")
			}
			return i18n.Shared(lang, "desktop.scienceQuery.ascending")
		}).Label(i18n.Shared(lang, "desktop.scienceQuery.direction")).Width(152).MinWidth(96).Shrink(1)
		if _, clicked := a.toolIconButton(c.Part("move"), i18n.Shared(lang, "desktop.scienceQuery.moveUp"), icons.ArrowUp, false, i == 0); clicked {
			c.After(func() { q.order[i-1], q.order[i] = q.order[i], q.order[i-1] })
		}
		if _, clicked := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.scienceQuery.dropSort"), icons.X, false, false); clicked {
			c.After(func() { q.order = slices.Delete(q.order, i, i+1) })
		}
	})
}

func scienceOperatorLabel(lang i18n.Language, op string) string {
	switch op {
	case "eq":
		return i18n.Shared(lang, "desktop.scienceQuery.eq")
	case "ne":
		return i18n.Shared(lang, "desktop.scienceQuery.ne")
	case "gt":
		return i18n.Shared(lang, "desktop.scienceQuery.gt")
	case "ge":
		return i18n.Shared(lang, "desktop.scienceQuery.ge")
	case "lt":
		return i18n.Shared(lang, "desktop.scienceQuery.lt")
	case "le":
		return i18n.Shared(lang, "desktop.scienceQuery.le")
	case "missing":
		return i18n.Shared(lang, "desktop.scienceQuery.missing")
	case "present":
		return i18n.Shared(lang, "desktop.scienceQuery.present")
	default:
		return i18n.Shared(lang, "desktop.scienceQuery.contains")
	}
}
