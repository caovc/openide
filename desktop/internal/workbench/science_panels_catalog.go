package workbench

import (
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/treelist"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

// A session response replaces the immutable snapshot. Filtering builds an
// index into it only when the snapshot or the query changes. A list row keeps
// its original key while the user narrows the results.
type scienceCatalog[T any] struct {
	list           ui.ListState
	query, applied string
	onlyTables     bool
	snapshot       []T
	indices        []int
}

func (v *scienceCatalog[T]) filter(items []T, tables bool, match func(T, string) bool) bool {
	same := len(v.snapshot) == len(items) && (len(items) == 0 || &v.snapshot[0] == &items[0])
	if same && v.query == v.applied && tables == v.onlyTables {
		return false
	}
	v.list.Select(-1)
	v.list.ScrollTo(0, ui.ListStart)
	v.snapshot, v.applied, v.onlyTables = items, v.query, tables
	v.indices = v.indices[:0]
	needle := strings.ToLower(strings.TrimSpace(v.query))
	for i, item := range items {
		if match(item, needle) {
			v.indices = append(v.indices, i)
		}
	}
	v.list.Key = func(i int) int { return v.indices[i] }
	return true
}

func (a *App) scienceListRow(row ui.ListRow) ui.Box {
	box := row.Element.FillWidth().Height(treelist.RowHeight + 4).Items(ui.Center).PadX(10).Gap(8)
	if row.Selected() {
		return box.Background(a.colors.Selection)
	}
	return box.Hover(ui.Look{}.Background(a.colors.Hover))
}

func (a *App) scienceListEmpty(c ui.C, busy bool, total int, message string) {
	switch {
	case total > 0:
		message = a.text.Console.NoMatches
	case busy:
		message = i18n.Shared(a.language(), "native.loading")
	}
	a.panelMessage(c, message, a.colors.Subtle)
}

func (a *App) scienceCatalogBar(c ui.C, p *project, query *string, label, op string, controls func()) {
	bar := func(k ui.C) ui.Box {
		return ui.Row(k).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8)
	}
	search := func() {
		ui.Row(c.Part("search")).Grow(1).Basis(0).MinWidth(0).Items(ui.Center).Gap(4).Children(func() {
			ui.TextField(c.Part("filter"), query, label, label).Icon(icons.Search).Tooltip(label).Grow(1).Basis(0).MinWidth(0).MaxWidth(360)
			if *query != "" {
				if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(a.language(), "ui.clear"), icons.X, false, false); clicked {
					*query = ""
				}
			}
		})
	}
	buttons := func() {
		controls()
		if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(a.language(), "ui.refresh"), icons.RefreshCw, false, p.science.busy); clicked {
			c.After(func() { a.sendScience(p, datasession.Request{Op: op}) })
		}
	}
	if op == "packages" && !c.AtLeast(ui.Width(packageInlineWidth)) {
		bar(c.Part("filter-line")).Children(search)
		bar(c.Part("toolbar")).Height(shellHideSize + 4).Justify(ui.End).Children(buttons)
	} else {
		bar(c.Part("toolbar")).Children(func() { search(); buttons() })
	}
	ui.Divider(c)
}

func scienceObjectAction(object datasession.Object) datasession.Request {
	op := "inspect"
	switch {
	case object.Table:
		op = "table"
	case object.Widget:
		op = "widget"
	}
	return datasession.Request{Op: op, Name: object.Name}
}

const (
	catalogGap          = 6
	catalogActionGap    = 4
	packageActionsWidth = 3*shellHideSize + 2*catalogActionGap
	packageInlineWidth  = 216 // 64 for the name, 40 for status, actions, gaps and padding
	objectActionsWidth  = 2*shellHideSize + catalogActionGap
)

// Read the width of the docked panel once, before declaring virtual rows.
// A zero first width allocates all remaining space to the name and omits
// the summary. A zero second width also omits the version or type.
type scienceCatalogColumns struct{ first, second float32 }

func sciencePackageColumns(c ui.C) scienceCatalogColumns {
	switch {
	case c.AtLeast(ui.Width(610)):
		return scienceCatalogColumns{150, 82}
	case c.AtLeast(ui.Width(500)):
		return scienceCatalogColumns{122, 72}
	case c.AtLeast(ui.Width(410)):
		return scienceCatalogColumns{96, 60}
	case c.AtLeast(ui.Width(302)):
		return scienceCatalogColumns{0, 64}
	default:
		return scienceCatalogColumns{}
	}
}

func (a *App) scienceCatalogHeading(c ui.C, label string) ui.Box {
	return ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Weight(gfx.WeightMedium).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
}

