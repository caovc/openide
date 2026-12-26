package workbench

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// The Debug tool window can show one of the adapter's threads. Core owns the DAP request and
// the thread list; this file only asks for it when the debuggee stops and lets the user pick
// which thread's stack the Frames section shows.

// The thread list belongs to the stop. It must survive a frame switch, but
// an older stop's list cannot select a thread or replace the current stack.
func (a *App) inspectDebugThreads(p *project) {
	d := &p.debug
	if d.activeSession() == nil || d.state != "paused" {
		return
	}
	d.threadsFailure = ""
	a.debugOperation(p, "threads", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID: session.id, OperationID: operationID, Kind: "threads",
		})
	}, debugOperationHandlers{stopScoped: true, done: func(a *App, result core.DebugOperationResult) {
		if result.Kind == "threads" && d.state == "paused" {
			a.applyDebugThreads(p, result.Threads)
		}
	}, failed: func(_ *App, message string, _ bool) {
		d.threadsFailure = message
	}})
}

// applyDebugThreads publishes one thread list and keeps the paused thread selected. The
// caller has checked the session and generation.
func (a *App) applyDebugThreads(p *project, threads []core.DebugThread) {
	d := &p.debug
	d.threads = threads
	d.threadsFailure = ""
	if q := d.queuedResume; q != nil && q.singleThread != nil && !d.hasThread(*q.singleThread) {
		d.cancelQueuedResume()
	}
	if d.pausedThread != nil && d.hasThread(d.selectedThread) {
		return
	}
	if len(threads) > 0 {
		d.withPausedThread(func() { a.selectDebugThread(p, threads[0].ID) })
	}
}

// A late stack must not move the editor or evaluate a watch during a
// Continue or Step. A refusal can still use the original reply.
func (d *debugState) withPausedThread(show func()) {
	if d.resumingRFrame() {
		d.vars.deferredStack = show
		return
	}
	show()
}

func (d *debugSessionView) hasThread(threadID int64) bool {
	for _, thread := range d.threads {
		if thread.ID == threadID {
			return true
		}
	}
	return false
}

// selectDebugThread shows one thread's stack. A thread the adapter no longer lists is ignored.
func (a *App) selectDebugThread(p *project, threadID int64) {
	d := &p.debug
	if d.activeSession() == nil || d.resumingRFrame() || d.pausedThread != nil && threadID == d.selectedThread || !d.hasThread(threadID) {
		return
	}
	d.selectedThread = threadID
	d.conditionDialog = nil
	d.queuedResume = nil
	d.pausedThread = &threadID
	d.vars.reset()
	d.exception = nil
	d.clearStack()
	d.memory.reset()
	d.disassembly.reset()
	d.watch.valuesCleared()
	// A thread resumed alone has no stack to show until it stops again.
	if d.resumedThreads[threadID] {
		return
	}
	a.inspectDebugStack(p, threadID)
}

// A new selection discards the pending operations, including stackTrace.
// A unique request ID also distinguishes two visits to the same thread.
func (a *App) inspectDebugStack(p *project, threadID int64) {
	d := &p.debug
	source := a.captureScienceDebugSource(p)
	serial := d.vars.sourceSerial
	d.vars.loading, d.vars.failure = true, ""
	a.debugOperation(p, "stackTrace", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID: session.id, OperationID: operationID, Kind: "stackTrace", ThreadID: &threadID,
		})
	}, debugOperationHandlers{failed: d.vars.inspectionFailed, done: func(a *App, result core.DebugOperationResult) {
		if d.state != "paused" || d.selectedThread != threadID || d.resumedThreads[threadID] {
			return
		}
		d.vars.loading = false
		if result.Kind != "stackTrace" {
			return
		}
		frames := result.StackFrames
		if len(frames) > debugMaxFrames {
			frames = frames[:debugMaxFrames]
		}
		frames = source.projectFrames(frames)
		index := 0
		stop := d.pauseStop
		pausedR := stop != nil && (stop.ThreadID == nil || *stop.ThreadID == threadID) &&
			d.activeSession().adapterID == integrations.R.DebugAdapterID
		if d.showingException() || pausedR {
			index = debugConditionFrame(p, frames)
		}
		publish := func(index int) {
			if d.state != "paused" || d.selectedThread != threadID || d.resumedThreads[threadID] {
				return
			}
			d.frames, d.framesExpanded = frames, false
			if d.activeSession().adapterID == integrations.R.DebugAdapterID {
				d.frameFiles = debugRFrameFiles(p.root, frames)
				d.frameShort = debugShortSourcePaths(d.frameFiles)
				d.classifyRFrames(p.root)
			}
			// Switching away and back preserves a session's pending inspection.
			// It may still populate the stack, but no longer owns navigation.
			reveal := serial == d.vars.sourceSerial
			a.selectDebugFrame(p, index)
			if reveal {
				source.follow(a, p)
			}
		}
		show := func(index int) {
			d.withPausedThread(func() { publish(index) })
		}
		if pausedR && !d.showingException() && index+1 < len(frames) && rPauseIndexPair(p, frames[index], frames[index+1]) {
			d.vars.loading = true
			d.withPausedThread(func() { a.inspectRPausePair(p, frames, index, show) })
			return
		}
		show(index)
	}})
}

