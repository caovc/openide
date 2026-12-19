package workbench

import (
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

// The debugger owns a separate R process, even when no interactive
// console has been started. Do not discard the user's breakpoints.
func (a *App) stopScienceDebug(p *project) {
	for _, session := range slices.Clone(p.debug.sessions) {
		if session.adapterID == integrations.R.DebugAdapterID && p.debug.hasSession(session) {
			a.endDebugSession(p, session)
		}
	}
}