func scienceCatalogText(c ui.C, value string) ui.Box {
	display := gridText(value)
	box := ui.Text(c, display).Ellipsis().EllipsisTooltip(true)
	if display != value {
		box.EllipsisTooltip(false).OverflowTooltip(value)
	}
	return box
}

func (columns scienceCatalogColumns) name(box ui.Box, indent float32) ui.Box {
	if columns.first == 0 {
		return box.Grow(1).Basis(0).MinWidth(0)
	}
	return box.Width(columns.first - indent).Shrink(0)
}

func (columns scienceCatalogColumns) headings(a *App, c ui.C, name, detail, summary string) {
	columns.name(a.scienceCatalogHeading(c, name), 0)
	if columns.second > 0 {
		a.scienceCatalogHeading(c, detail).Width(columns.second).Shrink(0)
	}
	if columns.first > 0 {
		a.scienceCatalogHeading(c, summary).Grow(1).Basis(0).MinWidth(0)
	}
}

func (columns scienceCatalogColumns) nameText(c ui.C, indent float32, name, detail, summary string) ui.Box {
	box := columns.name(scienceCatalogText(c, name), indent).Mono().Weight(gfx.WeightMedium)
	if columns.first == 0 {
		// In the compact layout keep the omitted information on the name.
		box.EllipsisTooltip(false).OverflowTooltip(strings.TrimSpace(name + "  " + detail + "\n" + summary))
	}
	return box
}

func (a *App) sciencePackages(c ui.C, p *project) {
	ui.Container(c.Part("package-pane")).Fill().MinWidth(0).MinHeight(0).Children(func() {
		a.sciencePackageList(c, p, sciencePackageColumns(c))
	})
}

func (a *App) sciencePackageList(c ui.C, p *project, columns scienceCatalogColumns) {
	s, lang := &p.science, a.language()
	v := &s.panels.packages
	label := i18n.Shared(lang, "desktop.science.panels.packages")
	a.scienceCatalogBar(c, p, &v.query, label, "packages", func() {
		install := i18n.Shared(lang, "desktop.science.panels.install")
		button := ui.Button(c.Part("install"), install).Icon(icons.PackagePlus).Ghost().Shrink(0).Disabled(s.busy)
		if !c.AtLeast(ui.Width(444)) {
			button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(install)
		}
		if button.Clicked() {
			s.panels.pending = datasession.Request{Op: "install", Name: strings.TrimSpace(v.query)}
		}
		a.scienceEnvironmentMenu(c.Part("environment"), p)
	})
	v.filter(s.packages, false, func(item datasession.Package, query string) bool {
		return query == "" || strings.Contains(strings.ToLower(item.Name), query) || strings.Contains(strings.ToLower(item.Description), query)
	})
	if len(v.indices) == 0 {
		a.scienceListEmpty(c, s.busy, len(s.packages), i18n.Shared(lang, "desktop.science.panels.emptyPackages"))
	} else {
		stacked := !c.AtLeast(ui.Width(packageInlineWidth))
		statusWidth := float32(54)
		nameTitle := i18n.Shared(lang, "desktop.science.panels.packageName")
		if !c.AtLeast(ui.Width(244)) {
			statusWidth = 40
			nameTitle = i18n.Shared(lang, "desktop.science.objects.name")
		}
		ui.Row(c.Part("headings")).FillWidth().Height(treelist.RowHeight).Shrink(0).Items(ui.Center).PadX(10).Gap(catalogGap).Children(func() {
			columns.headings(a, c, nameTitle, i18n.Shared(lang, "desktop.science.packages.version"), i18n.Shared(lang, "desktop.science.packages.description"))
			a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.packages.status")).Width(statusWidth).Shrink(0).TextCenter()
			if !stacked {
				a.scienceCatalogHeading(c, i18n.Shared(lang, "desktop.science.panels.actions")).Width(packageActionsWidth).Shrink(0).TextCenter()
			}
		})
		ui.Divider(c)
		v.list.Label = func(i int) string { return s.packages[v.indices[i]].Name }
		ui.List(c.Part("packages"), &v.list, len(v.indices), func(row ui.ListRow) {
			a.sciencePackageRow(row, p, s.packages[v.indices[row.Index]], columns, statusWidth, stacked)
		}).Scrollbars().Label(label).FillWidth().Grow(1).MinHeight(0).PadY(treelist.PadY)
		if i, ok := v.list.Submitted(); ok && !s.busy && i >= 0 && i < len(v.indices) {
			name := s.packages[v.indices[i]].Name
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Name: name}) })
		}
	}
	a.sciencePackageConfirmation(c.Part("package-dialog"), p)
}

