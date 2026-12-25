package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceObjectRecursiveBar(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	if !v.recursive && v.selected == 0 && !v.expanded && v.applied == "" {
		return
	}
	parent, ok := v.descendantParent()
	label := i18n.Shared(lang, "desktop.science.descendants.toggle")
	help := i18n.Shared(lang, "desktop.science.descendants.hint")
	if !ok {
		help = i18n.Shared(lang, "desktop.science.descendants.choose")
	}
	ui.Row(c.Part("descendant-scope")).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(8).Children(func() {
		enabled := v.recursive
		if ui.Checkbox(c.Part("descendants"), &enabled, label).Tooltip(help).Disabled(!ok && !enabled).Changed() {
			a.performed("science.objects.recursive", surfaceButton)
			v.setRecursive(enabled)
			v.sync(v.items(s), s.panels.tablesOnly)
		}
		if !c.AtLeast(ui.Width(214)) {
			return
		}
		if page := v.descendants; page != nil && !page.invalid {
			count := i18n.SharedFormat(lang, "desktop.science.descendants.scanned", map[string]string{"count": strconv.Itoa(page.scanned)})
			scienceCatalogText(c, count).MinWidth(0).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		} else if ok {
			scope := scienceObjectReference(parent.environment, parent.root, parent.path)
			scienceCatalogText(c, scope).Mono().MinWidth(0).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		} else {
			scienceCatalogText(c, help).MinWidth(0).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		}
	})
}

func (a *App) scienceObjectDescendantList(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	page := v.descendants
	switch {
	case page == nil && (v.findToken != 0 || s.busy):
		a.scienceListEmpty(c, true, 0, "")
		return
	case page == nil:
		msg := i18n.Shared(lang, "desktop.science.descendants.choose")
		if _, valid := scienceObjectFindQuery(strings.TrimSpace(v.query.Text())); !valid {
			msg = i18n.Shared(lang, "desktop.science.descendants.badQuery")
		}
		a.panelMessage(c, msg, a.colors.Subtle)
		return
	case page.invalid:
		a.panelMessage(c, i18n.Shared(lang, "desktop.science.descendants.invalid"), a.theme.Danger)
		return
	}
	if v.findTruncated || page.depthLimited {
		var limits []string
		if v.findTruncated {
			limits = append(limits, i18n.Shared(lang, "desktop.science.descendants.limit"))
		}
		if page.depthLimited {
			limits = append(limits, i18n.Shared(lang, "desktop.science.descendants.depth"))
		}
		msg := strings.Join(limits, " ")
		ui.Paragraph(c, msg, 3).FillWidth().Shrink(0).PadX(8).PadY(3).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).OverflowTooltip(msg)
	}
	page.filterRows(v.appliedFilter)
	if len(page.visible) == 0 {
		label := i18n.Shared(lang, "desktop.science.objects.findNone")
		if len(page.rows) > 0 {
			label = i18n.Shared(lang, "desktop.science.descendants.pageEmpty")
		}
		a.panelMessage(c, label, a.colors.Subtle)
		return
	}
	hit := func(i int) scienceObjectHit { return page.rows[page.visible[i]] }
	page.list.Label = func(i int) string { return hit(i).expression }
	page.list.Key = func(i int) int { return hit(i).row.key }
	ui.List(c.Part("descendant-results"), &page.list, len(page.visible), func(row ui.ListRow) {
		a.scienceObjectDescendantRow(row, p, page, hit(row.Index))
	}).Scrollbars().FillWidth().Grow(1).MinHeight(0).Label(i18n.Shared(lang, "desktop.science.descendants.list"))
	if i, ok := page.list.Submitted(); ok && i >= 0 && i < len(page.visible) {
		target := p.descendantTarget(page, hit(i))
		op := "inspect"
		if target.hit.row.item.Table {
			op = "table"
		}
		c.After(func() { a.openScienceDescendant(p, target, op, surfaceButton) })
	}
}

func (a *App) openScienceDescendant(p *project, target scienceDescendantTarget, op string, surface actionSurface) {
	if a.closingProject || a.project != p {
		return
	}
	if req, ok := target.request(p, op); ok {
		a.performed("science.objects.open", surface)
		a.sendScience(p, req)
	}
}

func (a *App) useScienceDescendant(p *project, target scienceDescendantTarget, insert bool, surface actionSurface) {
	if !a.closingProject && a.project == p && target.current(p) {
		a.useScienceObjectReference(p, target.hit.row, insert, surface)
	}
}

