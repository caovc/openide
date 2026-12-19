package workbench

import (
	"path/filepath"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// The editor's choice is local and starts nothing. A dedicated console is
// allocated from the project's normal pool only when the user requests R.
type rDocumentMode uint8

const (
	rDocumentDefault rDocumentMode = iota
	rDocumentUseCurrent
	rDocumentUseDedicated
)

func (d *document) usesDedicatedR() bool {
	ext := filepath.Ext(d.path)
	return d.rSessionMode == rDocumentUseDedicated ||
		d.rSessionMode == rDocumentDefault && (strings.EqualFold(ext, ".qmd") || strings.EqualFold(ext, ".ipynb"))
}

// An open document is identified by editor ID. Keeping the console on close
// drops that ID and captures its exact client for an explicit reconnection.
// Neither a basename nor a recycled numeric session label establishes ownership.
type rDocumentSession struct {
	id   int
	path string
	kept *datasession.Client
}

func (s *scienceState) rDocumentRecord(d *document) *rSessionRecord {
	if d == nil || d.id == 0 {
		return nil
	}
	rec := s.activeRRecord()
	if rec.document != nil && rec.document.id == d.id {
		return rec
	}
	for i := range s.rSessions {
		rec := &s.rSessions[i]
		if rec.document != nil && rec.document.id == d.id {
			return rec
		}
	}
	return nil
}

func (rec *rSessionRecord) rDocumentClient(s *scienceState) *datasession.Client {
	if rec.away != nil {
		return rec.away.client
	}
	return s.client
}

func (rec *rSessionRecord) reconnects(s *scienceState, path string) bool {
	b := rec.document
	return b != nil && b.id == 0 && b.path == path && b.kept != nil &&
		b.kept == rec.rDocumentClient(s) && b.kept.ArkDirectory() != ""
}

// Checking the recorded client, not just the active index, keeps a parked
// document's output visible and invalidates it on restart or process exit.
func (v *scienceRChunks) belongs(p *project, d *document) bool {
	if v == nil || p == nil || d == nil || d.view == nil || d.path != v.path {
		return false
	}
	s := &p.science
	if v.owner == nil {
		return v.generation == s.rGeneration
	}
	return v.documentID == d.id && v.owner.ArtifactContext().Err() == nil &&
		(s.client == v.owner || s.parkedByClient(v.owner) != nil)
}

func (v *scienceRChunks) ownsActive(p *project, d *document) bool {
	return v.belongs(p, d) && (v.owner == nil || v.owner == p.science.client)
}

func (a *App) scienceRDocumentBusy(p *project, d *document) bool {
	if p == nil || d == nil {
		return true
	}
	s := &p.science
	if d.rSessionClosing || d.rChunks.belongs(p, d) && d.rChunks.run != nil {
		return true
	}
	if !d.usesDedicatedR() || s.active() != &integrations.R {
		return s.busy
	}
	rec := s.rDocumentRecord(d)
	if rec == s.activeRRecord() {
		return s.busy
	}
	// Switching away stops an external render. Never do so implicitly.
	return s.render != nil || rec != nil && rec.away != nil && rec.away.busy
}

func savedRDocumentPath(p *project, d *document) string {
	if p == nil || p.standalone || p.remote != nil || d == nil || d.virtual || d.scratch ||
		d.view == nil || d.view.IsComposing() || d.conflicted || d.conflictMissing || d.recreateMissing ||
		p.docs.find(d.id) != d {
		return ""
	}
	// The notebook editor submits a validated cell snapshot. Its own
	// execution count and output edits already make the JSON dirty.
	// Qmd/Rmd lookups still read disk and therefore require a saved buffer.
	ext := strings.ToLower(filepath.Ext(d.path))
	if ext != ".ipynb" && (d.dirty() || d.saving) {
		return ""
	}
	switch ext {
	case ".qmd", ".rmd", ".ipynb":
		if relative, ok := projectRelative(p.root, d.path); ok {
			return relative
		}
	}
	return ""
}

// Call only after the edit/selection snapshot and project trust are confirmed.
// If no slot is available, do not execute against another console.
func (a *App) selectScienceRDocumentSession(p *project, d *document) bool {
	path := savedRDocumentPath(p, d)
	if p == nil || a.project != p || a.closingProject || p.trust.asking || !p.trust.allowed() ||
		p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R ||
		path == "" || a.scienceRDocumentBusy(p, d) {
		return false
	}
	s := &p.science
	if !d.usesDedicatedR() {
		return true
	}
	rec := s.rDocumentRecord(d)
	if rec == nil {
		if !a.addScienceRSession(p, a.scienceBuildLauncher(s)) {
			return false
		}
		rec = s.activeRRecord()
		rec.document = &rDocumentSession{id: d.id, path: path}
	} else if rec != s.activeRRecord() {
		for i := range s.rSessions {
			if &s.rSessions[i] == rec {
				if !a.switchScienceRSession(p, i) {
					return false
				}
				break
			}
		}
	}
	if s.activeRRecord() != rec || s.busy {
		return false
	}
	rec.document.path = path
	return true
}