func (a *App) sciencePackageRow(row ui.ListRow, p *project, item datasession.Package, columns scienceCatalogColumns, statusWidth float32, stacked bool) {
	c, lang, s := row.C, a.language(), &p.science
	box := a.scienceListRow(row).Gap(catalogGap)
	if stacked {
		box.Column().Height(2*shellHideSize + 6).PadY(3).Gap(0)
	}
	details := func() {
		columns.nameText(c, 0, item.Name, item.Version, item.Description).Color(treelist.Text(a.colors.Dark))
		if columns.second > 0 {
			scienceCatalogText(c, item.Version).Width(columns.second).Shrink(0).Color(a.colors.Subtle)
		}
		if columns.first > 0 {
			scienceCatalogText(c, item.Description).Grow(1).Basis(0).MinWidth(0).Color(a.colors.Subtle)
		}
		ui.Row(c.Part("status")).Width(statusWidth).Shrink(0).Center().Children(func() {
			if item.Loaded {
				label := i18n.Shared(lang, "desktop.science.panels.loaded")
				if statusWidth == 40 {
					ui.Icon(c, icons.CircleCheck).Size(16, 16).Color(a.colors.Success).OverflowTooltip(label)
				} else {
					scienceCatalogText(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Success)
				}
			} else if _, clicked := a.toolIconButton(c.Part("load"), i18n.Shared(lang, "desktop.science.panels.load"), icons.PackageOpen, false, s.busy); clicked {
				c.After(func() { a.sendScience(p, datasession.Request{Op: "load", Name: item.Name}) })
			}
		})
	}
	box.Children(func() {
		if stacked {
			ui.Row(c.Part("details")).FillWidth().Height(shellHideSize).Items(ui.Center).Gap(catalogGap).Children(details)
		} else {
			details()
		}
		actions := ui.Row(c.Part("actions")).Width(packageActionsWidth).Shrink(0).Items(ui.Center).Gap(catalogActionGap)
		if stacked {
			actions.FillWidth().Height(shellHideSize)
		}
		actions.Children(func() {
			if stacked {
				scienceCatalogText(c, item.Version).Grow(1).Basis(0).MinWidth(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			}
			if _, clicked := a.toolIconButton(c.Part("docs"), i18n.Shared(lang, "desktop.science.panels.packageDocs"), icons.BookOpen, false, s.busy); clicked {
				c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Name: item.Name}) })
			}
			if _, clicked := a.toolIconButton(c.Part("update"), i18n.Shared(lang, "desktop.science.panels.update"), icons.CircleArrowUp, false, s.busy); clicked {
				s.panels.pending = datasession.Request{Op: "update", Name: item.Name}
			}
			if _, clicked := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.science.panels.remove"), icons.Trash2, false, s.busy); clicked {
				s.panels.pending = datasession.Request{Op: "remove", Name: item.Name}
			}
		})
	})
}

func (a *App) scienceEnvironmentMenu(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	label := i18n.Shared(lang, "desktop.science.panels.renv")
	anchor := ui.Button(c, label).Icon(icons.ChevronDown).Ghost().Disabled(s.busy).Shrink(0)
	if !c.AtLeast(ui.Width(300)) {
		anchor.Icon(icons.Layers).IconOnly().Size(shellHideSize, shellHideSize).Tooltip(label)
	}
	if anchor.Clicked() {
		s.panels.environmentMenu = !s.panels.environmentMenu
	}
	if !s.panels.environmentMenu {
		return
	}
	ui.Menu(c, anchor, &s.panels.environmentMenu, func(menu *ui.MenuItems) {
		if menu.Item(i18n.Shared(lang, "desktop.science.panels.renvStatus")).Clicked() {
			c.After(func() { a.sendScience(p, datasession.Request{Op: "renvStatus"}) })
		}
		menu.Separator()
		for _, op := range []string{"renvInit", "renvSnapshot", "renvRestore"} {
			request := datasession.Request{Op: op}
			title, _ := sciencePackagePrompt(lang, request)
			if menu.Item(title).Clicked() {
				c.After(func() { s.panels.pending = request })
			}
		}
	})
}

func sciencePackagePrompt(lang i18n.Language, request datasession.Request) (title, prompt string) {
	switch request.Op {
	case "install":
		return i18n.Shared(lang, "desktop.science.panels.install"), i18n.Shared(lang, "desktop.science.panels.installPrompt")
	case "update":
		return i18n.Shared(lang, "desktop.science.panels.update"), i18n.SharedFormat(lang, "desktop.science.panels.updatePrompt", map[string]string{"name": request.Name})
	case "remove":
		return i18n.Shared(lang, "desktop.science.panels.remove"), i18n.SharedFormat(lang, "desktop.science.panels.removePrompt", map[string]string{"name": request.Name})
	case "renvInit":
		return i18n.Shared(lang, "desktop.science.panels.renvInit"), i18n.Shared(lang, "desktop.science.panels.renvInitPrompt")
	case "renvSnapshot":
		return i18n.Shared(lang, "desktop.science.panels.renvSnapshot"), i18n.Shared(lang, "desktop.science.panels.renvSnapshotPrompt")
	case "renvRestore":
		return i18n.Shared(lang, "desktop.science.panels.renvRestore"), i18n.Shared(lang, "desktop.science.panels.renvRestorePrompt")
	}
	return "", ""
}

