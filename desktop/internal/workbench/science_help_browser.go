package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The session supplies read-only pages, not executable HTML. Keep the list
// state with each page so returning to a long index retains the exact topic,
// filter and scroll offset, even when a newer request failed.
type scienceHelpPage struct {
	indexState  scienceHelpIndex
	document    *datasession.HelpDocument
	query, text string
	topicState  scienceHelpTopicState
}

type scienceHelpBrowser struct {
	*scienceHelpPage
	back, forward []*scienceHelpPage
}

func (a *App) requestScienceHelp(p *project, req datasession.Request) {
	if p == nil || p != a.project || p.science.busy || (req.Op != "help" && req.Op != "search") {
		return
	}
	a.sendScience(p, req)
}

func (s *scienceState) showHelpPage(page *scienceHelpPage) {
	v := &s.panels
	v.docs.scienceHelpPage = page
	v.topic, s.help = page.query, page.text
	v.help.view.Selection.Clear()
	v.help.view.ScrollTo(0)
}

func (s *scienceState) receiveHelp(req datasession.Request, r datasession.Response) {
	docs := &s.panels.docs
	q := req.Query
	if doc := r.Document; doc != nil {
		q = doc.Topic
		if doc.Kind == "topic" && doc.Package != "" && q != "" {
			q = doc.Package + "::" + q
		}
	}
	// The plain-text and structured payloads are limited to 1 and 2 MiB
	// respectively in the R session. Keep a bounded number of intact pages.
	if prev := docs.scienceHelpPage; prev != nil && (prev.query != q || prev.text != r.Help || !sameHelpSource(prev.document, r.Document)) {
		if len(docs.back) >= 16 {
			docs.back = slices.Delete(docs.back, 0, 1)
		}
		docs.back = append(docs.back, prev)
	}
	docs.forward = nil
	s.showHelpPage(&scienceHelpPage{document: r.Document, query: q, text: r.Help})
}

func sameHelpSource(a, b *datasession.HelpDocument) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.Package == b.Package && a.Topic == b.Topic
}

func (s *scienceState) navigateHelp(forward bool) {
	docs := &s.panels.docs
	from, to := &docs.back, &docs.forward
	if forward {
		from, to = to, from
	}
	if s.busy || docs.scienceHelpPage == nil || len(*from) == 0 {
		return
	}
	n := len(*from) - 1
	page := (*from)[n]
	*from = slices.Delete(*from, n, n+1)
	*to = append(*to, docs.scienceHelpPage)
	s.showHelpPage(page)
}

func (a *App) scienceHelp(c ui.C, p *project) {
	ui.Container(c.Part("browser")).Fill().MinWidth(0).MinHeight(0).Children(func() {
		a.scienceHelpContent(c, p)
	})
}

func (a *App) scienceHelpContent(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels
	docs := &v.docs
	nav := func() {
		if _, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.panels.back"), icons.ChevronLeft, false, s.busy || len(docs.back) == 0); clicked {
			c.After(func() { s.navigateHelp(false) })
		}
		if _, clicked := a.toolIconButton(c.Part("forward"), i18n.Shared(lang, "desktop.science.docs.forward"), icons.ChevronRight, false, s.busy || len(docs.forward) == 0); clicked {
			c.After(func() { s.navigateHelp(true) })
		}
	}
	narrow := !c.AtLeast(ui.Width(220))
	if narrow {
		ui.Row(c.Part("navigation")).FillWidth().Height(shellHideSize + 2).Gap(3).PadX(6).Items(ui.Center).Shrink(0).Children(nav)
	}
	ui.Row(c.Part("help-search")).FillWidth().Height(logToolbarHeight).Items(ui.Center).Gap(4).PadX(6).Shrink(0).Children(func() {
		if !narrow {
			nav()
		}
		label := i18n.Shared(lang, "desktop.science.panels.topic")
		field := ui.TextField(c.Part("topic"), &v.topic, label, label).Tooltip(label).Grow(1).Basis(0).MinWidth(0)
		query := strings.TrimSpace(v.topic)
		disabled := query == "" || s.busy
		lookup := i18n.Shared(lang, "desktop.science.panels.lookup")
		_, open := a.toolIconButton(c.Part("lookup"), lookup, icons.BookOpen, false, disabled)
		if open || field.Submitted() && !disabled {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Query: query}) })
		}
		if _, clicked := a.toolIconButton(c.Part("search"), i18n.Shared(lang, "desktop.science.panels.search"), icons.Search, false, disabled); clicked {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "search", Query: query}) })
		}
	})
	ui.Divider(c)
	if page := docs.scienceHelpPage; page != nil && page.document != nil {
		switch page.document.Kind {
		case "topic":
			a.scienceHelpTopic(c, p, page.document)
			return
		case "search", "package":
			a.scienceHelpIndex(c, p, page.document, page.text, &page.indexState)
			return
		}
	}
	a.scienceOutput(c, p, &v.help, s.help, "", i18n.Shared(lang, "desktop.science.help"), i18n.Shared(lang, "desktop.science.panels.emptyHelp"))
}
