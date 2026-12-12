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

func (v *scienceCatalog[T]) filter(items []T, tables bool, match func(T, string) bool) {
	same := len(v.snapshot) == len(items) && (len(items) == 0 || &v.snapshot[0] == &items[0])
	if same && v.query == v.applied && tables == v.onlyTables {
		return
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
	ui.Row(c.Part("toolbar")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		ui.TextField(c.Part("filter"), query, label, label).Icon(icons.Search).Grow(1).MinWidth(0).MaxWidth(360)
		if *query != "" {
			if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(a.language(), "ui.clear"), icons.X, false, false); clicked {
				*query = ""
			}
		}
		ui.Spacer(c)
		controls()
		if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(a.language(), "ui.refresh"), icons.RefreshCw, false, p.science.busy); clicked {
			c.After(func() { a.sendScience(p, datasession.Request{Op: op}) })
		}
	})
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

func (a *App) scienceObjects(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	a.scienceCatalogBar(c, p, &v.query, i18n.Shared(lang, "desktop.science.panels.variables"), "objects", func() {
		if _, clicked := a.toolIconButton(c.Part("tables"), i18n.Shared(lang, "desktop.science.panels.tablesOnly"), icons.LayoutGrid, s.panels.tablesOnly, false); clicked {
			s.panels.tablesOnly = !s.panels.tablesOnly
		}
	})
	v.filter(s.objects, s.panels.tablesOnly, func(item datasession.Object, query string) bool {
		return (!s.panels.tablesOnly || item.Table) && (query == "" ||
			strings.Contains(strings.ToLower(item.Name), query) || strings.Contains(strings.ToLower(item.Type), query))
	})
	if len(v.indices) == 0 {
		a.scienceListEmpty(c, s.busy, len(s.objects), i18n.Shared(lang, "desktop.science.panels.emptyObjects"))
		return
	}
	v.list.Label = func(i int) string { return s.objects[v.indices[i]].Name }
	ui.List(c.Part("objects"), &v.list, len(v.indices), func(row ui.ListRow) {
		item := s.objects[v.indices[row.Index]]
		request := scienceObjectAction(item)
		icon, label := icons.Variable, i18n.Shared(lang, "desktop.science.panels.inspect")
		switch request.Op {
		case "table":
			icon, label = icons.LayoutGrid, i18n.Shared(lang, "desktop.science.panels.viewTable")
		case "widget":
			icon, label = icons.ExternalLink, i18n.Shared(lang, "desktop.science.panels.viewWidget")
		}
		a.scienceListRow(row).Children(func() {
			ui.Icon(row.C, icon).Size(treelist.Icon, treelist.Icon).Shrink(0).Color(a.colors.Subtle)
			ui.Text(row.C, item.Name).Width(180).Shrink(1).MinWidth(56).Mono().Weight(gfx.WeightMedium).Ellipsis().Color(treelist.Text(a.colors.Dark))
			ui.Text(row.C, item.Type).Width(128).MinWidth(40).Shrink(1).Ellipsis().Color(a.colors.Subtle)
			ui.Text(row.C, item.Summary).Mono().Grow(1).MinWidth(0).Shrink(1).Ellipsis().Color(a.colors.Text)
			if request.Op != "inspect" {
				if _, clicked := a.toolIconButton(row.C.Part("view"), label, icon, false, s.busy); clicked {
					row.C.After(func() { a.sendScience(p, request) })
				}
			}
			if _, clicked := a.toolIconButton(row.C.Part("inspect"), i18n.Shared(lang, "desktop.science.panels.inspect"), icons.Info, false, s.busy); clicked {
				row.C.After(func() { a.sendScience(p, datasession.Request{Op: "inspect", Name: item.Name}) })
			}
		})
	}).Scrollbars().Label(i18n.Shared(lang, "desktop.science.variables")).FillWidth().Grow(1).PadY(treelist.PadY)
	if i, ok := v.list.Submitted(); ok && !s.busy && i >= 0 && i < len(v.indices) {
		request := scienceObjectAction(s.objects[v.indices[i]])
		c.After(func() { a.sendScience(p, request) })
	}
}

