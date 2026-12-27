package workbench

import (
	"context"
	"errors"
	"slices"

	"github.com/caovc/openide/desktop/internal/core"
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
		p.science.provider != &integrations.R || p.science.client == nil || p.science.client.ArkDebugFailed() {
		return ""
	}
	if dir := p.science.client.ArkDirectory(); dir != "" {
		return dir
	}
	s := &p.science
	if s.rActive >= 0 && s.rActive < len(s.rSessions) {
		return s.rSessions[s.rActive].arkDirectory
	}
	return ""
}

// A console can be the first R surface in a workspace. Only a successful
// handshake activates the language provider. Subsequent commands must not
// undo an explicit Stop or retry a failed launch on every submission.
func (a *App) scienceRStarted(p *project) {
	if p == nil || a.project != p || p.remote != nil || p.standalone || !p.trust.allowed() ||
		p.science.rStarted || p.science.client == nil || p.science.provider != &integrations.R {
		return
	}
	p.science.rStarted = true
	p.science.noteActiveArkDirectory()
	// A console that has not published an Ark transport records the handshake
	// and leaves the editor on the session that already has one.
	if p.scienceArkDirectory() == "" && len(p.science.rSessions) > 1 && p.science.arkClient != nil && p.science.arkClient != p.science.client {
		return
	}
	p.science.arkClient = p.science.client
	if p.scienceArkDirectory() != "" {
		a.attachEditorArk(p)
		return
	}
	a.startPluginServer("r")
}

// followActiveEditorArk points the editor language service at the shown
// console. When that console has an Ark transport, the language service is
// asked to attach to it. Other consoles keep their completion indexes, and
// their R processes stay up.
func (a *App) followActiveEditorArk(p *project) {
	if p == nil || a.project != p || p.remote != nil || p.standalone || !p.trust.allowed() ||
		p.science.provider != &integrations.R {
		return
	}
	s := &p.science
	s.noteActiveArkDirectory()
	dir := ""
	if s.rStarted && s.client != nil {
		dir = p.scienceArkDirectory()
	}
	if dir == "" {
		if s.arkClient != nil && s.arkClient != s.client {
			a.detachEditorArk(p)
		}
		return
	}
	if s.arkClient == s.client {
		return
	}
	s.arkClient = s.client
	a.attachEditorArk(p)
}

// attachEditorArk asks the language service to open the shown console's Ark
// directory. A start already in flight for another directory is replaced.
// This restarts the language service only, not the R sessions.
func (a *App) attachEditorArk(p *project) {
	if a.plugins == nil || p == nil || a.project != p || !p.trust.allowed() {
		return
	}
	want := p.scienceArkDirectory()
	if want == "" {
		return
	}
	a.pluginServerMu.Lock()
	suppressed := a.pluginServerSuppressed[scienceArkID]
	pending := a.pluginServerPreparations["r"]
	server := a.pluginServers[scienceArkID]
	a.pluginServerMu.Unlock()
	if suppressed {
		return
	}
	if pending != nil && pending.project == p && pending.arkDirectory == want {
		return
	}
	if pending != nil && pending.project == p {
		a.pluginServerMu.Lock()
		if a.pluginServerPreparations["r"] == pending {
			delete(a.pluginServerPreparations, "r")
			delete(a.pluginServerStarting, "r")
			pending.stop()
		} else {
			pending = nil
		}
		a.pluginServerMu.Unlock()
		if pending != nil {
			a.dismissRuntimePreparationNotice(pending)
		}
	}
	if server != nil && server.project == p {
		// An editor may already have an isolated language service. Restart it
		// so the next start reads this console's Ark directory.
		a.restartLSPServer(server)
		return
	}
	a.startPluginServer("r")
}

// detachEditorArk drops the editor's attachment to a console that is no
// longer shown. That console's process keeps running.
func (a *App) detachEditorArk(p *project) {
	s := &p.science
	if s.arkClient == nil || s.arkClient == s.client || a.project != p {
		return
	}
	was := s.rStarted
	s.rStarted = true
	a.releaseScienceArk(p, true)
	s.rStarted = was
	s.arkClient = nil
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
	// This console's transport is going away with its process. A detach from
	// another shown console leaves that record's directory in place.
	if p.science.arkClient == p.science.client {
		if i := p.science.rActive; i >= 0 && i < len(p.science.rSessions) {
			p.science.rSessions[i].arkDirectory = ""
		}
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
		if v := d.visibleNotebook(p); v != nil {
			if v.book.Cells[v.index].Kind == "code" && p.notebookConnected(d) && p.notebookPaired() {
				return "r"
			}
			return ""
		}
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

// scienceScriptDiagnosticsCurrent accepts a diagnostics publish for the open R
// script it names. A versioned publish older than one already applied is a
// syntax error for text the script has already left, so it does not return.
// Other languages, and publishes that name no version, are unchanged.
func (a *App) scienceScriptDiagnosticsCurrent(server *pluginServer, event core.PluginDiagnosticsEvent) bool {
	if server == nil || server.session == nil || server.session.LanguageID != "r" || event.Version == nil || event.URI == "" || a.project == nil {
		return true
	}
	var script *document
	for _, d := range a.project.docs.list {
		if d.languageID == "r" && d.sync.uri == event.URI {
			script = d
			break
		}
	}
	if script == nil {
		return true
	}
	version := *event.Version
	if script.sync.scienceDiagnosticVersion > version {
		return false
	}
	script.sync.scienceDiagnosticVersion = version
	return true
}
