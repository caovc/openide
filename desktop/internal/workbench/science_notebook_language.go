package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep the cell's draft and requests separate from the console, even
// when the same kernel is providing the two language services.
type notebookLanguage struct {
	suggestions scienceConsoleSuggestions
	target      notebookTarget
}

type notebookTarget struct {
	client            *datasession.Client
	server            *pluginServer
	generation, trust uint64
	mode              rDocumentMode
}

func (l *notebookLanguage) close() {
	l.suggestions.close()
	l.target = notebookTarget{}
}

func (l *notebookLanguage) active() bool {
	m := &l.suggestions
	return m.open || m.ark != nil || m.signature.shown || m.signature.pending != nil
}

// The visible console may belong to a different document. Both the
// suggestions and the status bar must follow the document's selection.
func (p *project) notebookConnected(d *document) bool {
	s := &p.science
	return p.trust.allowed() && !p.trust.asking && s.rStarted && s.client != nil &&
		s.active() == &integrations.R && p.scienceProfile() == &integrations.R &&
		(!d.usesDedicatedR() || s.rDocumentRecord(d) == s.activeRRecord())
}

func (p *project) notebookPaired() bool {
	s := &p.science
	return len(s.rSessions) <= 1 || s.arkClient == s.client
}

// Querying the editor must never start or switch a kernel. A dedicated
// notebook without its own active session gets only static R identifiers.
func (a *App) notebookTarget(p *project, d *document, v *scienceNotebook) (notebookTarget, bool) {
	if p == nil || p != a.project || a.closingProject || a.selectedEditorDocument() != d ||
		!v.current(p, d) || !v.selected() || v.book.Cells[v.index].Kind != "code" ||
		d.conflicted || d.conflictMissing || d.rSessionClosing || v.menu || v.remove || d.editorComposing() {
		return notebookTarget{}, false
	}
	s := &p.science
	target := notebookTarget{generation: s.rGeneration, trust: p.trust.revision, mode: d.rSessionMode}
	if !p.notebookConnected(d) {
		return target, true
	}
	target.client = s.client
	if p.notebookPaired() {
		target.server = a.scienceRFieldServer(p)
	}
	return target, true
}

func (a *App) notebookSuggest(p *project, d *document, v *scienceNotebook, explicit, signature bool, trigger string) {
	target, ok := a.notebookTarget(p, d, v)
	l := &v.language
	l.close()
	if !ok {
		return
	}
	l.target = target
	m, editor := &l.suggestions, v.editor.GetEditor()
	index := v.index
	current := func() bool {
		latest, valid := a.notebookTarget(p, d, v)
		return valid && v.index == index && target == latest && l.target == target
	}
	switch {
	case signature:
		a.requestRFieldSignature(p, target.server, m, editor, trigger, current)
	case target.server != nil:
		a.requestRFieldCompletion(p, target.server, m, editor, explicit, current, nil)
	case target.client != nil:
		p.science.suggestRInput(m, editor, explicit, nil)
	default:
		m.suggestFrom(&integrations.R, editor, explicit, integrations.ConsoleScope{})
	}
}

func (a *App) pickNotebookSuggestion(p *project, d *document, v *scienceNotebook, index int) bool {
	l := &v.language
	target, ok := a.notebookTarget(p, d, v)
	trigger, ask := l.suggestions.signatureAfterCompletion(index)
	accepted := ok && target == l.target && l.suggestions.insert(v.editor.GetEditor(), index)
	l.close()
	if !accepted {
		return false
	}
	v.focus = true
	if a.flushNotebook(p, d, v) && ask && target.server != nil && !a.settings.Science.DisableRConsoleSuggestions {
		a.notebookSuggest(p, d, v, false, true, trigger)
	}
	return true
}

