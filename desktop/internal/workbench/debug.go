package workbench

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

const (
	// debugOutputLines bounds the adapter diagnostics the panel keeps.
	debugOutputLines = 200
	// debugMaxFrames bounds the call stack a panel row list can hold.
	debugMaxFrames = 200
	// debugOperationTimeout bounds one inspect or execute request when the
	// adapter never answers.
	debugOperationTimeout = 20 * time.Second
	// debugStopTimeout bounds the disconnect and process shutdown on Stop.
	debugStopTimeout = 10 * time.Second
)

// debugAdapter is one installed plugin's debug adapter declaration, reached over
// stdio, over the loopback TCP endpoint its process prints (tcpAnnounced), or
// through its plugin's language server (tcpLanguageServer).
type debugAdapter struct {
	PluginID    string
	Directory   string
	Version     string
	Manifest    json.RawMessage
	Declaration pluginservice.DebugAdapterDeclaration
}

// debugState is the Debug tool window's state for one project. The window shows
// one session at a time: debugSessionView is the view of that session, and
// sessions[current] owns it. A session keeps its own view while it is not shown.
type debugState struct {
	loaded          bool
	loading         bool
	adapters        []debugAdapter
	selectedAdapter int
	// adaptersStale is set when the plugins change while the adapters are read: that answer
	// may predate the change, so they are read again before anyone uses them.
	adaptersStale bool
	// afterLoad are the starts waiting for the installed adapters, run once they are read.
	afterLoad []func()
	// preparing is set while a build provider prepares a program for debugging.
	preparing bool
	// breakpoints maps an absolute source path to its breakpoints, sorted by line, and
	// breakpointEdit is the open editor of one of them (debug_breakpoints.go).
	breakpoints    map[string][]debugBreakpoint
	breakpointEdit debugBreakpointEdit
	// functionBreakpoints are the named method breakpoints of the session, and functionName the
	// text the user is typing for the next one.
	functionBreakpoints []core.DebugFunctionBreakpoint
	functionName        string
	// instructionBreakpoints are the machine-instruction breakpoints of the session, by address text.
	instructionBreakpoints []core.DebugInstructionBreakpoint
	// Only identities explicitly marked persistent survive into a fresh
	// session of the same adapter installation.
	savedDataBreakpoints map[debugDataOwner][]debugDataBreakpoint
	// Exception filter names and defaults belong to an adapter installation.
	savedExceptions map[debugExceptionOwner]debugExceptions
	// sessions are the live sessions of the project in start order; a child session
	// follows the parent that started it. current indexes the one the window shows.
	sessions   []*debugSession
	current    int
	generation uint64
	// The call stack list is shared by the sessions in this window.
	frameSession string
	// keymap caches one Core projection so painting does not cross the ABI per chord.
	keymap debugKeymapProjection
	// remote is the non-local attach the user has not yet confirmed.
	remote *debugRemotePrompt
	// pendingRemote is the start in flight, kept so a remote endpoint can be
	// confirmed and the same start repeated.
	pendingRemote *debugStart
	// muted keeps the breakpoints but sends the sessions none of them (debug_mute.go), and
	// rerun starts the shown session again the way it was first started; nil before a start
	// the window can repeat.
	muted bool
	rerun func()
	// debugSessionView is what the window shows for the current session.
	debugSessionView
}

// debugSessionView is what the Debug window shows for one session: its stop, stack,
// variables, output and the status of its own start.
type debugSessionView struct {
	state     string
	status    string
	failure   string
	rExitCode int64 // Explicit nonzero script exit, distinct from adapter failures.
	// output is the adapter's bounded stderr and console text, and outputCount the additions
	// to it, which tell the console new lines from a list that only dropped its oldest ones.
	output      []string
	outputCount int
	rOutputBase uint32 // R console row identities. Never key by potentially sensitive text.
	exception   *core.DebugExceptionInfo
	// The adapter can supply a condition on stopped even when it does not
	// support a separate exceptionInfo request.
	exceptionStop   *core.DebugEvent
	conditionDialog *debugRConditionDialog
	pauseStop       *core.DebugEvent
	frames          []core.DebugStackFrame
	// hideFiltered collapses the frames the session's stepping filters match into one
	// row per run; framesExpanded shows them again until the next stack arrives.
	hideFiltered   bool
	framesExpanded bool
	// Folding R calls with no project location is a per-session view
	// preference. The classification only belongs to the current stack.
	foldRExternal bool
	frameExternal []bool
	// frameRows is the call stack's rows of the last paint, kept to reuse its memory.
	frameRows []debugFrameRow
	// frameFiles qualifies ambiguous R source names once per stack.
	frameFiles map[string]string
	frameShort map[string]string
	// Keep the keyboard cursor and scroll position independent of the
	// inspected R frame while the user browses other calls.
	frameView debugFrameViewport
	// pausedThread is the thread the last stopped event named.
	pausedThread *int64
	// A pending continue or step belongs only to this stop and thread.
	queuedResume *debugResume
	resumeID     string
	// A refused R command leaves this stop usable. Keep its message
	// separate from session failures so a retry clears only that warning.
	resumeFailure string
	// The most recent unanswered Ark inspection at this stop. Keep the
	// recovery hint visible across tabs, even if no stack was returned.
	rTimeoutID string
	// This session's complete set, including identities valid for one run.
	dataBreakpoints []debugDataBreakpoint
	// threads is the adapter's thread list for the current stop and selectedThread the
	// one its stack shows; both are cleared when the debuggee continues.
	threads        []core.DebugThread
	selectedThread int64
	threadsFailure string
	// resumedThreads are the threads resumed alone while the session stays paused; their
	// stacks are gone until the next stop, which clears the set.
	resumedThreads map[int64]bool
	// watch holds the expressions the user added and their last values, and
	// memory the read-only bytes of the selected frame.
	watch  debugWatch
	memory debugMemory
	// capabilities is what the adapter negotiated; nil until its capabilities
	// event arrives, and a UI treats nil as unknown rather than unsupported.
	capabilities *core.DebugCapabilities
	// vars, exceptions and disassembly are the sections under the call stack.
	vars        debugVariables
	exceptions  debugExceptions
	disassembly debugDisassembly
	section     string
}