func (a *App) scienceObjectDescendantRow(row ui.ListRow, p *project, page *scienceObjectDescendants, hit scienceObjectHit) {
	c, lang, item := row.C, a.language(), hit.row.item
	v := &p.science.panels.objects
	target := p.descendantTarget(page, hit)
	canInsert := func() bool {
		editor := p.science.panels.prompt.GetEditor()
		return p.remote == nil && !p.standalone && (editor == nil || !editor.CompositionActive())
	}
	use := func(insert bool, surface actionSurface) {
		c.After(func() { a.useScienceDescendant(p, target, insert, surface) })
	}
	open := func(op string, surface actionSurface) {
		c.After(func() { a.openScienceDescendant(p, target, op, surface) })
	}
	copyLabel := i18n.Shared(lang, "desktop.science.objects.copyExpression")
	insertLabel := i18n.Shared(lang, "desktop.science.objects.insertExpression")
	inspectLabel := i18n.Shared(lang, "desktop.science.panels.inspect")
	tableLabel := i18n.Shared(lang, "desktop.science.panels.viewTable")
	pending := a.closingProject || v.findToken != 0
	disabled := pending || !target.canRead(p)
	box := row.Element.Column().FillWidth().Height(55).PadX(8).PadY(4).Gap(1)
	if row.Selected() {
		box.Background(a.colors.Selection)
	} else {
		box.Hover(ui.Look{}.Background(a.colors.Hover))
	}
	box.Children(func() {
		ui.Row(c.Part("match")).FillWidth().Height(shellHideSize).Gap(5).Items(ui.Center).Children(func() {
			if c.AtLeast(ui.Width(200)) {
				icon, tint := a.scienceObjectIcon(item)
				ui.Icon(c, icon).Size(objectIconSize, objectIconSize).Shrink(0).Color(tint).OverflowTooltip(item.Type)
			}
			label := gridText(item.Name)
			hint := strings.TrimSpace(hit.ancestors + "\n" + label + "  " + item.Type + "\n" + item.Summary)
			name := ui.Text(c, label).Bold().MinWidth(0).Grow(1).Ellipsis().OverflowTooltip(hint).LabelFor(row.ID)
			ui.ContextMenu(c, name, func(menu *ui.MenuItems) {
				if item.Table && menu.Item(tableLabel).Icon(icons.Eye).Disabled(disabled).Clicked() {
					open("table", surfaceContextMenu)
				}
				if menu.Item(inspectLabel).Icon(icons.Info).Disabled(disabled).Clicked() {
					open("inspect", surfaceContextMenu)
				}
				menu.Separator()
				if menu.Item(copyLabel).Icon(icons.Copy).Disabled(pending).Clicked() {
					use(false, surfaceContextMenu)
				}
				if menu.Item(insertLabel).Icon(icons.TextCursorInput).Disabled(pending || !canInsert()).Clicked() {
					use(true, surfaceContextMenu)
				}
			})
			if c.AtLeast(ui.Width(268)) && hit.ancestors != "" {
				scienceCatalogText(c, hit.ancestors).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Shrink(1)
			}
			op, action, icon := "inspect", inspectLabel, icons.Info
			if item.Table {
				op, action, icon = "table", tableLabel, icons.Eye
			}
			if _, clicked := a.toolIconButton(c.Part("open"), action, icon, false, disabled); clicked {
				open(op, surfaceButton)
			}
			if _, clicked := a.toolIconButton(c.Part("copy"), copyLabel, icons.Copy, false, pending); clicked {
				use(false, surfaceButton)
			}
			if _, clicked := a.toolIconButton(c.Part("insert"), insertLabel, icons.TextCursorInput, false, pending || !canInsert()); clicked {
				use(true, surfaceButton)
			}
		})
		ui.Row(c.Part("path")).FillWidth().Height(19).Gap(6).Items(ui.Center).Children(func() {
			scienceCatalogText(c, hit.expression).Mono().MinWidth(0).Grow(1).FontSize(a.theme.Metrics.FontSizeS)
			if c.AtLeast(ui.Width(300)) {
				scienceCatalogText(c, strings.TrimSpace(item.Type+"  "+item.Summary)).Color(a.colors.Subtle).MinWidth(0).Shrink(1).FontSize(a.theme.Metrics.FontSizeS)
			}
		})
	})
}
