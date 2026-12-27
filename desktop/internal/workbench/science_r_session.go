package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
)

// Two same-version consoles plus one other installation, with room for one
// more before the project has to close one. Each parked console keeps its
// own process, draft, history, objects and completion index.
const rSessionLimit = 4

var errScienceRExited = errors.New("R kernel exited")

// rSessionRecord is one R console in the project. The shown record has no
// away value; its process and transcript live on scienceState.
type rSessionRecord struct {
	id, name, launcher, version, failure string
	dependency                           *datasession.JSONLiteTarget
	// arkDirectory is the Ark transport this console published. The editor
	// language service attaches to the active console and leaves every other
	// console its own completion index.
	arkDirectory string
	away         *rSessionAway
	document     *rDocumentSession
	// A notebook count follows the actual kernel across console switches.
	notebookClient *datasession.Client
	notebookCount  int
}

// rSessionAway is a console that is still running but not shown.
type rSessionAway struct {
	client             *datasession.Client
	rStarted           bool
	busy               bool
	interrupt          *datasession.Interrupt
	interrupting       bool
	live               *scienceRExecution
	inputSequence      int
	console, log, help string
	objects            []datasession.Object
	consoleIndex       integrations.ConsoleIndex
	packages           []datasession.Package
	history            []string
	depth              int
	draft              string
	draftCaret         int
	prompt             string
	selStart, selEnd   int
	topic              string
	historyQuery       string
	docs               scienceHelpBrowser
	catalog            scienceObjectCatalog
	tablesOnly         bool
	packageQuery       string
	packageUpdates     sciencePackageUpdates
	recent             *scienceTableTab
	openTables         map[string]*scienceTableTab
	selectedTable      *scienceTableTab
	viewers            scienceViewers
	jobs               scienceJobs
	// recall is the failed command offered on this console. It is not the
	// session-start failure string on the record.
	recall *scienceConsoleFailure
}

func cloneConsoleFailure(failure *scienceConsoleFailure) *scienceConsoleFailure {
	if failure == nil {
		return nil
	}
	copy := *failure
	return &copy
}

func rSessionLastLine(console string) string {
	trimmed := strings.TrimSpace(console)
	return truncateDisplayText(strings.TrimSpace(trimmed[strings.LastIndexByte(trimmed, '\n')+1:]), 80)
}

func (s *scienceState) activeRRecord() *rSessionRecord {
	if s.rActive >= 0 && s.rActive < len(s.rSessions) {
		return &s.rSessions[s.rActive]
	}
	return &s.rSingle
}

// A named session snapshots its launch choice, including an empty string
// meaning Ark discovery. Editing application preferences must not retarget it.
func (a *App) rSessionLauncher(s *scienceState) string {
	rec := s.activeRRecord()
	if rec.id == "" {
		rec.launcher = a.scienceLauncher(&integrations.R)
	}
	rec.failure, rec.version, rec.arkDirectory = "", "", ""
	rec.dependency = nil
	return rec.launcher
}

func (rec *rSessionRecord) noteVersion(client *datasession.Client) {
	if client != nil {
		if _, version := client.ArkInstallation(); version != "" {
			rec.version = version
		}
	}
}

func (s *scienceState) noteActiveArkDirectory() {
	if s.client == nil || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return
	}
	if dir := s.client.ArkDirectory(); dir != "" {
		s.rSessions[s.rActive].arkDirectory = dir
	}
}

func (s *scienceState) noteRSessionVersion() {
	s.activeRRecord().noteVersion(s.client)
}

func (s *scienceState) parkedByClient(client *datasession.Client) *rSessionRecord {
	if client == nil {
		return nil
	}
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away != nil && away.client == client {
			return &s.rSessions[i]
		}
	}
	return nil
}

func (s *scienceState) parkedExecution(live *scienceRExecution) *rSessionAway {
	if live == nil {
		return nil
	}
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away != nil && away.live == live && away.busy {
			return away
		}
	}
	return nil
}

