package workbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/ui"
)

const (
	// debugVariablePageSize is how many children one variables request asks for.
	// Core plans the sequence of pages; the host only chooses their size.
	debugVariablePageSize = 100
	// A selection can change while the adapter is still replying to an
	// inspection. Route those replies here even after its handler is gone.
	debugFrameOperationPrefix = "frame-"
)

// debugVarNode is one row of the variable tree: a scope, a variable or a child
// of one. Rows are the host's: Core keeps the page cursor and the adapter keeps
// the values.
type debugVarNode struct {
	name, value, typeName, evaluateName string
	// ref is the adapter's variablesReference; positive when the value has children.
	ref int64
	// named and indexed are the adapter-reported child counts.
	named, indexed int64
	// parentRef is the container the variable lives in, which setVariable needs;
	// zero for a scope.
	parentRef int64
	// The same adapter reference can appear at multiple paths. Keep the
	// actual parent row for an action on a nested variable.
	parent   *debugVarNode
	depth    int
	expanded bool
	// container holds the children once the node was expanded.
	container *debugVarContainer
	// scope marks a top-level scope row.
	scope bool
	// An R evaluation or watch and its descendants are read-only. Even if
	// their names match locals they are not bindings in the frame.
	resultOf *debugWatchEntry
	// locals is set only on a scope with the DAP locals hint.
	locals bool
	// moreFor marks the status row at the end of an expanded container: it
	// stands for the next page, or shows that one is loading or failed.
	moreFor *debugVarNode
	// id names the row to the Tree so it keeps its focus while rows open.
	id int
	// expensive scopes load only when the user opens them.
	expensive bool
	// registers marks the scope of the adapter's registers (DAP presentationHint "registers"), which the
	// Registers tab shows apart from the variables.
	registers bool
}

// debugVarContainer is the children of one node and their page cursor.
type debugVarContainer struct {
	ref     int64
	planned bool
	page    core.DebugVariablePageState
	nodes   []*debugVarNode
	// Index each fingerprint by its first displayed row. Identical R
	// list elements in one result page are distinct, but an adapter
	// can repeat earlier rows on a later page.
	seen map[string]int
	// Identical children can share a fingerprint. In that case a visible
	// name alone is not sufficient to identify an unambiguous field.
	omittedDuplicate bool
	// status is the row after the children while more pages exist.
	status   *debugVarNode
	loading  bool
	complete bool
	failure  string
}

// debugVariableEdit is the value being typed for the selected variable.
type debugVariableEdit struct {
	node  *debugVarNode
	field ui.Field
}

// debugVariables is the Variables section of the Debug tool window.
type debugVariables struct {
	// frame is the selected index into debugState.frames.
	frame       int
	memberNames *debugMemberSnapshot
	table       *debugRTable
	scopes      []*debugVarNode
	evaluation  *debugVarNode
	loading     bool
	failure     string
	watchRoots  []*debugVarNode
	// One deferred read for this frame, while another REPL input or a
	// requested resume is outstanding. reset drops it with the selection.
	refreshLocals func()
	// A stack can arrive after the user already requested a step.
	// Only select it and run its watches if this stop survives.
	deferredStack func()
	// rows is the visible tree, possibly filtered by name or type.
	rows   []*debugVarNode
	tree   ui.TreeState
	filter *debugRVariableFilter
	// selected is the variable row the edit field acts on.
	selected *debugVarNode
	edit     debugVariableEdit
	// json shows the loaded tree as JSON instead.
	json bool
	// registersView shows the registers scope alone, as the Registers tab does; the Variables tab lists
	// every other scope. It stays on Variables when the adapter reports no registers scope.
	registersView bool
	// jsonLines and jsonList render that text; version rises with every change
	// of the tree so the text is rebuilt only when it changed.
	jsonLines   []string
	jsonList    ui.ListState
	version     uint64
	jsonVersion uint64
	// pending maps an operation ID to the handlers of its result.
	pending map[string]*debugOperationHandlers
	// sequence is unique for the session. selection also covers local page
	// planning and reduction, which have no DAP operation ID.
	sequence  uint64
	selection uint64
	// A reveal belongs to this selection. Repeated clicks on that same
	// frame must also invalidate a queued automatic reveal.
	source       *scienceDebugSource
	sourceSerial uint64
	// nextID hands out row ids; it only grows, so an id is never reused.
	nextID int
}

// The next expression replaces its predecessor immediately. Cancel only
// page requests for that result, leaving the other scopes and watches alone.
func (v *debugVariables) clearEvaluationTree() {
	if v.evaluation == nil {
		return
	}
	v.cancelResultReads(v.evaluation.resultOf)
	v.evaluation = nil
	v.version++
}

