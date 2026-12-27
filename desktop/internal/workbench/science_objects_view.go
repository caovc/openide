package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/fileicons"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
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
		a.scienceObjectList(c, p, scienceObjectColumns(c), func(req datasession.Request) {
			// Typing is not a click, so this cannot wait for AfterPaint.
			objects := &p.science.panels.objects
			if a.project != p || p.science.active() != &integrations.R || p.science.busy || req.Op != "objectFind" || req.Code != "" {
				if objects.findToken == req.FindToken {
					objects.findToken = 0
				}
				return
			}
			a.sendScience(p, req)
		})
	})
}

func (a *App) scienceObjectBar(c ui.C, p *project, find func(datasession.Request)) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	bar := func(k ui.C) ui.Box {
		return ui.Row(k).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8)
	}
	search := func() {
		label := i18n.Shared(lang, "desktop.science.panels.variables")
		id := ui.ID(c.Part("filter"))
		field := ui.TextField(c, &v.query, label, label, ui.WithID(id)).Icon(icons.Search).
			Tooltip(i18n.Shared(lang, "desktop.science.objects.searchLoaded")).Grow(1).Basis(0).MinWidth(0).MaxWidth(360)
		field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			if !event.Release && event.Modifiers == 0 && event.Key == gfx.KeyEscape && v.query.Text() != "" && !v.query.GetEditor().CompositionActive() {
				v.query.SetText("")
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		})
		if v.query.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
			v.query.SetText("")
			c.Canvas().RequestFocusOnce(id)
		}
	}
	isR := s.active() == &integrations.R
	refresh := func() {
		if find != nil && isR && a.objectFindStopButton(c, p) {
			return
		}
		if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "ui.refresh"), icons.RefreshCw, false, s.busy); clicked {
			c.After(func() {
				if v.environment != "" {
					a.selectScienceEnvironment(p, v.environment)
				} else {
					a.sendScience(p, datasession.Request{Op: "objects"})
				}
			})
		}
	}
	stacked := !c.AtLeast(ui.Width(252))
	manage := func() {
		a.scienceImportButton(c, p)
		a.scienceObjectClearButton(c, p)
	}
	if isR {
		bar(c.Part("environment-bar")).Children(func() {
			a.scienceObjectPicker(c, p)
			if s.debugging != nil {
				a.scienceObjectDebugStatus(c, p)
				return
			}
			a.rWorkspaceButton(c, p)
			if !stacked {
				manage()
			}
			refresh()
		})
	}
	controls := func() {
		if stacked && isR && s.debugging == nil {
			manage()
		}
		if _, clicked := a.toolIconButton(c.Part("collapse"), i18n.Shared(lang, "desktop.science.objects.collapse"), icons.ChevronsDownUp, false, !v.expanded); clicked {
			a.performed("science.objects.collapseAll", surfaceButton)
			v.collapseAll()
		}
		if _, clicked := a.toolIconButton(c.Part("tables"), i18n.Shared(lang, "desktop.science.panels.tablesOnly"), icons.Sheet, s.panels.tablesOnly, false); clicked {
			v.setTablesOnly(&s.panels.tablesOnly, !s.panels.tablesOnly)
		}
		if isR {
			a.scienceObjectFilterButton(c.Part("filters"), p)
		} else {
			refresh()
		}
	}
	if !stacked {
		bar(c.Part("toolbar")).Children(func() { search(); controls() })
	} else {
		bar(c.Part("search")).Children(search)
		bar(c.Part("toolbar")).Height(shellHideSize + 4).Gap(4).Justify(ui.End).Children(controls)
	}
	if scienceRprojVisible(p) {
		a.ensureScienceRproj(p)
		a.scienceRprojBar(c, p)
	}
	v.sync(v.items(s), s.panels.tablesOnly)
	if isR {
		a.scienceObjectRecursiveBar(c, p)
	}
	recursive := isR && v.recursive && v.applied != ""
	if recursive {
		if find != nil && v.descendants != nil && !v.descendants.invalid {
			a.scienceObjectFindBar(c, p, find)
		}
	} else if v.filtering() {
		message := i18n.SharedFormat(lang, "desktop.science.objects.matches", map[string]string{
			"matches": strconv.Itoa(v.matches), "loaded": strconv.Itoa(len(v.rows)),
		})
		ui.Text(c, message).PadX(8).PadY(3).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		if isR && find != nil && v.findPositions != nil {
			a.scienceObjectFindBar(c, p, find)
		}
	}
	if isR && find != nil {
		// Changing the query, collapsing a branch or leaving recursive mode
		// invalidates the token. Stop just the scan that lost its owner.
		if handle := v.findInterrupt; handle != nil && v.findToken == 0 && a.project == p {
			v.findInterrupt = nil
			a.beginScienceInterrupt(p, handle)
		}
		if v.findStopped != 0 {
			a.objectFindRetryBar(c, p, find)
		}
	}
	if !recursive && v.findTruncated {
		message := i18n.SharedFormat(lang, "desktop.science.objects.findTruncated", map[string]string{
			"total": strconv.Itoa(v.findTotal),
		})
		ui.Text(c, message).PadX(8).PadY(3).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
	}
	ui.Divider(c)
	// A name, type, or summary past the loaded page is one objectFind. The
	// session scans; this paint only records a new query. Further pages wait
	// for an explicit click. AfterPaint does not run for typing.
	if find != nil && s.active() == &integrations.R {
		if req, ok := v.objectFindRequest(s.busy || s.workspaceFile != nil); ok {
			find(req)
		}
	}
}

