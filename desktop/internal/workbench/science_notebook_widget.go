package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Only a validated response from this editor's explicit execution may
// create a link. Neither the path nor a browser origin crosses the JSON
// boundary. Holding just the lifetime signal cannot keep the kernel alive.
type notebookWidget struct {
	owner          <-chan struct{}
	document, path string
	trust          uint64
}

func (v *scienceNotebook) setCellOutputs(lang i18n.Language) {
	items := v.book.Cells[v.index].Outputs
	if _, live := v.widgets[v.index]; live && len(items) > 0 {
		// The last output is our plain-text fallback for other readers.
		// The live toolbar replaces it only in this instance of the cell.
		items = items[:len(items)-1]
	}
	v.output.setNotebookOutputs(lang, items)
}

func (a *App) commitNotebookWidget(p *project, v *scienceNotebook, run *notebookExecution, r datasession.Response) {
	delete(v.widgets, run.index)
	v.widgetRevision = v.revision
	if run.widgetNotice == "" || r.Widget == "" {
		return
	}
	s := &p.science
	viewer := &s.scienceViewers
	active := s.client == run.client
	if !active {
		rec := s.parkedByClient(run.client)
		if rec == nil {
			return
		}
		viewer = &rec.away.viewers
	}
	// Record an inactive output without switching consoles or changing the
	// page another document is using. Viewer history remains the authority.
	current := active && a.selectedEditorDocument() == run.document && run.index == v.index &&
		run.generation == s.rGeneration && !run.document.rSessionClosing
	viewer.recordWidget(r.Widget, current || active && len(viewer.widgetPaths) == 0)
	if v.widgets == nil {
		v.widgets = make(map[int]notebookWidget)
	}
	v.widgets[run.index] = notebookWidget{owner: run.client.ArtifactContext().Done(), document: run.path, path: r.Widget, trust: run.trust}
	if current {
		a.selectScienceTool(p, itemScienceViewer)
	}
}

// A cleared history, retired session or changed project never resolves to
// another console just because it has a widget with the same filename.
func (w notebookWidget) lookup(p *project, d *document) (session, entry int, ok bool) {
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

func (a *App) revealNotebookWidget(p *project, d *document, v *scienceNotebook, index int, w notebookWidget, browser bool) {
	if a.project != p || a.closingProject || !v.current(p, d) || d.rSessionClosing || d.conflicted || d.conflictMissing ||
		v.run != nil || !v.selected() || v.index != index || v.widgets[index] != w ||
		v.editor.Text() != v.book.Cells[index].Source || d.editorComposing() {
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

func (a *App) notebookWidgetBar(c ui.C, p *project, d *document, v *scienceNotebook, w notebookWidget) {
	lang, index := a.language(), v.index
	session, _, ok := w.lookup(p, d)
	enabled := ok && v.run == nil && !d.conflicted && !d.conflictMissing && !d.rSessionClosing && v.editor.Text() == v.book.Cells[index].Source && !d.editorComposing()
	label := i18n.SharedFormat(lang, "desktop.science.notebookWidget.label", map[string]string{"count": strconv.Itoa(v.book.Cells[index].Count)})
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
		button := a.notebookButtons(c, p, d, v)
		generation := p.science.rGeneration
		reveal := func(browser bool) {
			if generation == p.science.rGeneration {
				a.revealNotebookWidget(p, d, v, index, w, browser)
			}
		}
		button("widget", view, view, icons.AppWindow, session < 0 && c.AtLeast(ui.Width(300)), enabled, func() { reveal(false) })
		if session < 0 {
			outside := i18n.Shared(lang, "desktop.science.notebookWidget.browser")
			button("widgetBrowser", outside, outside, icons.ExternalLink, false, enabled, func() { reveal(true) })
		}
	})
}