// Ark may put a subscript of a call above the paused function at exactly
// the same source location. A label alone cannot distinguish that frame
// from a user's own implementation of the subscript operator.
var rPauseIndexedCall = regexp.MustCompile(`^(?:[\pL.][\pL\pN._]*:{2,3})?[\pL.][\pL\pN._]*\(\)\[[0-9]+L?\]$`)

func rPauseIndexPair(p *project, frame, caller core.DebugStackFrame) bool {
	if frame.IsFiltered || caller.IsFiltered || frame.SourceReference != nil || caller.SourceReference != nil ||
		frame.SourcePath != caller.SourcePath || frame.Line <= 0 || frame.Column <= 0 ||
		frame.Line != caller.Line || frame.Column != caller.Column || frame.ID == caller.ID ||
		!rPauseIndexedCall.MatchString(frame.Name) || integrations.ForSource(frame.SourcePath) != &integrations.R {
		return false
	}
	_, local := projectRelative(p.root, frame.SourcePath)
	return local && (strings.HasSuffix(caller.Name, "()") || strings.HasPrefix(caller.Name, "(function("))
}

// Decide once before publishing the stack so watches never run in two
// frames. Ask only for the first item of a single cheap Locals scope.
// Any missing evidence keeps the original selection. These operations
// share a short deadline and the usual stop and selection cancellation.
func (a *App) inspectRPausePair(p *project, frames []core.DebugStackFrame, index int, show func(int)) {
	deadline := time.Now().Add(2 * time.Second)
	inspect := func(req core.DebugInspectRequest, done func(core.DebugOperationResult)) {
		if time.Now().After(deadline) {
			show(index)
			return
		}
		id := a.debugOperation(p, req.Kind, func(ctx context.Context, s *debugSession, id string) (core.DebugUpdate, error) {
			req.SessionID, req.OperationID = s.id, id
			return a.kernel.InspectDebug(ctx, req)
		}, debugOperationHandlers{
			failed: func(*App, string, bool) { show(index) },
			done: func(_ *App, result core.DebugOperationResult) {
				if result.Kind != req.Kind || time.Now().After(deadline) {
					show(index)
					return
				}
				done(result)
			},
		})
		if op := p.debug.vars.pending[id]; op != nil {
			op.timer.Reset(time.Until(deadline))
		}
	}
	hasLocals := func(frameID int64, answer func(bool)) {
		inspect(core.DebugInspectRequest{Kind: "scopes", FrameID: &frameID}, func(result core.DebugOperationResult) {
			if len(result.Scopes) != 1 {
				show(index)
				return
			}
			scope := result.Scopes[0]
			if scope.PresentationHint != "locals" || scope.Expensive || scope.VariablesReference <= 0 {
				show(index)
				return
			}
			start, count := int64(0), int64(1)
			inspect(core.DebugInspectRequest{Kind: "variables", VariablesReference: &scope.VariablesReference, Start: &start, Count: &count},
				func(result core.DebugOperationResult) { answer(len(result.Variables) > 0) })
		})
	}
	hasLocals(frames[index].ID, func(present bool) {
		if present {
			show(index)
			return
		}
		hasLocals(frames[index+1].ID, func(present bool) {
			if present {
				show(index + 1)
			} else {
				show(index)
			}
		})
	})
}

// Pausing or raising a condition can land inside a built-in or library
// routine. Keep those frames selectable but prefer the project's R source.
func debugConditionFrame(p *project, frames []core.DebugStackFrame) int {
	preferProject := p.debug.activeSession().adapterID == integrations.R.DebugAdapterID
	first, project := -1, -1
	for i, frame := range frames {
		if frame.SourcePath == "" || frame.Line <= 0 || frame.SourceReference != nil {
			continue
		}
		if !preferProject {
			return i
		}
		if first < 0 {
			first = i
		}
		if _, ok := projectRelative(p.root, frame.SourcePath); ok {
			if !frame.IsFiltered && integrations.ForSource(frame.SourcePath) == &integrations.R {
				return i
			}
			if project < 0 {
				project = i
			}
		}
	}
	// A plain pause with no project script should show the actual top
	// frame. Conditions retain their first source location as a fallback.
	if !p.debug.showingException() {
		return 0
	}
	if project >= 0 {
		return project
	}
	return max(first, 0)
}