func (s *scienceState) appendParkedBanner(client *datasession.Client, banner, code, omitted string) {
	rec := s.parkedByClient(client)
	if rec == nil || rec.away == nil {
		return
	}
	scienceAppend(&rec.away.console, banner, omitted)
	rec.noteVersion(client)
	scienceAppendEcho(&rec.away.console, code, omitted)
}

func rSessionPrompt(v *sciencePanels) (prompt string, selStart, selEnd int) {
	editor := v.prompt.GetEditor()
	if editor == nil {
		return v.prompt.Text(), 0, 0
	}
	sel := editor.Selection()
	return editor.String(), sel.Start, sel.End
}

func (a *App) parkActiveRSession(p *project) {
	s := &p.science
	if len(s.rSessions) == 0 || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return
	}
	rec := &s.rSessions[s.rActive]
	if rec.away != nil {
		return
	}
	a.cancelHistoryFile(p)
	s.noteActiveArkDirectory()
	s.noteRSessionVersion()
	s.live.closeShinyPage()
	s.render.stop()
	s.render = nil
	// Keep only paths and the user's selection while away. A pending decoder
	// or HTML preview belongs to the painted view and must not bind to its
	// replacement. Already opened browser tabs keep their bounded sites.
	s.plotLoading = nil
	s.gallery = sciencePlotGallery{}
	s.selectPlot(s.plotIndex)
	s.replaceWidget("")
	for path, site := range s.widgetBrowsers {
		if site.url == "" {
			s.closeWidgetBrowser(path)
		}
	}
	v := &s.panels
	prompt, selStart, selEnd := rSessionPrompt(v)
	s.tables.pauseRefreshes()
	rec.away = &rSessionAway{
		client: s.client, rStarted: s.rStarted, busy: s.busy,
		interrupt: s.interrupt, interrupting: s.interrupting, live: s.live,
		inputSequence: s.inputSequence, console: s.console, log: s.log, help: s.help,
		objects: s.objects, consoleIndex: s.consoleIndex, packages: s.packages,
		docs: v.docs, catalog: v.objects, tablesOnly: v.tablesOnly, packageQuery: v.packages.query,
		packageUpdates: v.updates,
		openTables:     s.tables.open, selectedTable: p.selectedScienceTable(p.docs.group),
		viewers: s.scienceViewers, jobs: s.jobs, recent: s.tables.recent,
		history: v.history, depth: v.depth, draft: v.draft, draftCaret: v.draftCaret,
		prompt: prompt, selStart: selStart, selEnd: selEnd, topic: v.topic, historyQuery: v.historyPane.query,
		recall: cloneConsoleFailure(v.console.failure),
	}
	rec.launcher = s.launcher
}

func (s *scienceState) clearShownRSession() {
	s.restoreRSession(&rSessionAway{})
}

func (s *scienceState) restoreRSession(away *rSessionAway) {
	s.client = away.client
	s.rStarted = away.rStarted
	s.busy = away.busy
	s.interrupt = away.interrupt
	s.interrupting = away.interrupting
	s.live = away.live
	s.inputSequence = away.inputSequence
	s.console, s.log, s.help = away.console, away.log, away.help
	s.objects = away.objects
	s.consoleIndex = away.consoleIndex
	s.packages = away.packages
	s.tables.open = away.openTables
	s.jobs, s.tables.recent, s.scienceViewers = away.jobs, away.recent, away.viewers
	if len(s.widgetPaths) > 0 {
		s.selectWidget(s.widgetIndex)
	}
	s.arkRestart = nil
	v := &s.panels
	v.history = away.history
	v.docs, v.objects, v.tablesOnly = away.docs, away.catalog, away.tablesOnly
	v.objects.filterOpen, v.environmentMenu = false, false
	v.packages = scienceCatalog[datasession.Package]{query: away.packageQuery}
	v.updates = away.packageUpdates
	v.installer.installed = nil
	v.depth = away.depth
	v.draft = away.draft
	v.draftCaret = away.draftCaret
	v.topic = away.topic
	v.historyPane = scienceHistoryPane{query: away.historyQuery}
	v.console.failure = cloneConsoleFailure(away.recall)
}

