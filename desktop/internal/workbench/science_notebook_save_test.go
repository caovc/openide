package workbench

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// SetText without painting models a committed native edit arriving just
// before a save, focus change or close in the same frame.
func notebookSaveHarness(t *testing.T) (*harness, *project, *document, *scienceNotebook) {
	t.Helper()
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "计算.ipynb", notebookExample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() || v.index != 0 || v.fieldID.IsZero() || !v.current(p, d) {
		t.Fatal("missing current notebook input")
	}
	return h, p, d, v
}

func checkNotebookSaved(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	book, err := rnotebook.Parse(string(data))
	if err != nil || len(book.Cells) != 4 || book.Cells[0].Source != want ||
		!strings.Contains(string(data), "9007199254740993") {
		t.Fatalf("expected first cell %q and intact metadata, got %.400s (%v)", want, data, err)
	}
}

func TestScienceNotebookSavePendingCell(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	v.editor.SetText("手动保存")
	a.saveDocument(p, d.id)
	h.settleChain()
	checkNotebookSaved(t, d.path, "手动保存")

	a.settings.DisableAutoSave = false
	v.editor.SetText("失去窗口焦点")
	a.onFocusLost()
	h.settleChain()
	checkNotebookSaved(t, d.path, "失去窗口焦点")
	a.noteEditorFocus(v.fieldID)
	v.editor.SetText("切换控件")
	a.noteEditorFocus(gfx.ID{})
	h.settleChain()
	checkNotebookSaved(t, d.path, "切换控件")

	a.settings.DisableAutoSave = true
	v.editor.SetText("保存所有文件")
	ok := false
	a.saveProjectDocuments(p, func(saved bool) { ok = saved })
	h.settleChain()
	if !ok || d.dirty() || d.saving || p.science.client != nil {
		t.Fatal("save all did not drain the cell or started a kernel")
	}
	checkNotebookSaved(t, d.path, "保存所有文件")
}

func TestScienceNotebookSaveCloseDuringWrite(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	v.editor.SetText("first")
	a.saveDocument(p, d.id)
	a.closeDocument(p, d.id)
	if !d.saving || len(d.closeWaiters) != 1 {
		t.Fatal("close did not wait for the outstanding write")
	}
	v.editor.SetText("last edit before completion")
	h.settleChain()
	if p.docs.find(d.id) != nil || len(d.closeWaiters)+len(d.checkWaiters) != 0 {
		t.Fatal("completed saves did not release the tab")
	}
	checkNotebookSaved(t, d.path, "last edit before completion")
}

func TestScienceNotebookSaveHiddenCell(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	_, other := openSyncDocumentText(t, h, p.root, "other.txt", "kept")
	h.settleChain()
	limit := 1
	a.settings.EditorTabLimit = &limit
	v.editor.SetText("edit before switching tabs")
	a.enforceTabLimit(p, other)
	if p.docs.find(d.id) != d {
		t.Fatal("the tab limit evicted a cell before it reached the JSON editor")
	}
	saved := false
	a.pluginSave(p, d, "example", func(err error) { saved = err == nil })
	h.settleChain()
	checkNotebookSaved(t, d.path, "edit before switching tabs")
	a.settings.EditorTabLimit = &limit
	a.enforceTabLimit(p, other)
	if !saved || p.docs.find(d.id) != nil || p.docs.find(other.id) != other {
		t.Fatal("saving did not return the notebook to normal tab eviction")
	}
}

