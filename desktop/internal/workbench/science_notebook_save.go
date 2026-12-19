package workbench

import "github.com/caovc/openide/desktop/internal/documentio"

// A native input can change before the frame's after-paint callback writes
// that edit to the JSON view. Save, reload and close must see both editors.
func (d *document) notebookComposing() bool {
	v := d.rNotebook
	return v != nil && v.selected() && v.editor.GetEditor().CompositionActive()
}

func (d *document) editorComposing() bool {
	return d.view.IsComposing() || d.notebookComposing()
}

func (d *document) pendingNotebookInput(p *project) bool {
	v := d.rNotebook
	return v != nil && v.selected() && v.current(p, d) &&
		(v.editor.GetEditor().CompositionActive() || v.editor.Text() != v.book.Cells[v.index].Source)
}

// Let the normal save transaction own disk writes, conflict checks and
// history. Any close or plugin request already waiting on a previous write
// must also receive a result if the next cell snapshot cannot be taken.
func (a *App) prepareNotebookSave(p *project, d *document, mode saveMode) bool {
	v := d.rNotebook
	if v == nil || !v.selected() || !v.current(p, d) {
		return true
	}
	var err error
	switch {
	case d.editorComposing():
		err = errComposing
	case !a.flushNotebook(p, d, v):
		// flushNotebook reported the rejected edit at the cell.
		err = documentio.ErrTooLarge
	case d.conflicted || d.recoveredConflict:
		err = documentio.ErrConflict
	default:
		return true
	}
	if mode == saveUser && err != documentio.ErrTooLarge {
		a.saveFailed(d.id, d.view.Revision(), d.name, err)
	}
	if !d.saving {
		d.saveAgain = false
		a.finishSaveWaiters(d, err)
		waiters := d.closeWaiters
		d.closeWaiters = nil
		for _, done := range waiters {
			done(false)
		}
	}
	return false
}

// A process-exit prompt can outlive the first save pass. A notebook may
// receive output or an edit while it is open. Drain those changes before
// tearing down any document or kernel.
func (a *App) finishNotebookSaves(p *project, after, cancelled func()) {
	for _, d := range p.docs.list {
		if d.rNotebook == nil || !d.dirty() && !d.saving && !d.conflicted && !d.editorComposing() && !d.pendingNotebookInput(p) {
			continue
		}
		a.closingProject = true
		a.saveProjectDocuments(p, func(ok bool) {
			a.closingProject = false
			if ok && a.project == p {
				a.finishCloseProject(p, after)
			} else if cancelled != nil {
				cancelled()
			}
		})
		return
	}
	a.finishCloseProject(p, after)
}
