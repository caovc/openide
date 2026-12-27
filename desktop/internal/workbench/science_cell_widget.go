package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Only a validated response from this editor's explicit execution may
// create a link. Neither the path nor a browser origin crosses the JSON
// boundary. Holding just the lifetime signal cannot keep the kernel alive.
type scienceCellWidget struct {
	owner          <-chan struct{}
	document, path string
	trust          uint64
}

// Only the document that accepted this response can create a link. A
// parked console keeps its own bounded history and its current selection.
func (a *App) recordCellWidget(p *project, d *document, client *datasession.Client, reply *datasession.Response, show bool) scienceCellWidget {
	path := reply.Widget
	if a.project != p || a.closingProject || !p.trust.allowed() || d == nil || d.conflicted || d.conflictMissing ||
		p.docs.find(d.id) != d || client == nil || client.ArtifactContext().Err() != nil || path == "" {
		return scienceCellWidget{}
	}
	s := &p.science
	viewer := &s.scienceViewers
	active := s.client == client
	if !active {
		rec := s.parkedByClient(client)
		if rec == nil {
			return scienceCellWidget{}
		}
		viewer = &rec.away.viewers
	}
	current := active && show && a.selectedEditorDocument() == d && !d.rSessionClosing
	viewer.recordWidgets(reply.PreviousWidgets, path, current || active && len(viewer.widgetPaths) == 0)
	if current {
		a.selectScienceTool(p, itemScienceViewer)
	}
	return scienceCellWidget{owner: client.ArtifactContext().Done(), document: d.path, path: path, trust: p.trust.revision}
}

// A cleared history, retired session or changed project never resolves to
// another console just because it has a widget with the same filename.
func (w scienceCellWidget) lookup(p *project, d *document) (session, entry int, ok bool) {
	if w.owner == nil || w.path == "" || w.document != d.path || !p.trust.allowed() || w.trust != p.trust.revision ||
		p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return 0, 0, false
	}
	select {
	case <-w.owner:
		return 0, 0, false
	default:
	}
	s := &p.science
	if s.client != nil && s.client.ArtifactContext().Done() == w.owner {
		n := slices.Index(s.widgetPaths, w.path)
		return -1, n, n >= 0
	}
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away != nil && away.client != nil && away.client.ArtifactContext().Done() == w.owner {
			n := slices.Index(away.viewers.widgetPaths, w.path)
			return i, n, n >= 0
		}
	}
	return 0, 0, false
}

func (a *App) revealCellWidget(p *project, d *document, w scienceCellWidget, browser bool) {
	if a.project != p || a.closingProject || p.docs.find(d.id) != d || d.rSessionClosing || d.conflicted || d.conflictMissing || d.editorComposing() {
		return
	}
	session, _, ok := w.lookup(p, d)
	if !ok || browser && session >= 0 {
		return
	}
	if session >= 0 && !a.switchScienceRSession(p, session) {
		return
	}
	session, entry, ok := w.lookup(p, d)
	if !ok || session >= 0 {
		return
	}
	s := &p.science
	if s.widgetPreview == nil || s.widgetIndex != entry || s.widgetPreview.path != w.path {
		s.selectWidget(entry)
	}
	if browser {
		a.openWidgetBrowser(p, s.widgetPreview)
		return
	}
	a.selectScienceTool(p, itemScienceViewer)
}

func (a *App) cellWidgetBar(c ui.C, p *project, d *document, w scienceCellWidget, label string, button scienceCellButton, ready func() bool) {
	lang := a.language()
	session, _, ok := w.lookup(p, d)
	enabled := ok && !d.conflicted && !d.conflictMissing && !d.rSessionClosing && !d.editorComposing() && ready()
	view := i18n.Shared(lang, "desktop.science.notebookWidget.show")
	if !ok {
		label = i18n.Shared(lang, "desktop.science.notebookWidget.expired")
	} else if session >= 0 {
		view = i18n.SharedFormat(lang, "desktop.science.notebookWidget.switch", map[string]string{"session": p.science.rSessions[session].name})
	}
	ui.Row(c.Part("widget-line")).FillWidth().Height(1).Shrink(0).Background(a.colors.Line)
	ui.Row(c.Part("widget-controls")).FillWidth().Height(30).Shrink(0).Items(ui.Center).PadX(6).Gap(4).Clip().Children(func() {
		ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if !ok {
			return
		}
		generation := p.science.rGeneration
		reveal := func(browser bool) {
			if generation == p.science.rGeneration && ready() {
				a.revealCellWidget(p, d, w, browser)
			}
		}
		button("widget", view, view, icons.AppWindow, session < 0 && c.AtLeast(ui.Width(300)), enabled, func() { reveal(false) })
		if session < 0 {
			outside := i18n.Shared(lang, "desktop.science.notebookWidget.browser")
			button("widgetBrowser", outside, outside, icons.ExternalLink, false, enabled, func() { reveal(true) })
		}
	})
}
