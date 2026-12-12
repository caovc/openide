package workbench

import (
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/fileicons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/treelist"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/ui"
)

const (
	objectIndent   = 14
	objectIconSize = 14
	objectIconSlot = objectIconSize + catalogGap
)

func scienceObjectColumns(c ui.C) scienceCatalogColumns {
	switch {
	case c.AtLeast(ui.Width(560)):
		return scienceCatalogColumns{164, 104}
	case c.AtLeast(ui.Width(414)):
		return scienceCatalogColumns{128, 80}
	case c.AtLeast(ui.Width(342)):
		return scienceCatalogColumns{104, 68}
	case c.AtLeast(ui.Width(270)):
		return scienceCatalogColumns{0, 72}
	default:
		return scienceCatalogColumns{}
	}
}

func (a *App) scienceObjects(c ui.C, p *project) {
	ui.Container(c.Part("object-pane")).Fill().MinWidth(0).MinHeight(0).Children(func() {
		a.scienceObjectList(c, p, scienceObjectColumns(c))
	})
}

func (a *App) scienceObjectList(c ui.C, p *project, columns scienceCatalogColumns) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	a.scienceCatalogBar(c, p, &v.query, i18n.Shared(lang, "desktop.science.panels.variables"), "objects", func() {
		if _, clicked := a.toolIconButton(c.Part("collapse"), i18n.Shared(lang, "desktop.science.objects.collapse"), icons.ChevronsDownUp, false, len(v.rows) == len(v.indices)); clicked {
			a.performed("science.objects.collapseAll", surfaceButton)
			v.collapseAll()
		}
		if _, clicked := a.toolIconButton(c.Part("tables"), i18n.Shared(lang, "desktop.science.panels.tablesOnly"), icons.Filter, s.panels.tablesOnly, false); clicked {
			s.panels.tablesOnly = !s.panels.tablesOnly
		}
	})
	v.sync(s.objects, s.panels.tablesOnly)
	if len(v.rows) == 0 {
		a.scienceListEmpty(c, s.busy, len(s.objects), i18n.Shared(lang, "desktop.science.panels.emptyObjects"))
		return
	}
	// Give every row the same leading slot. Only the name can shrink with
	// depth, so changing the type icon cannot shift the next column.
	depthLimit := 5
	if columns.first > 0 {
		columns.first -= objectIconSlot
		depthLimit = min(depthLimit, int((columns.first-40)/objectIndent))
	} else if columns.second != 0 || !c.AtLeast(ui.Width(206)) {
		depthLimit = 1
	} else {
		depthLimit = 4
	}
	// Viva reserves eight pixels at the right edge of every tree row.
	ui.Row(c.Part("headings")).FillWidth().Height(treelist.RowHeight).Shrink(0).Items(ui.Center).PadLeft(treeChevron + objectIconSlot).PadRight(8).Gap(catalogGap).Children(func() {
		columns.headings(a, c, i18n.Shared(lang, "desktop.science.objects.name"), i18n.Shared(lang, "desktop.science.objects.type"), i18n.Shared(lang, "desktop.science.objects.value"))
		a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.panels.actions")).Width(objectActionsWidth).Shrink(0).TextCenter()
	})
	ui.Divider(c)
	tree := &v.tree
	tree.DisplayDepth = func(depth int) int { return min(depth, depthLimit) }
	if tree.Node == nil {
		tree.Label = func(i int) string { return v.rows[i].item.Name }
		tree.Key = func(i int) int { return v.rows[i].key }
		tree.RowHeight, tree.Indent = treelist.RowHeight+4, objectIndent
		tree.Node = func(i int) ui.TreeNode {
			row := v.rows[i]
			return ui.TreeNode{Depth: len(row.path), Branch: row.item.ChildCount > 0, Expanded: row.count > 0, Selected: row.key == v.selected, Loading: row.key == v.pending}
		}
	}
	if focused := c.Canvas().Focused(); focused != v.focus {
		v.focus = focused
		if i, ok := treelist.FocusedRow(tree, len(v.rows), focused); ok {
			v.selected = v.rows[i].key
		}
	}
	tree.SelectedColor = a.colors.Selection
	tree.Disclosure = &components.TreeDisclosure{Collapsed: fileicons.TreeChevron(false, a.colors.Dark), Expanded: fileicons.TreeChevron(true, a.colors.Dark), Size: treelist.Icon}
	ui.Tree(c.Part("objects"), tree, len(v.rows), tree.Label, func(i int) {
		a.drawScienceObject(c, p, i, columns)
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.variables")).FillWidth().Grow(1).MinHeight(0).PadY(treelist.PadY)
	if i, ok := tree.Toggled(); ok {
		c.Canvas().RequestFocus(tree.RowID(i))
		c.After(func() { a.toggleScienceObject(p, i) })
	}
	if i, ok := tree.Chosen(); ok {
		row := v.rows[i]
		c.Canvas().RequestFocus(tree.RowID(i))
		v.selected = row.key
		if info, clicked := c.Canvas().ClickInfo(); !clicked || info.Clicks >= 2 {
			op := scienceObjectAction(*row.item).Op
			if op == "inspect" && row.item.ChildCount > 0 {
				c.After(func() { a.toggleScienceObject(p, i) })
			} else if !s.busy && row.item.Binding == "" {
				c.After(func() { a.openScienceObject(p, row, op) })
			}
		}
	}
}

func (a *App) toggleScienceObject(p *project, i int) {
	v := &p.science.panels.objects
	row := v.rows[i]
	v.selected = row.key
	if row.count > 0 {
		a.performed("science.objects.collapse", surfaceButton)
		v.collapse(i)
	} else if !p.science.busy {
		a.pageScienceObject(p, row, 0)
	}
}

func (a *App) pageScienceObject(p *project, row scienceObjectRow, offset int) {
	if p.science.busy {
		return
	}
	a.performed("science.objects.expand", surfaceButton)
	req := row.request("children")
	req.Limit, req.Offset = scienceObjectPage, offset
	a.sendScience(p, req)
	if p.science.busy {
		p.science.panels.objects.pending = row.key
	}
}

func (a *App) openScienceObject(p *project, row scienceObjectRow, op string) {
	a.performed("science.objects.open", surfaceButton)
	a.sendScience(p, row.request(op))
}

func (a *App) drawScienceObject(c ui.C, p *project, i int, columns scienceCatalogColumns) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	row := v.rows[i]
	item := row.item
	indent := float32(v.tree.DisplayDepth(len(row.path)) * objectIndent)
	var slot float32
	if item.ChildCount == 0 {
		slot = treeChevron
	}
	kind, summary := item.Type, item.Summary
	switch item.Binding {
	case "active":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.active"), i18n.Shared(lang, "desktop.science.objects.deferred")
	case "lazy":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.lazy"), i18n.Shared(lang, "desktop.science.objects.deferred")
	}
	paged := row.count > 0 && item.ChildCount > scienceObjectPage
	if paged {
		summary = i18n.SharedFormat(lang, "desktop.science.objects.range", map[string]string{"first": strconv.Itoa(row.offset + 1), "last": strconv.Itoa(row.offset + row.count), "total": strconv.Itoa(item.ChildCount)})
	}
	ui.Row(c).FillWidth().MinWidth(0).Shrink(1).PadLeft(slot).Gap(catalogGap).Items(ui.Center).Children(func() {
		icon, tint := a.scienceObjectIcon(item)
		ui.Icon(c, icon).Size(objectIconSize, objectIconSize).Shrink(0).Color(tint).OverflowTooltip(kind)
		columns.nameText(c, indent, item.Name, kind, summary).LabelFor(v.tree.RowID(i)).Color(treelist.Text(a.colors.Dark))
		if columns.second > 0 {
			scienceCatalogText(c, kind).Width(columns.second).Shrink(0).Color(a.colors.Subtle)
		}
		if columns.first > 0 {
			value := scienceCatalogText(c, summary).Grow(1).Basis(0).MinWidth(0)
			if paged {
				value.FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			} else {
				value.Mono().Color(a.colors.Text)
			}
		}
		ui.Row(c.Part("actions")).Width(objectActionsWidth).Shrink(0).Items(ui.Center).Justify(ui.End).Gap(catalogActionGap).Children(func() {
			if paged {
				if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.science.objects.previous"), icons.ChevronLeft, false, s.busy || row.offset == 0); clicked {
					c.After(func() { a.pageScienceObject(p, row, max(0, row.offset-scienceObjectPage)) })
				}
				if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.objects.next"), icons.ChevronRight, false, s.busy || row.offset+row.count >= item.ChildCount); clicked {
					c.After(func() { a.pageScienceObject(p, row, row.offset+row.count) })
				}
				return
			}
			if item.Binding != "" {
				return
			}
			if item.Table || item.Widget {
				label := i18n.Shared(lang, "desktop.science.panels.viewTable")
				if !item.Table {
					label = i18n.Shared(lang, "desktop.science.panels.viewWidget")
				}
				if _, clicked := a.toolIconButton(c.Part("view"), label, icons.Eye, false, s.busy); clicked {
					c.After(func() { a.openScienceObject(p, row, scienceObjectAction(*item).Op) })
				}
			}
			if _, clicked := a.toolIconButton(c.Part("inspect"), i18n.Shared(lang, "desktop.science.panels.inspect"), icons.Info, false, s.busy); clicked {
				c.After(func() { a.openScienceObject(p, row, "inspect") })
			}
		})
	})
}