func (s *debugState) reset() { *s = debugState{} }

func (d *debugSessionView) clearStack() {
	d.frames, d.frameFiles, d.frameShort = nil, nil, nil
	d.frameView = debugFrameViewport{}
	d.frameExternal = nil
}

// clearStop drops references and displayed results as soon as the stop
// ends. A step can move directly to a new stop without a continued event.
func (d *debugSessionView) clearStop() {
	d.queuedResume = nil
	d.resumeID = ""
	d.resumeFailure = ""
	d.rTimeoutID = ""
	d.vars.cancelPending()
	d.vars.reset()
	d.disassembly.reset()
	d.memory.reset()
	d.clearStack()
	d.pausedThread = nil
	d.threads, d.selectedThread, d.threadsFailure, d.resumedThreads = nil, 0, "", nil
	d.exception, d.exceptionStop, d.pauseStop = nil, nil, nil
	d.conditionDialog = nil
	d.watch.valuesCleared()
}

func (d *debugSessionView) showingException() bool {
	stop := d.exceptionStop
	return stop != nil && (stop.ThreadID == nil || *stop.ThreadID == d.selectedThread)
}

// activeSession is the session the Debug window shows, or nil when none runs.
func (s *debugState) activeSession() *debugSession {
	if s.current < 0 || s.current >= len(s.sessions) {
		return nil
	}
	return s.sessions[s.current]
}

// hasSession reports whether the session is still one the project runs.
func (s *debugState) hasSession(session *debugSession) bool {
	return slices.Contains(s.sessions, session)
}

// addSession appends a started session and makes it the one the window shows. The
// session it replaces keeps the view it had.
func (s *debugState) addSession(session *debugSession) {
	if shown := s.activeSession(); shown != nil {
		s.conditionDialog = nil
		s.watch.leaveView()
		s.cancelQueuedResume()
		s.vars.discardSelectionRequests()
		s.vars.cancelSource()
		shown.view = s.debugSessionView
	}
	if session.adapter.isPackagedArk() {
		session.view.rOutputBase = scienceRowKeys(debugOutputLines)
	}
	session.view.dataBreakpoints = slices.Clone(s.savedDataBreakpoints[session.dataOwner()])
	s.sessions = append(s.sessions, session)
	s.current = len(s.sessions) - 1
	s.debugSessionView = session.view
}

// selectSession shows another live session and brings back the view it kept.
func (s *debugState) selectSession(index int) {
	if index == s.current || index < 0 || index >= len(s.sessions) {
		return
	}
	if shown := s.activeSession(); shown != nil {
		s.conditionDialog = nil
		s.watch.leaveView()
		s.cancelQueuedResume()
		s.vars.discardSelectionRequests()
		s.vars.cancelSource()
		shown.view = s.debugSessionView
	}
	s.current = index
	s.debugSessionView = s.sessions[index].view
}

// removeSession drops an ended session. When it was the one shown, the window moves to
// the next live session; with none left, the last view stays as it was after Stop.
func (s *debugState) removeSession(session *debugSession) {
	index := slices.Index(s.sessions, session)
	if index < 0 {
		return
	}
	shown := index == s.current
	session.pause.clear()
	// A stream may close without a final DAP terminated event.
	if len(s.sessions) == 1 {
		s.clearStop()
		s.dataBreakpoints = nil
	} else if shown {
		s.vars.cancelPending()
	} else {
		session.view.vars.cancelPending()
	}
	s.sessions = slices.Delete(s.sessions, index, index+1)
	switch {
	case len(s.sessions) == 0:
		s.current = 0
	case shown:
		if s.current >= len(s.sessions) {
			s.current = len(s.sessions) - 1
		}
		s.debugSessionView = s.sessions[s.current].view
	case s.current > index:
		s.current--
	}
}

// descendantsOf lists the live sessions that a session's adapter started, at any depth.
func (s *debugState) descendantsOf(session *debugSession) []*debugSession {
	var descendants []*debugSession
	for _, candidate := range s.sessions {
		for ancestor := candidate.parent; ancestor != nil; ancestor = ancestor.parent {
			if ancestor == session {
				descendants = append(descendants, candidate)
				break
			}
		}
	}
	return descendants
}

// bindSession makes session's view the one the state describes while one of its
// updates is applied, and returns the function that gives the shown session back. A
// session the window does not show keeps its events in its own view this way.
func (s *debugState) bindSession(session *debugSession) (restore func()) {
	shown := s.activeSession()
	if shown == nil || shown == session || !s.hasSession(session) {
		return func() {}
	}
	shownView := s.debugSessionView
	s.current = slices.Index(s.sessions, session)
	s.debugSessionView = session.view
	return func() {
		session.view = s.debugSessionView
		if index := slices.Index(s.sessions, shown); index >= 0 {
			s.current = index
			s.debugSessionView = shownView
			return
		}
		// The shown session ended inside this update, so the view of the update's
		// session stays as the window's last view.
		if index := slices.Index(s.sessions, session); index >= 0 {
			s.current = index
		} else {
			s.current = 0
		}
	}
}

// debugSession owns one adapter process and the matching Core session.
var debugSessionSequence atomic.Uint64