func (a *App) objectFindStopButton(c ui.C, p *project) bool {
	s, lang := &p.science, a.language()
	handle := s.panels.objects.findInterrupt
	if handle == nil || !s.busy || s.interrupt != handle {
		return false
	}
	label := i18n.Shared(lang, "desktop.science.objects.findStop")
	hint, icon := label, icons.CircleSlash
	if s.interrupting {
		hint, icon = i18n.Shared(lang, "desktop.science.interrupting"), icons.LoaderCircle
	}
	// Key the parent of the hit, not just the icon helper's first box.
	// A release after the original search ended cannot stop its replacement.
	key := "stop-find/" + strconv.FormatUint(s.panels.objects.findToken, 10)
	ui.Row(c.Key(key)).Shrink(0).Children(func() {
		if a.runToolButtonWithHint(c, label, hint, icon, a.colors.Warning, s.interrupting) {
			c.After(func() { a.interruptScience(p, handle, surfaceButton) })
		}
	})
	return true
}

func (a *App) objectFindRetryBar(c ui.C, p *project, find func(datasession.Request)) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	token, generation := v.findStopped, s.rGeneration
	ui.Row(c.Key("stopped-find/" + strconv.FormatUint(token, 10))).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
		scienceCatalogText(c, i18n.Shared(lang, "desktop.science.objects.findStopped")).
			MinWidth(0).Grow(1).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
		label := i18n.Shared(lang, "desktop.science.objects.findRetry")
		if a.runToolButton(c.Part("retry"), label, icons.RotateCcw, a.colors.Accent, s.busy || v.pending != 0) {
			c.After(func() {
				if a.project != p || generation != s.rGeneration || s.active() != &integrations.R {
					return
				}
				if req, ok := v.retryObjectFind(token, s.busy || s.workspaceFile != nil); ok {
					find(req)
				}
			})
		}
	})
}

