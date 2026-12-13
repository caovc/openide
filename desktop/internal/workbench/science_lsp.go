package workbench

import (
	"context"
	"errors"
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/pluginmanager"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

const scienceArkID = "io.github.caovc.r"

var errScienceArkUnavailable = errors.New("R console adapter unavailable")

// Capture the resolver before leaving the window thread. A console without
// a verified adapter must never start an unrelated R interpreter.
func (a *App) scienceArkResolver(p *project) func(context.Context) (string, error) {
	resolve := a.arkAdapter
	return func(ctx context.Context) (string, error) {
		if ctx.Err() != nil || !p.trust.allowed() {
			return "", context.Canceled
		}
		if resolve == nil {
			return "", errScienceArkUnavailable
		}
		path, err := resolve(ctx)
		if ctx.Err() != nil || !p.trust.allowed() {
			return "", context.Canceled
		}
		if path == "" || err != nil {
			return "", errors.Join(errScienceArkUnavailable, err)
		}
		return path, nil
	}
}

func (p *project) scienceArkDirectory() string {
	if p == nil || p.standalone || p.remote != nil || !p.trust.allowed() || !p.science.rStarted ||
		p.science.provider != &integrations.R || p.science.client == nil {
		return ""
	}
	return p.science.client.ArkDirectory()
}

// A console can be the first R surface in a workspace. Only a successful
// handshake activates the language provider. Subsequent commands must not
// undo an explicit Stop or retry a failed launch on every submission.
func (a *App) scienceRStarted(p *project) {
	if p == nil || a.project != p || p.remote != nil || p.standalone || !p.trust.allowed() ||
		p.science.rStarted || p.science.client == nil || p.science.provider != &integrations.R {
		return
	}
	// The editor keeps the first console's language service. Another live
	// session still records that its own handshake succeeded.
	if len(p.science.rSessions) > 1 && p.science.arkClient != nil && p.science.arkClient != p.science.client {
		p.science.rStarted = true
		return
	}
	p.science.rStarted = true
	p.science.arkClient = p.science.client
	if p.scienceArkDirectory() != "" {
		// An editor may have opened an isolated LSP before the user started
		// R. Reuse the ordinary restart path to drain and resync its files.
		a.pluginServerMu.Lock()
		server := a.pluginServers[scienceArkID]
		suppressed := a.pluginServerSuppressed[scienceArkID]
		a.pluginServerMu.Unlock()
		if suppressed {
			return
		}
		if server != nil && server.project == p {
			a.restartLSPServer(server)
			return
		}
	}
	a.startPluginServer("r")
}

func (p *project) hasScienceREditor() bool {
	return slices.ContainsFunc(p.docs.list, func(d *document) bool {
		return d.languageID == "r" && !d.virtual && !d.scratch && !d.large
	})
}

// Stopping the interpreter retires only its own LSP connection. Stopping
// the language service by itself never calls this path or discards objects.
func (a *App) releaseScienceArk(p *project, keepEditor bool) {
	if !p.science.rStarted || a.project != p || a.plugins == nil {
		return
	}
	p.science.rStarted = false
	a.pluginServerMu.Lock()
	pending := a.pluginServerPreparations["r"]
	if pending != nil && pending.project == p && pending.arkDirectory != "" {
		delete(a.pluginServerPreparations, "r")
		delete(a.pluginServerStarting, "r")
		pending.stop()
	} else {
		pending = nil
	}
	server := a.pluginServers[scienceArkID]
	suppressed := a.pluginServerSuppressed[scienceArkID]
	a.pluginServerMu.Unlock()
	if pending != nil {
		a.dismissRuntimePreparationNotice(pending)
	}
	if keepEditor && !suppressed && p.trust.allowed() && !a.closingProject && p.hasScienceREditor() {
		if server != nil && server.project == p {
			a.restartLSPServer(server)
		} else {
			a.startPluginServer("r")
		}
		return
	}
	if server != nil && server.project == p && !suppressed {
		a.stopPluginServer(scienceArkID)
		a.pluginServerMu.Lock()
		delete(a.pluginServerSuppressed, scienceArkID)
		a.pluginServerMu.Unlock()
	}
}

// An in-flight start was planned with the previous trust decision. Remove
// its identity so even a late successful process is disposed on arrival.
// Existing live servers follow the usual workspace trust policy.
func (a *App) cancelPendingScienceR(p *project) {
	a.pluginServerMu.Lock()
	pending := a.pluginServerPreparations["r"]
	if pending == nil || pending.project != p {
		a.pluginServerMu.Unlock()
		return
	}
	delete(a.pluginServerPreparations, "r")
	delete(a.pluginServerStarting, "r")
	pending.stop()
	a.pluginServerMu.Unlock()
	a.dismissRuntimePreparationNotice(pending)
	if p.hasScienceREditor() {
		// Let Core re-plan an open editor with the new restrictions.
		a.startPluginServer("r")
	}
}

// Preserve the selected editor and the log tab's own language. With no
// source selected (including a table tab), show the active R session.
func (p *project) lspStatusLanguage() string {
	if d := p.selectedDocument(p.docs.group); d != nil {
		return d.languageID
	}
	if p.science.rStarted && p.scienceProfile() == &integrations.R && !p.selectedLSPLog(p.docs.group) {
		return "r"
	}
	return ""
}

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
	if p.lspStatusLanguage() != "r" || a.languageServerStarting("r") ||
		a.lspStatusServer() != nil || a.lspStatusFailedServer() != nil {
		return arkUnknown
	}
	if d := p.selectedDocument(p.docs.group); d != nil && (d.virtual || d.scratch || d.large) && !p.science.rStarted {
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
