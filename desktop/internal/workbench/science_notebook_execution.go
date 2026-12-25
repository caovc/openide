package workbench

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/caovc/openide/integrations"
)

// A notebook request is bound to one open document, kernel and source
// snapshot. A newer edit or trust decision must not receive its results.
type notebookExecution struct {
	client                   *datasession.Client
	interrupt                *datasession.Interrupt
	document                 *document
	book                     *rnotebook.Book
	token, trust, generation uint64
	index, revision, count   int
	path                     string
	advance, all             bool
	widgetNotice             string
	pending                  func(*App)
}

var notebookSequence atomic.Uint64

func nextNotebookCode(book *rnotebook.Book, first int) int {
	for i := first; i < len(book.Cells); i++ {
		cell := book.Cells[i]
		if cell.Kind == "code" && strings.TrimSpace(cell.Source) != "" {
			return i
		}
	}
	return -1
}

func (a *App) advanceNotebook(p *project, d *document, v *scienceNotebook) {
	if v.index+1 < len(v.book.Cells) {
		v.showCell(a.language(), v.index+1, true)
		return
	}
	a.editNotebook(p, d, v, notebookCode)
}

func (a *App) runNotebook(p *project, d *document, v *scienceNotebook, advance, all bool) {
	v.language.close()
	if a.project != p || a.closingProject || a.selectedEditorDocument() != d || v.run != nil ||
		!a.flushNotebook(p, d, v) || p.science.sasFlowView.locked() {
		return
	}
	index := v.index
	if all {
		index = nextNotebookCode(v.book, 0)
		if index < 0 {
			return
		}
	} else if nextNotebookCode(v.book, index) != index {
		if advance {
			a.advanceNotebook(p, d, v)
		}
		return
	}
	if a.scienceRDocumentBusy(p, d) {
		a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		return
	}
	if savedRDocumentPath(p, d) == "" {
		a.notify(i18n.Shared(a.language(), "desktop.science.chunk.save"))
		return
	}
	s := &p.science
	provider, client, generation := s.active(), s.client, s.rGeneration
	path, mode, book, selected := d.path, d.rSessionMode, v.book, v.index
	valid := func() bool {
		return a.project == p && !a.closingProject && p.trust.allowed() && !p.trust.asking &&
			p.docs.find(d.id) == d && a.selectedEditorDocument() == d && v.current(p, d) && v.run == nil &&
			v.book == book && selected == v.index && !v.editor.GetEditor().CompositionActive() &&
			v.editor.Text() == book.Cells[selected].Source && path == d.path && mode == d.rSessionMode &&
			savedRDocumentPath(p, d) != "" && s.active() == provider && s.client == client &&
			s.rGeneration == generation && !s.sasFlowView.locked() && !a.scienceRDocumentBusy(p, d)
	}
	run := func() {
		a.showScienceSessionProfile(p, &integrations.R)
		if !a.selectScienceRDocumentSession(p, d) {
			a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.unavailable"))
			return
		}
		a.ensureScienceLayout(p)
		if index != v.index {
			v.showCell(a.language(), index, true)
		}
		v.focus = true
		a.sendNotebook(p, d, v, advance, all)
	}
	a.requireProjectTrust(p, func() {
		if !valid() {
			return
		}
		if provider != &integrations.R {
			a.changeScienceIf(p, &integrations.R, valid, run)
		} else {
			run()
		}
	})
}

// Only source from the visible, validated snapshot reaches Ark. In
// particular never load a command, executable or working directory from
// kernelspec, metadata, attachments or saved output.
func (a *App) sendNotebook(p *project, d *document, v *scienceNotebook, advance, all bool) {
	s := &p.science
	rel := savedRDocumentPath(p, d)
	if rel == "" || !p.trust.allowed() || s.active() != &integrations.R || s.busy || !v.current(p, d) ||
		!v.selected() || v.run != nil || v.book.Cells[v.index].Kind != "code" {
		return
	}
	rec := s.activeRRecord()
	run := &notebookExecution{document: d, book: v.book, index: v.index, revision: v.revision, path: d.path,
		trust: p.trust.revision, generation: s.rGeneration, token: notebookSequence.Add(1), advance: advance, all: all}
	req := datasession.Request{Op: "execute", Code: v.book.Cells[v.index].Source, Complete: true,
		ChunkDocument: d.id, NotebookToken: run.token}
	if d.usesDedicatedR() {
		if s.rDocumentRecord(d) != rec {
			return
		}
		req.ChunkPath = rel
	}
	a.sendScience(p, req)
	if s.client == nil || !s.busy {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.unavailable"))
		return
	}
	if rec.notebookClient != s.client {
		rec.notebookClient, rec.notebookCount = s.client, 0
	}
	rec.notebookCount++
	run.client, run.count, run.interrupt = s.client, rec.notebookCount, s.interrupt
	v.run = run
}

func (run *notebookExecution) current(p *project, v *scienceNotebook) bool {
	d := run.document
	s := &p.science
	return v.run == run && v.current(p, d) && v.book == run.book && v.revision == run.revision &&
		d.path == run.path && !d.conflicted && !d.conflictMissing &&
		p.trust.allowed() && p.trust.revision == run.trust && !d.view.IsComposing() &&
		v.selected() && !v.editor.GetEditor().CompositionActive() && v.editor.Text() == v.book.Cells[v.index].Source &&
		run.client != nil && run.client.ArtifactContext().Err() == nil &&
		(s.client == run.client || s.parkedByClient(run.client) != nil)
}

