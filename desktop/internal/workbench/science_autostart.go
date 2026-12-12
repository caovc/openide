package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// Queue only after an R layout or the R console actually becomes visible.
// The default provider of an unrelated, empty project is also R.
func (a *App) canAutoStartR(p *project) bool {
	if p == nil || p != a.project || a.closingProject || a.documentOnly || p.standalone || p.remote != nil ||
		a.plugins == nil || a.arkAdapter == nil || !p.trust.allowed() || a.settings.Science.DisableRAutoStart ||
		p.scienceLayout.rStartAttempted || p.science.client != nil || p.science.busy || p.scienceAgent.pending != nil ||
		p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return false
	}
	return p.scienceLayout.initialized || a.chrome.isOpen(catalogIndex[itemScience])
}

// Let project setup finish and leave an explicit first action (including a
// command that just granted trust) in control of its own startup and input.
func (a *App) queueScienceRStart(p *project) {
	if !a.canAutoStartR(p) || p.scienceLayout.rStartQueued {
		return
	}
	p.scienceLayout.rStartQueued = true
	a.post(func(a *App) {
		p.scienceLayout.rStartQueued = false
		if a.canAutoStartR(p) {
			a.sendScience(p, datasession.Request{Op: "start", Silent: true})
		}
		a.resumeScienceLanguage(p)
	})
}

// One pending editor request is enough. The successful handshake will start
// the shared server, or a failed/cancelled session can still use an editor
// provider. No console is launched in response to a language request.
func (a *App) resumeScienceLanguage(p *project) {
	if a.project != p || !p.scienceLayout.rLanguageWaiting || p.science.busy || p.scienceLayout.rStartQueued {
		return
	}
	p.scienceLayout.rLanguageWaiting = false
	if !p.science.rStarted && p.trust.allowed() && !a.closingProject && p.hasScienceREditor() {
		a.startPluginServer("r")
	}
}
