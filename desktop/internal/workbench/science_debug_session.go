package workbench

import (
	"context"
	"errors"
	"slices"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
	appupdate "github.com/vivaui/viva/update"
)

// The choice of a live workspace belongs to a user-initiated file launch.
// Save, adapter discovery and a later rerun must all keep that choice.
type scienceDebugConsole struct {
	client            *datasession.Client
	generation, trust uint64
}

func (adapter debugAdapter) supportsConsoleDebug() bool {
	if !adapter.supportsArkConditionInfo() || !adapter.Declaration.Serves("launch") {
		return false
	}
	// Earlier shared transports could acknowledge Stop while the script
	// was still executing or an evaluation was queued in the kernel.
	order, err := appupdate.Compare(adapter.Version, "0.2.15")
	return err == nil && order >= 0
}

func (a *App) currentDebugConsoleReady(p *project) bool {
	if !a.scienceProfileIdle(p) || !p.trust.allowed() || p.scienceProfile() != &integrations.R || p.debug.activeSession() != nil || p.debug.preparing {
		return false
	}
	s := &p.science
	if s.active() != &integrations.R || !s.rStarted || s.client == nil || s.client.ArkDirectory() == "" || s.client.ArkDebugFailed() || s.debugging != nil || s.interrupt != nil || s.live != nil || s.rSessionDialogOpen() || s.tableSwitchBlocked() {
		return false
	}
	editor := s.panels.prompt.GetEditor()
	return editor == nil || !editor.CompositionActive()
}

func (a *App) canDebugCurrentRSession(p *project, d *document) bool {
	return canDebugScienceFile(p, d) && p.selectedDocument(p.docs.group) == d && !d.syntaxOnly() && !d.large && !d.editorComposing() && a.currentDebugConsoleReady(p)
}

func (b *scienceDebugConsole) matches(p *project) bool {
	return p != nil && b != nil && b.client != nil && p.science.client == b.client && p.science.rGeneration == b.generation && p.trust.revision == b.trust
}

func (a *App) debugCurrentRSession(p *project, d *document) {
	a.debugCurrentRSessionAt(p, d, nil)
}

func (a *App) debugCurrentRSessionAt(p *project, d *document, until *debugRUntil) {
	if !a.canDebugCurrentRSession(p, d) || !until.current(a, p, d) {
		return
	}
	bound := &scienceDebugConsole{client: p.science.client, generation: p.science.rGeneration, trust: p.trust.revision}
	path := d.path
	a.whenDebugAdaptersLoaded(p, func() {
		if a.project != p || !bound.matches(p) || d.path != path || !a.canDebugCurrentRSession(p, d) || !until.current(a, p, d) {
			return
		}
		a.openToolWindow(itemDebug)
		index := slices.IndexFunc(p.debug.adapters, func(adapter debugAdapter) bool { return adapter.supportsConsoleDebug() })
		if index < 0 {
			p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.session.adapter")
			return
		}
		p.debug.remote = nil
		p.debug.selectedAdapter = index
		start := debugStart{adapter: p.debug.adapters[index], request: "launch", targetPath: path, console: bound}
		start.rerun = func() { a.saveAndBeginDebug(p, start) }
		// Rerun only keeps the script and console. The line belongs to
		// this launch, even when Ark never reaches it.
		first := start
		first.until = until
		a.saveAndBeginDebug(p, first)
	})
}

func (a *App) validDebugConsoleStart(p *project, start debugStart) bool {
	if start.until != nil && (start.console == nil || p == nil || !start.until.current(a, p, p.docs.byPath(start.targetPath))) {
		if p != nil && a.project == p && p.debug.activeSession() == nil {
			p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.session.untilExpired")
		}
		return false
	}
	if start.console == nil {
		return true
	}
	if start.console.matches(p) && start.request == "launch" && start.target == nil && start.launchTarget == nil && start.configuration == nil && start.parent == nil &&
		start.targetPath != "" && integrations.ForSource(start.targetPath) == &integrations.R && start.adapter.supportsConsoleDebug() && a.currentDebugConsoleReady(p) &&
		slices.ContainsFunc(p.debug.adapters, func(current debugAdapter) bool {
			return current.supportsConsoleDebug() && current.Version == start.adapter.Version && current.Directory == start.adapter.Directory && current.Declaration.ID == start.adapter.Declaration.ID
		}) {
		return true
	}
	if a.project == p && p != nil && p.debug.activeSession() == nil {
		p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.session.changed")
	}
	return false
}

