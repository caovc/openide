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

// An index belongs to one history entry. Returning to it restores its
// filter, keyboard selection and scroll position without parsing it again.
type scienceHelpIndex struct {
	document *datasession.HelpDocument
	source   string
	rows     []scienceHelpEntry
	search   ui.Field
	applied  string
	matches  []int
	list     ui.ListState
}

type scienceHelpEntry struct {
	key, topic, title, folded string
}

func (v *scienceHelpIndex) prepare(doc *datasession.HelpDocument, text string) {
	if v.document == doc && v.source == text {
		return
	}
	*v = scienceHelpIndex{document: doc, source: text}
	if doc == nil || doc.Kind != "package" && doc.Kind != "search" {
		return
	}
	// The R session emits one package::topic and one title per line. Only
	// the qualified key is navigable. Titles can contain arbitrary examples.
	v.rows = make([]scienceHelpEntry, 0, min(5000, strings.Count(text, "\n")+1))
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		key, title, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		pkg, topic, qualified := strings.Cut(key, "::")
		if !qualified || !validSciencePackageEnvironment("package:"+pkg) || strings.TrimSpace(topic) == "" ||
			strings.ContainsAny(topic, "\x00\r") || doc.Kind == "package" && pkg != doc.Package {
			continue
		}
		// A second qualification could override the package at lookup time.
		// Both namespace operators are also valid topics in their own right.
		if strings.Contains(topic, "::") && topic != "::" && topic != ":::" {
			continue
		}
		v.rows = append(v.rows, scienceHelpEntry{key: key, topic: topic, title: title, folded: strings.ToLower(line)})
	}
	v.list.Key = func(i int) int { return v.matches[i] }
	v.list.Name = func(i int) string { return v.rows[v.matches[i]].key }
	v.list.Label = func(i int) string { return v.rows[v.matches[i]].topic }
	v.filter()
}

func (v *scienceHelpIndex) filter() {
	query := strings.TrimSpace(v.search.Text())
	if v.matches != nil && query == v.applied {
		return
	}
	v.applied = query
	if v.matches == nil {
		v.matches = make([]int, 0, len(v.rows))
	}
	v.matches = v.matches[:0]
	needle := strings.ToLower(query)
	for i := range v.rows {
		if needle == "" || strings.Contains(v.rows[i].folded, needle) {
			v.matches = append(v.matches, i)
		}
	}
	v.list.Select(-1)
	v.list.ScrollTo(0, ui.ListStart)
}

func (v *scienceHelpIndex) request(i int) (datasession.Request, bool) {
	if i < 0 || i >= len(v.matches) {
		return datasession.Request{}, false
	}
	entry := v.rows[v.matches[i]]
	pkg, _, _ := strings.Cut(entry.key, "::")
	return datasession.Request{Op: "help", Name: pkg, Query: entry.topic}, true
}

