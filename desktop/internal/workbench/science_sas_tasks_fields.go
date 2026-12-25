package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations/sascode"
	"github.com/vivaui/viva/ui"
)

func (d *sasTaskDraft) name(n int) string {
	if n < 1 || n > len(d.labels) {
		return ""
	}
	return d.labels[n-1]
}

func sasTaskRow(c ui.C, label string, control func()) {
	ui.Row(c).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
		ui.Text(c, label).Width(118).Shrink(0).Ellipsis().EllipsisTooltip(true)
		control()
	})
}

func (a *App) sasTaskSettings(c ui.C, p *project, d *sasTaskDraft) {
	t, lang := &d.spec, a.language()
	option := func(value string) string { return sasTaskLabel(lang, value) }
	role := func(key, label string, value *int, columns []int) {
		k := c.Part(key)
		sasTaskRow(k, label, func() {
			ui.Combobox(k, value, columns, d.name, label).Grow(1).Basis(0).MinWidth(0).Tooltip(d.name(*value))
		})
	}
	group := func() {
		label := i18n.Shared(lang, "desktop.sasTasks.group")
		sasTaskRow(c.Part("group"), label, func() {
			choices := append([]int{0}, d.columns...)
			ui.Combobox(c, &t.Group, choices, func(n int) string {
				if n == 0 {
					return option("")
				}
				return d.name(n)
			}, label).Grow(1).Basis(0).MinWidth(0).Tooltip(d.name(t.Group))
		})
	}
	if t.Mode == "import" || t.Mode == "export" {
		label := i18n.Shared(lang, "desktop.sasTasks.file")
		ui.Text(c, label).Bold()
		ui.Row(c.Part("file")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			ui.TextField(c, &t.File, label, label).Grow(1).MinWidth(0)
			if _, clicked := a.toolIconButton(c.Part("browse"), i18n.Shared(lang, "desktop.sasTasks.browse"), icons.FolderOpen, false, d.browsing); clicked {
				c.After(func() { a.sasTaskFile(p, d) })
			}
		})
		if t.Mode == "export" {
			ui.Wrap(c, i18n.Shared(lang, "desktop.sasTasks.exportScope")).
				FillWidth().MinWidth(0).Shrink(0).Color(a.colors.Subtle)
		}
	}
	if t.Mode == "query" || t.Mode == "import" || t.Mode == "sort" {
		label := i18n.Shared(lang, "desktop.sasTasks.output")
		placeholder := label
		if t.Mode == "query" {
			placeholder = i18n.Shared(lang, "desktop.sasQueryAdvanced.previewOnly")
		}
		sasTaskRow(c.Part("target"), label, func() {
			ui.TextField(c, &t.Target, label, placeholder).Grow(1).MinWidth(0)
		})
	}
	switch t.Mode {
	case "contents", "import", "export":
		return
	case "query":
		a.sasTaskJoin(c.Part("join"), p, d)
		ui.Divider(c)
		label := i18n.Shared(lang, "desktop.sasTasks.aggregate")
		sasTaskRow(c.Part("aggregate"), label, func() {
			ui.Select(c, &t.Aggregate, []string{"", "count", "sum", "mean", "min", "max"}, option).Label(label).Grow(1).MinWidth(0)
		})
		if t.Aggregate == "" {
			a.sasTaskColumns(c.Part("columns"), d, d.columns)
		} else {
			group()
			if t.Group != 0 {
				label := i18n.Shared(lang, "desktop.sasQueryAdvanced.groupAlias")
				sasTaskRow(c.Part("group-alias"), label, func() { a.sasTaskAlias(c.Part("group-name"), label, &t.GroupAlias) })
			} else {
				t.GroupAlias = ""
			}
			if t.Aggregate != "count" {
				role("measure", i18n.Shared(lang, "desktop.sasTasks.measure"), &t.Measure, d.numeric)
			}
			label := i18n.Shared(lang, "desktop.sasQueryAdvanced.resultAlias")
			sasTaskRow(c.Part("statistic-alias"), label, func() { a.sasTaskAlias(c.Part("statistic-name"), label, &t.ResultAlias) })
		}
	case "summary":
		group()
		a.sasTaskColumns(c.Part("columns"), d, d.numeric)
	case "frequency":
		role("freq", i18n.Shared(lang, "desktop.sasTasks.frequencyColumn"), &t.X, d.columns)
		group()
		ui.Checkbox(c, &t.Missing, i18n.Shared(lang, "desktop.sasTasks.missing"))
	case "chart":
		label := i18n.Shared(lang, "desktop.sasTasks.chartType")
		sasTaskRow(c.Part("chart"), label, func() {
			ui.Select(c, &t.Chart, []string{"histogram", "bar", "scatter", "line"}, option).Label(label).Grow(1).MinWidth(0)
		})
		choices := d.numeric
		if t.Chart == "bar" {
			choices = d.columns
		}
		role("x", i18n.Shared(lang, "desktop.sasTasks.x"), &t.X, choices)
		if t.Chart == "scatter" || t.Chart == "line" {
			role("y", i18n.Shared(lang, "desktop.sasTasks.y"), &t.Y, d.numeric)
		}
		group()
	case "regression", "correlation":
		if t.Mode == "regression" {
			role("response", i18n.Shared(lang, "desktop.sasTasks.response"), &t.Y, d.numeric)
		}
		a.sasTaskColumns(c.Part("columns"), d, d.numeric)
	}
	if t.Mode == "sort" || t.Mode == "query" {
		ui.Divider(c)
		a.sasTaskOrder(c.Part("sort"), d)
	}
	ui.Divider(c)
	a.sasTaskFilters(c.Part("filters"), d)
	if t.Mode == "query" {
		ui.Divider(c)
		a.sasTaskLimits(c.Part("limits"), t)
	}
}

