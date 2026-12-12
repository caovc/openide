package workbench

import (
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginmanager"
	"github.com/vivaui/viva/ui"
)

const scienceArkID = "io.github.caovc.r"

type scienceArkState uint8

const (
	arkUnknown scienceArkState = iota
	arkMissing
	arkDisabled
	arkStopped
	arkSafeMode
)

// Reuse the inventory read by the language server worker. No package lookup
// or R process belongs on the UI thread when painting the status bar.
func scienceArkInstallation(entries []pluginmanager.Entry) scienceArkState {
	for _, entry := range entries {
		if entry.Installed.ID == scienceArkID {
			if entry.Enabled {
				return arkStopped
			}
			return arkDisabled
		}
	}
	return arkMissing
}

func (state scienceArkState) label(language i18n.Language) string {
	switch state {
	case arkMissing:
		return i18n.Shared(language, "desktop.science.lsp.missing")
	case arkDisabled:
		return i18n.Shared(language, "desktop.science.lsp.disabled")
	case arkStopped:
		return i18n.Shared(language, "desktop.science.lsp.stopped")
	case arkSafeMode:
		return i18n.Shared(language, "desktop.status.lspSafeMode")
	}
	return ""
}

// The ordinary status has priority whenever any provider serves R, is
// starting, or has recorded a launch failure with logs and a retry action.
func (a *App) scienceArkStatus() scienceArkState {
	p := a.project
	if a.plugins == nil || p == nil || p.remote != nil || p.standalone {
		return arkUnknown
	}
	d := a.selectedEditorDocument()
	if d == nil || d.languageID != "r" || d.virtual || d.scratch || d.large ||
		a.languageServerStarting("r") || a.lspStatusServer() != nil || a.lspStatusFailedServer() != nil {
		return arkUnknown
	}
	state := a.editor.lsp.ark
	// An explicit enable, disable or uninstall refreshes this snapshot even
	// when no language server start was requested.
	if current := a.pluginState.Load(); current != nil {
		plugin := (*current)[scienceArkID]
		switch {
		case !plugin.Installed:
			state = arkMissing
		case !plugin.Enabled:
			state = arkDisabled
		default:
			state = arkStopped
		}
	}
	if state == arkStopped && p.safeMode() {
		return arkSafeMode
	}
	return state
}

func (a *App) scienceArkMenu(c ui.C, menu *ui.MenuItems, p *project) bool {
	state := a.scienceArkStatus()
	label := state.label(a.language())
	switch state {
	case arkMissing, arkDisabled:
		if menu.Item(i18n.Shared(a.language(), "desktop.science.lsp.manage")).Description(label).Icon(icons.Settings).Clicked() {
			c.After(func() { a.openPluginSettings(surfaceMenu) })
		}
	case arkStopped, arkSafeMode:
		if menu.Item(i18n.Shared(a.language(), "desktop.science.lsp.start")).Description(label).Icon(icons.Play).Disabled(p.trust.asking).Clicked() {
			c.After(func() {
				a.requireProjectTrust(p, func() {
					if a.project != p || a.scienceArkStatus() != arkStopped || a.plugins.HasActiveLifecycle(scienceArkID) {
						return
					}
					// Only an explicit start undoes a previous Stop in this window.
					a.pluginServerMu.Lock()
					delete(a.pluginServerSuppressed, scienceArkID)
					a.pluginServerMu.Unlock()
					a.startPluginServer("r")
				})
			})
		}
	default:
		return false
	}
	return true
}