type debugSession struct {
	id            string
	adapterID     string
	project       *project
	scienceRoot   *scienceDebugRoot
	console       *scienceDebugConsole
	until         *debugRUntil // UI only, from launch through the first pause
	untilCanceled atomic.Bool  // startup worker checks before launch
	rerunConsole  bool         // UI only, after the console confirms detach
	bindings      debugBreakpointStatus
	pause         debugPause
	process       atomic.Pointer[buildprocess.Process]
	// transport is the write side of the adapter's byte stream: the adapter
	// process's stdin, or the TCP stream of a tcpLanguageServer or tcpAnnounced
	// adapter.
	// Closing it interrupts a blocked write, so Stop and shutdown use that.
	transportMu sync.Mutex
	transport   io.WriteCloser
	// writeTimeout bounds a stdio write against a stalled adapter.
	writeTimeout time.Duration
	// observing is set when a goroutine watches the stream or process end and
	// will close exitObserved.
	observing      atomic.Bool
	stateDirectory string
	ctx            context.Context
	startupDone    chan struct{}
	exitObserved   chan struct{}
	created        bool
	operationMu    sync.Mutex
	cleanupOnce    sync.Once
	// cleanupDone publishes native teardown completion independently of the UI
	// callback, so uninstall can wait before removing an adapter's package.
	cleanupDone chan struct{}
	cleanupErr  error
	writeMu     sync.Mutex
	cancel      context.CancelFunc
	// stopped is set when Stop or project close already took the session apart.
	stopped atomic.Bool
	// muted is the project's mute switch as this session should have it; written on the
	// window thread, read by the operations that tell Core (see debug_mute.go).
	muted atomic.Bool
	// Includes a pending data breakpoint lookup until its replacement is queued.
	breakpointWrites int
	// Last inspection sequence at removal, only while lookups can be
	// outstanding. Like breakpointWrites, owned by the window thread.
	removedDataIDs map[string]uint64
	// Each kind replaces its own set, independently of the others.
	exceptionRevision, functionRevision, instructionRevision, dataRevision atomic.Uint64
	// Each source has its own latest replacement, including an empty set.
	// The window publishes the snapshot and only its worker can remove it.
	pendingBreakpoints sync.Map // path -> *[]core.DebugSourceBreakpoint
	// An Ark source alias can make an otherwise valid point match a
	// different file. The worker publishes the affected paths for the UI.
	ambiguousSources sync.Map // breakpoint path -> conflicting sibling name
	// exitCode is the debuggee's exit code from the terminated event, when the
	// adapter reported one. ended, when set, receives it once the session is released.
	exitCode atomic.Pointer[int]
	ended    chan *int
	// stopRun reaps an attached process owned by Run after the adapter disconnects.
	stopRun func()
	// hosted is the lifecycle-driven stream of a tcpLanguageServer or
	// tcpAnnounced adapter; nil for a stdio adapter. It is also the session's
	// transport.
	hosted *debugTransport
	// drainOnStop marks a user stop: a live hosted session sends its disconnect
	// and lets Core's drain flush it instead of closing the stream at once.
	drainOnStop atomic.Bool
	failureMu   sync.Mutex
	failure     error
	// generation matches debugState.generation so an old pump publishes nothing.
	generation uint64
	// adapter is the declaration the session runs, so a child session starts on the same adapter.
	adapter debugAdapter
	// adapterStart is this session's start of its adapter, recorded on the plugin's channel
	// once it has a result (see recordDebugStart). reached is set once the adapter can be
	// talked to: its process runs, or its socket connected.
	adapterStart *core.PluginAttempt
	reached      atomic.Bool
	// parent is the session whose adapter asked for this one through startDebugging;
	// startRequestID is that reverse request, answered once with this session's outcome.
	parent         *debugSession
	startRequestID string
	startAnswered  atomic.Bool
	// coreGone is set once Core removed this session with its parent's tree, so the
	// release does not ask Core to destroy it again.
	coreGone bool
	// view is the window's view of this session while another session is shown.
	view debugSessionView
}

// writeFrames writes Core's framed bytes to the adapter. The mutex keeps two
// writers from interleaving a frame.
func (s *debugSession) writeFrames(frames []string) error {
	if s == nil {
		return nil
	}
	transport := s.currentTransport()
	if transport == nil {
		return nil
	}
	ctx := s.ctx
	if pipe, ok := transport.(*os.File); ok {
		// A stdio write can block in the OS. Hosted writes only enqueue frames.
		// Their stream must stay open for the disconnect after session cancellation.
		timeout := s.writeTimeout
		if timeout <= 0 {
			timeout = debugOperationTimeout
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
		stop := context.AfterFunc(ctx, func() { _ = pipe.Close() })
		defer stop()
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, frame := range frames {
		data, err := base64.StdEncoding.DecodeString(frame)
		if err != nil {
			return fmt.Errorf("debug frame: %w", err)
		}
		if _, err := transport.Write(data); err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return &debugWriteTimedOut{cause: err}
			}
			return err
		}
	}
	return nil
}

// debugWriteTimedOut is a write the adapter did not take within the session's write deadline.
// Its text is the write's own; it also is a context.DeadlineExceeded, so the adapter start
// it ends is a timeout.
type debugWriteTimedOut struct{ cause error }

func (e *debugWriteTimedOut) Error() string   { return e.cause.Error() }
func (e *debugWriteTimedOut) Unwrap() []error { return []error{e.cause, context.DeadlineExceeded} }

// recordFailure keeps the reason Core failed the stream so the termination that
// follows it can show that reason.
func (s *debugSession) recordFailure(err error) {
	s.failureMu.Lock()
	defer s.failureMu.Unlock()
	s.failure = err
}

func (s *debugSession) recordedFailure() error {
	s.failureMu.Lock()
	defer s.failureMu.Unlock()
	return s.failure
}

func (s *debugSession) currentTransport() io.WriteCloser {
	s.transportMu.Lock()
	defer s.transportMu.Unlock()
	return s.transport
}

// setTransport installs the write side of the adapter stream. A session that was
// already taken apart refuses it and the stream is closed at once, so a start
// that lost a race with Stop leaves no connection behind.
func (s *debugSession) setTransport(transport io.WriteCloser) bool {
	s.transportMu.Lock()
	defer s.transportMu.Unlock()
	if s.stopped.Load() {
		_ = transport.Close()
		return false
	}
	s.transport = transport
	return true
}

