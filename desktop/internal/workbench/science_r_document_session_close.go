package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
)

func (rec *rSessionRecord) rDocumentInUse(s *scienceState) bool {
	busy, jobs := s.busy || s.render != nil || len(s.tables.open) > 0 || s.rSessionDialogOpen(), &s.jobs
	if rec.away != nil {
		busy, jobs = rec.away.busy || len(rec.away.openTables) != 0, &rec.away.jobs
	}
	return busy || jobs.token != 0 || jobs.current != nil && (jobs.current.State == "running" || jobs.current.Alive)
}

// History navigation can hide an unfinished draft behind a recalled command.
// Keep both strings private and compare them again if Stop is chosen.
func (rec *rSessionRecord) rDocumentDraft(s *scienceState) [2]string {
	if rec.away != nil {
		return [2]string{rec.away.prompt, rec.away.draft}
	}
	return [2]string{s.panels.prompt.Text(), s.panels.draft}
}

// Called only after saving. A prompt can outlive the document or its kernel,
// so compare their identities again before removing either one.
func (a *App) confirmRDocumentClose(p *project, d *document) bool {
	s := &p.science
	rec := s.rDocumentRecord(d)
	if rec == nil {
		return false
	}
	if d.rSessionClosing {
		return true
	}
	if d.rChunks != nil && d.rChunks.render != nil {
		a.notify(i18n.Shared(a.language(), "desktop.science.document.rendering"))
		return true
	}
	binding, client := rec.document, rec.rDocumentClient(s)
	lang := a.language()
	text := i18n.SharedFormat(lang, "desktop.science.document.closeText", map[string]string{"session": rec.name, "path": binding.path})
	keep := i18n.Shared(lang, "desktop.science.document.keep")
	back := i18n.Shared(lang, "desktop.science.document.back")
	actions := []string{i18n.Shared(lang, "desktop.science.document.stop"), keep, back}
	protected := rec.rDocumentInUse(s)
	draft := rec.rDocumentDraft(s)
	if protected {
		text += "\n" + i18n.Shared(lang, "desktop.science.document.inUse")
		actions = []string{keep, back}
	} else if draft != [2]string{} {
		text += "\n" + i18n.Shared(lang, "desktop.science.document.unsent")
	}
	d.rSessionClosing = true
	if v := d.rChunks; v != nil && v.run != nil {
		// Returning from the prompt may retain the current result. It must
		// not silently resume a batch the user has tried to close.
		v.run.stopAfterBlock = true
	}
	path, rev := d.path, d.view.Revision()
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: i18n.Shared(lang, "desktop.science.document.close"),
		text:  text, actions: actions,
		onAnswer: func(choice *int) {
			d.rSessionClosing = false
			defer a.resumeNotebookResult(p, d)
			if choice == nil || *choice < 0 || *choice >= len(actions) || a.project != p || a.closingProject ||
				p.docs.find(d.id) != d || d.path != path || d.view == nil || d.view.Revision() != rev ||
				d.saving || d.dirty() || d.conflicted || d.editorComposing() || d.pendingNotebookInput(p) {
				return
			}
			if *choice == len(actions)-1 {
				a.selectDocument(p, d.id)
				return
			}
			target := s.rDocumentRecord(d)
			if target == nil || target.document != binding || target.rDocumentClient(s) != client ||
				d.rChunks != nil && d.rChunks.render != nil {
				return
			}
			stop := !protected && *choice == 0
			if stop && (target.rDocumentInUse(s) || target.rDocumentDraft(s) != draft ||
				target.away == nil && a.rSessionSwitchBlocked(p)) {
				return
			}
			a.removeDocument(p, d)
			if stop && p.docs.find(d.id) == nil && target.document == binding && target.rDocumentClient(s) == client {
				a.stopRDocumentSession(p, target)
			}
		},
	})
	return true
}

// Even forced removal (for example, deletion in the file tree) may never
// shut down another console. Keep the original client as a reconnect token.
func (s *scienceState) unpairRDocument(d *document) {
	if rec := s.rDocumentRecord(d); rec != nil {
		rec.document.id = 0
		rec.document.kept = rec.rDocumentClient(s)
	}
}

// Releasing a parked document must not activate it, replace the visible
// prompt, or interrupt work in the foreground.
func (a *App) stopRDocumentSession(p *project, target *rSessionRecord) {
	s := &p.science
	if target == s.activeRRecord() {
		a.stopActiveRSession(p)
		return
	}
	for i := range s.rSessions {
		if &s.rSessions[i] != target || target.away == nil {
			continue
		}
		away := target.away
		a.closeParkedTables(p, away)
		away.dropInput()
		away.viewers.close()
		if away.client != nil && away.client != s.client {
			a.stopScienceClient(away.client)
		}
		s.rSessions = slices.Delete(s.rSessions, i, i+1)
		if i < s.rActive {
			s.rActive--
		}
		if len(s.rSessions) == 1 {
			s.rSingle, s.rSessions, s.rActive = s.rSessions[0], nil, 0
		}
		return
	}
}
