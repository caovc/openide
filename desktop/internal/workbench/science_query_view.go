package workbench

import (
	"slices"
	"strconv"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// At this width two selectors and the condition actions no longer fit side by side.
func compactQueryRules(c ui.C) bool { return c.Bounds().Width < 420 }

func scienceQuerySize() ui.ModalSpec { return ui.ModalSpec{Width: 688, Height: 492} }

func (a *App) scienceQueryDialog(c ui.C, g *scienceGrid, title string, busy bool, send func(datasession.Request)) {
	q, lang := &g.scienceQuery, a.language()
	if q.values != nil {
		a.scienceQueryValuesPage(c, g, busy, send)
		return
	}
	submit, problem := false, ""
	columnLabel := func(n int) string { return q.columnName(lang, n) }
	ui.Modal(c, &q.open, title, scienceQuerySize(), func() {
		ui.Column(c.Part("body")).Fill().Gap(8).Children(func() {
			compact := compactQueryRules(c)
			scope := i18n.Shared(lang, "desktop.scienceQuery.scope")
			if compact {
				ui.Paragraph(c, scope, 2).Color(a.colors.Subtle).FillWidth().Shrink(0)
			}
			ui.Row(c.Part("page")).FillWidth().Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				if !compact {
					ui.Paragraph(c, scope, 2).Color(a.colors.Subtle).Grow(1).MinWidth(0)
				}
				label := i18n.Shared(lang, "desktop.scienceQuery.limit")
				ui.Text(c, label).Shrink(0)
				ui.Select(c.Part("limit"), &q.limit, queryLimits, strconv.Itoa).Label(label).Width(84).Shrink(0)
			})
			ui.Divider(c)
			ui.Scroll(c.Part("rules")).Scrollbars().FillWidth().Grow(1).MinHeight(0).Pad(3).Gap(8).Children(func() {
				if q.query != "" {
					ui.Row(c.Part("search")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
						ui.Icon(c, icons.Search).Size(14, 14).Color(a.colors.Subtle)
						ui.Text(c, q.query).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
						if _, clicked := a.toolIconButton(c.Part("remove-search"), i18n.Shared(lang, "desktop.science.grid.clearSearch"), icons.X, false, false); clicked {
							q.query = ""
						}
					})
					ui.Divider(c)
				}
				button := func(k ui.C, heading, action string, off bool, add func(), clearLabel string, clear func(), empty bool, explain bool) {
					ui.Row(k).FillWidth().Shrink(0).Gap(5).Items(ui.Center).Children(func() {
						ui.Text(k, heading).Bold().MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
						if explain {
							ui.Button(k.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).
								Tooltip(i18n.Shared(lang, "desktop.scienceQuery.groupHelp"))
						}
						ui.Spacer(k)
						if !empty {
							if _, clicked := a.toolIconButton(k.Part("clear"), clearLabel, icons.Eraser, false, false); clicked {
								clear()
							}
						}
						create := ui.Button(k.Part("add"), action).Ghost().Small().Icon(icons.Plus).Disabled(off)
						if compact {
							create.IconOnly().Size(24, 24).Tooltip(action)
						}
						if create.Clicked() {
							add()
						}
					})
				}
				button(c.Part("filter-heading"), i18n.Shared(lang, "desktop.scienceQuery.filters"), i18n.Shared(lang, "desktop.scienceQuery.addFilter"),
					len(q.filters) >= queryMaxFilters || len(g.page.Columns) == 0, func() {
						local := min(max(1, g.active), len(g.page.Columns))
						q.filters = append(q.filters, q.newFilter(g.page.ColumnOffset+local))
						q.groupPreview = nil
					}, i18n.Shared(lang, "desktop.science.grid.clearColumns"), func() {
						q.filters = nil
						q.groupPreview = nil
					}, len(q.filters) == 0, true)
				for i := range q.filters {
					row := c.Key("condition-" + strconv.Itoa(i))
					if a.scienceConditionRow(row, q, i, columnLabel, busy) {
						submit = true
					}
				}
				if proposed := q.previewFilters(); proposed != nil {
					ui.Paragraph(c, i18n.SharedFormat(lang, "desktop.scienceQuery.groupPreview", map[string]string{
						"expression": q.filterFormula(lang, proposed),
					}), 3).FillWidth().Shrink(0)
					ui.Row(c.Part("group-preview")).FillWidth().Shrink(0).Gap(6).Children(func() {
						if ui.Button(c.Part("confirm"), i18n.Shared(lang, "desktop.scienceQuery.confirmGroup")).Small().Clicked() {
							c.After(func() { q.confirmGroupPreview() })
						}
						if ui.Button(c.Part("dismiss"), i18n.Shared(lang, "desktop.scienceQuery.keepGroup")).Ghost().Small().Clicked() {
							c.After(func() { q.groupPreview = nil })
						}
					})
				}
				ui.Divider(c)
				column := q.nextSortColumn()
				button(c.Part("order-heading"), i18n.Shared(lang, "desktop.scienceQuery.sorting"), i18n.Shared(lang, "desktop.scienceQuery.addSort"),
					len(q.order) >= queryMaxSort || column == 0, func() { q.order = append(q.order, datasession.SortKey{Column: column}) },
					i18n.Shared(lang, "desktop.science.grid.clearSort"), func() { q.order = nil }, len(q.order) == 0, false)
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
		if ui.Button(c.Part("clear"), i18n.Shared(lang, "ui.clear")).Ghost().Tooltip(i18n.Shared(lang, "desktop.science.grid.clearAll")).Clicked() {
			q.query, q.filters, q.order, q.groupPreview = "", nil, nil, nil
		}
		ui.Spacer(c)
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			q.open = false
		}
		if ui.Button(c.Part("apply"), i18n.Shared(lang, "desktop.scienceQuery.apply")).Disabled(busy || problem != "").Clicked() {
			submit = true
		}
	})
	if q.open && q.values != nil && !busy {
		g.loadQueryValues(send)
	} else if q.open && submit && !busy && problem == "" {
		q.open = false
		applied := q.applied(g.request)
		g.offerFilterUndo(g.request, applied)
		send(applied)
	}
	if !q.open {
		*q = scienceQuery{}
	}
}

func (a *App) scienceConditionRow(c ui.C, q *scienceQuery, i int, columnLabel func(int) string, busy bool) bool {
	lang, rule := a.language(), &q.filters[i]
	submit := false
	narrow := c.Bounds().Width < 700
	compact := compactQueryRules(c)
	operator := func() {
		kind := q.kind(rule.Column)
		op := ui.Select(c.Part("operator"), &rule.Op, q.operators(*rule), func(op string) string { return scienceOperatorLabel(lang, op) }).
			Label(i18n.Shared(lang, "desktop.scienceQuery.operator")).
			Hint(scienceOperatorLabel(lang, rule.Op))
		if compact {
			op.FillWidth().Shrink(0)
		} else {
			op.Width(178).MinWidth(104).Shrink(1)
		}
		if op.Changed() {
			trimQueryFilter(rule)
			if kind == gridBoolean && queryHasValue(rule.Op) && !slices.Contains(queryBooleans, rule.Value) {
				rule.Value = queryBooleans[0]
			}
		}
	}
	open, close := filterGroupEdge(q.filters, i)
	remove := func() {
		if _, clicked := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.scienceQuery.dropFilter"), icons.X, false, false); clicked {
			c.After(func() {
				q.filters = datasession.NormalizeFilterGroups(slices.Delete(q.filters, i, i+1))
				q.groupPreview = nil
			})
		}
	}
	groupMarks := func() {
		if open {
			ui.Text(c, "(").Mono().Color(a.colors.Subtle).Width(12).Shrink(0)
		}
	}
	groupActions := func() {
		if canJoinFilterGroup(q.filters, i) {
			if _, clicked := a.toolIconButton(c.Part("group"), i18n.Shared(lang, "desktop.scienceQuery.groupWithNext"), icons.Parentheses, false, false); clicked {
				c.After(func() { q.joinWithNext(i) })
			}
		}
		if close {
			ui.Text(c, ")").Mono().Color(a.colors.Subtle).Width(12).Shrink(0)
			group := rule.Group
			if _, clicked := a.toolIconButton(c.Part("ungroup"), i18n.Shared(lang, "desktop.scienceQuery.removeGroup"), icons.Parentheses, true, false); clicked {
				c.After(func() { q.stageRelease(group) })
			}
		}
	}
	ui.Column(c).FillWidth().Shrink(0).Gap(5).Children(func() {
		if i > 0 {
			ui.Row(c.Part("join")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
				ui.Text(c, filterJoinWord(lang, filterJoinsWithOr(q.filters, i))).Color(a.colors.Subtle).Shrink(0)
				if or, ok := connectorSwitch(q.filters, i); ok && or {
					if ui.Button(c.Part("switch"), i18n.Shared(lang, "desktop.scienceQuery.switchAnd")).Ghost().Small().Clicked() {
						c.After(func() { q.stageConnector(i) })
					}
				} else if ok {
					if ui.Button(c.Part("switch"), i18n.Shared(lang, "desktop.scienceQuery.switchOr")).Ghost().Small().Clicked() {
						c.After(func() { q.stageConnector(i) })
					}
				}
			})
		}
		if rule.Paused {
			ui.Row(c.Part("paused")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
				groupMarks()
				if a.runToolButton(c.Part("resume"), i18n.Shared(lang, "desktop.science.grid.resume"), icons.Play, a.colors.Success, false) {
					rule.Paused = false
				}
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.paused")).Color(a.colors.Subtle).Shrink(0)
				ui.Text(c, columnLabel(rule.Column)+"  "+gridRuleLabel(lang, *rule)).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
				groupActions()
				remove()
			})
			return
		}
		ui.Row(c.Part("condition")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			groupMarks()
			if a.runToolButton(c.Part("pause"), i18n.Shared(lang, "desktop.science.grid.pause"), icons.Pause, a.colors.Warning, false) {
				rule.Paused = true
			}
			column := ui.Select(c.Part("column"), &rule.Column, q.columns, columnLabel).
				Label(i18n.Shared(lang, "desktop.scienceQuery.column")).Hint(columnLabel(rule.Column)).
				ListMaxWidth(min(520, c.Bounds().Width-24)).Width(188).MinWidth(64).Shrink(1)
			if column.Changed() {
				keptGroup, keptOr, keptGroupOr := rule.Group, rule.Or, rule.GroupOr
				*rule = q.newFilter(rule.Column)
				rule.Group, rule.Or, rule.GroupOr = keptGroup, keptOr, keptGroupOr
				q.groupPreview = nil
			}
			if !compact {
				operator()
			}
			if narrow || rule.Op == "between" || !queryHasValue(rule.Op) {
				column.Grow(1)
			} else {
				submit = a.scienceConditionValue(c, q, i, busy)
			}
			groupActions()
			remove()
		})
		if compact {
			operator()
		}
		if rule.Op == "between" {
			submit = a.scienceConditionRange(c, rule, q.queryColumn(rule.Column))
		} else if narrow && queryHasValue(rule.Op) {
			ui.Row(c.Part("operand")).FillWidth().Children(func() {
				submit = a.scienceConditionValue(c, q, i, busy)
			})
		}
		if column := q.queryColumn(rule.Column); queryHasValue(rule.Op) {
			if zone := gridTimeZoneHint(lang, column); zone != "" {
				ui.Row(c.Part("zone")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icons.Clock).Size(14, 14).Color(a.colors.Subtle)
					ui.Text(c, zone+"  ·  "+queryValueHint(lang, column)).FontSize(a.theme.Metrics.FontSizeS).
						Color(a.colors.Subtle).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
				})
			}
		}
	})
	return submit
}