func (a *App) sciencePackageConfirmation(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	request := &s.panels.pending
	if request.Op == "" {
		return
	}
	title, prompt := sciencePackagePrompt(lang, *request)
	submit := false
	// The pointer identifies this dialog and keeps focus on the install field
	// across paints while the user types its name.
	s.panels.confirming = true
	ui.Modal(c, &s.panels.confirming, title, ui.ModalSpec{Description: prompt, Width: 440}, func() {
		if request.Op == "install" {
			label := i18n.Shared(lang, "desktop.science.panels.packageName")
			submit = ui.TextField(c, &request.Name, label, label).FillWidth().Submitted()
		}
	}, func() {
		if ui.Button(c, i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			s.panels.confirming = false
		}
		action := ui.Button(c, title)
		if request.Op == "remove" {
			action.Destructive()
		}
		if action.Disabled(s.busy || request.Op == "install" && strings.TrimSpace(request.Name) == "").Clicked() {
			submit = true
		}
	})
	if !s.panels.confirming {
		*request = datasession.Request{}
		return
	}
	if submit && !s.busy && (request.Op != "install" || strings.TrimSpace(request.Name) != "") {
		accepted := *request
		accepted.Name = strings.TrimSpace(accepted.Name)
		c.After(func() {
			s.panels.confirming = false
			*request = datasession.Request{}
			a.sendScience(p, accepted)
		})
	}
}

func (a *App) requestScienceHelp(p *project, request datasession.Request) {
	if p.science.busy {
		return
	}
	v := &p.science.panels
	if v.doc.Op != "" && (v.doc.Query != request.Query || v.doc.Name != request.Name || v.doc.Op != request.Op) {
		if len(v.back) >= 32 {
			v.back = slices.Delete(v.back, 0, 1)
		}
		v.back = append(v.back, v.doc)
	}
	v.doc, v.topic = request, request.Query
	v.help.view.Selection.Clear()
	v.help.view.ScrollTo(0)
	a.sendScience(p, request)
}

func (a *App) scienceHelp(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels
	ui.Container(c.Part("help-search")).Row().FillWidth().Height(logToolbarHeight).Items(ui.Center).Gap(6).PadX(8).Shrink(0).Children(func() {
		if _, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.panels.back"), icons.ChevronLeft, false, s.busy || len(v.back) == 0); clicked {
			c.After(func() {
				n := len(v.back) - 1
				last := v.back[n]
				v.back, v.doc = v.back[:n], datasession.Request{}
				a.requestScienceHelp(p, last)
			})
		}
		label := i18n.Shared(lang, "desktop.science.panels.topic")
		field := ui.TextField(c.Part("topic"), &v.topic, label, label).Tooltip(label).Grow(1).Basis(0).MinWidth(0).MaxWidth(360)
		query := strings.TrimSpace(v.topic)
		disabled := query == "" || s.busy
		lookup := i18n.Shared(lang, "desktop.science.panels.lookup")
		open := ui.Button(c.Part("lookup"), lookup).Ghost().Disabled(disabled).Shrink(0)
		if !c.AtLeast(ui.Width(272)) {
			open.Icon(icons.BookOpen).IconOnly().Size(shellHideSize, shellHideSize).Tooltip(lookup)
		}
		if open.Clicked() || field.Submitted() && !disabled {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Query: query}) })
		}
		if _, clicked := a.toolIconButton(c.Part("search"), i18n.Shared(lang, "desktop.science.panels.search"), icons.Search, false, disabled); clicked {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "search", Query: query}) })
		}
	})
	ui.Divider(c)
	a.scienceOutput(c, p, &v.help, s.help, "", i18n.Shared(lang, "desktop.science.help"), i18n.Shared(lang, "desktop.science.panels.emptyHelp"))
}

// Help indexes and search responses give each topic a qualified lookup key
// before the tab. The remaining text, including usage examples, is inert.
func (a *App) scienceTopicSpans(_ int, line string, dst []textview.Span) []textview.Span {
	key, _, entry := strings.Cut(line, "\t")
	pkg, topic, qualified := strings.Cut(key, "::")
	if !entry || !qualified || pkg == "" || topic == "" || strings.ContainsAny(pkg, " \r\n") {
		return dst
	}
	return append(dst, textview.Span{From: 0, To: len(key), Color: a.colors.Accent, Link: true, Label: key, Underline: true})
}