func (s *debugSession) closeTransport() {
	s.transportMu.Lock()
	transport := s.transport
	s.transportMu.Unlock()
	if transport != nil {
		_ = transport.Close()
	}
}

// addOutput appends text to the bounded output and counts the addition.
func (v *debugSessionView) addOutput(text string) {
	if text == "" {
		return
	}
	before := len(v.output)
	v.output = appendDebugOutput(v.output, text)
	v.outputCount++
	// A menu opened on a discarded line must never copy its replacement.
	if v.rOutputBase != 0 && len(v.output) == debugOutputLines && (before == debugOutputLines || before+strings.Count(strings.TrimSuffix(text, "\n"), "\n")+1 > debugOutputLines) {
		v.rOutputBase = scienceRowKeys(debugOutputLines)
	}
}

// appendDebugOutput keeps the adapter's diagnostics bounded and whole-line.
func appendDebugOutput(lines []string, text string) []string {
	if text == "" {
		return lines
	}
	lines = append(lines, strings.Split(strings.TrimSuffix(text, "\n"), "\n")...)
	if len(lines) > debugOutputLines {
		lines = lines[len(lines)-debugOutputLines:]
	}
	return lines
}

// loadDebugAdapters reads installed plugin declarations in the background the
// first time the Debug panel needs them.
func (a *App) loadDebugAdapters(p *project) {
	if p == nil || p.debug.loading || p.debug.loaded {
		return
	}
	if a.plugins == nil || a.plugins.Backend == nil {
		p.debug.loaded = true
		p.debug.failure = a.text.Debug.PluginsUnavailable
		return
	}
	p.debug.loading = true
	p.debug.failure = ""
	a.background(p, 0, func(ctx context.Context) func(*App) {
		entries, err := a.plugins.Manager.Installed()
		if err != nil {
			return func(a *App) { a.finishDebugAdapters(p, nil, err) }
		}
		plugins, pluginErr := a.plugins.DebugPlugins(ctx, entries)
		var adapters []debugAdapter
		for _, plugin := range plugins {
			for _, declaration := range plugin.Adapters {
				if !debugTransportServed(declaration) {
					continue
				}
				adapters = append(adapters, debugAdapter{
					PluginID:    plugin.PluginID,
					Directory:   plugin.Directory,
					Version:     plugin.Version,
					Manifest:    plugin.Manifest,
					Declaration: declaration,
				})
			}
		}
		return func(a *App) { a.finishDebugAdapters(p, adapters, pluginErr) }
	})
}

func (a *App) finishDebugAdapters(p *project, adapters []debugAdapter, err error) {
	if a.project != p {
		return
	}
	p.debug.loading = false
	if p.debug.adaptersStale {
		// The plugins changed during the read: read again, and keep the waiting starts for the
		// answer that follows the change.
		p.debug.adaptersStale = false
		a.loadDebugAdapters(p)
		return
	}
	p.debug.loaded = true
	// The selection stays on the same adapter when it is still installed.
	selected := 0
	if previous := p.debug.selectedAdapter; previous < len(p.debug.adapters) {
		if index := slices.IndexFunc(adapters, func(adapter debugAdapter) bool { return sameDebugAdapter(adapter, p.debug.adapters[previous]) }); index >= 0 {
			selected = index
		}
	}
	p.debug.adapters, p.debug.selectedAdapter = adapters, selected
	if err != nil && len(adapters) == 0 {
		p.debug.failure = err.Error()
	}
	a.flushDebugAdapterWaiters(p)
}

// invalidateDebugAdapters reads the installed adapters again after the plugins changed:
// installed, updated, enabled, disabled or removed. A list read before keeps adapters of
// plugins that are disabled or gone and misses the ones just installed, so Debug would refuse
// an adapter the user just enabled. A list never read is read when first needed.
func (a *App) invalidateDebugAdapters(p *project) {
	if p == nil {
		return
	}
	switch {
	case p.debug.loading:
		p.debug.adaptersStale = true
	case p.debug.loaded:
		p.debug.loaded = false
		a.loadDebugAdapters(p)
	}
}

// whenDebugAdaptersLoaded runs start on the window thread once the installed adapters are
// read: now when they are, or after loadDebugAdapters answers. A project that closes before
// the answer drops start with it.
func (a *App) whenDebugAdaptersLoaded(p *project, start func()) {
	if p == nil {
		return
	}
	p.debug.afterLoad = append(p.debug.afterLoad, start)
	a.loadDebugAdapters(p)
	if p.debug.loaded && !p.debug.loading {
		a.flushDebugAdapterWaiters(p)
	}
}

// flushDebugAdapterWaiters runs the starts that waited for the installed adapters.
func (a *App) flushDebugAdapterWaiters(p *project) {
	waiting := p.debug.afterLoad
	p.debug.afterLoad = nil
	for _, start := range waiting {
		start()
	}
}

// receiveDebug feeds one stdout chunk to Core and publishes what it answered.
// It runs on the transport's reader goroutine; Core buffers partial frames.
func (a *App) receiveDebug(p *project, session *debugSession, chunk []byte) {
	if p == nil || session == nil || session.stopped.Load() {
		return
	}
	session.operationMu.Lock()
	defer session.operationMu.Unlock()
	if session.stopped.Load() {
		return
	}
	update, err := a.kernel.ReceiveDebug(session.ctx, session.id, chunk)
	if err != nil {
		if session.stopped.Load() || p.ctx.Err() != nil {
			return
		}
		// Bytes Core cannot read before initialize was answered fail the handshake.
		a.recordDebugStart(session.ctx, session, core.StageInitialize, err)
		a.post(func(a *App) { a.finishDebugError(p, session, err) })
		return
	}
	a.debugAdapterAnswered(session, update.State)
	if err := session.writeFrames(update.OutboundFrames); err != nil && !session.stopped.Load() {
		if finish := a.debugWriteFailed(p, session, err); finish != nil {
			a.post(finish)
		}
		return
	}
	a.postDebugUpdate(p, session, update)
}