// A live console can change between menu activation and the adapter's
// final identity check. Describe recovery without exposing transport detail.
// Standalone and child adapter failures keep their own diagnostics.
func (a *App) debugSessionFailureText(session *debugSession, err error) string {
	if session.console != nil {
		switch {
		case errors.Is(err, datasession.ErrArkDebugFailed):
			return i18n.Shared(a.language(), "desktop.science.debug.session.cleanup")
		case errors.Is(err, datasession.ErrArkDebugQueueFull):
			return i18n.Shared(a.language(), "desktop.science.debug.session.pendingLimit")
		case errors.Is(err, datasession.ErrArkDebugBusy):
			return i18n.Shared(a.language(), "desktop.science.debug.session.changed")
		case errors.Is(err, datasession.ErrUnavailable):
			return i18n.Shared(a.language(), "desktop.science.debug.session.unavailable")
		}
	}
	return a.debugFailureText(err)
}

// Core still owns DAP framing, replies and breakpoint state. The desktop
// only replaces the transport after verifying the same plugin executable.
func (a *App) openDebugConsoleTransport(ctx context.Context, p *project, session *debugSession, adapter string) error {
	stream, err := session.console.client.OpenArkDebug(ctx, adapter, func(data []byte) { a.receiveDebug(p, session, data) })
	if err != nil {
		return err
	}
	session.observing.Store(true)
	session.reached.Store(true)
	accepted := session.setTransport(stream)
	go func() {
		defer close(session.exitObserved)
		err := stream.Wait()
		a.recordDebugStart(session.ctx, session, core.StageExit, errDebugAdapterExited)
		session.cancel()
		session.closeTransport()
		a.debugStreamEnded(p, session, err)
	}()
	if !accepted {
		return context.Canceled
	}
	return nil
}

// Entering and leaving a script changes Ark's lookup environment without
// changing the identity of the language server. Drop both visible candidates
// and outstanding requests, including those in a hidden notebook tab.
func (a *App) clearDebugConsoleSuggestions(p *project) {
	p.science.panels.suggestions.close()
	for _, doc := range p.docs.list {
		if doc.rNotebook != nil {
			doc.rNotebook.language.close()
		}
	}
	if doc := a.selectedEditorDocument(); doc != nil && doc.languageID == "r" {
		a.closeSemanticSignatureHelp()
		a.closeSemanticCompletion()
		a.cancelSemanticKind(pluginSemanticCompletion)
		a.stopAutoCompletion()
		a.closeSemanticHover()
		a.cancelSemanticKind(pluginSemanticHover)
		a.dropHoverCandidate()
	}
}

// Called on the UI thread only after all writes, the cleanup receipt and
// stream exit. A late reply cannot release a different console's reservation.
func (a *App) releaseDebugConsole(p *project, session *debugSession) {
	b := session.console
	if b == nil || a.project != p || p.science.debugging != session {
		return
	}
	s := &p.science
	s.debugging = nil
	s.busy = false
	if !b.matches(p) || a.closingProject || !p.trust.allowed() || p.ctx.Err() != nil {
		return
	}
	a.clearDebugConsoleSuggestions(p)
	if b.client.ArkDebugFailed() {
		p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.session.cleanup")
		a.notifyError(p.debug.failure)
	}
	if b.client.ArtifactContext().Err() != nil {
		a.rSessionExited(p, b.client)
		return
	}
	if b.client.ArkDebugFailed() {
		// The debugger may still be in an inner browser(). Preserve the
		// console for explicit restart but detach this kernel from the
		// editor so that locals cannot leak through completion or hover.
		s.arkRestart = nil
		if s.arkClient == s.client {
			a.releaseScienceArk(p, true)
			s.arkClient = nil
		}
		s.rStarted = false
		return
	}
	a.refreshDebugConsole(p, session)
}

