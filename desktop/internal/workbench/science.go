package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A workbench shows one interpreter. Extra R consoles stay in rSessions
// with their own process. Replacing the shown client invalidates replies
// for that client, including a reply queued before trust was revoked.
type scienceState struct {
	sasLibraryView
	sasTaskView
	sasFlowView
	sasResults
	libraries          []datasession.Library
	schemaName         string
	schema             []datasession.Column
	provider           *integrations.Provider
	client             *datasession.Client
	rStarted           bool
	arkRestart         *pluginServer
	launcher           string
	busy               bool
	debugging          *debugSession
	debugRerun         *debugSession // UI only, while collecting the stopped run's catalog
	debugEnterHeld     bool
	interrupt          *datasession.Interrupt
	interrupting       bool
	interruptSerial    uint64 // Pairs toolbar presses with one request.
	live               *scienceRExecution
	inputSequence      int
	console, log, help string
	objects            []datasession.Object
	consoleIndex       integrations.ConsoleIndex
	packages           []datasession.Package
	tables             scienceTables
	jobs               scienceJobs
	workspaceFile      *rWorkspaceFile
	imports            *scienceImportDraft
	panels             sciencePanels
	scienceViewers
	// rSessions is empty until a second R console exists. rActive is the
	// record loaded into the fields above. arkClient is the kernel whose
	// language service the editor still uses.
	rSessions []rSessionRecord
	// Keep a surviving console's identity and launcher when it becomes the
	// only one again. A generation also distinguishes two idle (nil) clients.
	rSingle     rSessionRecord
	rGeneration uint64
	rDiscovery  *scienceRDiscovery
	setup       *scienceRSetup
	rActive     int
	rSessionSeq int
	arkClient   *datasession.Client
}

func (s *scienceState) active() *integrations.Provider {
	if s.provider != nil {
		return s.provider
	}
	return integrations.Providers()[0]
}

func (a *App) stopScienceClient(client *datasession.Client) {
	client.Close()
	a.background(nil, 5*time.Second, func(ctx context.Context) func(*App) {
		if err := client.Wait(ctx); err != nil {
			a.backgroundFailedIn(ctx, "science_shutdown", documentLogError(err))
		}
		return nil
	})
}

func (a *App) closeScience(p *project) {
	p.cancelDebugRerun()
	p.science.live.closeShinyPage()
	// Release the language service here only when a hidden console owns it.
	// The shown console still uses the release below, after a caller that
	// asked to keep the editor has already run.
	ownerParked := false
	for i := range p.science.rSessions {
		away := p.science.rSessions[i].away
		if away != nil && away.client != nil && away.client != p.science.client && p.science.arkClient == away.client {
			ownerParked = true
		}
	}
	p.science.stopRDiscovery()
	p.science.setup.stop()
	a.cancelHistoryFile(p)
	a.cancelRWorkspace(p)
	a.stopParkedRSessions(p)
	if ownerParked {
		p.science.rStarted = true
		a.releaseScienceArk(p, false)
	}
	p.science.dropRInput()
	find := &p.science.panels.console.find
	find.dispose()
	generation := find.generation
	p.science.panels.suggestions.close()
	p.science.panels.installer.stop()
	p.science.scienceViewers.close()
	a.cancelScienceAgentCall(p)
	if s := &p.science; s.client != nil {
		a.releaseScienceArk(p, false)
		a.stopScienceClient(s.client)
	}
	a.closeScienceTables(p)
	p.science = scienceState{rGeneration: p.science.rGeneration + 1}
	// A reopened console reuses this address. Keep its search generation
	// ahead of timers and worker replies from the previous session.
	p.science.panels.console.find.generation = generation
}

func (a *App) changeScience(p *project, provider *integrations.Provider, after func()) {
	a.changeScienceIf(p, provider, nil, after)
}