func (v *debugVariables) cancelResultReads(owner *debugWatchEntry) {
	if owner == nil {
		return
	}
	for id, op := range v.pending {
		if op.resultRead == owner {
			v.takePending(id)
		}
	}
	if v.selected != nil && v.selected.resultOf == owner {
		v.selected = nil
	}
}

// A new frame can reuse a reference from the same stop. Keep operation IDs
// unique, including when the user switches back before the first reply.
func (v *debugVariables) reset() {
	v.closeRTable()
	v.cancelSource()
	v.discardSelectionRequests()
	for id, op := range v.pending {
		if !op.stopScoped {
			v.takePending(id)
		}
	}
	*v = debugVariables{
		json: v.json, pending: v.pending, nextID: v.nextID, tree: v.tree,
		sequence: v.sequence, selection: v.selection + 1,
	}
}

func (v *debugVariables) cancelPending() {
	v.closeRTable()
	v.cancelSource()
	v.discardSelectionRequests()
	for id := range v.pending {
		v.takePending(id)
	}
}

// Unlike a passive inspection, changing a breakpoint would still affect
// execution after leaving this session. Discard that intent with the frame.
func (v *debugVariables) discardSelectionRequests() {
	for id, op := range v.pending {
		if op.discard != nil {
			v.takePending(id)
			op.discard()
		}
	}
}

func (v *debugVariables) takePending(id string) (*debugOperationHandlers, bool) {
	op, ok := v.pending[id]
	if ok {
		op.timer.Stop()
		op.cancel()
		delete(v.pending, id)
	}
	return op, ok
}

// debugVariableKey fingerprints a child by what identifies it on screen.
func debugVariableKey(name, value, typeName, evaluateName string, ref int64) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d", name, value, typeName, evaluateName, ref)
}

// flatten lists the visible rows in tree order.
func (v *debugVariables) flatten() []*debugVarNode {
	rows := v.rows[:0]
	var walk func(nodes []*debugVarNode)
	walk = func(nodes []*debugVarNode) {
		for _, node := range nodes {
			rows = append(rows, node)
			if node.expanded && node.container != nil {
				walk(node.container.nodes)
				container := node.container
				if container.loading || container.failure != "" || (container.planned && !container.complete) {
					if container.status == nil {
						container.status = &debugVarNode{moreFor: node}
					}
					container.status.depth = node.depth + 1
					rows = append(rows, container.status)
				}
			}
		}
	}
	walk(v.visibleScopes())
	v.rows = rows
	return rows
}

// visibleScopes are the scopes the current tab lists: the registers on the Registers tab, every other scope
// on the Variables tab.
func (v *debugVariables) visibleScopes() []*debugVarNode {
	shown := make([]*debugVarNode, 0, len(v.scopes)+len(v.watchRoots)+1)
	if !v.registersView {
		shown = append(shown, v.watchRoots...)
	}
	if v.evaluation != nil && !v.registersView {
		shown = append(shown, v.evaluation)
	}
	for _, scope := range v.scopes {
		if scope.registers == v.registersView {
			shown = append(shown, scope)
		}
	}
	return shown
}

// registersScope is the adapter's registers scope, nil when it reports none.
func (v *debugVariables) registersScope() *debugVarNode {
	i := slices.IndexFunc(v.scopes, func(scope *debugVarNode) bool { return scope.registers })
	if i < 0 {
		return nil
	}
	return v.scopes[i]
}

// debugOperationHandlers are what happens to one operation's answer. failed is
// optional: without it a refused request is shown as the Variables section's
// failure and nothing else changes.
type debugOperationHandlers struct {
	// A typed expression can change local bindings. A refresh can discard
	// old scope and variable reads, never user evaluations or watches.
	localRead, repl bool
	resultRead      *debugWatchEntry
	// A stop-scoped reply remains valid across frame selections.
	stopScoped bool
	// A response to work submitted before an Ark timeout need not mean
	// that the blocked evaluation has finished.
	rInspection   bool
	afterRTimeout string
	// Only for requests tied to the visible session and frame. Called on
	// selection loss instead of done or failed, exactly once.
	discard func()
	done    func(*App, core.DebugOperationResult)
	failed  func(a *App, message string, transport bool)
	timer   *time.Timer
	// Invalidate work waiting for the session lock before a subsequent
	// frame can reuse a variablesReference or receive an evaluation.
	cancel context.CancelFunc
}