func (a *App) scienceObjectFindBar(c ui.C, p *project, find func(datasession.Request)) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	parent, ok := v.findParent()
	if !ok {
		return
	}
	scope := parent.reference()
	label := i18n.Shared(lang, "desktop.science.objects.findNone")
	if v.findMatched > v.findOffset && v.findCount > 0 {
		first, last := strconv.Itoa(v.findOffset+1), strconv.Itoa(min(v.findOffset+v.findCount, v.findMatched))
		total := strconv.Itoa(v.findMatched)
		if c.AtLeast(ui.Width(222)) {
			label = i18n.SharedFormat(lang, "desktop.science.objects.findRange", map[string]string{
				"first": first, "last": last, "total": total,
			})
		} else {
			label = i18n.SharedFormat(lang, "desktop.science.objects.findRangeCompact", map[string]string{
				"first": first, "last": last, "total": total,
			})
		}
	}
	generation, query, page := s.rGeneration, v.findQuery, v.findPageToken
	navigate := func(offset int) {
		c.After(func() {
			if a.project != p || s.rGeneration != generation || v.findPageToken != page || v.findKey != parent.key || v.findQuery != query {
				return
			}
			if req, ok := v.objectFindPage(s.busy || s.workspaceFile != nil, offset); ok {
				find(req)
			}
		})
	}
	wide := c.AtLeast(ui.Width(275))
	if !wide {
		ui.Text(c, scope).Mono().PadX(8).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS)
	}
	// A press belongs to the page it started on, including after switching
	// to a console with the same query at the same screen coordinates.
	key := "find-page/" + strconv.FormatUint(generation, 10) + "/" + strconv.FormatUint(page, 10)
	ui.Row(c.Key(key)).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
		if wide {
			ui.Text(c, scope).Mono().Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS)
		}
		count := ui.Text(c, label).MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		if !wide {
			count.Grow(1).Basis(0)
		}
		previous, next := v.objectFindOffsets()
		disabled := s.busy || v.pending != 0 || v.findToken != 0
		if previous >= 0 {
			if _, clicked := a.toolIconButton(c.Part("find-previous"), i18n.Shared(lang, "desktop.science.objects.findPrevious"), icons.ChevronLeft, false, disabled); clicked {
				navigate(previous)
			}
		}
		if next >= 0 {
			if _, clicked := a.toolIconButton(c.Part("find-next"), i18n.Shared(lang, "desktop.science.objects.findNext"), icons.ChevronRight, false, disabled); clicked {
				navigate(next)
			}
		}
	})
}

// The global or package tree remains a filterable snapshot while Ark is
// reserved. Reuse the disabled management slots so no row is lost to a banner.
func (a *App) scienceObjectDebugStatus(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	label := i18n.Shared(lang, "desktop.science.debug.session.snapshot")
	if !c.AtLeast(ui.Width(270)) {
		label = i18n.Shared(lang, "desktop.science.debug.session.active")
	}
	if c.AtLeast(ui.Width(166)) {
		ui.Text(c, label).Shrink(0).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
	}
	if !a.hasPausedRDebugger(p) || p.debug.activeSession() != s.debugging || !s.debugging.console.matches(p) {
		ui.Icon(c, icons.Bug).Size(14, 14).Shrink(0).Color(a.colors.Warning)
		return
	}
	action := a.pausedRDebuggerButton(p)
	show := i18n.Shared(lang, "desktop.science.debug.session.showLocals")
	hit := actionTargetID(c, "object-locals", scienceSessionKey(p, "object-locals", true))
	if a.runToolIconWithHint(c.Part("object-locals"), hit, show, action.hint, action.icon, action.tint, false, false, gfx.HitOptions{Role: gfx.RoleButton}) {
		c.After(action.run)
	}
}