func (a *App) presentShownRSession(p *project, prompt string, selStart, selEnd int) {
	s := &p.science
	v := &s.panels
	p.cancelDebugRerun()
	s.rGeneration++
	a.cancelScienceAgentCall(p)
	v.suggestions.close()
	v.search = scienceConsoleSearch{}
	v.console.find.dispose()
	v.console.find.query.Wipe()
	v.console.code = nil
	v.console.view.Selection.Clear()
	v.help = scienceTranscript{}
	v.log = scienceTranscript{}
	if editor := v.prompt.GetEditor(); editor != nil && !editor.CompositionActive() {
		// Drop the undo stack so a later undo cannot pull the other session's draft back.
		editor.ReplaceRange(text.Range{End: editor.RuneCount()}, prompt)
		editor.ClearHistory()
		v.prompt.Select(selStart, selEnd)
	} else if v.prompt.GetEditor() == nil {
		v.prompt.SetText(prompt)
		v.prompt.Select(selStart, selEnd)
	}
	// sync drops a recall bar only when the transcript becomes empty. A session
	// that already has output would otherwise keep the previous session's command.
	recall := v.console.failure
	v.console.sync(s.displayConsole(), "")
	v.console.failure = recall
	v.objects.dirty = true
}

func (a *App) activateRSession(p *project, index int) {
	s := &p.science
	if index < 0 || index >= len(s.rSessions) {
		return
	}
	rec := &s.rSessions[index]
	var selected *scienceTableTab
	prompt, selStart, selEnd := "", 0, 0
	if rec.away == nil {
		s.clearShownRSession()
		s.launcher = rec.launcher
	} else {
		prompt, selStart, selEnd = rec.away.prompt, rec.away.selStart, rec.away.selEnd
		selected = rec.away.selectedTable
		s.restoreRSession(rec.away)
		rec.away = nil
		s.launcher = rec.launcher
	}
	s.rActive = index
	a.presentShownRSession(p, prompt, selStart, selEnd)
	a.resumeRSessionTables(p, selected)
	a.followActiveEditorArk(p)
}

func (a *App) adoptPrimaryRSession(p *project) {
	s := &p.science
	if s.rStarted && s.client != nil && s.arkClient == nil {
		s.arkClient = s.client
	}
	rec := s.rSingle
	if rec.id == "" {
		s.rSessionSeq = 1
		rec.id = "1"
		rec.name = i18n.SharedFormat(a.language(), "desktop.science.session.name", map[string]string{"index": rec.id})
		if s.client == nil && s.launcher == "" {
			s.launcher = a.scienceLauncher(&integrations.R)
		}
	}
	rec.launcher = s.launcher
	s.rSessions, s.rSingle = []rSessionRecord{rec}, rSessionRecord{}
	s.rActive = 0
}

func (s *scienceState) rSessionDialogOpen() bool {
	return s.setup != nil || s.workspaceFile != nil || s.imports != nil || s.plotDialog != nil || s.plotExport != nil ||
		s.panels.confirming || s.panels.pending.Op != "" || s.panels.historyPane.confirming || s.panels.historyPane.file != nil
}

func (a *App) rSessionSwitchBlocked(p *project) bool {
	s := &p.science
	if s.tableSwitchBlocked() {
		a.operationRejected("science_session", "table_operation")
		a.notify(i18n.Shared(a.language(), "desktop.science.session.tables"))
		return true
	}
	return a.rSessionActionBlocked(p)
}

func (a *App) rSessionActionBlocked(p *project) bool {
	s := &p.science
	if a.debugConsoleBlocked(p) || s.rSessionDialogOpen() || p.trust.asking {
		return true
	}
	editor := s.panels.prompt.GetEditor()
	if s.live != nil && s.live.input != nil {
		editor = s.live.input.field.GetEditor()
	}
	if editor == nil || !editor.CompositionActive() {
		return false
	}
	a.operationRejected("science_session", "composition")
	a.notify(i18n.Shared(a.language(), "desktop.science.session.composing"))
	return true
}