func (a *App) scienceConditionValue(c ui.C, q *scienceQuery, i int, busy bool) bool {
	lang, rule := a.language(), &q.filters[i]
	if rule.Op == "in" || rule.Op == "not_in" {
		label := i18n.Shared(lang, "desktop.scienceQuery.pickValues")
		if n := len(rule.Values); n > 0 {
			label = i18n.SharedFormat(lang, "desktop.scienceQuery.pickedValues", map[string]string{"count": strconv.Itoa(n)})
		}
		tip := label
		if len(rule.Values) == 1 {
			tip = strconv.Quote(rule.Values[0])
			width := 15
			if q.kind(rule.Column) == gridDateTime {
				// A quoted timestamp needs the minutes and seconds to
				// distinguish two choices in the same hour.
				width = len(time.DateTime) + 2
			} else if q.queryColumn(rule.Column).Type == "integer64" {
				width = len("-9223372036854775807") + 2
			} else if queryIsDuration(q.queryColumn(rule.Column)) && queryDurationPattern.MatchString(rule.Values[0]) {
				// A duration has no fixed hour width. Keep all fractional digits.
				width = len(tip)
			}
			label = gridShortLabel(tip, width)
		}
		if ui.Button(c.Part("pick-values"), label).Outline().Grow(1).MinWidth(0).Tooltip(tip).Disabled(busy).Clicked() {
			q.openQueryValues(i)
		}
		return false
	}
	label := i18n.Shared(lang, "desktop.scienceQuery.value")
	column := q.queryColumn(rule.Column)
	if rule.Op == "contains" {
		column = datasession.Column{}
	}
	if gridKindOf(column) == gridBoolean {
		ui.Select(c.Part("boolean"), &rule.Value, queryBooleans, nil).Label(label).Placeholder(label).Grow(1).MinWidth(0)
		return false
	}
	return ui.TextField(c.Part("value"), &rule.Value, label, queryValueHint(lang, column)).Grow(1).MinWidth(0).Submitted()
}