func (v *scienceHelpIndex) navigate(event gfx.KeyEvent) gfx.EventResult {
	if editor := v.search.GetEditor(); event.Release || event.Modifiers != 0 || editor != nil && editor.CompositionActive() {
		return gfx.EventResult{}
	}
	if event.Key == gfx.KeyEscape && v.search.Text() != "" {
		v.search.SetText("")
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if len(v.matches) == 0 {
		return gfx.EventResult{}
	}
	i := v.list.Selected()
	switch event.Key {
	case gfx.KeyDown:
		i = min(i+1, len(v.matches)-1)
	case gfx.KeyUp:
		i = max(i-1, 0)
	default:
		return gfx.EventResult{}
	}
	v.list.Select(i)
	v.list.ScrollIntoView(i)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) scienceHelpIndex(c ui.C, p *project, doc *datasession.HelpDocument, text string, index *scienceHelpIndex) {
	if doc == nil || index == nil {
		return
	}
	index.prepare(doc, text)
	ui.Container(c.Part("help-index")).FillWidth().Grow(1).Basis(0).MinHeight(0).MinWidth(0).Clip().Children(func() {
		a.scienceHelpIndexHeader(c, doc)
		submit := a.scienceHelpIndexFilter(c, index)
		ui.Divider(c)
		if len(index.matches) == 0 {
			message := i18n.Shared(a.language(), "desktop.science.helpIndex.empty")
			if len(index.rows) > 0 {
				message = i18n.Shared(a.language(), "native.noMatches")
			}
			a.panelMessage(c, message, a.colors.Subtle)
			return
		}
		search := doc.Kind == "search"
		width := float32(0)
		if c.AtLeast(ui.Width(544)) {
			width = 206
		} else if c.AtLeast(ui.Width(380)) {
			width = 136
			if search {
				width = 168
			}
		}
		open := -1
		ui.List(c.Part("topics"), &index.list, len(index.matches), func(row ui.ListRow) {
			entry := index.rows[index.matches[row.Index]]
			a.scienceHelpIndexRow(row, entry, search, width, p.science.busy)
			// A link follows a single click. Viva delivers Enter as a row
			// click too, while arrow keys change only the selection.
			if row.C.Canvas().Clicked(row.ID) {
				open = row.Index
			}
		}).Label(i18n.Shared(a.language(), "desktop.science.helpIndex.topics")).Scrollbars().FillWidth().Grow(1).MinHeight(0).PadY(3)
		if index.applied != "" && index.list.Selected() < 0 {
			index.list.Select(0)
		}
		if submit {
			open = max(0, index.list.Selected())
		}
		if request, ok := index.request(open); ok && !p.science.busy {
			page := p.science.panels.docs.scienceHelpPage
			c.After(func() {
				if a.project == p && !p.science.busy && page != nil && page == p.science.panels.docs.scienceHelpPage && page.document == doc && index.document == doc {
					a.requestScienceHelp(p, request)
				}
			})
		}
	})
}

func (a *App) scienceHelpIndexHeader(c ui.C, doc *datasession.HelpDocument) {
	lang := a.language()
	name, icon := doc.Package, icons.Package
	if doc.Kind == "search" {
		icon = icons.Search
		name = i18n.Shared(lang, "desktop.science.helpIndex.search")
		if doc.Topic != "" {
			name = i18n.SharedFormat(lang, "desktop.science.helpIndex.results", map[string]string{"query": doc.Topic})
		}
	}
	ui.Column(c.Part("summary")).FillWidth().MinWidth(0).PadSides(8, 10, 2, 10).Gap(3).Shrink(0).Children(func() {
		ui.Row(c.Part("name")).FillWidth().MinWidth(0).Items(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, icon).Size(16, 16).Shrink(0).Color(a.colors.Subtle)
			scienceCatalogText(c, name).Bold().FontSize(a.theme.Metrics.FontSizeM + 1).Shrink(1).MinWidth(0)
			if doc.Version != "" {
				scienceCatalogText(c, doc.Version).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).MaxWidthPercent(35).Shrink(0)
			}
		})
		if doc.Kind == "package" && doc.Title != "" && doc.Title != name {
			scienceCatalogText(c, doc.Title).FillWidth().MinWidth(0).Weight(gfx.WeightMedium)
		}
		if doc.Description != "" && doc.Description != doc.Title {
			ui.Paragraph(c, doc.Description, 2).FillWidth().MinWidth(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).OverflowTooltip(doc.Description)
		}
	})
}

func (a *App) scienceHelpIndexFilter(c ui.C, v *scienceHelpIndex) bool {
	lang := a.language()
	submit := false
	ui.Row(c.Part("filter-bar")).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Gap(8).Items(ui.Center).Children(func() {
		label := i18n.Shared(lang, "desktop.science.helpIndex.filter")
		id := ui.ID(c.Part("topic-filter"))
		field := ui.TextField(c, &v.search, label, label, ui.WithID(id)).Icon(icons.ListFilter).
			Grow(1).Basis(0).MinWidth(0).OnKey(v.navigate)
		if v.search.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
			v.search.SetText("")
			c.Canvas().RequestFocusOnce(id)
		}
		v.filter()
		submit = field.Submitted()
		if c.AtLeast(ui.Width(236)) {
			count := i18n.SharedFormat(lang, "desktop.science.helpIndex.count", map[string]string{
				"shown": strconv.Itoa(len(v.matches)), "total": strconv.Itoa(len(v.rows)),
			})
			ui.Text(c, count).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
		}
	})
	return submit
}

func (a *App) scienceHelpIndexRow(row ui.ListRow, entry scienceHelpEntry, search bool, width float32, busy bool) {
	c := row.C
	name, ink := entry.topic, a.colors.Accent
	if search {
		name = entry.key
	}
	if busy {
		ink = a.colors.Subtle
	}
	box := a.scienceListRow(row).MinWidth(0).Disabled(busy)
	if width == 0 {
		box = box.Column().Height(43).Items(ui.Start).Justify(ui.Center).Gap(2)
	}
	box.Children(func() {
		topic := scienceCatalogText(c, name).Mono().Weight(gfx.WeightMedium).Color(ink)
		if width > 0 {
			topic.Width(width).Shrink(0)
			scienceCatalogText(c, entry.title).Grow(1).Basis(0).MinWidth(0).Color(a.colors.Text)
		} else {
			topic.FillWidth().MinWidth(0)
			scienceCatalogText(c, entry.title).FillWidth().MinWidth(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		}
	})
}