func (a *App) addScienceRSession(p *project, launcher string) bool {
	if p == nil || a.project != p || p.standalone || p.remote != nil || a.closingProject {
		return false
	}
	s := &p.science
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R {
		return false
	}
	if launcher != "" && (!filepath.IsAbs(launcher) || strings.ContainsAny(launcher, "\r\n\x00")) {
		a.operationRejected("science_session", "launcher")
		a.notify(i18n.Shared(a.language(), "desktop.science.session.launcher"))
		return false
	}
	if a.rSessionSwitchBlocked(p) {
		return false
	}
	if len(s.rSessions) == 0 {
		a.adoptPrimaryRSession(p)
	}
	if len(s.rSessions) >= rSessionLimit {
		a.operationRejected("science_session", "limit")
		a.notify(i18n.SharedFormat(a.language(), "desktop.science.session.limit", map[string]string{
			"limit": strconv.Itoa(rSessionLimit),
		}))
		return false
	}
	a.parkActiveRSession(p)
	s.rSessionSeq++
	s.rSessions = append(s.rSessions, rSessionRecord{
		id: strconv.Itoa(s.rSessionSeq),
		name: i18n.SharedFormat(a.language(), "desktop.science.session.name", map[string]string{
			"index": strconv.Itoa(s.rSessionSeq),
		}),
		launcher: launcher,
	})
	a.activateRSession(p, len(s.rSessions)-1)
	return true
}

func (a *App) switchScienceRSession(p *project, index int) bool {
	if p == nil || a.project != p || p.standalone || p.remote != nil || a.closingProject {
		return false
	}
	s := &p.science
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R || len(s.rSessions) < 2 {
		return false
	}
	if index < 0 || index >= len(s.rSessions) || index == s.rActive {
		return false
	}
	if a.rSessionSwitchBlocked(p) {
		return false
	}
	a.performed("science.session.switch", surfaceButton)
	a.parkActiveRSession(p)
	a.activateRSession(p, index)
	return true
}

// The chooser and a trust prompt can outlive the console that opened them.
// Do not leave an idle extra console behind on cancellation.
func (a *App) startScienceRSession(p *project, launcher string) {
	if p == nil || a.project != p || a.closingProject || p.trust.asking {
		return
	}
	generation := p.science.rGeneration
	a.requireProjectTrust(p, func() {
		if a.project == p && generation == p.science.rGeneration && p.trust.allowed() && a.addScienceRSession(p, launcher) {
			a.sendScience(p, datasession.Request{Op: "start"})
		}
	})
}

func (a *App) browseScienceRSession(p *project) {
	if p == nil || a.project != p || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.session.browse")
	options := app.OpenFileOptions{Title: title}
	if runtime.GOOS == "windows" {
		options.Filters = []app.FileFilter{{Name: title, Pattern: "*.exe"}}
	}
	generation := p.science.rGeneration
	a.performed("science.session.browse", surfaceButton)
	a.background(p, 0, func(context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		return func(a *App) {
			// log-exempt: 用户取消：关闭 Rscript 选择器不新建会话。
			if errors.Is(err, app.ErrCanceled) || a.project != p || generation != p.science.rGeneration {
				return
			}
			if err != nil {
				a.operationFailed("science_session_pick", err)
				a.notifyError(i18n.Shared(a.language(), "desktop.science.session.pickFailed"))
				return
			}
			if len(paths) == 0 || paths[0] == "" {
				return
			}
			a.startScienceRSession(p, paths[0])
		}
	})
}