// canExecuteDebugThread reports which single-thread command the thread menu offers for one
// thread and whether Core would accept it now. Core takes continue only while the session is
// paused and pause only while it runs, and both need the adapter's single-thread support; a
// thread resumed alone while the others stay stopped can therefore not be paused alone.
func canExecuteDebugThread(d *debugState, threadID int64) (command string, enabled bool) {
	if d.activeSession() == nil || d.capabilities == nil || !d.capabilities.SupportsSingleThreadExecutionRequests {
		return "", false
	}
	switch {
	case d.state == "paused" && !d.resumedThreads[threadID]:
		return "continue", true
	case d.state == "paused":
		return "pause", false
	case d.state == "running":
		return "pause", true
	}
	return "", false
}

// executeDebugThread resumes or pauses one thread alone. A request Core refuses is shown as
// a notice and leaves the session as it was: it is about one thread, not the connection.
func (a *App) executeDebugThread(p *project, threadID int64) {
	d := &p.debug
	command, enabled := canExecuteDebugThread(d, threadID)
	if !enabled || d.queueResume(debugResume{command: command, singleThread: &threadID}) {
		return
	}
	session := d.activeSession()
	operationID := fmt.Sprintf("%s-%s-thread-%d", session.id, command, threadID)
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if session.stopped.Load() {
			return nil
		}
		update, err := a.kernel.ExecuteDebugThread(ctx, session.id, operationID, command, threadID)
		if err != nil {
			return func(a *App) { a.notify(err.Error()) }
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
}

// debugThreadResumed records that the adapter resumed one thread while the session stays
// paused. Core keeps the other threads' frames and variables valid, so only what the
// resumed thread showed is dropped.
func (a *App) debugThreadResumed(p *project, threadID int64) {
	d := &p.debug
	if d.resumedThreads == nil {
		d.resumedThreads = make(map[int64]bool)
	}
	d.resumedThreads[threadID] = true
	resumed := func(stop *core.DebugEvent) bool {
		if stop == nil {
			return false
		}
		if stop.ThreadID != nil {
			return *stop.ThreadID == threadID
		}
		return d.selectedThread == threadID
	}
	if resumed(d.exceptionStop) {
		d.exceptionStop = nil
		d.conditionDialog = nil
	}
	if resumed(d.pauseStop) {
		d.pauseStop = nil
	}
	if threadID != d.selectedThread {
		return
	}
	d.rTimeoutID = ""
	d.vars.reset()
	d.disassembly.reset()
	d.memory.reset()
	d.clearStack()
	d.exception = nil
	d.watch.valuesCleared()
}

// debugThreadPicker is the thread selector above the call stack. It shows a single thread
// too, as IntelliJ IDEA does, so the stack always says whose it is.
func (a *App) debugThreadPicker(c ui.C, p *project) {
	d := &p.debug
	if d.state == "paused" && d.threadsFailure != "" {
		ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).PadX(8).Gap(6).Items(ui.Center).Children(func() {
			ui.Text(c, d.threadsFailure).Shrink(1).FontSize(a.theme.Metrics.FontSizeS).Color(a.theme.Danger).Ellipsis().EllipsisTooltip(true)
			if ui.Button(c.Part("threads-retry"), i18n.Shared(a.language(), "ui.retry")).Small().Outline().Clicked() {
				c.After(func() { a.inspectDebugThreads(p) })
			}
		})
	}
	if len(d.threads) == 0 {
		return
	}
	t := a.text.Debug
	indexes := make([]int, len(d.threads))
	selected := 0
	for index, thread := range d.threads {
		indexes[index] = index
		if d.pausedThread != nil && thread.ID == d.selectedThread {
			selected = index
		}
	}
	// The picker fills its row; the thread's own items are at the end of each frame's menu.
	ui.Row(c.Key("debugThreads")).FillWidth().Height(panelHeaderHeight).Shrink(0).PadX(8).Items(ui.Center).Children(func() {
		ui.Select(c.Key("debugThread"), &selected, indexes, func(index int) string {
			name := d.threads[index].Name
			if name == "" {
				name = t.ThreadFallback(int(d.threads[index].ID))
			}
			if d.resumedThreads[d.threads[index].ID] {
				name = t.ThreadRunning(name)
			}
			return name
		}).Label(t.Threads).FillWidth().Height(24)
		if selected != threadIndexOf(d.threads, d.selectedThread) {
			id := d.threads[selected].ID
			c.After(func() { a.selectDebugThread(p, id) })
		}
	})
}

// threadIndexOf reports the position of one thread in the list, or 0 when it is absent.
func threadIndexOf(threads []core.DebugThread, id int64) int {
	for index, thread := range threads {
		if thread.ID == id {
			return index
		}
	}
	return 0
}