func (a *App) sasTaskJoin(c ui.C, p *project, d *sasTaskDraft) {
	t, lang := &d.spec, a.language()
	j := &t.Join
	label := i18n.Shared(lang, "desktop.sasTasks.join")
	sasTaskRow(c.Part("kind"), label, func() {
		ui.Select(c, &j.Kind, []string{"", "inner", "left"}, func(op string) string { return sasTaskLabel(lang, op) }).Label(label).Grow(1).MinWidth(0)
	})
	if j.Kind == "" {
		if len(d.right) > 0 {
			d.discardPartner()
		}
		return
	}
	other := i18n.Shared(lang, "desktop.sasTasks.other")
	sasTaskRow(c.Part("source"), other, func() {
		ui.Combobox(c, &d.partner, p.science.sasTaskView.tables, func(name string) string { return name }, other).Grow(1).Basis(0).MinWidth(0).Tooltip(d.partner)
		if len(d.right) > 0 && j.Table.Name != d.partner {
			d.discardPartner()
		}
		if len(d.right) == 0 {
			if _, clicked := a.toolIconButton(c.Part("read"), i18n.Shared(lang, "desktop.sasTasks.load"), icons.RefreshCw, false, d.partner == "" || p.science.busy); clicked {
				c.After(func() { a.sendScience(p, datasession.Request{Op: "schema", Name: d.partner}) })
			}
		}
	})
	if len(d.right) == 0 {
		return
	}
	a.sasTaskJoinKeys(c.Part("keys"), d)
}

func (a *App) sasTaskSection(c ui.C, title, add string, disabled bool) bool {
	clicked := false
	ui.Row(c.Part("heading")).FillWidth().Items(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, title).Bold().Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		clicked = ui.Button(c.Part("plus"), add).Icon(icons.Plus).Ghost().Small().Disabled(disabled).Clicked()
	})
	return clicked
}

func (a *App) sasTaskColumns(c ui.C, d *sasTaskDraft, choices []int) {
	t, lang := &d.spec, a.language()
	label := i18n.Shared(lang, "desktop.sasTasks.columns")
	if t.Mode == "regression" {
		label = i18n.Shared(lang, "desktop.sasTasks.predictors")
	}
	next := 0
	for _, n := range choices {
		if t.Mode == "regression" && t.Y == n || slices.Contains(t.Columns, n) {
			continue
		}
		next = n
		break
	}
	if t.Mode == "query" && len(t.Columns) > 0 && len(t.Aliases) == 0 {
		t.Aliases = make([]string, len(t.Columns))
	}
	if a.sasTaskSection(c, label, i18n.Shared(lang, "desktop.sasTasks.addColumn"), next == 0) {
		t.Columns = append(t.Columns, next)
		if t.Mode == "query" {
			t.Aliases = append(t.Aliases, "")
		}
	}
	if len(t.Columns) == 0 {
		switch t.Mode {
		case "query":
			ui.Text(c, i18n.Shared(lang, "desktop.sasTasks.all")).Color(a.colors.Subtle)
		case "summary":
			ui.Text(c, i18n.Shared(lang, "desktop.sasTasks.allNumeric")).Color(a.colors.Subtle)
		}
	}
	for i := range t.Columns {
		row := c.Key("field-" + strconv.Itoa(i))
		ui.Row(row).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
			ui.Combobox(row, &t.Columns[i], choices, d.name, label).Grow(1).Basis(0).MinWidth(0).Tooltip(d.name(t.Columns[i]))
			if t.Mode == "query" && i < len(t.Aliases) {
				a.sasTaskAlias(row.Part("alias"), i18n.Shared(lang, "desktop.sasQueryAdvanced.alias"), &t.Aliases[i])
			}
			if _, clicked := a.toolIconButton(row.Part("up"), i18n.Shared(lang, "desktop.scienceQuery.moveUp"), icons.ArrowUp, false, i == 0); clicked {
				c.After(func() { d.moveColumnUp(i) })
			}
			if _, clicked := a.toolIconButton(row.Part("remove"), i18n.Shared(lang, "desktop.sasTasks.removeColumn"), icons.X, false, false); clicked {
				c.After(func() { d.removeColumn(i) })
			}
		})
	}
}