// postDebugUpdate captures a value snapshot before startup reuses its local update.
func (a *App) postDebugUpdate(p *project, session *debugSession, update core.DebugUpdate) {
	a.post(func(a *App) { a.applyDebugUpdate(p, session, update) })
}

// debugStaleReference is Core's failure code for a reply that used a frame or variables
// reference from before the latest resume or stop.
const debugStaleReference = "staleReference"

// applyDebugUpdate publishes one Core update on the window thread. It can ask
// for the next inspection; it never writes adapter bytes there.
func (a *App) applyDebugUpdate(p *project, session *debugSession, update core.DebugUpdate) {
	if a.project != p || !p.debug.hasSession(session) || p.debug.generation != session.generation {
		return
	}
	defer p.debug.bindSession(session)()
	p.debug.state = update.State
	for _, event := range update.Events {
		switch event.Type {
		case "capabilities":
			p.debug.capabilities = event.Capabilities
			a.sendDebugExceptions(p)
		case "initialized":
			p.debug.status = a.text.Debug.Initialized
		case "breakpoint":
			if session.reportDebugRUntil(a, p, event.Breakpoint) {
				continue
			}
			if session.reportBreakpoint(p, event.Breakpoint) {
				a.explainRBreakpointRejection(p, session, event.Breakpoint)
			} else if session.bindings.rGroups != nil {
				a.warnRBreakpointOverlap(p, session, event.Breakpoint)
			}
		case "stateChanged":
			p.debug.state = event.State
			// Some adapters acknowledge execution before (or instead of)
			// sending continued. Core has already invalidated the old stop.
			if event.State == "running" {
				if p.debug.pausedThread != nil || p.debug.exceptionStop != nil || p.debug.pauseStop != nil ||
					len(p.debug.frames) != 0 || len(p.debug.vars.pending) != 0 || p.debug.rTimeoutID != "" {
					p.debug.clearStop()
				}
				p.debug.status = a.text.Debug.Running
			}
		case "stopped":
			// Replace the temporary point before Continue or Step can
			// resume execution, including a stop at an earlier breakpoint.
			if session.until != nil {
				a.sendSessionBreakpoints(p, session, session.until.point.path)
			}
			// Ark can report "step" for a requested interrupt. Keep the real
			// stop reason and prefer user source only for that live request.
			interrupted := event.Reason == "step" && session.pause.sent && session.adapterID == integrations.R.DebugAdapterID
			session.pause.clear()
			p.debug.clearStop()
			switch {
			case event.Reason == "exception":
				p.debug.exceptionStop = &event
			case event.Reason == "pause" || interrupted:
				p.debug.pauseStop = &event
			}
			p.debug.pausedThread = event.ThreadID
			p.debug.status = a.text.Debug.Paused
			if event.ThreadID != nil {
				p.debug.selectedThread = *event.ThreadID
				a.inspectDebugStack(p, *event.ThreadID)
			}
			a.inspectDebugThreads(p)
		case "continued":
			// Core keeps the session paused when the adapter resumed one thread alone
			// (allThreadsContinued false), so only that thread's stop is gone.
			if p.debug.state == "paused" && event.ThreadID != nil {
				a.debugThreadResumed(p, *event.ThreadID)
				continue
			}
			p.debug.clearStop()
			p.debug.state = "running"
			p.debug.status = a.text.Debug.Running
		case "terminated":
			a.recordRScriptExit(p, session, event.ExitCode)
			if event.ExitCode != nil {
				code := int(*event.ExitCode)
				session.exitCode.Store(&code)
			}
			p.debug.state = "terminated"
			p.debug.status = a.text.Debug.Terminated
			// A stdio adapter can still be shutting down its debuggee after
			// reporting termination. Reserve the bounded exit grace before
			// cancelling its context can signal the whole process group.
			if process := session.process.Load(); process != nil && session.hosted == nil {
				process.StopAfterRequest()
			}
			// The adapter ended the session itself, so the host releases the
			// process and Core record without waiting for the user to press Stop.
			p.debug.removeSession(session)
			a.releaseDebugSession(p, session)
			if p.debug.activeSession() == nil {
				p.debug.state = "terminated"
				p.debug.status = a.text.Debug.Terminated
			}
			return
		case "operationFailed":
			if strings.HasPrefix(event.OperationID, debugPauseOperationPrefix) {
				session.pause.fail(a, event.OperationID, errors.New(event.Message))
				continue
			}
			if a.completeDebugOperation(p, event) {
				continue
			}
			// A reply to an inspection the debuggee outran (it resumed or stopped again
			// before the adapter answered) is about a stop that is gone. The new stop
			// asks again, so stepping quickly is not a failure to show.
			if event.Code == debugStaleReference {
				continue
			}
			p.debug.failure = event.Message
			p.debug.status = a.text.Debug.Failed
		case "operationCompleted":
			a.completeDebugOperation(p, event)
		case "startDebuggingRequested":
			// Opening the child changes the sessions, so it runs after this update.
			a.post(func(a *App) { a.startChildDebug(p, session, event) })
		case "output":
			p.debug.addOutput(session.displayedOutput(event))
		}
	}
}

// continueDebug asks the debuggee to resume.
func (a *App) continueDebug(p *project) {
	a.executeDebug(p, "continue")
}

// pauseDebug asks the debuggee to pause on the adapter's current thread.
func (a *App) pauseDebug(p *project) {
	a.executeDebug(p, "pause")
}

func (a *App) executeDebug(p *project, command string) {
	a.executeDebugWithGranularity(p, command, "")
}