func TestScienceNotebookSavePluginVersion(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	// Keep the JSON editor off-screen, so a paint cannot mask an API that
	// reads the previous version instead of the native input.
	openSyncDocumentText(t, h, p.root, "selected.txt", "active")
	h.settleChain()
	w, root, id := pluginWorkbench{app: h.app}, p.root, documentPublicID(d)
	edit := func(version int) error {
		t.Helper()
		at := pluginservice.Position{Line: 1, Column: 1}
		_, err := callOnWindow(h, "edit notebook", func(ctx context.Context) (pluginservice.EditResult, error) {
			return w.Edit(ctx, root, pluginservice.EditRequest{
				DocumentID: id, ExpectedVersion: version, Edits: []pluginservice.RangeEdit{{
					Range: pluginservice.Range{Start: at, End: at}, Text: " ",
				}},
			})
		})
		return err
	}
	copyAs := func(name string) error {
		t.Helper()
		_, err := callOnWindow(h, "copy notebook", func(ctx context.Context) (pluginservice.DocumentSummary, error) {
			return w.SaveDocumentAs(ctx, root, id, name)
		})
		return err
	}
	version := d.view.Revision()
	v.editor.SetText("newer than the plugin edit")
	if err := edit(version); hostErrorCode(err) != pluginservice.CodeVersionConflict || v.book.Cells[0].Source != v.editor.Text() {
		t.Fatalf("stale edit did not preserve the cell: %v", err)
	}
	version = d.view.Revision()
	v.editor.SetText("newer than the plugin save")
	_, err := callOnWindow(h, "versioned save", func(ctx context.Context) (pluginservice.DocumentSummary, error) {
		return w.SaveDocument(ctx, root, id, &version)
	})
	if hostErrorCode(err) != pluginservice.CodeVersionConflict {
		t.Fatalf("stale save error: %v", err)
	}
	checkNotebookSaved(t, d.path, "# Iris experiment")
	input := v.editor.GetEditor()
	input.SetMarkedText("输", text.Range{})
	if err := edit(d.view.Revision()); hostErrorCode(err) != pluginservice.CodeBusy {
		t.Fatalf("edit during composition: %v", err)
	}
	if err := copyAs("partial.ipynb"); hostErrorCode(err) != pluginservice.CodeBusy || !input.CompositionActive() {
		t.Fatalf("copy disturbed marked input: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "partial.ipynb")); !os.IsNotExist(err) {
		t.Fatal("an uncommitted cell was copied")
	}
	input.Insert("输入")
	want := v.editor.Text()
	if err := copyAs("copy.ipynb"); err != nil {
		t.Fatal(err)
	}
	checkNotebookSaved(t, filepath.Join(root, "copy.ipynb"), want)
	checkNotebookSaved(t, d.path, "# Iris experiment")
}

func TestScienceNotebookSaveIME(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a, input := h.app, v.editor.GetEditor()
	input.SetMarkedText("暂", text.Range{})
	a.saveDocumentMode(p, d.id, saveAuto)
	a.saveDocument(p, d.id)
	a.closeDocument(p, d.id)
	var closed bool
	a.Config().OnCloseRequest(func() { closed = true })
	h.settleChain()
	if closed || a.closingProject || p.docs.find(d.id) != d || d.saving || d.dirty() ||
		!input.CompositionActive() || len(d.closeWaiters)+len(d.checkWaiters) != 0 {
		t.Fatal("an uncommitted composition was saved, discarded or left the window waiting")
	}
	checkNotebookSaved(t, d.path, "# Iris experiment")
	input.CancelComposition()
	v.editor.SetText("committed")
	a.saveDocument(p, d.id)
	a.closeDocument(p, d.id)
	var pluginErr error
	a.pluginSave(p, d, "example", func(err error) { pluginErr = err })
	input.SetMarkedText("候选", text.Range{})
	h.settleChain()
	if pluginErr == nil || p.docs.find(d.id) != d || len(d.saveWaiters)+len(d.closeWaiters) != 0 || !input.CompositionActive() {
		t.Fatal("a composition begun during the write did not cancel both waiters")
	}
	checkNotebookSaved(t, d.path, "committed")
	input.Insert("候选词")
	want := v.editor.Text()
	a.closeDocument(p, d.id)
	h.settleChain()
	if p.docs.find(d.id) != nil || !strings.Contains(want, "候选词") {
		t.Fatal("a committed cell could not be closed")
	}
	checkNotebookSaved(t, d.path, want)
}

func TestScienceNotebookSaveWindow(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	v.editor.SetText("最后一笔")
	a.documentWriter = func(string, []byte, []byte) error { return os.ErrPermission }
	closed := false
	a.Config().OnCloseRequest(func() { closed = true })
	h.settleChain()
	if closed || a.project != p || a.closingProject || !d.dirty() || v.book.Cells[0].Source != "最后一笔" {
		t.Fatal("window lost an unsaved cell on a failed close")
	}
	checkNotebookSaved(t, d.path, "# Iris experiment")
	a.documentWriter = documentio.WriteGuarded
	a.Config().OnCloseRequest(func() { closed = true })
	h.await("notebook window to finish saving", func() bool { return closed && a.project == nil })
	checkNotebookSaved(t, d.path, "最后一笔")
}

func TestScienceNotebookSaveBeforeTeardown(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	// A process confirmation may follow the first successful save.
	v.editor.SetText("changed during confirmation")
	closed := false
	a.finishNotebookSaves(p, func() { closed = true }, nil)
	h.await("late notebook edit to save", func() bool { return closed && a.project == nil })
	checkNotebookSaved(t, d.path, "changed during confirmation")
}

func TestScienceNotebookSaveExternalConflict(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a := h.app
	v.editor.SetText("本地编辑")
	data := []byte(strings.Replace(notebookExample, "# Iris experiment", "来自磁盘", 1))
	if err := os.WriteFile(d.path, data, 0600); err != nil {
		t.Fatal(err)
	}
	base := d.view.SavedSnapshot()
	a.applyDocumentCheck(p, d, base, editorview.PrepareAgainst(base, data), true, true, nil, data)
	if !d.conflicted || !d.dirty() || !strings.Contains(d.view.TextSnapshot().String(), "本地编辑") {
		t.Fatalf("watcher lost pending cell: conflict=%t dirty=%t pending=%t", d.conflicted, d.dirty(), d.pendingNotebookInput(p))
	}
	h.redraw()
	h.settleChain()
	if !v.source {
		t.Fatal("the conflict did not open the JSON editor")
	}
	if !d.dirty() || !strings.Contains(d.view.TextSnapshot().String(), "本地编辑") {
		t.Fatal("switching to conflict resolution lost the pending cell")
	}
	a.saveDocumentMode(p, d.id, saveAuto)
	a.closeDocument(p, d.id)
	h.settleChain()
	if !d.conflicted || p.docs.find(d.id) != d {
		t.Fatal("closing a conflict discarded the cell")
	}
	checkNotebookSaved(t, d.path, "来自磁盘")
	h.await("external check to settle", func() bool { return !d.checkPending && !d.checking })
	a.keepDocumentEditor(p, d)
	a.saveDocument(p, d.id)
	h.settleChain()
	if d.conflicted || d.dirty() {
		t.Fatal("keeping the notebook did not acknowledge the observed disk revision")
	}
	checkNotebookSaved(t, d.path, "本地编辑")
}

func TestScienceNotebookSaveComposingConflict(t *testing.T) {
	h, p, d, v := notebookSaveHarness(t)
	a, input := h.app, v.editor.GetEditor()
	input.SetMarkedText("标", text.Range{})
	data := []byte(strings.Replace(notebookExample, "# Iris experiment", "external", 1))
	if err := os.WriteFile(d.path, data, 0600); err != nil {
		t.Fatal(err)
	}
	base := d.view.SavedSnapshot()
	a.applyDocumentCheck(p, d, base, editorview.PrepareAgainst(base, data), true, true, nil, data)
	a.loadDocumentDisk(p, d)
	a.keepDocumentEditor(p, d)
	h.redraw()
	h.settleChain()
	if !d.conflicted || d.dirty() || v.source || !input.CompositionActive() {
		t.Fatal("a disk change resolved or replaced a cell with active marked text")
	}
	h.await("external check during composition", func() bool { return !d.checkPending && !d.checking })
	input.Insert("标签")
	want := v.editor.Text()
	h.redraw()
	h.settleChain()
	if !v.source || !d.dirty() || !strings.Contains(d.view.TextSnapshot().String(), want) {
		t.Fatal("committing marked text did not carry it into the conflict editor")
	}
	h.await("external check after composition", func() bool { return !d.checkPending && !d.checking })
	a.keepDocumentEditor(p, d)
	a.saveDocument(p, d.id)
	h.settleChain()
	if d.conflicted || d.dirty() || !strings.Contains(want, "标签") {
		t.Fatal("keeping newly committed local text failed")
	}
	checkNotebookSaved(t, d.path, want)
}
