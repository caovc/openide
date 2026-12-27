package workbench

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The JSON editor remains authoritative. A cell edit updates its source
// field immediately through normal editor transactions. Other actions use
// the exact revision and never serialize a stale model over an external edit.
type scienceNotebook struct {
	revision                           int
	cancel                             context.CancelFunc
	book, previous                     *rnotebook.Book
	err                                error
	source, empty, menu, remove, focus bool
	index                              int
	list                               ui.ListState
	editor                             ui.Field
	input                              app.TextInput
	language                           notebookLanguage
	markdown                           notebookMarkdownState
	flushPosted                        bool
	fieldID                            gfx.ID
	position                           notebookPosition
	colors                             *scienceConsoleHighlight
	output                             scienceCellOutput
	stale                              map[int]bool
	widgets                            map[int]scienceCellWidget
	widgetRevision                     int
	run                                *notebookExecution
}

func notebookDocument(p *project, d *document) bool {
	return p != nil && !p.standalone && p.remote == nil && d != nil && d.view != nil &&
		!d.scratch && !d.virtual && !d.large && !d.view.ReadOnly() && strings.EqualFold(filepath.Ext(d.path), ".ipynb")
}

func (v *scienceNotebook) close() {
	if v == nil {
		return
	}
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.stopColoring()
	v.output.clear()
	v.widgets = nil
	v.run = nil
}

func (v *scienceNotebook) stopColoring() {
	v.language.close()
	v.markdown.clear()
	v.position = notebookPosition{}
	if v.colors != nil {
		v.colors.cancel()
		v.colors = nil
	}
}

func (v *scienceNotebook) selected() bool {
	return v.book != nil && v.index >= 0 && v.index < len(v.book.Cells)
}

func (v *scienceNotebook) current(p *project, d *document) bool {
	return notebookDocument(p, d) && p.docs.find(d.id) == d && d.rNotebook == v &&
		v.revision == d.view.Revision() && v.cancel == nil && !v.source
}

func (v *scienceNotebook) showCell(lang i18n.Language, index int, focus bool) {
	v.menu, v.remove = false, false
	v.stopColoring()
	v.output.clear()
	v.index = index
	v.focus = focus
	if !v.selected() {
		v.editor.SetText("")
		v.editor.GetEditor().ClearHistory()
		return
	}
	v.list.Select(index)
	v.list.ScrollTo(index, ui.ListCenter)
	cell := v.book.Cells[index]
	v.editor.SetText(cell.Source)
	v.editor.GetEditor().ClearHistory()
	v.setCellOutputs(lang)
}

