package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceGridDuplicates(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	o := &g.overview
	scan := o.duplicateScan
	if !o.duplicateOpen || scan == nil {
		o.duplicateOpen = false
		return
	}
	a.offerDuplicateGroups(g, busy, send)
	lang := g.language
	ui.Column(c.Part("duplicate-groups")).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
			back := i18n.Shared(lang, "desktop.science.grid.profile.back")
			title := i18n.Shared(lang, "desktop.science.grid.duplicates.title")
			if scan.expanded != nil || scan.editing != nil {
				back = i18n.Shared(lang, "desktop.science.grid.analysis.groups")
			}
			if scan.expanded != nil {
				title = i18n.SharedFormat(lang, "desktop.science.grid.analysis.group", map[string]string{"count": strconv.Itoa(len(scan.expanded.rows))})
			}
			_, clicked := a.toolIconButton(c.Part("back"), back, icons.ChevronLeft, false, false)
			if clicked {
				if scan.expanded != nil || scan.editing != nil {
					scan.expanded, scan.editing = nil, nil
				} else {
					o.duplicateOpen = false
					o.duplicateScan = nil
					o.refocus = true
				}
				return
			}
			ui.Text(c, title).Bold().MinWidth(0).Shrink(1).Ellipsis()
			ui.Button(c.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.analysis.duplicateHelp"))
			if scan.hasCounts && scan.expanded == nil && scan.editing == nil {
				ui.Spacer(c)
				ui.Text(c, i18n.SharedFormat(lang, "desktop.science.grid.analysis.count", map[string]string{"count": strconv.Itoa(scan.rows)})).
					Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Shrink(1).Ellipsis()
			}
		})
		if !o.duplicateOpen {
			return
		}
		ui.Divider(c)
		switch {
		case scan.editing != nil:
			a.duplicateKeyEditor(c, g, scan, busy, send)
		case scan.expanded != nil:
			a.gridSourceRecordList(c, g, scan.expanded, busy, send)
		default:
			a.duplicateScope(c, g, scan, busy, send)
			a.duplicateGroupsBody(c, g, o.duplicateScan)
		}
	})
}

func (a *App) duplicateScope(c ui.C, g *scienceGrid, scan *gridDuplicateScan, busy bool, send func(datasession.Request)) {
	lang := g.language
	blocked := busy || scan.token != 0 || g.catalog.token != 0
	if g.request.Query != "" || len(g.request.Filters) > 0 {
		ui.Row(c.Part("scope")).FillWidth().Gap(4).Children(func() {
			for _, scope := range [...]gridProfileScope{gridProfileScopeSource, gridProfileScopeMatches} {
				button := ui.Button(c.KeyInt(int(scope)), gridProfileScopeLabel(lang, scope)).Small().Grow(1).Basis(0).Disabled(blocked)
				if scan.scope == scope {
					button = button.Ghost().Background(a.colors.Selection).Color(a.colors.Text)
				} else {
					button = button.Ghost()
				}
				if button.Clicked() && scan.scope != scope {
					a.performed("science.grid.duplicates.scope", surfaceButton)
					g.overview.compareDuplicates(g, scope, scan.keys)
					a.offerDuplicateGroups(g, busy, send)
				}
			}
		})
	}
	label := i18n.SharedFormat(lang, "desktop.science.grid.analysis.keys", map[string]string{"count": strconv.Itoa(len(scan.keys))})
	if a.gridOverviewAction(c.Part("keys"), label, icons.Columns2, icons.ChevronRight, blocked) {
		a.performed("science.grid.duplicates.keys", surfaceButton)
		scan.editKeys(g.page.TotalColumns)
	}
}

