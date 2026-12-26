package workbench

import (
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Ark does not advertise DAP completions. Only use names already fetched
// from this frame. In particular the R console has a different environment.
type debugLocalCompletion struct {
	session            *debugSession
	frameID            int64
	selection, version uint64
	field              gfx.ID
	focus              bool
	choices            scienceConsoleSuggestions
}

// A pending Continue still belongs to the same stop. A REPL reply for it
// can invalidate displayed results, but must not start another read yet.
func (d *debugState) pausedRStop() bool {
	session := d.activeSession()
	return session != nil && session.adapterID == integrations.R.DebugAdapterID && !session.stopped.Load() &&
		d.state == "paused"
}

func (d *debugState) pausedRFrame() bool {
	return d.pausedRStop() && d.vars.frame >= 0 && d.vars.frame < len(d.frames) &&
		!d.resumedThreads[d.selectedThread]
}

func (d *debugState) currentRFrame() bool {
	return d.queuedResume == nil && d.resumeID == "" && d.pausedRFrame()
}

// Keep the displayed R frame intact while Continue waits for pending
// breakpoints or for a reply that may reject the requested resume.
func (d *debugState) resumingRFrame() bool {
	return (d.queuedResume != nil || d.resumeID != "") && d.rWatchSession() != nil
}

func (d *debugState) localInputPending() bool {
	for _, op := range d.vars.pending {
		if op.repl {
			return true
		}
	}
	return false
}

// The previous tree stays readable while the user runs code. Do not start
// another operation with its references or replay watches during that time.
// Stack retries are also valid before the first frame has arrived.
func (d *debugState) busyRLocals() bool {
	session := d.activeSession()
	return session != nil && session.adapterID == integrations.R.DebugAdapterID &&
		(session.stopped.Load() || d.queuedResume != nil || d.resumeID != "" ||
			d.resumedThreads[d.selectedThread] || d.vars.loading || d.localInputPending())
}

func (d *debugState) hasLocalFrame() bool {
	return d.currentRFrame() && !d.localInputPending() && !d.vars.loading && d.vars.failure == "" && len(d.vars.scopes) > 0
}

func (d *debugState) canRefreshScienceLocals() bool {
	if !d.currentRFrame() || d.vars.loading || d.localInputPending() {
		return false
	}
	for _, scope := range d.vars.scopes {
		if scope.container != nil && scope.container.loading {
			return false
		}
	}
	return true
}

// Ark does not invalidate variables after REPL evaluation. In particular
// an old list reference still returns the old members after reassignment.
// Refresh only the tree, preserving the draft, one-off result and watches.
// Several outstanding submissions share the read after their last reply.
func (a *App) refreshScienceDebugLocals(p *project, afterInput bool) {
	d, v := &p.debug, &p.debug.vars
	if a.project != p || a.closingProject || !p.trust.allowed() || !d.currentRFrame() ||
		d.localInputPending() || !afterInput && !d.canRefreshScienceLocals() {
		return
	}
	for id, op := range v.pending {
		if op.localRead {
			v.takePending(id)
		}
	}
	// Retire asynchronous page plans and reductions, including the ones
	// which no longer have an outstanding DAP operation.
	v.selection++
	v.version++
	v.refreshLocals = nil
	v.scopes, v.rows, v.selected, v.jsonLines = nil, nil, nil, nil
	v.watchRoots = nil
	for _, entry := range d.watch.entries {
		if root := entry.tree; root != nil {
			root.expanded, root.container = false, nil
		}
	}
	if result := v.evaluation; result != nil {
		// A manual refresh cancels in-flight pages. Keep the original
		// value, but let the next expansion start a fresh page plan.
		result.expanded, result.container = false, nil
	}
	v.edit = debugVariableEdit{}
	d.watch.completion = nil
	a.inspectDebugScopes(p)
}

// Ark reports unevaluated arguments as the underlying call or symbol.
func debugLocalType(typ string) (string, bool) {
	switch strings.ToLower(strings.Trim(typ, "<> ")) {
	case "promise", "lazy promise", "active binding", "call", "symbol", "language":
		return "", false
	case "function", "closure":
		// A completion names the binding. It never inserts a call.
		return "", true
	}
	return typ, true
}

// Only direct bindings of this frame's local scopes can own a suggestion.
func (d *debugState) localBindings(yield func(scope, binding *debugVarNode) bool) {
	for _, scope := range d.vars.scopes {
		if !scope.scope || !scope.locals || scope.ref <= 0 || scope.container == nil ||
			scope.container.ref != scope.ref || scope.container.failure != "" {
			continue
		}
		for _, n := range scope.container.nodes {
			if n.scope || n.moreFor != nil || n.parentRef != scope.ref || n.depth != 1 {
				continue
			}
			if !yield(scope, n) {
				return
			}
		}
	}
}

func (d *debugState) localNames(yield func(string, string) bool) {
	for _, n := range d.localBindings {
		if typ, ok := debugLocalType(n.typeName); ok && !yield(n.name, typ) {
			return
		}
	}
}

// Use the same name limits for field actions as for console suggestions.
func debugLocalName(name string) bool {
	return len(name) <= 1024 && validScienceObjectRoot(name) && strings.TrimSpace(name) != "" &&
		strings.IndexFunc(name, unicode.IsControl) < 0
}

// Only an already expanded list or data frame with a complete set of
// children can identify a field by name. Neither completion nor opening
// a context menu should fetch or evaluate additional variables.
func (n *debugVarNode) loadedLocalObject() bool {
	if n == nil || !n.expanded || n.ref <= 0 {
		return false
	}
	switch strings.Trim(n.typeName, "<> ") {
	case "list", "data.frame":
	default:
		return false
	}
	c := n.container
	return c != nil && c.ref == n.ref && c.complete && !c.loading && c.failure == "" && !c.omittedDuplicate && len(c.nodes) <= 4096
}

func (d *debugState) localObjects(yield func(*debugVarNode) bool) {
	if d.vars.json || d.vars.registersView {
		return
	}
	counts := make(map[string]int)
	for _, n := range d.localBindings {
		counts[n.name]++
	}
	for scope, n := range d.localBindings {
		if !scope.expanded || scope.container.omittedDuplicate || counts[n.name] != 1 ||
			!n.loadedLocalObject() || strings.HasPrefix(n.name, "..") || !debugLocalName(n.name) {
			continue
		}
		if !yield(n) {
			return
		}
	}
}

func (n *debugVarNode) namedFields(yield func(*debugVarNode, string) bool) {
	c := n.container
	// Count the full visible set before matching a prefix. R's $ would
	// otherwise silently choose the first of two equally named columns.
	counts := make(map[string]int, len(c.nodes))
	for _, child := range c.nodes {
		counts[child.name]++
	}
	for _, child := range c.nodes {
		// Ark uses numeric positions for unnamed elements.
		if child.parentRef != c.ref || child.parent != nil && child.parent != n || child.depth != n.depth+1 || child.scope || child.moreFor != nil ||
			counts[child.name] != 1 || strings.Trim(child.name, "0123456789") == "" || !debugLocalName(child.name) {
			continue
		}
		if typ, ok := debugLocalType(child.typeName); ok && !yield(child, typ) {
			return
		}
	}
}

func (n *debugVarNode) ownsLocalField(field *debugVarNode) bool {
	if !n.loadedLocalObject() || field.parentRef != n.ref || field.parent != nil && field.parent != n {
		return false
	}
	for child := range n.namedFields {
		if child == field {
			return true
		}
	}
	return false
}

// Walk only the displayed ancestors. Verify each link, including the
// root's membership in this frame. No DAP request or R evaluation is needed.
func (d *debugState) localFieldPath(field *debugVarNode) []string {
	if field.depth < 2 || field.depth > 16 || !d.hasLocalFrame() {
		return nil
	}
	path := make([]string, field.depth)
	for field.depth > 2 {
		if !field.parent.ownsLocalField(field) {
			return nil
		}
		path[field.depth-1] = field.name
		field = field.parent
	}
	for root := range d.localObjects {
		if root.ownsLocalField(field) {
			path[0], path[1] = root.name, field.name
			return path
		}
	}
	return nil
}

// Follow exactly the path already typed. A collapsed row or an ambiguous
// name ends the search without expanding nodes or inspecting another frame.
func (d *debugState) localFields(path []string) integrations.ConsoleNames {
	if len(path) == 0 || len(path) >= 16 || !d.hasLocalFrame() {
		return nil
	}
	var object *debugVarNode
	for root := range d.localObjects {
		if root.name == path[0] {
			object = root
			break
		}
	}
	if object == nil {
		return nil
	}
	for _, key := range path[1:] {
		var next *debugVarNode
		for child := range object.namedFields {
			if child.name == key {
				next = child
				break
			}
		}
		if !next.loadedLocalObject() {
			return nil
		}
		object = next
	}
	return func(yield func(string, string) bool) {
		for child, typ := range object.namedFields {
			if !yield(child.name, typ) {
				return
			}
		}
	}
}

func (d *debugState) openLocalCompletion(field gfx.ID, editor *text.Editor) bool {
	d.watch.completion = nil
	if !d.hasLocalFrame() || editor == nil || editor.CompositionActive() || editor.Selection().Start != editor.Selection().End {
		return false
	}
	// Reuse the console's R token boundaries, prefix matching and limits,
	// but keep neither built-in snippets nor argument or history candidates.
	draft, caret := editor.String(), editor.Caret()
	edits := integrations.R.ConsoleSuggestions(draft, editor.ByteOffset(caret), true, integrations.ConsoleScope{
		Variables: d.localNames, Fields: d.localFields,
	})
	items := edits.Items[:0]
	for _, item := range edits.Items {
		switch item.Kind {
		case integrations.ConsoleVariable:
			item.Insert = scienceObjectRootIn(item.Label, "base::environment()")
		case integrations.ConsoleColumn:
			// Keep the console's quoted R field name, with no evaluation.
		default:
			continue
		}
		items = append(items, item)
	}
	edits.Items = items
	d.watch.completion = &debugLocalCompletion{
		session: d.activeSession(), frameID: d.frames[d.vars.frame].ID,
		selection: d.vars.selection, version: d.vars.version, field: field,
		choices: scienceConsoleSuggestions{open: true, draft: draft, caret: caret, edits: edits},
	}
	return true
}

func (m *debugLocalCompletion) current(d *debugState) bool {
	return m != nil && d.watch.completion == m && d.hasLocalFrame() && d.activeSession() == m.session &&
		m.frameID == d.frames[d.vars.frame].ID && m.selection == d.vars.selection && m.version == d.vars.version
}

// A click can be delivered after the debugger has stepped, or after the
// user has moved the caret. Never apply an old edit to another draft.
func (d *debugState) insertLocalCompletion(m *debugLocalCompletion, editor *text.Editor, index int) bool {
	if !m.current(d) {
		return false
	}
	d.watch.completion = nil
	if !m.choices.insert(editor, index) {
		return false
	}
	d.watch.recall = nil
	d.watch.input = editor.String()
	return true
}

func (a *App) debugLocalEditor(id gfx.ID) *text.Editor {
	if input := a.root.TextInput(app.TextInputContext{ID: id}); input != nil {
		return input.Editor
	}
	return nil
}

// The last row is the unsent draft. Keep a snapshot while browsing, so
// adding a watch from a variable's menu cannot displace it. Generated
// lookup expressions remain available by their label in the picker.
type debugLocalRecall struct {
	rows         []string
	index, caret int
}

func (w *debugWatch) recallLocalInput(editor *text.Editor, key gfx.Key) bool {
	if selection := editor.Selection(); selection.Start != selection.End {
		return false
	}
	code := editor.String()
	r := w.recall
	if r != nil && code != r.rows[r.index] {
		// A committed edit is now the user's draft. A cancelled input
		// composition leaves the previous text and the snapshot intact.
		r, w.recall = nil, nil
	}
	if r == nil {
		if key != gfx.KeyUp || len(w.history) == 0 {
			return false
		}
		rows := make([]string, 0, len(w.history)+1)
		for _, expression := range w.history {
			if expression != code && w.historyLabels[expression] == "" {
				rows = append(rows, expression)
			}
		}
		if len(rows) == 0 {
			return false
		}
		r = &debugLocalRecall{rows: append(rows, code), index: len(rows), caret: editor.Caret()}
		w.recall = r
	}
	if key == gfx.KeyUp {
		if r.index == 0 {
			return true
		}
		r.index--
	} else {
		r.index++
	}
	editor.ReplaceRange(text.Range{End: editor.RuneCount()}, r.rows[r.index])
	if r.index == len(r.rows)-1 {
		editor.MoveTo(r.caret, false)
		w.recall = nil
	}
	w.input = editor.String()
	return true
}

// TextField.OnKey excludes Space. Route Ctrl+Space and the popup keys
// before the native text service, only for the focused expression field.
func (a *App) debugLocalKey(event gfx.KeyEvent) bool {
	p, id := a.project, event.Target
	if p == nil || event.Release || id.IsZero() || id != p.debug.watch.fieldID || !a.chrome.isOpen(catalogIndex[itemDebug]) {
		return false
	}
	d := &p.debug
	offered := d.watch.completion
	trigger := event.Modifiers == gfx.ModifierControl && (event.Key == gfx.KeySpace || event.Text == " ")
	browse := offered == nil && event.Modifiers == 0 && (event.Key == gfx.KeyUp || event.Key == gfx.KeyDown)
	if !trigger && !browse && (offered == nil || offered.field != id || event.Modifiers != 0) {
		return false
	}
	editor := a.debugLocalEditor(id)
	if editor == nil || editor.CompositionActive() {
		return false
	}
	if browse {
		return !a.closingProject && p.trust.allowed() && d.section == debugSectionThreads &&
			d.currentRFrame() && d.watch.recallLocalInput(editor, event.Key)
	}
	if trigger {
		if d.busyRLocals() {
			d.watch.completion = nil
			return true
		}
		return d.openLocalCompletion(id, editor)
	}
	switch event.Key {
	case gfx.KeyEscape:
		d.watch.completion = nil
		return true
	case gfx.KeyEnter, gfx.KeyTab:
		d.insertLocalCompletion(offered, editor, offered.choices.selectedSuggestion())
		return true
	}
	return offered.current(d) && offered.choices.navigate(event.Key)
}

func (a *App) debugLocalChoices(c ui.C, p *project, field ui.Box) {
	d := &p.debug
	session := d.activeSession()
	if session == nil || session.adapterID != integrations.R.DebugAdapterID {
		return
	}
	id := field.N().ID
	refresh := i18n.Shared(a.language(), "desktop.science.debug.refreshLocals")
	if a.runToolButton(c.Part("refreshDebugLocals"), refresh, icons.RefreshCw, a.colors.Text, !d.canRefreshScienceLocals()) {
		current := a.debugVariableActionGuard(p, true)
		c.After(func() {
			if current() {
				a.refreshScienceDebugLocals(p, false)
			}
		})
	}
	label := i18n.Shared(a.language(), "desktop.science.debug.completeLocal")
	if a.runToolButton(c.Part("debugLocals"), label, icons.Variable, a.colors.Accent, !d.hasLocalFrame()) {
		// The button takes focus on press. Open the field's popup on
		// the following paint, after the click has finished.
		if d.openLocalCompletion(id, a.debugLocalEditor(id)) {
			d.watch.completion.focus = true
			c.Canvas().RequestFrame()
		}
		return
	}
	m := d.watch.completion
	if m == nil {
		return
	}
	editor := a.debugLocalEditor(id)
	if !m.current(d) || id != m.field || editor == nil {
		d.watch.completion = nil
		return
	}
	if m.focus {
		c.Canvas().RequestFocus(id)
		m.focus = false
	} else if !field.State().Focused {
		d.watch.completion = nil
		return
	}
	if !m.choices.matches(editor) {
		if m.choices.draft == editor.String() || !d.openLocalCompletion(id, editor) {
			d.watch.completion = nil
			return
		}
		m = d.watch.completion
	}
	frame := a.debugFrameLabel(session, d.vars.frame, d.frames[d.vars.frame].Name)
	keys := i18n.Shared(a.language(), "desktop.science.console.manualKeys")
	spec := ui.PopoverSpec{Side: components.PopoverTop, Align: ui.Start, Offset: 4, Width: min(420, max(220, c.Bounds().Width-24)), Padding: 2, Instant: true, KeepOpenOnAnchor: true}
	choices := &m.choices
	if ui.Popover(c.Part("debugLocalChoices"), field, &choices.open, spec, func() {
		ui.Column(c).FillWidth().Children(func() {
			a.scienceConsoleChoices(c, &choices.list, len(choices.edits.Items), frame, keys, func(i int) (gfx.Icon, string, string) {
				item := choices.edits.Items[i]
				if item.Kind == integrations.ConsoleColumn {
					return consoleSuggestionChoice(a.language(), item, item.Source)
				}
				return icons.Variable, item.Label, item.Type
			}, func(index int) {
				if a.project == p && d.insertLocalCompletion(m, editor, index) {
					c.Canvas().RequestFocus(id)
					c.Canvas().RequestFrame()
				}
			}, consoleSnapshotPreview{})
			choices.syncSelection(c)
		})
	}) {
		d.watch.completion = nil
	}
}