// Revalidate a pending script before closing an existing session. A file
// reload or changed selection can invalidate the action while a prompt is up.
func (a *App) changeScienceIf(p *project, provider *integrations.Provider, valid func() bool, after func()) {
	if p == nil || p != a.project || p.remote != nil || p.standalone {
		return
	}
	s := &p.science
	if a.debugConsoleBlocked(p) {
		return
	}
	if s.sasFlowView.editor != nil || s.sasFlowView.pending != "" {
		a.notify(i18n.Shared(a.language(), "desktop.sasFlow.finishEdit"))
		return
	}
	client, current, draft := s.client, s.active(), s.panels.prompt.Text()
	generation := s.rGeneration
	leavingGroup := len(s.rSessions) > 1 && current == &integrations.R && provider != current
	apply := func() {
		if a.project != p || s.rGeneration != generation || s.client != client || s.active() != current || s.panels.prompt.Text() != draft || valid != nil && !valid() {
			return
		}
		if a.debugConsoleBlocked(p) {
			return
		}
		if current == &integrations.R && s.imports != nil {
			return
		}
		if current == &integrations.R && provider == current && (len(s.rSessions) > 1 || after != nil && s.rSingle.id != "") {
			if a.rSessionActionBlocked(p) {
				return
			}
			if after == nil {
				a.stopActiveRSession(p)
			} else {
				a.restartActiveRSession(p, after)
			}
			return
		}
		flow := s.sasFlowView.stopped()
		if after == nil || provider != &integrations.R {
			a.releaseScienceArk(p, true)
		}
		a.closeScience(p)
		s.sasFlowView = flow
		s.provider = provider
		if current == &integrations.R && (after == nil || provider != &integrations.R) {
			// A cancelled first handshake has no completion to wake up an
			// editor that opened while the console was still starting.
			a.resumeScienceLanguage(p)
		}
		if after != nil {
			a.showScienceSessionProfile(p, provider)
			after()
		} else {
			s.console = i18n.Shared(a.language(), "desktop.science.stopped") + "\n"
		}
	}
	if client == nil && draft == "" && !leavingGroup {
		apply()
		return
	}
	lang := a.language()
	title, msg := i18n.Shared(lang, "desktop.science.stop"), i18n.Shared(lang, "desktop.science.confirmStop")
	if after != nil {
		title, msg = i18n.Shared(lang, "desktop.science.restart"), i18n.Shared(lang, "desktop.science.confirmRestart")
		if s.active() != provider {
			title = i18n.SharedFormat(lang, "desktop.science.switch", map[string]string{"name": provider.Name})
		}
	}
	if named, ok := a.rSessionChangeMessage(lang, s, provider, after != nil); ok {
		msg = named
	}
	if draft != "" {
		name := current.Name
		if current == &integrations.R && s.activeRRecord().name != "" {
			name = s.activeRRecord().name
		}
		warning := i18n.SharedFormat(lang, "desktop.science.profilePreview.discard", map[string]string{"name": name})
		if client == nil && !leavingGroup {
			msg = warning
		} else {
			msg += "\n" + warning
		}
	}
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: title, text: msg, actions: []string{i18n.Shared(lang, "desktop.projectOpen.cancel"), title},
		onAnswer: func(choice *int) {
			if choice != nil && *choice == 1 {
				apply()
			}
		},
	})
}

func scienceSource(p *project, d *document) *integrations.Provider {
	if p == nil || p.standalone || p.remote != nil || d == nil || d.virtual || d.view == nil {
		return nil
	}
	return integrations.ForSource(d.path)
}

// A single physical press must never turn a frame evaluation or a
// preserved draft into a global command when the debugger detaches.
func (s *scienceState) repeatDebugEnter(repeat bool) bool {
	if s.debugging != nil || s.debugRerun != nil {
		s.debugEnterHeld = true
	}
	return repeat && s.debugEnterHeld
}