type debugResume struct {
	command, granularity string
	thread               *int64
	singleThread         *int64
	remainingThreads     bool
}

func (d *debugState) currentResume(request *debugResume) bool {
	if request == nil || request.thread != d.pausedThread {
		return false
	}
	if target := request.singleThread; target != nil {
		command, enabled := canExecuteDebugThread(d, *target)
		return enabled && command == request.command
	}
	// A toolbar continue may intentionally target the remaining threads
	// when the selected one was already running at the time of the click.
	return request.remainingThreads || !d.resumedThreads[d.selectedThread]
}

// Keep the first command for this selection. A thread-menu target can be
// different from the selected thread whose stop owns the pending command.
func (d *debugState) queueResume(request debugResume) bool {
	if request.command == "pause" || d.state != "paused" || d.activeSession().breakpointWrites == 0 {
		return false
	}
	if !d.currentResume(d.queuedResume) {
		request.thread = d.pausedThread
		request.remainingThreads = request.command == "continue" && request.singleThread == nil && d.resumedThreads[d.selectedThread]
		d.queuedResume = &request
	}
	return true
}

// Only the most recent replacement of a given kind should reach Core.
func (a *App) replaceDebugBreakpoints(p *project, session *debugSession, latest *atomic.Uint64, replace func(context.Context) (core.DebugUpdate, error)) {
	revision := latest.Add(1)
	a.writeDebugBreakpoints(p, session, func(ctx context.Context) error {
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if session.stopped.Load() || latest.Load() != revision {
			return nil
		}
		update, err := replace(ctx)
		if err != nil {
			return err
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return err
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
}

// A worker waiting for operationMu can be overtaken by a later worker.
// Finish sending the pending changes before scheduling execution. Neither
// Stop nor Pause waits for these callbacks.
func (a *App) writeDebugBreakpoints(p *project, session *debugSession, change func(context.Context) error) {
	session.breakpointWrites++
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		err := change(ctx)
		expired := ctx.Err() != nil
		return func(a *App) {
			a.finishDebugBreakpointChange(p, session, err == nil && !expired)
			if err != nil {
				a.finishDebugError(p, session, err)
			}
		}
	})
}

// A refused or canceled control leaves the stop usable. Finish selecting
// its stack, or refresh the locals of an already selected frame.
func (d *debugState) finishDeferredInspection() {
	if !d.pausedRStop() || d.resumingRFrame() {
		return
	}
	if show := d.vars.deferredStack; show != nil {
		d.vars.deferredStack = nil
		show()
	} else if refresh := d.vars.refreshLocals; refresh != nil {
		refresh()
	}
}

func (d *debugState) cancelQueuedResume() {
	if d.queuedResume == nil {
		return
	}
	d.queuedResume = nil
	session := d.activeSession()
	if session != nil && session.generation == d.generation {
		d.finishDeferredInspection()
	}
}

func (a *App) finishDebugBreakpointChange(p *project, session *debugSession, ok bool) {
	session.breakpointWrites--
	if session.breakpointWrites == 0 {
		session.removedDataIDs = nil
	}
	d := &p.debug
	if d.activeSession() != session || d.queuedResume == nil {
		return
	}
	if !ok {
		d.cancelQueuedResume()
		return
	}
	if session.breakpointWrites != 0 {
		return
	}
	request := d.queuedResume
	if d.state != "paused" || d.generation != session.generation || session.stopped.Load() || !d.currentResume(request) {
		d.cancelQueuedResume()
		return
	}
	d.queuedResume = nil
	if target := request.singleThread; target != nil {
		a.executeDebugThread(p, *target)
	} else {
		a.executeDebugWithGranularity(p, request.command, request.granularity)
	}
}

// executeDebugWithGranularity asks for one control command at an explicit step
// granularity, so the disassembly view can step one instruction at a time.
func (a *App) executeDebugWithGranularity(p *project, command, granularity string) {
	if p == nil || p.debug.activeSession() == nil {
		return
	}
	session := p.debug.activeSession()
	thread := p.debug.pausedThread
	if command != "pause" && p.debug.resumingRFrame() {
		return
	}
	if command != "pause" && p.debug.pausedRStop() {
		p.debug.resumeFailure = ""
	}
	if p.debug.queueResume(debugResume{command: command, granularity: granularity}) {
		return
	}
	operationID := fmt.Sprintf("%s-%s", session.id, command)
	if command == "pause" {
		if !p.debug.canPause() {
			return
		}
		operationID = session.beginPause()
	} else if d := &p.debug; d.pausedRStop() {
		// Continue and step belong to the stop, even before stackTrace
		// arrives or if it failed. Frame selection cannot cancel them.
		d.resumeID = a.debugOperation(p, command, func(ctx context.Context, session *debugSession, id string) (core.DebugUpdate, error) {
			return a.kernel.ExecuteDebug(ctx, session.id, id, command, thread, granularity)
		}, debugOperationHandlers{
			stopScoped: true,
			done: func(*App, core.DebugOperationResult) {
				d.resumeID = ""
				d.finishDeferredInspection()
			},
			failed: func(_ *App, message string, _ bool) {
				d.resumeID = ""
				d.resumeFailure = message
				d.finishDeferredInspection()
			},
		})
		return
	}
	cancel := a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if session.stopped.Load() || command == "pause" && ctx.Err() != nil {
			return nil
		}
		update, err := a.kernel.ExecuteDebug(ctx, session.id, operationID, command, thread, granularity)
		if err != nil {
			if command == "pause" {
				return func(a *App) { session.pause.fail(a, operationID, err) }
			}
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		if command == "pause" {
			// Publish in transport order under operationMu. A stop received
			// before this write belongs to the running program, even if the
			// user has already queued Pause. Keep all pause state on the UI.
			a.post(func(a *App) {
				if session.pause.id == operationID {
					session.pause.sent = true
					a.applyDebugUpdate(p, session, update)
				}
			})
			return nil
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
	if command == "pause" {
		session.pause.wait(a, operationID, cancel)
	}
}

// toggleBreakpoint adds or removes the caret line of the selected document.
func (a *App) toggleBreakpoint(p *project) {
	if p == nil {
		return
	}
	doc := p.selectedDocument(p.docs.group)
	if doc == nil {
		a.notify(a.text.Debug.NoDocument)
		return
	}
	if doc.syntaxOnly() {
		return
	}
	caretLine, _ := doc.view.Caret()
	a.toggleBreakpointAt(p, doc.path, int64(caretLine+1))
}

// toggleBreakpointAt adds a breakpoint on the one-based line of path or removes the one there,
// and with a session sends the file's breakpoints to the adapter again.
func (a *App) toggleBreakpointAt(p *project, path string, line int64) {
	lines := p.debug.breakpoints[path]
	index, found := breakpointIndex(lines, line)
	if found {
		lines = slices.Delete(lines, index, index+1)
	} else {
		lines = slices.Insert(lines, index, debugBreakpoint{line: line})
	}
	if p.debug.breakpoints == nil {
		p.debug.breakpoints = make(map[string][]debugBreakpoint)
	}
	if len(lines) == 0 {
		delete(p.debug.breakpoints, path)
	} else {
		p.debug.breakpoints[path] = lines
	}
	if p.debug.activeSession() != nil {
		a.sendDebugBreakpoints(p, path)
	}
}

// sendDebugBreakpoints replaces one file's adapter breakpoints.
func (a *App) sendDebugBreakpoints(p *project, path string) {
	if p == nil {
		return
	}
	// Every running session gets the change, the parent and the children it started
	// alike: a breakpoint belongs to the file, not to the session shown.
	for _, session := range p.debug.sessions {
		a.sendSessionBreakpoints(p, session, path)
	}
}

// sendSessionBreakpoints replaces one session's breakpoints in the file at path.
func (a *App) sendSessionBreakpoints(p *project, session *debugSession, path string) {
	if session == nil || session.stopped.Load() {
		return
	}
	if session.until != nil && session.until.point.path == path {
		session.until = nil
		session.untilCanceled.Store(true)
	}
	session.replacingRBreakpoints(&p.debug, path)
	delete(session.bindings.reports, path)
	delete(session.bindings.rGroups, path)
	delete(session.bindings.inlineBrace, path)
	lines := p.debug.breakpoints[path]
	if session.sourcePathEdited(p, path) {
		if version := session.bindings.scripts[path]; version.closed != nil {
			// A point toggled before the reopen comparison finishes can
			// be installed only if the original source is confirmed.
			version.resend = len(lines) > 0
			session.bindings.scripts[path] = version
		}
		// The relocated lines describe a future run. Do not set them in
		// the copy Ark already loaded.
		lines = nil
	}
	points := sourceBreakpoints(lines)
	// Workers may acquire operationMu in any order. Use the snapshot's
	// identity so even two clears of the same path are distinct requests.
	session.pendingBreakpoints.Store(path, &points)
	a.writeDebugBreakpoints(p, session, func(ctx context.Context) error {
		defer session.pendingBreakpoints.CompareAndDelete(path, &points)
		// A session still starting takes the change once Core has it; one that never
		// got that far has no breakpoints to replace.
		select {
		case <-session.startupDone:
		case <-ctx.Done():
			return nil
		}
		if !session.created {
			return nil
		}
		if latest, _ := session.pendingBreakpoints.Load(path); session.stopped.Load() || latest != &points {
			return nil
		}
		other := scienceDebugDirectories{}.conflict(ctx, session, path, points)
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if latest, _ := session.pendingBreakpoints.Load(path); ctx.Err() != nil || session.stopped.Load() || latest != &points {
			return nil
		}
		checked := a.checkedScienceBreakpoints(p, session, path, other, points)
		update, err := a.kernel.SetDebugBreakpoints(ctx, session.id, path, checked)
		if err != nil {
			return err
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return err
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
}

// stopDebug ends the adapter process and the Core session. It never blocks the
// window thread; the transport and process are released with bounded waits.
func (a *App) stopDebug(p *project) {
	if p == nil || p.debug.activeSession() == nil {
		return
	}
	session := p.debug.activeSession()
	p.debug.removeSession(session)
	a.releaseDebugSession(p, session)
	if p.debug.activeSession() == nil {
		p.debug.state = "idle"
		p.debug.status = ""
	}
}

// endDebugSession ends one session of the project, shown or not. The shown one stops
// the way the Stop button does; another one is released in place.
func (a *App) endDebugSession(p *project, session *debugSession) {
	if p.debug.activeSession() == session {
		a.stopDebug(p)
		return
	}
	p.debug.removeSession(session)
	a.releaseDebugSession(p, session)
}

// stopDebugByUser is the Stop button: like stopDebug, but a live hosted session
// first sends its DAP disconnect and lets Core's bounded drain flush it, so a
// shared language server learns the session ended.
func (a *App) stopDebugByUser(p *project) {
	if p != nil && p.debug.activeSession() != nil {
		p.debug.activeSession().drainOnStop.Store(true)
	}
	a.stopDebug(p)
}

// releaseDebugSession closes transport immediately and destroys Core state only
// after startup returned, so cancellation cannot race a late session creation.
// Note: Run 进程所有权见 .agents/notes/implemented/bug-fix/2026-11-13-viva-plugin-run-debug-lifecycle.md。
func (a *App) releaseDebugSession(p *project, session *debugSession) {
	if session.cleanupDone == nil {
		session.cleanupDone = make(chan struct{})
	}
	session.cleanupOnce.Do(func() {
		// A child that ends before its start was answered fails the parent's request.
		a.answerChildStart(p, session, false, a.text.Debug.Child.Stopped)
		// The children go with this session: they leave the list now and their
		// transports close once Core has removed the tree.
		children := p.debug.descendantsOf(session)
		for _, child := range children {
			p.debug.removeSession(child)
		}
		session.stopped.Store(true)
		// A start still without a result when its session is taken apart was stopped, or
		// failed for a reason that is not the adapter's: it records nothing.
		session.adapterStart.Abandon()
		session.cancel()
		drain := session.drainOnStop.Load() && session.hosted != nil
		if !drain {
			session.closeTransport()
			// A tcpAnnounced adapter's process outlives the session's context; a
			// drained one is stopped once its disconnect was flushed.
			if process := session.process.Load(); process != nil {
				process.Stop()
			}
		}
		// Cleanup belongs to the app, not the now-cancelled project.
		a.background(nil, 0, func(_ context.Context) func(*App) {
			defer close(session.cleanupDone)
			if session.ended != nil {
				// The run that stands for the session ends once it is fully released.
				defer func() { session.ended <- session.exitCode.Load() }()
			}
			<-session.startupDone
			ctx, cancel := context.WithTimeout(context.Background(), debugStopTimeout)
			defer cancel()
			var cleanupErr error
			var destroyed []string
			if session.hosted != nil {
				if drain && session.created {
					a.drainHostedSession(ctx, session)
				}
				// Stop is a no-op once the drain finished; it also covers a
				// session that never got to send a disconnect.
				_ = session.hosted.Close()
			}
			// A locally flushed disconnect still needs time in the adapter. Give
			// an owned process Core's exit grace without a platform signal that
			// could kill it first. Startup failures still stop immediately.
			if process := session.process.Load(); process != nil {
				if drain && session.created {
					process.StopAfterRequest()
				} else {
					process.Stop()
				}
			}
			if session.created && !session.coreGone {
				destroyed, cleanupErr = a.kernel.DestroyDebugSession(ctx, session.id)
			}
			// The owned run can use the user's full exit grace. Finish Core
			// destruction first so that wait cannot consume its deadline.
			if session.stopRun != nil {
				session.stopRun()
			}
			process := session.process.Load()
			if process != nil {
				_ = process.Wait()
			}
			// The goroutine that watches the process or the TCP stream closes
			// exitObserved once it is done with the session.
			if process != nil || session.observing.Load() {
				<-session.exitObserved
			}
			if session.hosted != nil {
				session.hosted.Release()
			}
			if session.stateDirectory != "" {
				cleanupErr = errors.Join(cleanupErr, os.RemoveAll(session.stateDirectory))
			}
			session.cleanupErr = cleanupErr
			return func(a *App) {
				a.releaseChildSessions(p, children, destroyed)
				a.releaseDebugConsole(p, session)
				if cleanupErr != nil {
					a.backgroundFailed("debug_cleanup", cleanupErr)
				}
			}
		})
	})
}

// drainHostedSession sends the DAP disconnect through the stream's write queue
// and asks Core to flush it: local write completion for at most the drain
// budget, never a remote acknowledgement.
func (a *App) drainHostedSession(ctx context.Context, session *debugSession) {
	update, err := a.kernel.DisconnectDebug(ctx, session.id)
	if err == nil {
		for _, frame := range update.OutboundFrames {
			data, decodeErr := base64.StdEncoding.DecodeString(frame)
			if decodeErr != nil {
				break
			}
			if _, writeErr := session.hosted.Write(data); writeErr != nil {
				break
			}
		}
	}
	if err := session.hosted.FinishSendingAndStop(); err != nil {
		return
	}
	select {
	case <-session.hosted.Done():
	case <-ctx.Done():
	}
}

func (a *App) stopDebugForProject(p *project) {
	if p == nil {
		return
	}
	// Roots first: releasing one also releases the children it started.
	for _, session := range slices.Clone(p.debug.sessions) {
		if session.parent == nil && p.debug.hasSession(session) {
			p.debug.removeSession(session)
			a.releaseDebugSession(p, session)
		}
	}
	p.debug.reset()
}

// finishDebugError records a start or transport failure and stops the process.
func (a *App) finishDebugError(p *project, session *debugSession, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	if session.parent != nil {
		a.failChildDebug(p, session, err)
		return
	}
	if a.project != p || !p.debug.hasSession(session) || p.debug.generation != session.generation {
		return
	}
	var remote *debugRemoteError
	if errors.As(err, &remote) {
		// Not a failure: Core classified the endpoint as non-local, so the panel
		// asks before connecting. Nothing was started yet.
		endpoint := net.JoinHostPort(remote.host, strconv.Itoa(remote.port))
		if start := p.debug.pendingRemote; start != nil {
			p.debug.remote = &debugRemotePrompt{start: *start, endpoint: endpoint}
		}
		p.debug.pendingRemote = nil
		a.endDebugSession(p, session)
		return
	}
	message := a.debugSessionFailureText(session, err)
	a.operationFailed("debug", err)
	a.endDebugSession(p, session)
	p.debug.failure = message
	if p.debug.activeSession() != nil {
		p.debug.status = a.text.Debug.Failed
	}
}

func (a *App) debugFailureText(err error) string {
	var settingsError *debugSettingsError
	var executableError *debugAdapterExecutableError
	switch {
	case errors.As(err, &settingsError):
		return i18n.Shared(a.language(), "desktop.debug.settingsUnreadable")
	case errors.As(err, &executableError):
		return i18n.Shared(a.language(), "desktop.debug.adapterExecutableUnavailable")
	default:
		return a.launchFailureText(err)
	}
}

func (a *App) appendDebugOutput(p *project, session *debugSession, text string) {
	if a.project != p || !p.debug.hasSession(session) {
		return
	}
	defer p.debug.bindSession(session)()
	p.debug.addOutput(text)
}

// debugFileName is the label of a breakpoint row.
func debugFileName(path string) string {
	return filepath.Base(path)
}