func (a *App) scienceConditionRange(c ui.C, rule *datasession.Filter, column datasession.Column) bool {
	lang := a.language()
	hint := queryValueHint(lang, column)
	submit := false
	bound := func(k ui.C, value *string, label string) {
		ui.Text(k, label).Color(a.colors.Subtle).Shrink(0)
		if ui.TextField(k, value, label, hint).Grow(1).MinWidth(0).Submitted() {
			submit = true
		}
	}
	lower := func() { bound(c.Part("lower"), &rule.Value, i18n.Shared(lang, "desktop.scienceQuery.lower")) }
	upper := func() { bound(c.Part("upper"), &rule.Upper, i18n.Shared(lang, "desktop.scienceQuery.upper")) }
	if c.Bounds().Width < 670 {
		ui.Row(c.Part("from")).FillWidth().Items(ui.Center).Gap(6).Children(lower)
		ui.Row(c.Part("to")).FillWidth().Items(ui.Center).Gap(6).Children(upper)
	} else {
		ui.Row(c.Part("range")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			lower()
			upper()
		})
	}
	return submit
}

func queryValueHint(lang i18n.Language, column datasession.Column) string {
	switch gridKindOf(column) {
	case gridNumber:
		if column.Type == "integer64" {
			return i18n.Shared(lang, "desktop.scienceQuery.integer64Hint")
		}
		return i18n.Shared(lang, "desktop.scienceQuery.numberHint")
	case gridDate:
		return i18n.Shared(lang, "desktop.scienceQuery.dateHint")
	case gridTime:
		if queryIsDuration(column) {
			return i18n.Shared(lang, "desktop.scienceQuery.durationHint")
		}
		return i18n.Shared(lang, "desktop.scienceQuery.timeHint")
	case gridDateTime:
		return i18n.Shared(lang, "desktop.scienceQuery.dateTimeHint")
	default:
		return i18n.Shared(lang, "desktop.scienceQuery.value")
	}
}