// debugOperation queues one session operation and registers the handlers of its
// result. The operation ID is how Core correlates the answer, so the handlers
// are stored before the request is sent. A caller that replaces or removes
// an entry can discard its pending operation by the returned ID.
func (a *App) debugOperation(p *project, label string, call func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error), handlers debugOperationHandlers) string {
	if p == nil || p.debug.activeSession() == nil {
		return ""
	}
	session := p.debug.activeSession()
	vars := &p.debug.vars
	vars.sequence++
	operationID := fmt.Sprintf("%s%s-%s-%d", debugFrameOperationPrefix, session.id, label, vars.sequence)
	if vars.pending == nil {
		vars.pending = make(map[string]*debugOperationHandlers)
	}
	if p.debug.pausedRStop() {
		// A nested browser can replace the original stop before evaluate
		// replies. In that case the new stack and thread requests time out.
		switch label {
		case "evaluate", "stackTrace", "threads", "scopes", "variables":
			handlers.rInspection = true
			handlers.afterRTimeout = p.debug.rTimeoutID
		}
	}
	// The background task ends once it writes the request. A silent adapter
	// can leave the reply outstanding well beyond that worker's lifetime.
	handlers.timer = time.AfterFunc(debugOperationTimeout, func() {
		if !session.stopped.Load() {
			a.post(func(a *App) {
				a.finishDebugOperationError(p, session, operationID, context.DeadlineExceeded)
			})
		}
	})
	vars.pending[operationID] = &handlers
	handlers.cancel = a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		if session.stopped.Load() || ctx.Err() != nil {
			return nil
		}
		update, err := call(ctx, session, operationID)
		if err != nil {
			return func(a *App) {
				a.finishDebugOperationError(p, session, operationID, err)
			}
		}
		if err := session.writeFrames(update.OutboundFrames); err != nil {
			return func(a *App) { a.finishDebugError(p, session, err) }
		}
		a.postDebugUpdate(p, session, update)
		return nil
	})
	return operationID
}

// finishDebugOperationError shows a failed inspect or edit without ending the
// session: the adapter is still there, only this request was refused.
func (a *App) finishDebugOperationError(p *project, session *debugSession, operationID string, err error) {
	if a.project != p || !p.debug.hasSession(session) {
		return
	}
	defer p.debug.bindSession(session)()
	handlers, ok := p.debug.vars.takePending(operationID)
	if !ok {
		return
	}
	message := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		message = a.text.Debug.TimedOut
		if handlers.rInspection && p.debug.pausedRStop() {
			p.debug.rTimeoutID = operationID
			a.backgroundFailed("debug_inspection", context.DeadlineExceeded)
		}
	}
	handlers.reject(a, p, message, true)
}

func (h debugOperationHandlers) reject(a *App, p *project, message string, transport bool) {
	if message == "" {
		message = a.text.Debug.Failed
	}
	if h.failed != nil {
		h.failed(a, message, transport)
		return
	}
	p.debug.vars.failure = message
}

// Only stackTrace and scopes own the loading indicator. For example, a
// rejected exceptionInfo can arrive while scopes are still outstanding.
func (v *debugVariables) inspectionFailed(_ *App, message string, _ bool) {
	v.loading, v.failure = false, message
}

// completeDebugOperation hands a finished operation's result to its handler and
// reports whether it belongs to a frame inspection.
func (a *App) completeDebugOperation(p *project, event core.DebugEvent) bool {
	handlers, ok := p.debug.vars.takePending(event.OperationID)
	if id := p.debug.rTimeoutID; id != "" && (event.OperationID == id || ok && handlers.afterRTimeout == id) {
		// A late R error is still a reply. Core's local timeout, cancellation
		// and stale reference events do not confirm the current stop is usable.
		if event.Type == "operationCompleted" && event.Result != nil ||
			event.Type == "operationFailed" && event.Code == "adapterRejected" {
			p.debug.rTimeoutID = ""
		}
	}
	if !ok {
		// A late refusal for a discarded frame is not a session failure.
		return strings.HasPrefix(event.OperationID, debugFrameOperationPrefix)
	}
	switch event.Type {
	case "operationCompleted":
		if event.Result == nil {
			handlers.reject(a, p, a.text.Debug.Failed, false)
		} else if handlers.done != nil {
			handlers.done(a, *event.Result)
		}
	case "operationFailed":
		handlers.reject(a, p, event.Message, false)
	}
	return true
}