func (a *App) rSessionChangeMessage(lang i18n.Language, s *scienceState, provider *integrations.Provider, restart bool) (string, bool) {
	if s.active() != &integrations.R {
		return "", false
	}
	rec := s.activeRRecord()
	if len(s.rSessions) < 2 {
		if rec.id == "" || provider != &integrations.R {
			return "", false
		}
		program := rec.program(lang, s.client)
		if restart {
			return i18n.SharedFormat(lang, "desktop.science.session.restartLast", map[string]string{"name": rec.name, "program": program}), true
		}
		return i18n.SharedFormat(lang, "desktop.science.session.stopLast", map[string]string{"name": rec.name, "program": program}), true
	}
	if provider != &integrations.R {
		msg := i18n.SharedFormat(lang, "desktop.science.session.confirmLeave", map[string]string{
			"name": provider.Name, "count": strconv.Itoa(len(s.rSessions)),
		})
		for _, other := range s.rSessions {
			if other.away != nil && other.away.prompt != "" {
				msg += "\n" + i18n.Shared(lang, "desktop.science.session.lostDrafts")
				break
			}
		}
		return msg, msg != ""
	}
	program := rec.program(lang, s.client)
	if restart {
		msg := i18n.SharedFormat(lang, "desktop.science.session.confirmRestart", map[string]string{"name": rec.name, "program": program})
		msg += "\n" + i18n.Shared(lang, "desktop.science.session.restartLoss")
		return msg, msg != ""
	}
	msg := i18n.SharedFormat(lang, "desktop.science.session.confirmStop", map[string]string{"name": rec.name, "program": program})
	return msg, msg != ""
}

func (a *App) stopParkedRSessions(p *project) {
	if p == nil {
		return
	}
	s := &p.science
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away == nil {
			continue
		}
		a.closeParkedTables(p, away)
		away.viewers.close()
		away.dropInput()
		if away.client == nil || away.client == s.client {
			continue
		}
		client := away.client
		away.client = nil
		s.rSessions[i].arkDirectory = ""
		if s.arkClient == client {
			s.arkClient = nil
		}
		a.stopScienceClient(client)
	}
}

func (a *App) stopActiveRSession(p *project) {
	a.cancelRWorkspace(p)
	a.cancelHistoryFile(p)
	s := &p.science
	client := s.client
	if client != nil && s.arkClient == client {
		a.releaseScienceArk(p, true)
		s.arkClient = nil
	}
	if client != nil {
		a.stopScienceClient(client)
		s.client = nil
	}
	s.dropRInput()
	s.scienceViewers.close()
	a.closeScienceTables(p)
	idx := s.rActive
	if idx >= 0 && idx < len(s.rSessions) {
		s.rSessions = slices.Delete(s.rSessions, idx, idx+1)
	}
	if len(s.rSessions) == 0 {
		a.closeScience(p)
		return
	}
	if idx >= len(s.rSessions) {
		idx = len(s.rSessions) - 1
	}
	a.activateRSession(p, idx)
	if len(s.rSessions) == 1 {
		s.rSingle = s.rSessions[0]
		s.rSessions = nil
		s.rActive = 0
	}
}

func (a *App) restartActiveRSession(p *project, after func()) {
	a.cancelRWorkspace(p)
	a.cancelHistoryFile(p)
	s := &p.science
	client := s.client
	if client != nil && s.arkClient == client {
		a.releaseScienceArk(p, true)
		s.arkClient = nil
	}
	if client != nil {
		a.stopScienceClient(client)
	}
	s.dropRInput()
	s.scienceViewers.close()
	a.closeScienceTables(p)
	rec := s.activeRRecord()
	rec.failure, rec.version, rec.arkDirectory = "", "", ""
	rec.dependency = nil
	if rec.document != nil && rec.document.id == 0 {
		// A retained console is reconnectable only for its original process.
		rec.document = nil
	}
	s.clearShownRSession()
	s.launcher = rec.launcher
	a.presentShownRSession(p, "", 0, 0)
	if after != nil {
		after()
	}
}

// An idle kernel can exit without a request to report the failure. Follow
// its lifetime across console switches. Explicit stops remove the client
// first, so a delayed notification cannot affect its replacement.
func (a *App) watchRSessionExit(p *project, client *datasession.Client) {
	context.AfterFunc(client.ArtifactContext(), func() {
		a.post(func(a *App) { a.rSessionExited(p, client) })
	})
}

