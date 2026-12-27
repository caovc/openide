package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Reuse the rule editor's modal and keep a separate draft until confirmation.
func (a *App) scienceQueryValuesPage(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	q, v, lang := &g.scienceQuery, g.values, a.language()
	search, use := false, false
	title := i18n.Shared(lang, "desktop.scienceQuery.values.title")
	column := q.columnName(lang, v.column)
	compact := c.Bounds().Width < 400
	meta, sas := q.queryColumn(v.column), a.gridUsingSAS()
	if v.paste != nil {
		a.queryPastePage(c.Part("paste-values"), v, column, meta, sas)
		return
	}
	// Bind dismissal to the picker: Escape and the title-bar close button
	// cancel this list, just like Cancel, while preserving unsaved rules.
	ui.Modal(c, &v.open, title, scienceQuerySize(), func() {
		ui.Column(c.Part("values")).Fill().Gap(8).Children(func() {
			ui.Row(c.Part("values-title")).FillWidth().Shrink(0).Gap(6).Items(ui.Center).Children(func() {
				ui.Text(c, column).Bold().Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				if queryPasteSupported(meta, sas) {
					paste := i18n.Shared(lang, "desktop.scienceQuery.paste.title")
					button := ui.Button(c.Part("paste"), paste).Small().Ghost().Icon(icons.ListPlus)
					if compact {
						button.IconOnly().Size(28, 28).Tooltip(paste)
					}
					if button.Clicked() {
						v.paste = &queryPasteDraft{open: true}
					}
				}
			})
			if zone := gridTimeZoneHint(lang, meta); zone != "" {
				detail := zone + "  ·  " + i18n.Shared(lang, "desktop.scienceQuery.values.timeGrouping")
				ui.Row(c.Part("zone")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
					ui.Icon(c, icons.Clock).Size(14, 14).Color(a.colors.Subtle)
					ui.Paragraph(c, detail, 3).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
						MinWidth(0).Grow(1).EllipsisTooltip(true)
				})
			}
			ui.Row(c.Part("search-bar")).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
				label := i18n.Shared(lang, "desktop.scienceQuery.values.find")
				field := ui.TextField(c.Part("needle"), &v.search, label, label).Grow(1).MinWidth(0)
				searchLabel := i18n.Shared(lang, "desktop.scienceQuery.values.search")
				button := ui.Button(c.Part("search"), searchLabel).Outline().Disabled(busy || !v.canSearch())
				if compact {
					button.Icon(icons.Search).IconOnly().Size(28, 28).Tooltip(searchLabel)
				} else {
					field.Icon(icons.Search)
				}
				search = field.Submitted()
				if button.Clicked() {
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
				remove, enabled := v.shownAction()
				action, icon := i18n.Shared(lang, "desktop.scienceQuery.values.selectAll"), icons.ListChecks
				if remove {
					action, icon = i18n.Shared(lang, "desktop.scienceQuery.values.deselectShown"), icons.SquareSlash
				}
				button := ui.Button(c.Part("select-shown"), action).Small().Ghost().Disabled(!enabled)
				if compact {
					button.Icon(icon).IconOnly().Size(28, 28).Tooltip(action)
				}
				if button.Clicked() {
					if remove {
						v.deselectShown()
					} else {
						v.selectShown()
					}
				}
			})
			ui.Divider(c)
			a.scienceQueryValueList(c, v, column)
			if hint, warn := v.hint(lang); hint != "" {
				color := a.colors.Subtle
				if warn {
					color = a.theme.Danger
				}
				ui.Paragraph(c, hint, 3).FillWidth().Shrink(0).Color(color).
					HitWith(ui.ID(c.Part("hint")), hint, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
			}
		})
	}, func() {
		clearLabel := i18n.Shared(lang, "ui.clear")
		clearButton := ui.Button(c.Part("clear-values"), clearLabel).Ghost().Disabled(len(v.selected) == 0)
		if compact {
			clearButton.Icon(icons.Eraser).IconOnly().Size(28, 28).Tooltip(clearLabel)
		}
		if clearButton.Clicked() {
			v.selected, v.picks = nil, nil
			v.selectedOnly, v.list = false, ui.ListState{}
		}
		ui.Spacer(c)
		cancel := ui.Button(c.Part("cancel-values"), i18n.Shared(lang, "ui.cancel")).Outline()
		apply := ui.Button(c.Part("use-values"), i18n.Shared(lang, "desktop.scienceQuery.values.use")).Disabled(len(v.selected) == 0)
		if compact {
			cancel.Small().MinWidth(56)
			apply.Small()
		}
		if cancel.Clicked() {
			q.values = nil
		}
		use = apply.Clicked()
	})
	switch {
	case !v.open:
		q.values = nil
	case use:
		q.useQueryValues(v)
	case search && !busy && v.canSearch():
		if request, ok := g.queryValuesRequest(); ok {
			send(request)
		}
	}
}

func (v *scienceQueryValues) canSearch() bool {
	return validQueryText(v.search) && (v.token == 0 || v.submitted != v.search)
}

func (v *scienceQueryValues) hint(lang i18n.Language) (string, bool) {
	switch {
	case !validQueryText(v.search):
		return i18n.Shared(lang, "desktop.scienceQuery.invalidValue"), true
	case v.search != v.submitted:
		return i18n.Shared(lang, "desktop.scienceQuery.values.pending"), false
	case v.failed:
		return i18n.Shared(lang, "desktop.scienceQuery.values.failed"), true
	case len(v.selected) >= queryMaxValues:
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
		case v.token != 0 && v.search == v.submitted:
			text = i18n.Shared(lang, "native.loading")
		case v.search == v.submitted && !v.failed:
			text = i18n.Shared(lang, "native.noMatches")
		}
		ui.Column(c.Part("message")).FillWidth().Grow(1).MinHeight(0).Center().Children(func() {
			if text != "" {
				ui.Text(c, text).Color(a.colors.Subtle).HitWith(ui.ID(c.Part("state")), text, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
			}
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
		checked := v.selectedOnly || v.picked(value)
		disabled := !checked && len(v.selected) >= queryMaxValues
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
