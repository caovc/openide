package workbench

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// The variables pane and its evaluate field belong to the selected debug
// frame. In the R layout the ordinary console still has its own environment.
func (a *App) debugFrameLabel(session *debugSession, index int, name string) string {
	number := strconv.Itoa(index + 1)
	if session.adapterID == integrations.R.DebugAdapterID {
		return i18n.SharedFormat(a.language(), "desktop.science.debug.activeFrame", map[string]string{"number": number, "name": name})
	}
	return i18n.SharedFormat(a.language(), "desktop.debug.activeFrame", map[string]string{"number": number, "name": name})
}

// File actions use the provider's DAP identifier. Never send an R program to
// whichever unrelated adapter happened to be selected in the Debug window.
func (a *App) debugScienceFile(p *project, d *document) bool {
	provider := scienceSource(p, d)
	if provider == nil || provider.DebugAdapterID == "" {
		return false
	}
	a.requireProjectTrust(p, func() {
		revision := p.trust.revision
		a.whenDebugAdaptersLoaded(p, func() {
			if p != a.project || p.trust.revision != revision || p.selectedDocument(p.docs.group) != d || !p.trust.allowed() || p.debug.activeSession() != nil || p.debug.preparing {
				return
			}
			a.openToolWindow(itemDebug)
			index := slices.IndexFunc(p.debug.adapters, func(adapter debugAdapter) bool {
				return adapter.Declaration.AdapterID == provider.DebugAdapterID && adapter.Declaration.Serves("launch")
			})
			if index < 0 {
				if p.debug.failure == "" {
					p.debug.failure = i18n.Shared(a.language(), "desktop.science.debugMissing")
				}
				return
			}
			p.debug.selectedAdapter = index
			a.startDebug(p)
		})
	})
	return true
}

func canDebugScienceFile(p *project, d *document) bool {
	provider := scienceSource(p, d)
	return provider == &integrations.R && provider.DebugAdapterID != ""
}

// Reject an unavailable R launch before saving unrelated editor buffers.
// Rerun checks the original script again, even after another tab was opened.
// The adapter still resolves and checks the paths at the point of use.
func (a *App) checkScienceDebugTarget(p *project, start debugStart) bool {
	if start.request != "launch" || start.adapter.Declaration.AdapterID != integrations.R.DebugAdapterID {
		return false
	}
	if a.closingProject || p.debug.preparing || p.debug.activeSession() != nil {
		return true
	}
	// Keep the original target even if another tab is selected during a
	// save. A closed or replaced tab no longer owns this request. A rerun
	// may start with no open document at all.
	root, revision, generation := p.root, p.trust.revision, p.debug.generation
	target := p.docs.byPath(start.targetPath)
	current := func() bool {
		return a.project == p && !a.closingProject && p.root == root && p.trust.allowed() && p.trust.revision == revision &&
			p.debug.generation == generation && p.debug.activeSession() == nil && p.docs.byPath(start.targetPath) == target
	}
	p.debug.preparing = true
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		valid := scienceDebugScript(root, start.targetPath) && ctx.Err() == nil
		return func(a *App) {
			if !current() {
				p.debug.preparing = false
				return
			}
			if !valid {
				p.debug.preparing = false
				p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.scriptRequired")
				return
			}
			a.saveDebugDocuments(p, func(ok bool) {
				p.debug.preparing = false
				if ok && current() {
					a.beginDebug(p, start)
				}
			})
		}
	})
	return true
}

func scienceDebugScript(root, script string) bool {
	if !filepath.IsAbs(script) || integrations.ForSource(script) != &integrations.R {
		return false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	target, err := filepath.EvalSymlinks(script)
	if err != nil || integrations.ForSource(target) != &integrations.R {
		return false
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && info.Mode().IsRegular()
}

// The debugger owns a separate R process, even when no interactive
// console has been started. Do not discard the user's breakpoints.
func (a *App) stopScienceDebug(p *project) {
	for _, session := range slices.Clone(p.debug.sessions) {
		if session.adapterID == integrations.R.DebugAdapterID && p.debug.hasSession(session) {
			a.endDebugSession(p, session)
		}
	}
}
