package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Reuse the rule editor's modal and keep a separate draft until confirmation.
func (a *App) scienceQueryValuesPage(c ui.C, g *scienceGrid, title string, busy bool, send func(datasession.Request)) {
	q, v, lang := &g.scienceQuery, g.values, a.language()
	search, use := false, false
	column := q.columnName(lang, v.column)
	ui.Modal(c, &q.open, title, scienceQuerySize(), func() {
		ui.Column(c.Part("values")).Fill().Gap(8).Children(func() {
			ui.Text(c, column).Bold().FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
			ui.Row(c.Part("search-bar")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
				label := i18n.Shared(lang, "desktop.scienceQuery.values.find")
				search = ui.TextField(c.Part("needle"), &v.search, label, label).Icon(icons.Search).Grow(1).MinWidth(0).Submitted()
				if ui.Button(c.Part("search"), i18n.Shared(lang, "desktop.scienceQuery.values.search")).Outline().
					Disabled(busy || !validQueryText(v.search)).Clicked() {
					search = true
				}
			})
			ui.Row(c.Part("selection")).FillWidth().Shrink(0).Gap(6).Items(ui.Center).Children(func() {
				label := i18n.SharedFormat(lang, "desktop.scienceQuery.values.selected", map[string]string{
					"count": strconv.Itoa(len(v.selected)), "limit": strconv.Itoa(queryMaxValues),
				})
				if ui.Checkbox(c.Part("only-selected"), &v.selectedOnly, label).Disabled(len(v.selected) == 0).Changed() {
					v.list = ui.ListState{}
				}
				ui.Spacer(c)
				if ui.Button(c.Part("select-shown"), i18n.Shared(lang, "desktop.scienceQuery.values.selectAll")).Small().Ghost().
					Disabled(v.selectedOnly || v.submitted != v.search || len(v.matches) == 0 || len(v.selected) == queryMaxValues).Clicked() {
					v.selectShown()
				}
			})
			ui.Divider(c)
			a.scienceQueryValueList(c, v, column)
			if hint, warn := v.hint(lang); hint != "" {
				color := a.colors.Subtle
				if warn {
					color = a.theme.Danger
				}
				ui.Paragraph(c, hint, 3).FillWidth().Shrink(0).Color(color)
			}
		})
	}, func() {
		if ui.Button(c.Part("clear-values"), i18n.Shared(lang, "ui.clear")).Ghost().Disabled(len(v.selected) == 0).Clicked() {
			v.selected, v.selectedOnly, v.list = nil, false, ui.ListState{}
		}
		ui.Spacer(c)
		if ui.Button(c.Part("cancel-values"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			q.values = nil
		}
		use = ui.Button(c.Part("use-values"), i18n.Shared(lang, "desktop.scienceQuery.values.use")).Disabled(len(v.selected) == 0).Clicked()
	})
	switch {
	case !q.open:
		*q = scienceQuery{}
	case use:
		q.useQueryValues(v)
	case search && !busy:
		if request, ok := g.queryValuesRequest(); ok {
			send(request)
		}
	}
}

func (v *scienceQueryValues) hint(lang i18n.Language) (string, bool) {
	switch {
	case !validQueryText(v.search):
		return i18n.Shared(lang, "desktop.scienceQuery.invalidValue"), true
	case v.search != v.submitted:
		return i18n.Shared(lang, "desktop.scienceQuery.values.pending"), false
	case v.failed:
		return i18n.Shared(lang, "desktop.scienceQuery.values.failed"), true
	case len(v.selected) == queryMaxValues:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.values.full", map[string]string{"limit": strconv.Itoa(queryMaxValues)}), false
	case v.token != 0 || v.selectedOnly:
		return "", false
	case v.more:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.values.more", map[string]string{"count": strconv.Itoa(len(v.matches))}), false
	default:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.values.scope", map[string]string{"count": strconv.Itoa(len(v.matches))}), false
	}
}

func (a *App) scienceQueryValueList(c ui.C, v *scienceQueryValues, column string) {
	lang := a.language()
	rows := v.matches
	if v.selectedOnly {
		rows = v.selected
	} else if v.search != v.submitted {
		rows = nil
	}
	if len(rows) == 0 {
		text := ""
		switch {
		case v.token != 0:
			text = i18n.Shared(lang, "native.loading")
		case v.search == v.submitted && !v.failed:
			text = i18n.Shared(lang, "native.noMatches")
		}
		ui.Column(c.Part("message")).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
			ui.Text(c, text).Color(a.colors.Subtle)
		})
		return
	}
	empty := i18n.Shared(lang, "desktop.scienceQuery.values.empty")
	v.list.Label = func(i int) string {
		value := rows[i]
		switch {
		case value == "":
			return empty
		case value == empty || strings.TrimSpace(value) != value || strings.HasPrefix(value, `"`):
			return strconv.Quote(value)
		default:
			return value
		}
	}
	ui.List(c.Part("choices"), &v.list, len(rows), func(row ui.ListRow) {
		value, label := rows[row.Index], v.list.Label(row.Index)
		checked := slices.Contains(v.selected, value)
		disabled := !checked && len(v.selected) == queryMaxValues
		box := a.scienceListRow(row)
		toggle := false
		box.Children(func() {
			toggle = ui.Checkbox(row.C.Part("pick"), &checked, "").Label(label).Disabled(disabled).Changed()
			text := ui.Text(row.C, label).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if disabled {
				text.Color(a.colors.Subtle)
			}
		})
		if !disabled && (toggle || box.Clicked()) {
			row.C.After(func() { v.toggle(value) })
		}
	}).Scrollbars().Label(column).FillWidth().Grow(1).MinHeight(0)
}