func (a *App) scienceOrderRow(c ui.C, q *scienceQuery, i int, columnLabel func(int) string) {
	lang, key := a.language(), &q.order[i]
	ui.Row(c).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Text(c, strconv.Itoa(i+1)).Mono().Color(a.colors.Subtle).Width(18)
		compact := compactQueryRules(c)
		fields := func() {
			column := ui.Select(c.Part("column"), &key.Column, q.columns, columnLabel).Label(i18n.Shared(lang, "desktop.scienceQuery.column")).
				ListMaxWidth(min(520, c.Bounds().Width-24)).Hint(columnLabel(key.Column))
			direction := ui.Select(c.Part("direction"), &key.Descending, []bool{false, true}, func(desc bool) string {
				if desc {
					return i18n.Shared(lang, "desktop.scienceQuery.descending")
				}
				return i18n.Shared(lang, "desktop.scienceQuery.ascending")
			}).Label(i18n.Shared(lang, "desktop.scienceQuery.direction"))
			if compact {
				column.FillWidth().Shrink(0)
				direction.FillWidth().Shrink(0)
			} else {
				column.Grow(1).MinWidth(56)
				direction.Width(152).MinWidth(96).Shrink(1)
			}
		}
		if compact {
			ui.Column(c.Part("sort-fields")).Grow(1).MinWidth(0).Gap(5).Children(fields)
		} else {
			fields()
		}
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
	case "starts":
		return i18n.Shared(lang, "desktop.scienceQuery.starts")
	case "ends":
		return i18n.Shared(lang, "desktop.scienceQuery.ends")
	case "not_contains":
		return i18n.Shared(lang, "desktop.scienceQuery.notContains")
	case "in":
		return i18n.Shared(lang, "desktop.scienceQuery.in")
	case "not_in":
		return i18n.Shared(lang, "desktop.scienceQuery.notIn")
	case "between":
		return i18n.Shared(lang, "desktop.scienceQuery.between")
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