func (a *App) notebookLanguageKey(p *project, d *document, v *scienceNotebook, event gfx.KeyEvent) bool {
	if v.book.Cells[v.index].Kind != "code" {
		return false
	}
	l, editor := &v.language, v.editor.GetEditor()
	m := &l.suggestions
	switch {
	case event.Modifiers == gfx.ModifierControl && (event.Key == gfx.KeySpace || event.Text == " "):
		a.notebookSuggest(p, d, v, true, false, "")
		return true
	case event.Modifiers == primaryModifier() && strings.EqualFold(event.Text, "p"):
		target, ok := a.notebookTarget(p, d, v)
		if !ok || target.server == nil {
			return false
		}
		a.notebookSuggest(p, d, v, true, true, "")
		return true
	case event.Modifiers != 0:
		return false
	case event.Key == gfx.KeyF1:
		req, ok := scienceHelpEditorRequest(rope.FromString(editor.String()), editor.ByteOffset(editor.Caret()))
		if !ok {
			return false
		}
		l.close()
		target, ok := a.notebookTarget(p, d, v)
		if !ok || target.client == nil {
			a.notify(i18n.Shared(a.language(), "desktop.science.notebook.unavailable"))
		} else if p.science.busy || v.run != nil {
			// A received cell can still be encoding a plot before the
			// next Run All request. Help shares that same Ark shell.
			a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		} else {
			p.science.panels.topic = scienceHelpEditorLabel(req.Name, req.Query)
			a.selectScienceTool(p, itemScienceHelp)
			a.requestScienceHelp(p, req)
		}
		return true
	case event.Key == gfx.KeyEscape && l.active():
		l.close()
		return true
	case event.Key == gfx.KeyTab:
		if m.current(editor) {
			return a.pickNotebookSuggestion(p, d, v, m.selectedSuggestion())
		}
		if editor.Selection().Start != editor.Selection().End || !scienceCompletionPrefix(editor) {
			return false
		}
		a.notebookSuggest(p, d, v, true, false, "")
		return m.open || m.ark != nil
	case event.Key == gfx.KeyEnter:
		if m.acceptEnter && m.current(editor) {
			return a.pickNotebookSuggestion(p, d, v, m.selectedSuggestion())
		}
		return m.ark != nil && m.ark.manual && m.matches(editor)
	case m.current(editor) && scienceConsoleNavigate(event.Key, &m.list, len(m.edits.Items)):
		m.acceptEnter = true
		return true
	default:
		return false
	}
}

// A native paste can contain a complete script. Only short text inserts
// and a backspace in an existing list trigger automatic requests.
func (a *App) notebookLanguageChanged(p *project, d *document, v *scienceNotebook, event app.TextEvent, changed, signature bool) {
	l := &v.language
	open := l.suggestions.open
	l.suggestions.noteInputChange()
	l.close()
	if !changed || a.settings.Science.DisableRConsoleSuggestions || v.book.Cells[v.index].Kind != "code" ||
		v.editor.GetEditor().CompositionActive() {
		return
	}
	inserted := event.Kind == app.TextInsert && len(event.Text) <= 4 && !strings.ContainsAny(event.Text, "\r\n")
	backspace := event.Kind == app.TextCommandEvent && event.Command == app.TextDeleteBackward && open
	if signature {
		a.notebookSuggest(p, d, v, false, true, event.Text)
	} else if (inserted || backspace) && scienceCompletionPrefix(v.editor.GetEditor()) {
		a.notebookSuggest(p, d, v, false, false, "")
	}
}

func (a *App) notebookLanguageView(c ui.C, p *project, d *document, v *scienceNotebook, field ui.Box) {
	l := &v.language
	if !l.active() {
		return
	}
	target, ok := a.notebookTarget(p, d, v)
	m, editor := &l.suggestions, v.editor.GetEditor()
	if !ok || l.target != target || !(field.State().Focused || c.Canvas().FocusRequest() == v.fieldID) ||
		(m.open || m.ark != nil) && !m.matches(editor) || m.signature.shown && !m.signature.current(editor) {
		l.close()
		return
	}
	if !m.open && !m.signature.shown {
		return
	}
	snapshot := &base.WidgetsOf(field.GetF()).GetTextareas()[field.N().Aux]
	if snapshot.Layout == nil {
		return
	}
	rect, visible := snapshot.Layout.CaretBounds()
	if !visible {
		return
	}
	// Bind the popup to the line at the insertion point. Its height must
	// not consume any of the space available for source or output.
	anchor := ui.Overlay(c.Part("caret"), ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: rect})
	if !m.open {
		a.showScienceSignature(c, anchor, &m.signature)
		return
	}
	var objects *scienceState
	if target.client != nil {
		objects = &p.science
	}
	a.showScienceSuggestions(c, anchor, m, objects, target.server != nil, func(index int) {
		a.pickNotebookSuggestion(p, d, v, index)
	}, components.PopoverBottom)
}