func (a *App) scienceKey(event gfx.KeyEvent) gfx.EventResult {
	// Some backends omit key-up. The next physical press starts fresh too.
	if event.Key == gfx.KeyEnter && (event.Release || !event.Repeat) && a.project != nil {
		a.project.science.debugEnterHeld = false
	}
	if result := a.scienceGridKey(event); result.Handled {
		return result
	}
	if a.debugLocalKey(event) || a.scienceFindEscape(event) || a.scienceRInputKey(event) || a.scienceRShortcut(event) {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if result := a.scienceConsoleKey(event); result.Handled {
		return result
	}
	if a.scienceInterruptKey(event) {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if event.Release || event.Key != gfx.KeyEnter || event.Target.IsZero() ||
		event.Modifiers != ui.Primary && event.Modifiers != ui.Shift {
		return gfx.EventResult{}
	}
	p, d := a.project, a.selectedEditorDocument()
	source := scienceSource(p, d)
	if source == nil || a.focusedDocument(event.Target) != d.view || d.view.IsComposing() {
		return gfx.EventResult{}
	}
	mode, command := scienceRunExpression, "science.run"
	if event.Modifiers == ui.Shift {
		if source != &integrations.R || d.view.ReadOnly() || d.large || !a.scienceRPreview(p, d, true).targets.Cells {
			return gfx.EventResult{}
		}
		mode, command = scienceRunNext, "science.runCellAndAdvance"
	}
	// Track the physical press even when another action owns it. A plugin
	// or keymap change during a hold must not turn a repeat into a run.
	repeated := source == &integrations.R && p.science.repeatDebugEnter(event.Repeat)
	if !a.scienceRScriptKey(command).Valid() {
		return gfx.EventResult{}
	}
	if repeated {
		return gfx.EventResult{Handled: true}
	}
	if source == &integrations.R && mode == scienceRunExpression {
		if shown, ok := a.debugMenuSelection(p); ok {
			a.evaluateScienceSelection(p, shown, false)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	a.runSciencePart(p, d, mode)
	return gfx.EventResult{Handled: true, Repaint: true}
}

const scienceCodeLimit = 4 << 20

// SAS retains its line, selection and file semantics. R uses the same
// immutable snapshot but resolves a complete expression or script cell.
func scienceRunRange(text rope.Rope, start, end int, whole bool) (from, to, next int) {
	if whole {
		return 0, text.Len(), -1
	}
	if start != end {
		return start, end, -1
	}
	from, to = text.LineSpan(text.LineOf(start))
	next = -1
	if to < text.Len() {
		next = to + 1
	}
	return
}

// Do not copy a multi-megabyte selection into the command catalog.
func scienceHasCode(text rope.Rope, from, to int) bool {
	found := false
	text.Chunks(from, to, func(chunk string) bool {
		found = strings.TrimSpace(chunk) != ""
		return !found
	})
	return found
}

func (a *App) runScience(p *project, d *document, whole bool) {
	mode := scienceRunExpression
	if whole {
		mode = scienceRunFile
	}
	a.runSciencePart(p, d, mode)
}

func (a *App) runSciencePart(p *project, d *document, mode scienceRunMode) {
	provider := scienceSource(p, d)
	if provider == nil || a.project != p || p.docs.find(d.id) != d || a.selectedEditorDocument() != d ||
		d.view.IsComposing() || p.trust.asking || a.closingProject || p.science.sasFlowView.locked() ||
		mode >= scienceRunCell && provider != &integrations.R {
		return
	}
	if p.science.busy {
		a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		return
	}
	if a.refuseLarge(d) {
		return
	}
	snapshot := d.view.TextSnapshot()
	revision, path := d.view.Revision(), d.path
	client, active, generation := p.science.client, p.science.active(), p.science.rGeneration
	whole := mode == scienceRunFile
	anchor, caret := d.view.SelectionOffsets()
	start, end := d.view.Selection()
	from, to, next := scienceRunRange(snapshot, start, end, whole)
	if provider == &integrations.R {
		target := a.scienceRPreview(p, d, true).target(mode)
		if target.Incomplete {
			a.notify(i18n.Shared(a.language(), "desktop.science.rExecution.incomplete"))
			return
		}
		from, to, next = target.Start, target.End, target.Next
	}
	if to-from > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	// Never request trust or replace a live interpreter for whitespace.
	if !scienceHasCode(snapshot, from, to) {
		if mode == scienceRunExpression && next >= 0 && a.selectedEditorDocument() == d && !d.view.IsComposing() {
			d.view.SetSelection(next, next)
		}
		return
	}
	valid := func() bool {
		if a.project != p || a.closingProject || !p.trust.allowed() || p.science.busy || a.selectedEditorDocument() != d ||
			p.science.client != client || p.science.rGeneration != generation || p.science.active() != active || p.science.sasFlowView.locked() ||
			p.docs.find(d.id) != d || d.path != path || scienceSource(p, d) != provider ||
			d.view.Revision() != revision || !snapshot.Same(d.view.TextSnapshot()) || d.view.IsComposing() || d.large {
			return false
		}
		left, right := d.view.SelectionOffsets()
		return whole || anchor == left && caret == right
	}
	run := func() {
		a.showScienceSessionProfile(p, provider)
		if p.scienceProfile() != provider || p.science.active() != provider {
			return
		}
		if p.science.client.ArkDebugFailed() {
			a.notifyError(i18n.Shared(a.language(), "desktop.science.debug.session.cleanup"))
			return
		}
		a.ensureScienceLayout(p)
		if next >= 0 {
			d.view.SetSelection(next, next)
		}
		code, _ := snapshot.Substring(from, to)
		req := datasession.Request{Op: "execute", Code: code, Complete: whole}
		if provider == &integrations.R {
			req.PlotSource = sciencePlotLocation(p, d, snapshot.LineOf(from)+1)
		}
		a.sendScience(p, req)
	}
	a.requireProjectTrust(p, func() {
		if !valid() {
			return
		}
		if provider != p.science.active() {
			a.changeScienceIf(p, provider, valid, run)
		} else {
			run()
		}
	})
}

const scienceTranscriptBytes = 1 << 20

// Keep the same byte budget even for a single pasted script much larger
// than the transcript. Slice first, so a discarded prefix is never copied
// into a temporary concatenation on the window thread.
func scienceAppend(dst *string, text, omitted string) {
	if text == "" {
		return
	}
	previous, newline := *dst, ""
	if !strings.HasSuffix(text, "\n") {
		newline = "\n"
	}
	available := scienceTranscriptBytes - len(text) - len(newline)
	if len(previous) <= available {
		*dst = previous + text + newline
		return
	}
	if available < 0 {
		previous = ""
		text = scienceUTF8Tail(text, -available)
	} else {
		previous = scienceUTF8Tail(previous, len(previous)-available)
	}
	*dst = omitted + "\n" + previous + text + newline
}

func scienceUTF8Tail(value string, at int) string {
	for at < len(value) && !utf8.RuneStart(value[at]) {
		at++
	}
	return value[at:]
}

func (a *App) sendScience(p *project, req datasession.Request) {
	a.sendScienceTo(p, req, nil)
}

func (a *App) keepSASPanel(s *scienceState, req datasession.Request) bool {
	return req.Op == "execute" && s.active() == &integrations.SAS && a.settings.Science.KeepSASConsole
}

func (a *App) sendScienceTo(p *project, req datasession.Request, tab *scienceTableTab) {
	a.sendScienceSubmission(p, req, tab, nil)
}

func (a *App) sendScienceSubmission(p *project, req datasession.Request, tab *scienceTableTab, shiny *scienceShiny) {
	if p == nil || p != a.project || p.standalone || p.remote != nil || p.science.busy {
		return
	}
	if p.science.client.ArkDebugFailed() {
		a.notifyError(i18n.Shared(a.language(), "desktop.science.debug.session.cleanup"))
		return
	}
	// A queued grid callback must not resolve a same-named object in
	// another kernel after a console switch or a tab close.
	if tab != nil && p.science.tables.open[tab.member] != tab {
		return
	}
	if req.Op == "install" || req.Op == "update" {
		repos, err := a.settings.Science.Repositories()
		if err != nil {
			a.notifyError(i18n.Shared(a.language(), "desktop.science.install.invalidSource"))
			return
		}
		req.Repositories = repos
	}
	// Native selection, both confirmations and the transfer belong to one
	// R session. A queued catalog poll must not invalidate its pending image.
	if req.WorkspaceOperation() {
		if req.AgentCall != "" || p.science.workspaceFile == nil || !a.rWorkspaceHost(p) {
			return
		}
	} else if p.science.workspaceFile != nil {
		return
	}
	if (req.Op == "clearObjects" || req.Op == "removeObjects") && !a.canClearScienceObjects(p) {
		return
	}
	if req.Environment != "" || req.Op == "environment" || req.Op == "resolveObject" {
		if req.Environment == "" || p.science.active() != &integrations.R || p.science.client == nil || !p.trust.allowed() ||
			!slices.Contains(p.science.panels.objects.environments, req.Environment) ||
			req.Op != "environment" && req.Environment != p.science.panels.objects.environment {
			return
		}
	}
	// The agent contract keeps messages separate from command output.
	req.MergeConsole = p.science.active() == &integrations.R && req.AgentCall == ""
	if req.Op == "table" && p.science.active() == &integrations.R && (req.ScrollRows || req.AgentCall != "") {
		req.StableOnly = true
	}
	if len(req.Code) > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	generation := p.science.rGeneration
	a.requireProjectTrust(p, func() {
		if p != a.project || p.science.rGeneration != generation || p.science.busy || !p.trust.allowed() ||
			req.WorkspaceOperation() != (p.science.workspaceFile != nil) ||
			tab != nil && p.science.tables.open[tab.member] != tab {
			return
		}
		if req.Op == "install" || req.Op == "update" {
			if repos, err := a.settings.Science.Repositories(); err != nil || !slices.Equal(repos, req.Repositories) {
				a.notifyError(i18n.Shared(a.language(), "desktop.science.install.changed"))
				return
			}
		}
		s := &p.science
		firstRun := s.client == nil && s.active() == &integrations.R && req.Op == "execute"
		if s.client == nil {
			s.provider = s.active()
			if s.provider == &integrations.R {
				s.launcher = a.rSessionLauncher(s)
				p.scienceLayout.rStartAttempted = true
				s.client = datasession.NewWithArk(p.ctx, p.root, s.launcher, a.scienceArkResolver(p))
				a.watchRSessionExit(p, s.client)
			} else {
				s.launcher = a.scienceLauncher(s.provider)
				s.client = datasession.NewWithExecutable(p.ctx, s.provider, p.root, s.launcher)
			}
		}
		client := s.client
		rerun := s.debugRerun
		s.busy = true
		s.interruptSerial++
		var live *scienceRExecution
		if req.Op == "table" || req.Op == "refreshTable" {
			s.interrupt = tab.prepareGridRead(client, &req)
		} else {
			s.interrupt = client.PrepareInterrupt(&req)
			if req.Op == "objectFind" && req.FindToken != 0 && s.panels.objects.findToken == req.FindToken {
				s.panels.objects.findInterrupt = s.interrupt
				// Typing starts a read after the toolbar was drawn. Show its stop
				// action immediately, even if no more input events arrive.
				a.invalidator.Invalidate()
			}
			if s.interrupt != nil && req.MergeConsole && !req.Silent {
				live = &scienceRExecution{shiny: shiny}
			}
		}
		s.live = live
		if req.Op == "resolveObject" {
			// A package promise may change globals even if forcing it fails.
			s.tables.markStale()
		}
		if req.Op == "execute" {
			if s.active() != &integrations.SAS || !s.sasTaskView.validating(req) {
				s.tables.markStale()
			}
			if s.active() == &integrations.SAS {
				// Wrapping arbitrary selections in ODS statements can corrupt
				// DATALINES and unfinished macros. Only opt in for complete submissions.
				req.HTML = s.sasResults.htmlEnabled && req.Complete
			}
			s.panels.remember(req.Code)
			if !firstRun {
				a.echoScienceCode(p, req.Code, i18n.Shared(a.language(), "desktop.science.truncated"))
			}
		}
		if req.FlowStep == "" && !req.Silent && !a.keepSASPanel(s, req) && (req.Op == "execute" || req.Op == "inspect" || strings.HasPrefix(req.Op, "renv")) {
			a.openToolWindow(itemScience)
			s.panels.console.view.ScrollToEnd()
		}
		// Cancelling an RPC closes the entire session. Interrupting an R
		// calculation instead leaves this reader waiting for its final frame.
		source := captureSciencePlotSource(p, req.PlotSource)
		// Capture the owning kernel's pages on the UI thread. The console can
		// be parked while the request is in flight, or an editor closed.
		var retained *[]string
		if s.active() == &integrations.R {
			ids := s.tables.livePreviewIDs()
			retained = &ids
		}
		a.background(p, 0, func(ctx context.Context) func(*App) {
			req.PlotSource = source.confirm()
			var onStart func(string)
			if firstRun {
				onStart = func(banner string) {
					a.post(func(a *App) {
						if a.project != p {
							return
						}
						if p.science.client != client {
							p.science.appendParkedBanner(client, banner, req.Code, i18n.Shared(a.language(), "desktop.science.truncated"))
							return
						}
						// A running command owns Ark's shell. Attach the LSP
						// after its reply, even if the greeting arrives early.
						omitted := i18n.Shared(a.language(), "desktop.science.truncated")
						scienceAppend(&p.science.console, banner, omitted)
						p.science.noteRSessionVersion()
						a.echoScienceCode(p, req.Code, omitted)
						p.science.panels.console.view.ScrollToEnd()
					})
				}
			}
			wire := req
			wire.LivePreviewIDs = retained
			reply, err := a.runScienceRequest(ctx, p, client, wire, onStart, live)
			return func(a *App) {
				a.deliverScienceResult(p, client, req, reply, err, tab)
				if rerun != nil {
					a.finishDebugRerun(p, rerun, req, reply, err)
				}
			}
		})
	})
}

func (a *App) receiveScience(p *project, req datasession.Request, r datasession.Response, err error) {
	a.receiveScienceFor(p, req, r, err, nil)
}

// A package binding and its pinned preview must agree with the requested
// environment, even when their session is no longer visible.
func scienceEnvironmentReply(lang i18n.Language, req datasession.Request, r datasession.Response) datasession.Response {
	if r.OK && req.Environment != "" && (req.Environment != r.Environment ||
		req.Op == "table" && (r.Table == nil || r.Table.PreviewID == "") ||
		req.Op == "environment" && r.EnvironmentObjects == nil) {
		return datasession.Response{Error: i18n.Shared(lang, "desktop.science.objects.environmentMismatch")}
	}
	return r
}

func (a *App) receiveScienceFor(p *project, req datasession.Request, r datasession.Response, err error, tab *scienceTableTab) {
	defer func() { a.scienceAgentFinished(p, req, r, err) }()
	defer a.sasFlowFinished(p, req, r, err)
	s, lang := &p.science, a.language()
	if s.live != nil {
		r.Output = s.live.finish(r.Output, err != nil || r.Interrupted || !r.OK)
		s.dropRInput()
		s.live = nil
	}
	s.busy = false
	if err != nil || req.WorkspaceOperation() && (!r.OK || req.Op != "workspacePreview" || r.Workspace == nil) {
		a.cancelRWorkspace(p)
	}
	if !r.AllowAutoRefresh {
		// Even a rejected read would fire an R top-level task callback.
		s.tables.cancelGridRefresh()
	} else if gridRefreshTrigger(req) && err == nil && r.OK && !r.Interrupted && s.active() == &integrations.R {
		defer a.armGridRefresh(p, s.client, s.rGeneration)
	}
	if server := s.arkRestart; server != nil {
		s.arkRestart = nil
		if err == nil && a.isCurrentPluginServer(scienceArkID, server) && p.trust.allowed() {
			a.restartLSPServer(server)
		}
	}
	if err == nil {
		r = scienceEnvironmentReply(lang, req, r)
		// A background job can be the first request and return before any
		// console output is appended. Its Ark handshake still identifies R.
		if s.active() == &integrations.R {
			s.noteRSessionVersion()
		}
	}
	s.noteConsoleReply(req, r, err)
	s.panels.objects.finishFindInterrupt(&req)
	s.interrupt, s.interrupting = nil, false
	if (req.Op == "table" || req.Op == "refreshTable") && a.finishGridRead(p, tab, req.TakeInterrupt(), r.Interrupted && err == nil) {
		return
	}
	if req.BuildToken != 0 {
		a.receiveScienceBuildSession(p, req, &r, err)
	}
	if a.receiveScienceImport(p, req, r, err) {
		return
	}
	if req.ChunkToken != 0 && err != nil {
		a.receiveScienceRChunk(p, req, r, err)
	}
	if req.Op == "queryCode" && err == nil {
		// The expression is copied as text. It must not publish a page or run.
		a.receiveScienceQueryCode(p, tab, req, r)
		return
	}
	if isScienceJobRequest(req) && err == nil {
		// Progress, rerun, a chosen-name copy, and a background start stay on
		// this record. They must not publish a page, replace the object list,
		// or run a script in this session.
		a.receiveScienceJob(p, req, r)
		return
	}
	if req.Op == "objectFind" && err == nil {
		// A match past the loaded page stays on this tree. It must not publish
		// a table, replace the object list, or run code.
		a.receiveScienceObjectFind(p, req, r)
		return
	}
	if req.Op == "columnProfile" && err == nil {
		// A full-column summary stays on this grid. It must not publish a
		// page, replace the object list, or run submitted code.
		a.receiveScienceColumnProfile(p, tab, req, r)
		return
	}
	if req.Op == "columnRange" && err == nil {
		// The column's endpoints stay on this grid. The reply must not
		// publish a page, replace the object list, or run submitted code.
		a.receiveScienceColumnRange(p, tab, req, r)
		return
	}
	if req.Op == "tableDrill" && err == nil {
		// Nested reads stay inside their originating table and never replace View().
		a.receiveGridDrill(p, tab, req, r)
		return
	}
	if req.Op == "duplicateGroups" && err == nil {
		// Whole-table groups stay on this grid. The reply must not publish a
		// page, replace the object list, or run submitted code.
		a.receiveScienceDuplicateGroups(p, tab, req, r)
		return
	}
	if err == nil && r.ConsoleIndex != nil && s.active() == &integrations.R {
		s.consoleIndex.Update(r.ConsoleIndex)
		s.panels.suggestions.close()
	}
	if req.Op == "columnValues" && err == nil {
		a.receiveScienceValues(p, tab, req, r)
		return
	}
	if req.CatalogToken != 0 && err == nil {
		if tab != nil && s.tables.open[tab.member] == tab {
			tab.receiveCatalog(req, r)
		}
		return
	}
	if req.Op == "table" && err == nil && r.OK {
		switch {
		case s.active() == &integrations.SAS && (len(req.Filters) > 0 || len(req.SortKeys) > 0) && (r.Table == nil || r.Table.QueryVersion != 1):
			// Older external SAS bridges silently ignore unsupported fields.
			// Do not present or export those rows as filtered results.
			r.OK, r.Error = false, i18n.Shared(lang, "desktop.science.grid.oldBridge")
		case req.AgentCall != "" && !validScienceAgentPage(req, r.Table):
			r.OK, r.Error = false, i18n.Shared(lang, "desktop.scienceAgent.tableMismatch")
		}
	}
	if req.Op == "refreshTable" && err == nil {
		a.receiveGridRefresh(p, tab, req, r)
		return
	}
	if req.ProfileToken != 0 && err == nil {
		// A column summary is not a new page. Leave paging, export and the
		// accepted window alone, including when this reply is too late.
		if tab != nil && s.tables.open[tab.member] == tab {
			if reason := tab.receiveProfile(req, r); reason != nil {
				a.operationFailed("grid_profile", reason)
			}
		}
		return
	}
	if err == nil && req.ScrollRows {
		if tab != nil && s.tables.open[tab.member] == tab {
			tab.receiveScrollRows(req, r)
		}
		return
	}
	if err == nil {
		s.tables.noteReply(req, tab, r)
	}
	if req.Op == "table" && !r.OK {
		// An incomplete reply cannot make a stale page current.
		r.Table = nil
	}
	objects := &s.panels.objects
	previousEnvironment := objects.environment
	objects.receive(req, r, err)
	if previousEnvironment != objects.environment {
		s.panels.tablesOnly = false
	}
	if err == nil && r.OK {
		switch req.Op {
		case "clearObjects":
			s.tables.markStale()
		case "removeObjects":
			s.tables.markRemovedObjects(req.Names)
		}
	}
	omitted := i18n.Shared(lang, "desktop.science.truncated")
	scienceAppend(&s.console, r.Output, omitted)
	if err == nil && r.Interrupted {
		r.Error = i18n.Shared(lang, "desktop.science.interrupted")
	}
	scienceAppend(&s.log, r.Log, omitted)
	scienceAppend(&s.log, r.Diagnostics, omitted)
	if s.active() == &integrations.R {
		// Merged responses already include messages in Output. Remaining
		// streams are adapter diagnostics or separate agent responses.
		scienceAppend(&s.console, r.Log, omitted)
		scienceAppend(&s.console, r.Diagnostics, omitted)
	} else if r.Log != "" || r.Diagnostics != "" {
		s.panels.log.view.ScrollToEnd()
	}
	if err != nil {
		a.operationFailed("data_session", err)
		provider := s.active()
		a.releaseScienceArk(p, true)
		a.stopScienceClient(s.client)
		s.client = nil
		s.rStarted = false
		a.closeScienceTables(p)
		s.objects, s.packages = nil, nil
		s.panels.discardPackageUpdates()
		s.jobs = scienceJobs{}
		s.consoleIndex = integrations.ConsoleIndex{}
		s.panels.suggestions.close()
		s.scienceViewers.close()
		s.libraries, s.schema, s.schemaName = nil, nil, ""
		s.sasLibraryView = sasLibraryView{}
		s.sasResults.clearHTML()
		r.Error = scienceSessionError(lang, provider, s.launcher, r, err)
		if provider == &integrations.R {
			rec := s.activeRRecord()
			rec.failure, rec.arkDirectory, rec.version = r.Error, "", ""
			rec.dependency = r.JSONLiteTarget
			s.arkClient = nil
		}
	}
	if req.WorkspaceOperation() && err == nil && !r.OK {
		if message := rWorkspaceError(lang, r.ErrorCode); message != "" {
			r.Error = message
		}
	}
	if r.Error != "" {
		scienceAppend(&s.console, "! "+r.Error, omitted)
		scienceAppend(&s.log, r.Error, omitted)
		if req.FlowStep == "" && !req.Silent {
			if a.keepSASPanel(s, req) {
				a.notifyError(r.Error)
			} else {
				a.openToolWindow(itemScience)
			}
		}
	}
	validating := s.active() == &integrations.SAS && s.sasTaskView.validating(req)
	if s.active() == &integrations.SAS && req.Op == "execute" {
		s.sasTaskView.receiveValidation(req, r, err)
		s.sasResults.record(req, r)
		if req.FlowStep == "" && !req.Silent && !a.settings.Science.KeepSASConsole {
			if r.OK && err == nil {
				a.selectScienceTool(p, itemScienceViewer)
			} else {
				a.openToolWindow(itemScienceLog)
			}
		}
	}
	if err != nil {
		return
	}
	if r.Libraries != nil {
		s.libraries = r.Libraries
	}
	if req.Op == "schema" && r.OK {
		s.schemaName, s.schema = req.Name, r.Schema
	} else if req.Op == "execute" && !validating || (req.Op == "objects" || req.Op == "workspaceApply") && r.OK {
		s.schemaName, s.schema = "", nil
	}
	if r.Objects != nil {
		s.objects = r.Objects
	}
	s.panels.updates.receivePackages(&s.packages, &r)
	if req.PackageToken != 0 {
		a.receiveSciencePackageUpdates(p, req, r)
	}
	s.updatePlotVectors(&r)
	// Pin a debug View before the package refresh acknowledges live IDs.
	if req.AfterDebug {
		a.receiveDebugViews(p, nil, req, &r)
	}
	// The next report block or package-environment refresh can be sent
	// synchronously below. It must already acknowledge this View() result.
	tableShown := false
	if !req.Silent && r.Table != nil && (req.ChunkToken == 0 || r.OK && !r.Interrupted) {
		tableShown = a.showScienceReplyTable(p, tab, r.Table, req)
	}
	if req.ChunkToken != 0 {
		// Even a lookup can start Ark. Commit its welcome, warnings and
		// completion index before dispatching code into that same session.
		a.receiveScienceRChunk(p, req, r, nil)
		// The chunk owner publishes HTML only after validating the source.
		r.Widget, r.PreviousWidgets = "", nil
		if req.Op != "execute" {
			return
		}
	}
	// Code can detach and reattach a different environment with the same
	// name. Refresh that tree without replacing the global catalog or taking focus.
	refreshPackage := req.Op == "execute" || req.Op == "load" || req.Op == "loadAll" ||
		req.Op == "objects" && req.Silent && r.OK
	if name := objects.environment; name != "" && !s.busy && req.NotebookToken == 0 && refreshPackage {
		objects.switchEnvironment(name, nil)
		a.sendScience(p, datasession.Request{Op: "environment", Environment: name, Silent: true})
	}
	if req.WorkspaceOperation() && err == nil {
		a.receiveRWorkspace(p, req, r)
	}
	if req.Silent {
		if req.AfterDebug {
			s.receiveDebugPlots(lang, &s.console, &r)
		}
		return
	}
	if len(r.Plots) > 0 {
		s.addPlots(r.Plots, req.PlotSource)
	}
	if r.Widget != "" {
		if s.active().Widgets {
			s.recordWidgets(r.PreviousWidgets, r.Widget, true)
		} else {
			a.setScienceWidget(p, r.Widget)
		}
	}
	hasHelp := r.OK && (r.Document != nil || r.Help != "" || req.Op == "search" || req.Op == "help")
	if hasHelp {
		s.receiveHelp(req, r)
	}
	if r.Table != nil && !tableShown {
		// Keep the agent response accurate if the open-tab limit was hit.
		if req.AgentCall != "" && req.Op == "table" {
			r.OK, r.Error = false, i18n.Shared(lang, "desktop.science.tableLimit")
		}
		return
	}
	if !r.OK || req.FlowStep != "" {
		return
	}
	switch {
	case r.Table != nil:
		// The active editor tab owns the table.
	case r.Widget != "" && s.active().Widgets:
		// SAS reports follow the per-submission routing above.
		a.selectScienceTool(p, itemScienceViewer)
	case hasHelp:
		a.selectScienceTool(p, itemScienceHelp)
	case len(r.Plots) > 0:
		a.selectScienceTool(p, itemSciencePlots)
	case req.NotebookToken == 0 && p.scienceProfile() == s.active() && s.active().Packages && a.chrome.isOpen(catalogIndex[itemSciencePackages]) && s.packages == nil && req.Op != "packages":
		a.sendScience(p, datasession.Request{Op: "packages"})
	}
}

func scienceSessionError(lang i18n.Language, provider *integrations.Provider, launcher string, r datasession.Response, err error) string {
	if errors.Is(err, errScienceRExited) {
		return i18n.Shared(lang, "desktop.science.stopped")
	}
	reason := i18n.SharedFormat(lang, "desktop.science.failed", map[string]string{"reason": err.Error()})
	if provider == &integrations.R && r.ErrorCode == "missingJSONLite" {
		reason = i18n.Shared(lang, "desktop.science.arkJsonlite")
		if r.JSONLiteTarget != nil {
			reason = i18n.Shared(lang, "desktop.science.setup.help")
		}
	} else if errors.Is(err, errScienceArkUnavailable) {
		reason = i18n.Shared(lang, "desktop.science.arkSessionUnavailable")
	} else if errors.Is(err, datasession.ErrUnavailable) {
		if launcher != "" {
			reason = i18n.SharedFormat(lang, "desktop.science.configuredUnavailable", map[string]string{"program": launcher})
		} else if runtime.GOOS == "darwin" && provider == &integrations.R && provider.Executable == "Rscript" {
			reason = i18n.Shared(lang, "desktop.science.rUnavailableMac")
		} else {
			reason = i18n.SharedFormat(lang, "desktop.science.unavailable", map[string]string{"program": provider.Executable})
		}
	}
	return reason
}

func (a *App) chooseScienceProject() {
	lang := a.language()
	options := app.OpenFileOptions{Title: i18n.Shared(lang, "desktop.science.descriptor"), Filters: []app.FileFilter{{Name: i18n.Shared(lang, "desktop.science.descriptorFile"), Pattern: "*.Rproj;*.rproj"}}}
	a.background(nil, 0, func(context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		var dir string
		if err == nil && len(paths) > 0 {
			var path string
			path, err = filepath.EvalSymlinks(paths[0])
			if err == nil {
				dir, _ = integrations.ProjectFolder(path)
			}
		}
		return func(a *App) {
			if errors.Is(err, app.ErrCanceled) {
				return
			}
			if err != nil {
				a.operationFailed("science_project", err)
				a.notifyError(a.text.Errors.OpenFailed(err.Error()))
				return
			}
			if dir != "" {
				a.openProject(dir)
			}
		}
	})
}