// Keep plots with the session that drew them. This silent refresh must not
// move focus from the editor or open a hidden tool window.
func (v *scienceViewers) receiveDebugPlots(lang i18n.Language, console *string, reply *datasession.Response) {
	v.addPlots(reply.Plots, nil)
	if reply.DebugPlotSkipped {
		scienceAppend(console, i18n.Shared(lang, "desktop.science.debug.plotSkipped"), i18n.Shared(lang, "desktop.science.truncated"))
	}
}

func (a *App) debugConsoleBlocked(p *project) bool {
	if p.science.debugging == nil {
		return false
	}
	a.operationRejected("science_session", "debugging")
	a.notify(i18n.Shared(a.language(), "desktop.science.debug.session.busy"))
	return true
}

// Only a debugger attached to this particular R console may reuse its
// Run Selection chord. An independent debugger leaves the console available.
func (shown scienceDebugSelection) inCurrentRSession(p *project) bool {
	return shown.session != nil && p.science.debugging == shown.session && shown.session.console.matches(p)
}

const (
	debugConsoleCommandID   = "science.debug.currentSession"
	debugSelectionCommandID = "science.debug.evaluateSelection"
)

// Keep independent debugging on its ordinary console. Only the shared
// workspace can substitute a paused frame for Run Selection.
func (a *App) debugMenuSelection(p *project) (scienceDebugSelection, bool) {
	if p != nil && p.science.debugging != nil {
		if shown, ok := a.selectedDebugCode(p); ok && shown.inCurrentRSession(p) {
			return shown, true
		}
	}
	return scienceDebugSelection{}, false
}

// A native menu routes by item identity. A new document or a replacement
// Ark can have exactly the same title. Compare values only so a menu
// callback cannot keep an interpreter, project or editor buffer alive.
type debugConsoleTarget struct {
	kernel, path, selection string
	document                int
	generation, trust       uint64
}

func (a *App) debugConsoleTarget(p *project, d *document) debugConsoleTarget {
	if !a.canDebugCurrentRSession(p, d) {
		return debugConsoleTarget{}
	}
	return debugConsoleIdentity(p, d)
}

func debugConsoleIdentity(p *project, d *document) debugConsoleTarget {
	return debugConsoleTarget{kernel: p.science.client.ArkDirectory(), path: d.path, document: d.id,
		generation: p.science.rGeneration, trust: p.trust.revision}
}

func (a *App) debugConsoleCommand(p *project, d *document) command {
	if !canDebugScienceFile(p, d) || p.scienceProfile() != &integrations.R {
		return command{}
	}
	target := a.debugConsoleTarget(p, d)
	client, lang := p.science.client, a.language()
	return command{
		id: debugConsoleCommandID, group: i18n.Shared(lang, "desktop.science.title"),
		title: i18n.Shared(lang, "desktop.science.debug.session.launch"), enabled: target.kernel != "",
		runFrom: func(surface actionSurface) {
			if target.kernel == "" || a.project != p || p.science.client != client || a.selectedEditorDocument() != d || a.debugConsoleTarget(p, d) != target {
				return
			}
			a.performed(debugConsoleCommandID, surface)
			a.debugCurrentRSession(p, d)
		},
	}
}

func (a *App) debugConsoleMenuItem(c ui.C, menu *ui.MenuItems, p *project, d *document, surface actionSurface) {
	cmd := a.debugConsoleCommand(p, d)
	if cmd.id == "" {
		return
	}
	item := menu.Item(cmd.title).Icon(icons.Bug).Description(i18n.Shared(a.language(), "desktop.science.debug.session.hint")).Disabled(!cmd.enabled)
	if item.Clicked() && cmd.enabled {
		c.After(func() { cmd.runFrom(surface) })
	}
}
