package workbench

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Shift+Enter in a multiline field arrives as a line-break command on
// native windows. Return during IME composition still belongs to the IME.
func (a *App) notebookInput(id gfx.ID, original *app.TextInput) *app.TextInput {
	p := a.project
	if p == nil || id.IsZero() || original == nil || original.Editor == nil {
		return nil
	}
	d := a.selectedEditorDocument()
	if !notebookDocument(p, d) || d.rNotebook == nil {
		return nil
	}
	v := d.rNotebook
	editor := original.Editor
	if id != v.fieldID || !v.current(p, d) || !v.selected() || editor != v.editor.GetEditor() {
		return nil
	}
	v.input = *original
	v.input.Editor = nil
	v.input.State = app.TextStateOf(editor)
	v.input.OnEvent = func(event app.TextEvent) (app.TextState, error) {
		if p != a.project || !v.current(p, d) || !v.selected() || v.fieldID != id {
			return app.TextStateOf(editor), nil
		}
		if event.Kind == app.TextCommandEvent && event.Command == app.TextInsertLineBreak && !editor.CompositionActive() {
			a.notebookShortcut(p, gfx.KeyEvent{Target: id, Key: gfx.KeyEnter, Modifiers: ui.Shift})
		} else {
			event.Apply(editor)
			// Make the edit visible to a concurrent save or kernel
			// reply, even before the first frame showing it is painted.
			if !editor.CompositionActive() && editor.String() != v.book.Cells[v.index].Source {
				a.flushNotebook(p, d, v)
			}
		}
		state := app.TextStateOf(editor)
		state.Redraw = true
		return state, nil
	}
	return &v.input
}