// activateDebugFrame handles a stack row click. Even a second click on the
// same frame replaces a pending source reveal, without repeating evaluations.
func (a *App) activateDebugFrame(p *project, session *debugSession, selection uint64, index int) {
	d := &p.debug
	if a.project != p || session == nil || d.activeSession() != session || d.state != "paused" || d.resumingRFrame() ||
		d.vars.selection != selection || index < 0 || index >= len(d.frames) {
		return
	}
	if index != d.vars.frame {
		a.selectDebugFrame(p, index)
	} else {
		d.vars.cancelSource()
	}
	frame := d.frames[index]
	if frame.SourcePath == "" || session.sourcePathEdited(p, frame.SourcePath) || a.openScienceDebugFrame(p, session, frame) {
		return
	}
	// Explicitly selected library files and other adapters keep the regular
	// editor open action.
	a.openFileAtPosition(p, frame.SourcePath, int(max(1, frame.Line)-1), 0)
}

// selectDebugFrame loads the selected frame once for both a new stack and
// an explicit selection. Never replay a one-off evaluation on another frame.
func (a *App) selectDebugFrame(p *project, index int) {
	d := &p.debug
	if d.activeSession() == nil || index < 0 || index >= len(d.frames) {
		return
	}
	d.vars.reset()
	d.watch.valuesCleared()
	// The disassembly and memory belong to the frame shown before; the tab that shows them
	// loads them again for this one.
	d.disassembly.reset()
	d.memory.reset()
	d.vars.frame = index
	a.refreshDebugWatches(p)
	a.inspectDebugScopes(p)
}

// Retrying an unanswered scope request keeps the user's evaluations intact.
func (a *App) inspectDebugScopes(p *project) {
	d := &p.debug
	index := d.vars.frame
	if d.activeSession() == nil || d.state != "paused" || index < 0 || index >= len(d.frames) {
		return
	}
	d.vars.loading, d.vars.failure = true, ""
	frameID := d.frames[index].ID
	a.debugOperation(p, "scopes", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{SessionID: session.id, OperationID: operationID, Kind: "scopes", FrameID: &frameID})
	}, debugOperationHandlers{localRead: true, failed: d.vars.inspectionFailed, done: func(a *App, result core.DebugOperationResult) {
		p.debug.vars.loading = false
		if p.debug.vars.frame != index || result.Kind != "scopes" {
			return
		}
		scopes := make([]*debugVarNode, 0, len(result.Scopes))
		for _, scope := range result.Scopes {
			scopes = append(scopes, &debugVarNode{
				name: scope.Name, ref: scope.VariablesReference, named: scope.NamedVariables, indexed: scope.IndexedVariables,
				scope: true, expensive: scope.Expensive, registers: scope.PresentationHint == "registers",
				locals: scope.PresentationHint == "locals",
			})
		}
		p.debug.vars.scopes = scopes
		p.debug.vars.version++
		// The locals open by themselves; an expensive scope waits for the user.
		for _, scope := range scopes {
			if !scope.expensive {
				a.expandDebugNode(p, scope)
				break
			}
		}
	}})
}

// expandDebugNode opens a row and loads its first page of children.
func (a *App) expandDebugNode(p *project, node *debugVarNode) {
	if node.ref <= 0 || !p.debug.vars.currentResult(node) {
		return
	}
	node.expanded = true
	p.debug.vars.version++
	if node.container == nil {
		node.container = &debugVarContainer{ref: node.ref, seen: make(map[string]int)}
	}
	a.loadDebugContainer(p, node)
}

// collapseDebugNode closes a row; its loaded children are kept for the next open.
func (a *App) collapseDebugNode(p *project, node *debugVarNode) {
	if node.resultOf != nil && node.resultOf.tree == node {
		p.debug.vars.hideWatchRoot(node)
	}
	node.expanded = false
	p.debug.vars.version++
}

// loadDebugContainer asks for the next page of a node's children: the first call
// plans the cursor through Core, every later one follows the cursor's next window.
func (a *App) loadDebugContainer(p *project, node *debugVarNode) {
	container := node.container
	if container == nil || container.loading || container.complete || p.debug.activeSession() == nil || !p.debug.vars.currentResult(node) {
		return
	}
	// A page plan may finish after Continue or a new console input was
	// requested. Do not inspect a result handle across that boundary.
	if node.resultOf != nil && (!p.trust.allowed() || !p.debug.currentRFrame() || p.debug.localInputPending()) {
		return
	}
	container.loading, container.failure = true, ""
	session := p.debug.activeSession()
	if !container.planned {
		selection := p.debug.vars.selection
		a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
			state, err := a.kernel.PlanDebugVariablePage(ctx, container.ref, node.named, node.indexed, debugVariablePageSize)
			return func(a *App) {
				if a.project != p || !p.debug.hasSession(session) {
					return
				}
				defer p.debug.bindSession(session)()
				if p.debug.vars.selection != selection || !p.debug.vars.currentResult(node) {
					return
				}
				container.loading = false
				if err != nil {
					container.failure = err.Error()
					return
				}
				container.page, container.planned = state, true
				a.loadDebugContainer(p, node)
			}
		})
		return
	}
	if container.page.Next == nil {
		container.loading, container.complete = false, true
		return
	}
	requested := *container.page.Next
	start, count, reference := int64(requested.Start), int64(requested.Count), container.ref
	a.debugOperation(p, "variables", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID: session.id, OperationID: operationID, Kind: "variables",
			VariablesReference: &reference, VariableFilter: requested.Filter, Start: &start, Count: &count,
		})
	}, debugOperationHandlers{localRead: true, resultRead: node.resultOf, done: func(a *App, result core.DebugOperationResult) {
		if result.Kind != "variables" {
			container.loading = false
			return
		}
		a.reduceDebugVariablePage(p, node, requested, result.Variables)
	}, failed: func(a *App, message string, _ bool) {
		container.loading, container.failure = false, message
	}})
}