func (a *App) rSessionExited(p *project, client *datasession.Client) {
	if a.project != p || a.closingProject || !p.trust.allowed() || p.ctx.Err() != nil {
		return
	}
	s := &p.science
	if s.client == client {
		if s.busy {
			return
		}
		if pending := p.scienceAgent.pending; pending != nil && pending.client == client {
			a.cancelScienceAgentCall(p)
		}
	} else if rec := s.parkedByClient(client); rec == nil || rec.away.busy {
		return
	}
	a.deliverScienceResult(p, client, datasession.Request{Silent: true}, datasession.Response{}, errScienceRExited, nil)
}

func (a *App) deliverScienceResult(p *project, client *datasession.Client, req datasession.Request, reply datasession.Response, err error, tab *scienceTableTab) {
	if a.project != p {
		return
	}
	// A Shiny launch can finish after switching away from its console.
	switch reply.ErrorCode {
	case "shinyNeedsArk":
		reply.Error = i18n.Shared(a.language(), "desktop.science.shiny.needsArk")
	case "shinyPrepareFailed":
		reply.Error = i18n.Shared(a.language(), "desktop.science.shiny.prepareFailed")
	}
	if req.NotebookToken != 0 {
		// Save the full reply, even if the console was cleared during the run.
		defer a.receiveNotebook(p, client, req, reply, err)
		// Only publish a live widget after the cell revision is accepted.
		reply.Widget, reply.PreviousWidgets = "", nil
	}
	// A final successful frame and an exit can race. In that case present
	// the result before retiring the now-idle kernel.
	if err == nil && p.science.active() == &integrations.R && client != nil && client.ArtifactContext().Err() != nil {
		defer a.rSessionExited(p, client)
	}
	if p.science.client != client {
		a.finishParkedRSession(p, client, req, reply, err, tab)
		return
	}
	if err == nil {
		a.scienceRStarted(p)
	}
	a.receiveScienceFor(p, req, reply, err, tab)
	if err == nil && p.science.active() == &integrations.R {
		p.science.activeRRecord().failure = ""
	}
	a.resumeScienceLanguage(p)
}

func (away *rSessionAway) dropInput() {
	if away.live != nil && away.live.input != nil {
		away.live.input.field.Wipe()
		away.live.input = nil
	}
}