func (a *App) duplicateKeyEditor(c ui.C, g *scienceGrid, scan *gridDuplicateScan, busy bool, send func(datasession.Request)) {
	lang, e := g.language, scan.editing
	label := i18n.SharedFormat(lang, "desktop.science.grid.analysis.keys", map[string]string{"count": strconv.Itoa(e.count)})
	ui.Row(c.Part("selection")).FillWidth().Gap(4).Items(ui.Center).Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).Ellipsis()
		if ui.Button(c.Part("all"), i18n.Shared(lang, "menu.selectAll")).Small().Ghost().Clicked() {
			e.selectAll(true)
		}
		if ui.Button(c.Part("clear"), i18n.Shared(lang, "ui.clear")).Small().Ghost().Clicked() {
			e.selectAll(false)
		}
	})
	if len(g.page.Columns) < g.page.TotalColumns && g.catalog.columns == nil {
		if ui.Button(c.Part("names"), i18n.Shared(lang, "desktop.science.grid.analysis.names")).Small().Outline().Icon(icons.ListTree).
			Disabled(busy || g.catalog.token != 0).Clicked() {
			a.performed("science.grid.duplicates.names", surfaceButton)
			send(g.catalogRequest())
		}
		if g.catalog.failed {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.catalog.failed"), 2).FillWidth().Color(a.colors.Warning)
		}
	}
	columns, offset := g.overviewColumns()
	e.list.Label = func(i int) string {
		if i < offset || i-offset >= len(columns) {
			return i18n.SharedFormat(lang, "desktop.science.grid.analysis.keyColumn", map[string]string{"column": strconv.Itoa(i + 1)})
		}
		return "#" + strconv.Itoa(i+1) + "  " + g.overviewTitle(columns[i-offset], i+1)
	}
	ui.List(c.Part("choices"), &e.list, len(e.picked), func(row ui.ListRow) {
		index := row.Index
		text := e.list.Label(index)
		box := a.scienceListRow(row)
		checked, changed := e.picked[index], false
		box.Children(func() {
			changed = ui.Checkbox(row.C.Part("pick"), &checked, "").Label(text).Changed()
			ui.Text(row.C, text).MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
		if changed || box.Clicked() {
			row.C.After(func() { e.toggle(index) })
		}
	}).Label(label).FillWidth().Height(gridAnalysisListHeight(c, len(e.picked))).Scrollbars()
	if row, ok := e.list.Submitted(); ok && row >= 0 && row < len(e.picked) {
		e.toggle(row)
	}
	ui.Divider(c)
	ui.Row(c.Part("actions")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
		ui.Spacer(c)
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Small().Outline().Clicked() {
			scan.editing = nil
		}
		if ui.Button(c.Part("compare"), i18n.Shared(lang, "desktop.science.grid.analysis.compare")).Small().
			Disabled(busy || e.count == 0 || g.catalog.token != 0).Clicked() {
			keys := e.columns()
			scan.editing = nil
			if !slices.Equal(keys, scan.keys) {
				a.performed("science.grid.duplicates.compare", surfaceButton)
				g.overview.compareDuplicates(g, scan.scope, keys)
				a.offerDuplicateGroups(g, busy, send)
			}
		}
	})
}

func gridAnalysisListHeight(c ui.C, count int) float32 {
	const height = treelist.RowHeight + 4
	return min(float32(min(count, 9))*height, max(height, c.Bounds().Height-252))
}

func (a *App) duplicateGroupsBody(c ui.C, g *scienceGrid, scan *gridDuplicateScan) {
	lang := g.language
	note := func(text string) {
		if text == "" {
			return
		}
		ui.Paragraph(c, text, 0).FillWidth().Shrink(0).PadX(5).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
	}
	switch {
	case !scan.answered:
		note(i18n.Shared(lang, "native.loading"))
	case scan.failed:
		note(i18n.Shared(lang, "desktop.science.grid.duplicates.failed"))
	case scan.truncated:
		note(duplicateStoppedLine(lang, scan.rows))
	case scan.nested:
		note(i18n.Shared(lang, "desktop.science.grid.duplicates.nested"))
	case scan.hasCounts:
		note(duplicateSummaryLine(lang, scan.groups, scan.extra, scan.involved))
		note(scan.offPage)
		if len(scan.lists) == 0 {
			return
		}
		ui.Divider(c)
		list := &scan.groupsList
		list.Label = func(i int) string { return duplicateRowsLine(lang, scan.lists[i]) }
		expand := func(i int) {
			a.performed("science.grid.duplicates.expand", surfaceButton)
			scan.expand(g.page, i)
		}
		ui.List(c.Part("groups"), list, len(scan.lists), func(row ui.ListRow) {
			text := list.Label(row.Index)
			box := a.scienceListRow(row)
			box.Children(func() {
				ui.Icon(row.C, icons.Copy).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
				ui.Text(row.C, text).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				ui.Icon(row.C, icons.ChevronRight).Size(14, 14).Shrink(0).Color(a.colors.Subtle)
			})
			if box.Clicked() {
				row.C.After(func() { expand(row.Index) })
			}
		}).Label(i18n.Shared(lang, "desktop.science.grid.duplicates.title")).FillWidth().Height(gridAnalysisListHeight(c, len(scan.lists))).Scrollbars()
		if i, ok := list.Submitted(); ok {
			expand(i)
		}
	default:
		note(i18n.Shared(lang, "desktop.science.grid.duplicates.failed"))
	}
}