// Large JSON and base64 values are only parsed on a worker. Switching off
// the notebook or closing the editor invalidates outstanding parses.
func (a *App) readNotebook(p *project, d *document, v *scienceNotebook) {
	if v.revision == d.view.Revision() || v.source {
		return
	}
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.stopColoring()
	v.output.clear()
	// Keep the old snapshot until a successful parse. Revisions from
	// editing JSON, undo or a disk reload may have reordered the cells.
	if v.book != nil {
		v.previous = v.book
	}
	before, stale := v.previous, v.stale
	v.book, v.err, v.run = nil, nil, nil
	v.menu, v.remove = false, false
	revision := d.view.Revision()
	v.revision = revision
	// An external reload, raw JSON edit or undo may replace a cell with
	// an identical-looking one. Never reconstruct live links from disk.
	if v.widgetRevision != revision {
		v.widgets = nil
	}
	snapshot := d.view.TextSnapshot()
	v.empty = snapshot.Len() == 0
	if v.empty {
		return
	}
	if snapshot.Len() > rnotebook.MaxBytes {
		v.err = rnotebook.ErrLimit
		v.source = true
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	v.cancel = cancel
	a.background(p, 0, func(_ context.Context) func(*App) {
		if ctx.Err() != nil {
			return nil
		}
		book, err := rnotebook.Parse(snapshot.String())
		if before != nil && err == nil {
			stale = notebookStaleOutputs(before, book, stale)
		}
		return func(a *App) {
			defer cancel()
			if ctx.Err() != nil || a.project != p || p.docs.find(d.id) != d || d.rNotebook != v ||
				d.view == nil || d.view.Revision() != revision || v.revision != revision || v.source {
				return
			}
			v.book, v.err, v.cancel = book, err, nil
			if err != nil {
				v.source = true
				return
			}
			v.stale, v.previous = stale, nil
			v.showCell(a.language(), min(max(0, v.index), len(book.Cells)-1), v.focus)
		}
	})
}

// Preserve a stale flag across a switch to JSON, including when a cell
// moves. New outputs from an external save do not inherit a previous flag.
func notebookStaleOutputs(before, after *rnotebook.Book, stale map[int]bool) map[int]bool {
	ids := make(map[string]int, len(before.Cells))
	for i, c := range before.Cells {
		if c.ID != "" {
			ids[c.ID] = i
		}
	}
	var changed map[int]bool
	for i, c := range after.Cells {
		if len(c.Outputs) == 0 {
			continue
		}
		j := i
		if c.ID != "" {
			var found bool
			if j, found = ids[c.ID]; !found {
				continue
			}
		}
		if j >= len(before.Cells) {
			continue
		}
		prior := before.Cells[j]
		if c.ID != prior.ID || c.Count != prior.Count || !slices.Equal(c.Outputs, prior.Outputs) {
			continue
		}
		if stale[j] || c.Source != prior.Source {
			if changed == nil {
				changed = map[int]bool{}
			}
			changed[i] = true
		}
	}
	return changed
}

func notebookEdits(d *document, edits []rnotebook.Edit) error {
	mapped := make([]editorview.TextEdit, len(edits))
	for i, edit := range edits {
		mapped[i] = editorview.TextEdit{Range: editorview.Range{Start: edit.Start, End: edit.End}, Text: edit.Text}
	}
	return d.view.ApplyEdits(mapped)
}

// Flush also runs before keyboard commands. An oversized paste is reverted
// to the last valid cell rather than silently disappearing on the next save.
func (a *App) flushNotebook(p *project, d *document, v *scienceNotebook) bool {
	// On an external conflict the JSON editor must receive the local cell
	// before the view switches to source. Only saving and running are blocked.
	if !v.current(p, d) || !v.selected() || d.editorComposing() {
		return false
	}
	cell := v.book.Cells[v.index]
	text := v.editor.Text()
	if text == cell.Source {
		return true
	}
	edit, book, err := v.book.Source(v.index, text)
	if err == nil {
		err = notebookEdits(d, []rnotebook.Edit{edit})
	}
	if err != nil {
		v.editor.SetText(cell.Source)
		v.editor.GetEditor().ClearHistory()
		a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.editLimit"))
		return false
	}
	v.book, v.revision = book, d.view.Revision()
	v.widgetRevision = v.revision
	if _, ok := v.widgets[v.index]; ok {
		delete(v.widgets, v.index)
		v.setCellOutputs(a.language())
	}
	if len(cell.Outputs) > 0 {
		if v.stale == nil {
			v.stale = map[int]bool{}
		}
		v.stale[v.index] = true
	}
	return true
}

type notebookAction uint8

const (
	notebookCreate notebookAction = iota
	notebookCode
	notebookMarkdown
	notebookRemove
	notebookUp
	notebookDown
	notebookClear
)

func (a *App) editNotebook(p *project, d *document, v *scienceNotebook, kind notebookAction) {
	if a.project != p || !v.current(p, d) || v.run != nil || d.conflicted || d.view.IsComposing() ||
		v.selected() && !a.flushNotebook(p, d, v) {
		return
	}
	i := v.index
	var edits []rnotebook.Edit
	var err error
	next := i
	if !v.selected() && kind != notebookCreate && kind != notebookCode && kind != notebookMarkdown {
		return
	}
	switch kind {
	case notebookCreate:
		if !v.empty || d.view.TextSnapshot().Len() != 0 {
			return
		}
		next = 0
		edits = []rnotebook.Edit{{Text: rnotebook.New()}}
	case notebookCode, notebookMarkdown:
		if v.book == nil {
			return
		}
		next = i + 1
		cellKind := "code"
		if kind == notebookMarkdown {
			cellKind = "markdown"
		}
		var edit rnotebook.Edit
		edit, err = v.book.Insert(next, cellKind)
		edits = []rnotebook.Edit{edit}
	case notebookRemove:
		var edit rnotebook.Edit
		edit, err = v.book.Delete(i)
		edits = []rnotebook.Edit{edit}
		next = min(i, len(v.book.Cells)-2)
	case notebookUp, notebookDown:
		next = i - 1
		if kind == notebookDown {
			next = i + 1
		}
		edits, err = v.book.Swap(min(i, next), d.view.TextSnapshot().String())
	case notebookClear:
		edits, err = v.book.Results(i, nil)
	default:
		return
	}
	if err == nil {
		err = notebookEdits(d, edits)
	}
	if err != nil {
		a.operationFailed("notebook_edit", err)
		a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.editLimit"))
		return
	}
	// Stale flags and live results must follow exactly the same permutation.
	v.stale = moveNotebookValues(v.stale, kind, i, next)
	v.widgets = moveNotebookValues(v.widgets, kind, i, next)
	v.widgetRevision = d.view.Revision()
	v.book = nil // the remapped markers already refer to the new order
	v.revision = -1
	v.index, v.focus = next, true
	a.readNotebook(p, d, v)
}

func moveNotebookValues[T any](items map[int]T, kind notebookAction, i, next int) map[int]T {
	if len(items) == 0 {
		return nil
	}
	updated := make(map[int]T, len(items))
	for k, value := range items {
		switch kind {
		case notebookCode, notebookMarkdown:
			if k >= next {
				k++
			}
		case notebookRemove:
			if k == i {
				continue
			}
			if k > i {
				k--
			}
		case notebookUp, notebookDown:
			switch k {
			case i:
				k = next
			case next:
				k = i
			}
		case notebookClear:
			if k == i {
				continue
			}
		}
		updated[k] = value
	}
	return updated
}

// Only handle notebook chords on the native cell input. The JSON editor,
// the console and an active IME composition keep their normal key paths.
func (a *App) notebookShortcut(p *project, event gfx.KeyEvent) bool {
	d := a.selectedEditorDocument()
	if !notebookDocument(p, d) || d.rNotebook == nil {
		return false
	}
	v := d.rNotebook
	if event.Target != v.fieldID || v.fieldID.IsZero() || !v.current(p, d) || !v.selected() || v.menu || v.remove {
		return false
	}
	editor := v.editor.GetEditor()
	if editor.CompositionActive() {
		return false
	}
	if v.book.Cells[v.index].Kind == "markdown" && event.Key == gfx.KeyEnter && event.Modifiers == ui.Primary {
		if a.flushNotebook(p, d, v) {
			v.markdown.toggle()
			a.performed("science.notebook.preview", surfaceShortcut)
		}
		return true
	}
	if a.notebookLanguageKey(p, d, v, event) {
		return true
	}
	if event.Key == gfx.KeyEnter && (event.Modifiers == ui.Primary || event.Modifiers == ui.Shift) {
		a.performed("science.notebook.run", surfaceShortcut)
		a.runNotebook(p, d, v, event.Modifiers == ui.Shift, false)
		return true
	}
	if event.Modifiers == scienceRunAllChord.Modifiers && strings.EqualFold(event.Text, "r") && a.scienceNotebookRunAllKey().Valid() {
		if event.Repeat {
			return true
		}
		a.performed("science.notebook.all", surfaceShortcut)
		a.runNotebook(p, d, v, false, true)
		return true
	}
	if event.Modifiers == gfx.ModifierAlt && (event.Key == gfx.KeyUp || event.Key == gfx.KeyDown) {
		next := v.index - 1
		if event.Key == gfx.KeyDown {
			next = v.index + 1
		}
		a.notebookPick(p, d, v, next)
		return true
	}
	if event.Modifiers == ui.Primary && strings.EqualFold(event.Text, "s") {
		return !a.flushNotebook(p, d, v)
	}
	if v.book.Cells[v.index].Kind != "code" {
		return false
	}
	if !insertRFieldOperator(editor, a.scienceOperatorKey(event)) {
		return false
	}
	a.flushNotebook(p, d, v)
	return true
}