func (a *App) sciencePackages(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels.packages
	label := i18n.Shared(lang, "desktop.science.panels.packages")
	a.scienceCatalogBar(c, p, &v.query, label, "packages", func() {
		if ui.Button(c.Part("install"), i18n.Shared(lang, "desktop.science.panels.install")).Icon(icons.Plus).Ghost().Shrink(0).Disabled(s.busy).Clicked() {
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
		v.list.Label = func(i int) string { return s.packages[v.indices[i]].Name }
		ui.List(c.Part("packages"), &v.list, len(v.indices), func(row ui.ListRow) {
			a.sciencePackageRow(row, p, s.packages[v.indices[row.Index]])
		}).Scrollbars().Label(label).FillWidth().Grow(1).PadY(treelist.PadY)
		if i, ok := v.list.Submitted(); ok && !s.busy && i >= 0 && i < len(v.indices) {
			name := s.packages[v.indices[i]].Name
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Name: name}) })
		}
	}
	a.sciencePackageConfirmation(c.Part("package-dialog"), p)
}

func (a *App) sciencePackageRow(row ui.ListRow, p *project, item datasession.Package) {
	c, lang, s := row.C, a.language(), &p.science
	a.scienceListRow(row).Children(func() {
		ui.Text(c, item.Name).Mono().Width(168).MinWidth(64).Shrink(1).Ellipsis().Weight(gfx.WeightMedium).Color(treelist.Text(a.colors.Dark))
		ui.Text(c, item.Version).Width(92).MinWidth(40).Shrink(1).Ellipsis().Color(a.colors.Subtle)
		ui.Text(c, item.Description).Grow(1).MinWidth(0).Shrink(1).Ellipsis().Color(a.colors.Subtle)
		if item.Loaded {
			ui.Text(c, i18n.Shared(lang, "desktop.science.panels.loaded")).FontSize(a.theme.Metrics.FontSizeS).Shrink(0).Color(a.colors.Success)
		} else if _, clicked := a.toolIconButton(c.Part("load"), i18n.Shared(lang, "desktop.science.panels.load"), icons.Play, false, s.busy); clicked {
			c.After(func() { a.sendScience(p, datasession.Request{Op: "load", Name: item.Name}) })
		}
		if _, clicked := a.toolIconButton(c.Part("docs"), i18n.Shared(lang, "desktop.science.panels.packageDocs"), icons.FileText, false, s.busy); clicked {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Name: item.Name}) })
		}
		if _, clicked := a.toolIconButton(c.Part("update"), i18n.Shared(lang, "desktop.science.panels.update"), icons.Download, false, s.busy); clicked {
			s.panels.pending = datasession.Request{Op: "update", Name: item.Name}
		}
		if _, clicked := a.toolIconButton(c.Part("remove"), i18n.Shared(lang, "desktop.science.panels.remove"), icons.Trash2, false, s.busy); clicked {
			s.panels.pending = datasession.Request{Op: "remove", Name: item.Name}
		}
	})
}

func (a *App) scienceEnvironmentMenu(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	anchor := ui.Button(c, i18n.Shared(lang, "desktop.science.panels.renv")).Icon(icons.ChevronDown).Ghost().Disabled(s.busy).Shrink(0)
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
	ui.Row(c.Part("help-search")).FillWidth().Height(logToolbarHeight).Items(ui.Center).Gap(6).PadX(8).Shrink(0).Children(func() {
		if _, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.panels.back"), icons.ChevronLeft, false, s.busy || len(v.back) == 0); clicked {
			c.After(func() {
				n := len(v.back) - 1
				last := v.back[n]
				v.back, v.doc = v.back[:n], datasession.Request{}
				a.requestScienceHelp(p, last)
			})
		}
		label := i18n.Shared(lang, "desktop.science.panels.topic")
		field := ui.TextField(c.Part("topic"), &v.topic, label, label).Grow(1).MinWidth(0).MaxWidth(360)
		query := strings.TrimSpace(v.topic)
		disabled := query == "" || s.busy
		if ui.Button(c.Part("lookup"), i18n.Shared(lang, "desktop.science.panels.lookup")).Ghost().Disabled(disabled).Clicked() || field.Submitted() && !disabled {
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