func (a *App) scienceObjectList(c ui.C, p *project, columns scienceCatalogColumns, find func(datasession.Request)) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	a.scienceObjectBar(c, p, find)
	if v.environment == "" && s.active() == &integrations.R {
		if v.catalogStatus == "omitted" {
			a.scienceListEmpty(c, s.busy && s.debugging == nil, 0, i18n.Shared(lang, "desktop.science.rWorkspace.catalogOmitted"))
			return
		}
		if v.catalogStatus == "compact" {
			ui.Row(c.Part("compact-catalog")).FillWidth().Height(22).Shrink(0).Items(ui.Center).PadX(8).Children(func() {
				ui.Text(c, i18n.Shared(lang, "desktop.science.rWorkspace.compact")).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			})
		}
	}
	// The stopped bar is the empty state until the user retries. Do not
	// report zero matches or ask them to select an already selected branch.
	if v.findStopped != 0 && (v.recursive && v.descendants == nil || !v.recursive && len(v.indices) == 0) {
		return
	}
	if s.debugging != nil && (len(v.rows) == 0 || v.recursive && v.applied != "" && v.descendants == nil) {
		a.panelMessage(c, i18n.Shared(lang, "desktop.science.debug.session.refresh"), a.colors.Subtle)
		return
	}
	if s.active() == &integrations.R && v.recursive && v.applied != "" {
		a.scienceObjectDescendantList(c, p)
		return
	}
	if len(v.indices) == 0 {
		a.scienceListEmpty(c, s.busy, len(v.rows), i18n.Shared(lang, "desktop.science.panels.emptyObjects"))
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
		tree.Label = func(i int) string { return v.visible(i).item.Name }
		tree.Key = func(i int) int { return v.visible(i).key }
		tree.RowHeight, tree.Indent = treelist.RowHeight+4, objectIndent
		tree.Node = func(i int) ui.TreeNode {
			row := v.visible(i)
			return ui.TreeNode{Depth: len(row.path), Branch: row.item.ChildCount > 0, Expanded: row.count > 0, Selected: row.key == v.selected, Loading: row.key == v.pending}
		}
	}
	if focused := c.Canvas().Focused(); focused != v.focus {
		v.focus = focused
		if i, ok := treelist.FocusedRow(tree, len(v.indices), focused); ok {
			v.selected = v.visible(i).key
		}
	}
	tree.SelectedColor = a.colors.Selection
	tree.Disclosure = &components.TreeDisclosure{Collapsed: fileicons.TreeChevron(false, a.colors.Dark), Expanded: fileicons.TreeChevron(true, a.colors.Dark), Size: treelist.Icon}
	var searched scienceObjectRow
	if v.findPositions != nil {
		searched, _ = v.findParent()
	}
	ui.Tree(c.Part("objects"), tree, len(v.indices), tree.Label, func(i int) {
		a.drawScienceObject(c, p, i, columns, searched)
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.variables")).FillWidth().Grow(1).MinHeight(0).PadY(treelist.PadY)
	if i, ok := tree.Toggled(); ok {
		c.Canvas().RequestFocus(tree.RowID(i))
		row := v.visible(i)
		c.After(a.afterScienceObject(p, row, func() { a.toggleScienceObject(p, row) }))
	}
	if i, ok := tree.Chosen(); ok {
		index := v.indices[i]
		row := v.rows[index]
		c.Canvas().RequestFocus(tree.RowID(i))
		v.selected = row.key
		if info, clicked := c.Canvas().ClickInfo(); !clicked || info.Clicks >= 2 {
			op := scienceObjectAction(*row.item).Op
			if op == "inspect" && row.item.ChildCount > 0 {
				c.After(a.afterScienceObject(p, row, func() { a.toggleScienceObject(p, row) }))
			} else if !s.busy && row.item.Binding == "" {
				c.After(a.afterScienceObject(p, row, func() { a.openScienceObject(p, row, op) }))
			}
		}
	}
	if v.selected != 0 && s.active() == &integrations.R {
		for _, index := range v.indices {
			if row := v.rows[index]; row.key == v.selected {
				a.scienceObjectReferenceBar(c, p, row)
				break
			}
		}
	}
}

func (a *App) toggleScienceObject(p *project, row scienceObjectRow) {
	v := &p.science.panels.objects
	i := slices.IndexFunc(v.rows, func(current scienceObjectRow) bool {
		return current.key == row.key && current.item == row.item
	})
	if i < 0 || v.rows[i].count != row.count || v.rows[i].offset != row.offset {
		return
	}
	v.selected = row.key
	if row.count > 0 {
		a.performed("science.objects.collapse", surfaceButton)
		v.collapse(i)
	} else if !p.science.busy {
		a.pageScienceObject(p, row, 0)
	}
}

func (a *App) pageScienceObject(p *project, row scienceObjectRow, offset int) {
	if p.science.busy || !p.science.panels.objects.currentRow(row) {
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
	if p.science.busy || !p.science.panels.objects.currentRow(row) {
		return
	}
	a.performed("science.objects.open", surfaceButton)
	a.sendScience(p, row.request(op))
}

func (a *App) drawScienceObject(c ui.C, p *project, i int, columns scienceCatalogColumns, searched scienceObjectRow) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	row := v.visible(i)
	item := row.item
	indent := float32(v.tree.DisplayDepth(len(row.path)) * objectIndent)
	var slot float32
	if item.ChildCount == 0 {
		slot = treeChevron
	}
	kind, summary := item.Type, item.Summary
	switch item.Binding {
	case "unavailable":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.unavailable"), i18n.Shared(lang, "desktop.science.objects.deferred")
	case "private":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.protected"), i18n.Shared(lang, "desktop.science.objects.protectedValue")
	case "active":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.active"), i18n.Shared(lang, "desktop.science.objects.deferred")
	case "lazy":
		kind, summary = i18n.Shared(lang, "desktop.science.objects.lazy"), i18n.Shared(lang, "desktop.science.objects.deferred")
	}
	// Paging an ancestor would replace the searched branch and lose
	// the page to restore when the query is cleared.
	paged := row.count > 0 && item.ChildCount > scienceObjectPage && (searched.key == 0 || !row.contains(searched))
	if paged {
		summary = i18n.SharedFormat(lang, "desktop.science.objects.range", map[string]string{"first": strconv.Itoa(row.offset + 1), "last": strconv.Itoa(row.offset + row.count), "total": strconv.Itoa(item.ChildCount)})
	}
	ui.Row(c).FillWidth().MinWidth(0).Shrink(1).PadLeft(slot).Gap(catalogGap).Items(ui.Center).Children(func() {
		icon, tint := a.scienceObjectIcon(item)
		ui.Icon(c, icon).Size(objectIconSize, objectIconSize).Shrink(0).Color(tint).OverflowTooltip(kind)
		name := columns.nameText(c, indent, item.Name, kind, summary).LabelFor(v.tree.RowID(i)).Color(treelist.Text(a.colors.Dark))
		if s.active() == &integrations.R {
			a.scienceObjectMenu(c, p, name, row)
		}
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
					c.After(a.afterScienceObject(p, row, func() { a.pageScienceObject(p, row, max(0, row.offset-scienceObjectPage)) }))
				}
				if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.objects.next"), icons.ChevronRight, false, s.busy || row.offset+row.count >= item.ChildCount); clicked {
					c.After(a.afterScienceObject(p, row, func() { a.pageScienceObject(p, row, row.offset+row.count) }))
				}
				return
			}
			if item.Binding != "" {
				a.scienceResolveObjectButton(c, p, row)
				return
			}
			if item.Table || item.Widget {
				label := i18n.Shared(lang, "desktop.science.panels.viewTable")
				if !item.Table {
					label = i18n.Shared(lang, "desktop.science.panels.viewWidget")
				}
				if _, clicked := a.toolIconButton(c.Part("view"), label, icons.Eye, false, s.busy); clicked {
					c.After(a.afterScienceObject(p, row, func() { a.openScienceObject(p, row, scienceObjectAction(*item).Op) }))
				}
			}
			if _, clicked := a.toolIconButton(c.Part("inspect"), i18n.Shared(lang, "desktop.science.panels.inspect"), icons.Info, false, s.busy); clicked {
				c.After(a.afterScienceObject(p, row, func() { a.openScienceObject(p, row, "inspect") }))
			}
		})
	})
}