// reduceDebugVariablePage lets Core decide whether a returned page is kept and
// whether the container is exhausted.
func (a *App) reduceDebugVariablePage(p *project, node *debugVarNode, requested core.DebugVariablePageRequest, page []core.DebugVariable) {
	container, session := node.container, p.debug.activeSession()
	items := make([]core.DebugVariablePageItem, 0, len(page))
	fresh := uint64(0)
	for _, variable := range page {
		items = append(items, core.DebugVariablePageItem{
			Name: variable.Name, Value: variable.Value, Type: variable.Type,
			EvaluateName: variable.EvaluateName, VariablesReference: variable.VariablesReference,
		})
		key := debugVariableKey(variable.Name, variable.Value, variable.Type, variable.EvaluateName, variable.VariablesReference)
		if _, known := container.seen[key]; !known {
			fresh++
		}
	}
	state := container.page
	selection := p.debug.vars.selection
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		accept, next, err := a.kernel.ReduceDebugVariablePage(ctx, state, requested, items, fresh)
		return func(a *App) {
			if a.project != p || !p.debug.hasSession(session) {
				return
			}
			defer p.debug.bindSession(session)()
			if p.debug.vars.selection != selection || !p.debug.vars.currentResult(node) {
				return
			}
			container.loading = false
			if err != nil {
				container.failure = err.Error()
				return
			}
			container.page = next
			if accept {
				first := len(container.nodes)
				for _, variable := range page {
					key := debugVariableKey(variable.Name, variable.Value, variable.Type, variable.EvaluateName, variable.VariablesReference)
					if index, known := container.seen[key]; !known {
						container.seen[key] = len(container.nodes)
					} else if node.resultOf == nil || index < first {
						container.omittedDuplicate = true
						continue
					}
					container.nodes = append(container.nodes, &debugVarNode{
						name: variable.Name, value: variable.Value, typeName: variable.Type, evaluateName: variable.EvaluateName,
						ref: variable.VariablesReference, named: variable.NamedVariables, indexed: variable.IndexedVariables,
						parentRef: container.ref, parent: node, depth: node.depth + 1, resultOf: node.resultOf,
					})
				}
				p.debug.vars.version++
			}
			if next.Next == nil {
				container.complete = true
			}
		}
	})
}

// canEditDebugVariable reports whether the selected row can be given a new
// value: Core allows setVariable only while paused and when the adapter
// advertised it, so the host only mirrors that rule to enable the control.
func canEditDebugVariable(d *debugState, node *debugVarNode) bool {
	return node != nil && node.resultOf == nil && !node.scope && node.parentRef > 0 && d.state == "paused" &&
		d.capabilities != nil && d.capabilities.SupportsSetVariable
}

// setDebugVariable replaces the selected variable's value in its container.
func (a *App) setDebugVariable(p *project, node *debugVarNode, text string) {
	if !canEditDebugVariable(&p.debug, node) {
		return
	}
	text = strings.TrimSpace(text)
	parent, name := node.parentRef, node.name
	a.debugOperation(p, "setVariable", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.SetDebugVariable(ctx, session.id, operationID, parent, name, text)
	}, debugOperationHandlers{done: func(a *App, result core.DebugOperationResult) {
		if result.Kind != "setVariable" || result.Variable == nil {
			return
		}
		replaced := result.Variable
		node.value, node.typeName, node.ref = replaced.Value, replaced.Type, replaced.VariablesReference
		node.named, node.indexed = replaced.NamedVariables, replaced.IndexedVariables
		// The old children described the old value.
		node.expanded, node.container = false, nil
		p.debug.vars.version++
	}})
}