func (a *App) finishParkedRSession(p *project, client *datasession.Client, req datasession.Request, reply datasession.Response, err error, target *scienceTableTab) {
	s := &p.science
	rec := s.parkedByClient(client)
	if rec == nil || rec.away == nil {
		return
	}
	away := rec.away
	lang := a.language()
	omitted := i18n.Shared(lang, "desktop.science.truncated")
	if away.live != nil {
		reply.Output = away.live.finish(reply.Output, err != nil || reply.Interrupted || !reply.OK)
		away.dropInput()
		away.live = nil
	}
	away.busy = false
	away.catalog.finishFindInterrupt(&req)
	away.interrupt = nil
	away.interrupting = false
	tables := scienceTables{open: away.openTables, recent: away.recent}
	if !reply.AllowAutoRefresh {
		tables.cancelGridRefresh()
	} else if gridRefreshTrigger(req) && err == nil && reply.OK && !reply.Interrupted && p.trust.allowed() {
		// Only activation assigns a current generation and schedules reads.
		defer tables.armRefreshes(client, 0, p.trust.revision)
	}
	if req.ChunkToken != 0 {
		// An already executed chunk still belongs to its document. A parked
		// lookup must never launch more code into the current console.
		defer func() { a.archiveScienceRChunk(p, client, req, reply, err) }()
	}
	if err == nil {
		rec.failure = ""
		away.rStarted = true
		// A targeted request can only be parked after its editor was closed.
		// Never revive it as another tab or replace the owning session's recent page.
		if target != nil {
			return
		}
		reply = scienceEnvironmentReply(lang, req, reply)
		rec.noteVersion(client)
		if isScienceJobRequest(req) {
			// A job status or import has its own object and stale-page rules.
			state := scienceState{jobs: away.jobs, objects: away.objects, tables: tables}
			a.applyScienceJob(&state, req, reply)
			away.jobs, away.objects = state.jobs, state.objects
			return
		}
		if req.Op == "objectFind" {
			if away.catalog.acceptObjectFind(req, reply) && !reply.OK && !reply.Interrupted && reply.Error != "" {
				a.operationFailed("science_object_find", errors.New(reply.Error))
				scienceAppend(&away.console, "! "+reply.Error, omitted)
			}
			return
		}
	}
	previousEnvironment := away.catalog.environment
	away.catalog.receive(req, reply, err)
	if previousEnvironment != away.catalog.environment {
		away.tablesOnly = false
	}
	if err == nil && reply.ConsoleIndex != nil {
		away.consoleIndex.Update(reply.ConsoleIndex)
	}
	if err == nil && reply.Objects != nil {
		away.objects = reply.Objects
	}
	if err == nil {
		away.packageUpdates.receivePackages(&away.packages, &reply)
	}
	scienceAppend(&away.console, reply.Output, omitted)
	scienceAppend(&away.log, reply.Log, omitted)
	scienceAppend(&away.log, reply.Diagnostics, omitted)
	scienceAppend(&away.console, reply.Log, omitted)
	scienceAppend(&away.console, reply.Diagnostics, omitted)
	if err == nil && reply.Interrupted {
		reply.Error = i18n.Shared(lang, "desktop.science.interrupted")
	}
	if err != nil {
		a.operationFailed("data_session", err)
		a.closeParkedTables(p, away)
		away.viewers.close()
		away.jobs = scienceJobs{}
		away.recent = nil
		away.rStarted = false
		away.objects = nil
		away.packages = nil
		away.packageUpdates = sciencePackageUpdates{}
		away.consoleIndex = integrations.ConsoleIndex{}
		stopped := away.client
		away.client = nil
		rec.arkDirectory = ""
		if stopped != nil && s.arkClient == stopped {
			was := s.rStarted
			s.arkClient = nil
			s.rStarted = true
			a.releaseScienceArk(p, true)
			s.rStarted = was
		}
		if stopped != nil {
			a.stopScienceClient(stopped)
		}
		reply.Error = scienceSessionError(lang, &integrations.R, rec.launcher, reply, err)
		rec.failure, rec.version = reply.Error, ""
		rec.dependency = reply.JSONLiteTarget
	} else {
		if reply.OK && (req.Op == "clearObjects" || req.Op == "workspaceApply" && reply.Workspace != nil && reply.Workspace.Count > 0) {
			tables.markStale()
		} else if reply.OK && req.Op == "removeObjects" {
			tables.markRemovedObjects(req.Names)
		}
		away.viewers.updatePlotVectors(&reply)
		if req.AfterDebug {
			away.viewers.receiveDebugPlots(lang, &away.console, &reply)
			a.receiveDebugViews(p, away, req, &reply)
		} else if !req.Silent {
			// View() or a new table can finish in the background. Retain it
			// for Reopen without activating an editor or reviving a closed grid.
			if page := reply.Table; page != nil && reply.OK && req.AgentCall == "" {
				if req.ChunkToken == 0 {
					s.acceptParkedTable(away, req, page)
				} else if !reply.Interrupted && a.reportTableSource(p, client, req) != nil {
					away.recent = s.tables.pendingTable(away.recent, page, req)
				}
			}
			away.viewers.addPlots(reply.Plots, req.PlotSource)
			if reply.Widget != "" && req.ChunkToken == 0 {
				away.viewers.recordWidgets(reply.PreviousWidgets, reply.Widget, true)
			}
			if reply.OK && (reply.Document != nil || reply.Help != "" || req.Op == "search" || req.Op == "help") {
				state := scienceState{panels: sciencePanels{docs: away.docs}}
				state.receiveHelp(req, reply)
				away.docs, away.topic, away.help = state.panels.docs, state.panels.topic, state.help
			}
		}
	}
	if reply.Error != "" {
		scienceAppend(&away.console, "! "+reply.Error, omitted)
		scienceAppend(&away.log, reply.Error, omitted)
		state := scienceState{provider: &integrations.R}
		state.noteConsoleReply(req, reply, err)
		if state.panels.console.failure != nil {
			away.recall = state.panels.console.failure
		}
	}
}