func (a *App) sasTaskFilters(c ui.C, d *sasTaskDraft) {
	t, lang := &d.spec, a.language()
	if a.sasTaskSection(c, i18n.Shared(lang, "desktop.scienceQuery.filters"), i18n.Shared(lang, "desktop.scienceQuery.addFilter"), len(t.Filters) >= queryMaxFilters) {
		t.Filters = append(t.Filters, sascode.Filter{Column: 1, Op: "contains"})
	}
	for i := range t.Filters {
		row, f := c.Key("where-"+strconv.Itoa(i)), &t.Filters[i]
		ui.Container(row).FillWidth().Shrink(0).Gap(5).Children(func() {
			// Leave room for the column, comparison and value after the
			// preview and scrollbar have taken their share of the window.
			inline := row.AtLeast(ui.Width(420))
			value := func() ui.Box {
				label := i18n.Shared(lang, "desktop.scienceQuery.value")
				return ui.TextField(row.Part("value"), &f.Value, label, label)
			}
			ui.Row(row.Part("condition")).FillWidth().Shrink(0).Items(ui.Center).Gap(5).Children(func() {
				ui.Combobox(row.Part("column"), &f.Column, d.columns, d.name, i18n.Shared(lang, "desktop.scienceQuery.column")).
					Grow(1).Basis(0).MinWidth(72).Tooltip(d.name(f.Column))
				ui.Select(row.Part("operator"), &f.Op, queryOperators, func(op string) string { return scienceOperatorLabel(lang, op) }).
					Label(i18n.Shared(lang, "desktop.scienceQuery.operator")).Width(145).Shrink(1).EllipsisTooltip(true)
				if inline && queryHasValue(f.Op) {
					value().Grow(1).Basis(0).MinWidth(60)
				}
				if _, clicked := a.toolIconButton(row.Part("delete"), i18n.Shared(lang, "desktop.scienceQuery.dropFilter"), icons.X, false, false); clicked {
					c.After(func() { t.Filters = slices.Delete(t.Filters, i, i+1) })
				}
			})
			if !inline && queryHasValue(f.Op) {
				value().FillWidth().MinWidth(0)
			}
		})
	}
}

func (a *App) sasTaskOrder(c ui.C, d *sasTaskDraft) {
	t, lang := &d.spec, a.language()
	choices := d.columns
	if t.Aggregate != "" {
		choices = []int{0}
		if t.Group != 0 {
			choices = append(choices, t.Group)
		}
	}
	// Aggregated output may only be ordered by the grouping column or the result.
	t.Sort = slices.DeleteFunc(t.Sort, func(k sascode.SortKey) bool { return !slices.Contains(choices, k.Column) })
	next := -1
	for _, n := range choices {
		if !slices.ContainsFunc(t.Sort, func(key sascode.SortKey) bool { return key.Column == n }) {
			next = n
			break
		}
	}
	if a.sasTaskSection(c, i18n.Shared(lang, "desktop.scienceQuery.sorting"), i18n.Shared(lang, "desktop.scienceQuery.addSort"), len(t.Sort) >= queryMaxSort || next < 0) {
		t.Sort = append(t.Sort, sascode.SortKey{Column: next})
	}
	for i := range t.Sort {
		row, key := c.Key("sort-"+strconv.Itoa(i)), &t.Sort[i]
		ui.Row(row).FillWidth().Shrink(0).Gap(4).Items(ui.Center).Children(func() {
			ui.Combobox(row, &key.Column, choices, func(n int) string {
				if n == 0 {
					return i18n.Shared(lang, "desktop.sasTasks.statistic")
				}
				return d.name(n)
			}, i18n.Shared(lang, "desktop.scienceQuery.column")).Grow(1).Basis(0).MinWidth(64).Tooltip(d.name(key.Column))
			ui.Select(row, &key.Descending, []bool{false, true}, func(desc bool) string {
				if desc {
					return i18n.Shared(lang, "desktop.scienceQuery.descending")
				}
				return i18n.Shared(lang, "desktop.scienceQuery.ascending")
			}).Label(i18n.Shared(lang, "desktop.scienceQuery.direction")).Width(136)
			if _, clicked := a.toolIconButton(row.Part("up"), i18n.Shared(lang, "desktop.scienceQuery.moveUp"), icons.ArrowUp, false, i == 0); clicked {
				c.After(func() { t.Sort[i-1], t.Sort[i] = t.Sort[i], t.Sort[i-1] })
			}
			if _, clicked := a.toolIconButton(row.Part("delete"), i18n.Shared(lang, "desktop.scienceQuery.dropSort"), icons.X, false, false); clicked {
				c.After(func() { t.Sort = slices.Delete(t.Sort, i, i+1) })
			}
		})
	}
}