// Validation and all image/file work stay off the render thread. Use only
// local plot files accepted by the session client, never notebook paths.
func (run *notebookExecution) results(ctx context.Context, src rope.Rope, reply datasession.Response) ([]rnotebook.Edit, *rnotebook.Book, error) {
	result := rnotebook.Result{Count: run.count, Text: reply.Output, Error: reply.Error, DisplayText: run.widgetNotice}
	if len(reply.Plots) > rnotebook.MaxOutputs-2 {
		return nil, nil, rnotebook.ErrLimit
	}
	size := len(result.Text) + len(result.Error)
	for _, path := range reply.Plots {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		png, err := documentio.ReadFileLimit(path, rnotebook.MaxImageBytes)
		if err != nil {
			return nil, nil, err
		}
		size += len(png)
		if size > rnotebook.MaxBytes {
			return nil, nil, rnotebook.ErrLimit
		}
		result.Images = append(result.Images, png)
	}
	edits, err := run.book.Results(run.index, &result)
	if err != nil {
		return nil, nil, err
	}
	for i := len(edits) - 1; i >= 0; i-- {
		edit := edits[i]
		src = src.Replace(edit.Start, edit.End, []byte(edit.Text))
	}
	book, err := rnotebook.Parse(src.String())
	return edits, book, err
}

func (a *App) receiveNotebook(p *project, client *datasession.Client, req datasession.Request, reply datasession.Response, failure error) {
	d := p.docs.find(req.ChunkDocument)
	if d == nil || d.rNotebook == nil {
		return
	}
	v := d.rNotebook
	run := v.run
	if run == nil || run.token != req.NotebookToken || run.client != client {
		return
	}
	run.interrupt = nil
	if failure != nil || !run.current(p, v) {
		v.run = nil
		if failure != nil {
			a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.failed"))
		} else {
			a.notify(i18n.Shared(a.language(), "desktop.science.notebook.stale"))
		}
		return
	}
	if reply.Interrupted {
		reply.Error = i18n.Shared(a.language(), "desktop.science.interrupted")
	} else if !reply.OK && reply.Error == "" {
		reply.Error = i18n.Shared(a.language(), "desktop.science.notebook.failed")
	}
	if reply.Widget != "" && reply.OK && !reply.Interrupted && reply.Error == "" {
		run.widgetNotice = i18n.Shared(a.language(), "desktop.science.notebookWidget.notice")
	}
	snapshot := d.view.TextSnapshot()
	a.background(p, 0, func(ctx context.Context) func(*App) {
		edits, book, err := run.results(ctx, snapshot, reply)
		apply := func(a *App) {
			if a.project != p || v.run != run {
				return
			}
			defer a.notebookRefresh(p, v, run)
			current := run.current(p, v) && !a.closingProject && snapshot.Same(d.view.TextSnapshot())
			v.run = nil
			if !current {
				a.notify(i18n.Shared(a.language(), "desktop.science.notebook.stale"))
				return
			}
			if err == nil {
				err = notebookEdits(d, edits)
			}
			if err != nil {
				a.operationFailed("notebook_output", err)
				a.notifyError(i18n.Shared(a.language(), "desktop.science.notebook.failed"))
				return
			}
			v.book, v.revision = book, d.view.Revision()
			delete(v.stale, run.index)
			a.commitNotebookWidget(p, v, run, reply)
			if v.index != run.index {
				return
			}
			v.setCellOutputs(a.language())
			// Background completion may save this cell, never start another
			// one or steal focus after switching documents or consoles.
			if !reply.OK || reply.Interrupted || reply.Error != "" || a.selectedEditorDocument() != d ||
				p.science.client != client || p.science.rGeneration != run.generation || p.science.busy || d.rSessionClosing {
				return
			}
			switch {
			case run.all:
				if next := nextNotebookCode(book, run.index+1); next >= 0 {
					v.showCell(a.language(), next, false)
					a.sendNotebook(p, d, v, false, true)
				}
			case run.advance:
				a.advanceNotebook(p, d, v)
			}
		}
		return func(a *App) {
			if d.rSessionClosing && v.run == run {
				// Save-before-close already checked the previous revision.
				// Wait for the user's choice before touching the document.
				run.pending = apply
				return
			}
			apply(a)
		}
	})
}

// A dismissed close prompt returns a completed cell, but never resumes
// queued code. Removed documents have already dropped their notebook.
func (a *App) resumeNotebookResult(p *project, d *document) {
	v := d.rNotebook
	if a.project != p || p.docs.find(d.id) != d || v == nil || v.run == nil {
		return
	}
	run := v.run
	run.all, run.advance = false, false
	if apply := run.pending; apply != nil {
		run.pending = nil
		apply(a)
	}
}

// The ordinary post-execution catalog requests share Ark's shell. Run
// them once after a notebook batch instead of taking the shell between
// the execution reply and asynchronous image encoding for the next cell.
func (a *App) notebookRefresh(p *project, v *scienceNotebook, run *notebookExecution) {
	s := &p.science
	if v.run != nil || a.project != p || a.closingProject || !p.trust.allowed() ||
		p.trust.revision != run.trust || s.busy || s.client != run.client || s.rGeneration != run.generation ||
		s.active() != &integrations.R || run.client.ArtifactContext().Err() != nil {
		return
	}
	objects := &s.panels.objects
	if name := objects.environment; name != "" {
		objects.switchEnvironment(name, nil)
		a.sendScience(p, datasession.Request{Op: "environment", Environment: name, Silent: true})
	} else if p.scienceProfile() == s.active() && a.chrome.isOpen(catalogIndex[itemSciencePackages]) && s.packages == nil {
		a.sendScience(p, datasession.Request{Op: "packages"})
	}
}
