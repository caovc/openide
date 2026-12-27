package workbench

import (
	"context"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/desktop/internal/treelist"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// Watches are expressions the user evaluates in the paused debuggee. Core owns the DAP
// evaluate request and its result; this file keeps the list and re-evaluates it whenever the
// debuggee stops again, so the values shown always belong to the current stop.

// debugWatchEntry is one expression and the value it last evaluated to.
type debugWatchEntry struct {
	rowID      int
	expression string
	// label is a shorter name for a generated expression. Editing, copying
	// and history always use the expression sent to the selected frame.
	label    string
	tooltip  string
	value    string
	typeName string
	failure  string
	pending  string
	// A watch may have side effects. After an R console evaluation in
	// this frame, keep its previous result until explicitly refreshed.
	request string
	earlier bool
	printed *debugRPrint
	console *debugConsoleResult
	// For an R watch, this root belongs to one reply, not its expression.
	tree *debugVarNode
	// A suspended R edit belongs to this entry, even if two expressions
	// match or a preceding row is removed. Empty text is a valid draft.
	draft *string
}

// debugWatch is the Variables pane's evaluate field, the result it evaluated last, and the
// watch list with its editor.
type debugWatch struct {
	// Removing a row can change another row's index. Keep each pending
	// evaluation attached to the entry, even for identical expressions.
	entries []*debugWatchEntry
	// Reveal an explicitly added R watch once. New values, selection and
	// repainting must not undo manual scrolling.
	revealAdded bool
	input       string
	fieldID     gfx.ID
	// Keep expression text out of hit IDs. The print button changes
	// identity when its input changes between press and release.
	printDraft   string
	printVersion uint64
	// A local completion belongs to one visible, paused R frame.
	completion *debugLocalCompletion
	// evaluated is the expression Enter evaluated in the field and its result; nil before one,
	// and its value is dropped with the stop it belongs to.
	evaluated *debugWatchEntry
	// history is the expressions evaluated in this session, oldest first and without repeats, and
	// pick is what the recent-expressions picker chose last.
	history []string
	pick    string
	recall  *debugLocalRecall
	// Generated R watches can share a long lookup prefix. Keep the
	// human-readable path only while its exact expression is in history.
	historyLabels map[string]string
	// editOpen shows the watch at editIndex as a field holding edit. editFocus asks for the
	// keyboard on the next paint. Only adapters other than R submit on blur.
	editExplicit bool
	editNumber   uint64
	editOpen     bool
	editIndex    int
	edit         ui.Field
	editFocus    bool
	editFocused  bool
}

// beginEdit turns the watch at index into a field holding its expression.
func (w *debugWatch) beginEdit(index int) {
	if index < 0 || index >= len(w.entries) {
		return
	}
	w.suspendREdit()
	w.editNumber++
	w.editOpen, w.editIndex, w.editFocus, w.editFocused = true, index, true, false
	entry := w.entries[index]
	if entry.draft != nil {
		w.edit.SetText(*entry.draft)
		entry.draft = nil
	} else {
		w.edit.SetText(entry.expression)
	}
	// The same field edits every watch. Undo must stop at this entry's
	// starting text, even when the previous edit was suspended or cancelled.
	w.edit.GetEditor().ClearHistory()
}

// Keep typing in an R watch separate from registering executable code.
// Moving to another watch or frame shows the committed expression there.
// Editing the same entry again restores its unsent text.
func (w *debugWatch) suspendREdit() {
	if !w.editExplicit || !w.editOpen {
		return
	}
	entry := w.entries[w.editIndex]
	// Save only accepted input if a frame or watch changes during IME composition.
	if text := w.edit.GetEditor().CommittedString(); text != entry.expression {
		entry.draft = &text
	}
	w.endEdit()
}

// endEdit closes the field without changing the watch.
func (w *debugWatch) endEdit() {
	w.editOpen, w.editFocus, w.editFocused, w.editExplicit = false, false, false, false
}

// maxWatchHistory bounds the recent expressions the picker offers.
const maxWatchHistory = 20

// rememberExpression moves an evaluated expression to the end of the history.
func (w *debugWatch) rememberExpression(expression string) {
	w.history = slices.DeleteFunc(w.history, func(item string) bool { return item == expression })
	w.history = append(w.history, expression)
	if len(w.history) > maxWatchHistory {
		delete(w.historyLabels, w.history[0])
		w.history = w.history[len(w.history)-maxWatchHistory:]
	}
}

// Preserve the draft across a change of stop, frame or session. A field
// that had focus in the old view must not submit on the next paint just
// because focus moved to a different debugger control.
func (w *debugWatch) leaveView() {
	w.suspendREdit()
	w.completion = nil
	w.editFocus, w.editFocused = false, false
	if w.evaluated != nil && w.evaluated.printed != nil {
		w.evaluated.printed.open = false
	}
}

// valuesCleared drops the values of one stop but keeps the expressions: the next stop
// evaluates them again.
func (w *debugWatch) valuesCleared() {
	w.leaveView()
	for _, entry := range w.entries {
		*entry = debugWatchEntry{expression: entry.expression, label: entry.label, tooltip: entry.tooltip, draft: entry.draft}
	}
	w.evaluated = nil
}

// addDebugWatch adds the typed expression as a watch and, while the debuggee is paused,
// evaluates it at the current frame; a watch added while it runs is evaluated at the next stop.
func (a *App) addDebugWatch(p *project) {
	d := &p.debug
	expression := strings.TrimSpace(d.watch.input)
	if expression == "" || d.resumingRFrame() {
		return
	}
	a.performed("debug.watch.add", surfaceButton)
	d.watch.completion = nil
	d.watch.recall = nil
	d.watch.input = ""
	a.addDebugWatchExpression(p, expression, "")
}

// Adding a variable from its menu leaves the user's draft in the field.
func (a *App) addDebugWatchExpression(p *project, expression, label string) {
	d := &p.debug
	if d.resumingRFrame() {
		return
	}
	d.watch.entries = append(d.watch.entries, &debugWatchEntry{expression: expression, label: label})
	d.watch.revealAdded = d.rWatchSession() != nil
	d.watch.rememberExpression(expression)
	if label != "" {
		if d.watch.historyLabels == nil {
			d.watch.historyLabels = make(map[string]string)
		}
		d.watch.historyLabels[expression] = label
	}
	if d.activeSession() != nil && d.state == "paused" {
		a.evaluateDebugWatch(p, len(d.watch.entries)-1)
	}
}

// evaluateDebugInput evaluates the typed expression once at the selected frame with the DAP
// "repl" context, the way IntelliJ IDEA's Evaluate field does, and keeps the expression in the
// field so it can be changed and evaluated again.
func (a *App) evaluateDebugInput(p *project) {
	d := &p.debug
	w := &d.watch
	expression := strings.TrimSpace(w.input)
	if expression == "" || d.activeSession() == nil || d.state != "paused" || d.resumingRFrame() || len(d.frames) == 0 {
		return
	}
	w.recall = nil
	w.rememberExpression(expression)
	a.evaluateDebugOnce(p, expression, false)
}

// An editor selection shares the one-off result and variable refresh
// with typed code. Keep it out of the field's single-line input history.
func (a *App) evaluateDebugOnce(p *project, expression string, printResult bool) *debugWatchEntry {
	w := &p.debug.watch
	a.performed("debug.evaluate", surfaceButton)
	w.completion = nil
	p.debug.vars.clearEvaluationTree()
	entry := &debugWatchEntry{expression: expression, label: w.historyLabels[expression]}
	w.evaluated = entry
	if printResult {
		entry.printed = &debugRPrint{open: true}
	}
	entry.request = a.evaluateDebugExpression(p, entry, "repl", func(value core.DebugVariable, failure string) {
		if w.evaluated != entry {
			return
		}
		entry.value, entry.typeName, entry.failure = value.Value, value.Type, failure
		if entry.printed != nil {
			content := &entry.printed.content
			content.ReadOnly = true
			content.SetText(entry.printedText())
			content.Select(0, 0)
		}
		// Ark returns only a short summary for lists and data frames.
		// Keep the reference for explicit expansion without replaying R.
		if value.VariablesReference > 0 && p.debug.pausedRFrame() {
			v := &p.debug.vars
			v.filter = nil
			v.evaluation = &debugVarNode{
				name: i18n.Shared(a.language(), "desktop.science.debug.evaluationResult"),
				ref:  value.VariablesReference, named: value.NamedVariables, indexed: value.IndexedVariables,
				scope: true, resultOf: entry,
			}
			v.version++
			v.tree.ScrollTo(0, ui.ListStart)
		}
	})
	return entry
}

// removeDebugWatch drops one expression.
func (a *App) removeDebugWatch(p *project, index int) {
	d := &p.debug
	if index < 0 || index >= len(d.watch.entries) {
		return
	}
	d.vars.takePending(d.watch.entries[index].pending)
	d.vars.clearWatchTree(d.watch.entries[index])
	d.watch.entries = slices.Delete(d.watch.entries, index, index+1)
	if w := &d.watch; w.editOpen {
		switch {
		case index == w.editIndex:
			w.endEdit()
		case index < w.editIndex:
			w.editIndex--
		}
	}
}

// commitDebugWatchEdit replaces the edited watch's expression with the field's text and
// evaluates it at the current frame. An empty or unchanged text keeps the watch as it was.
func (a *App) commitDebugWatchEdit(p *project) {
	d := &p.debug
	w := &d.watch
	if d.resumingRFrame() {
		// A blur during Continue must not commit itself on a later paint
		// after that command is rejected. Keep the editable draft.
		w.editFocused = false
		return
	}
	if !w.editOpen {
		return
	}
	index := w.editIndex
	w.endEdit()
	expression := strings.TrimSpace(w.edit.Text())
	if index < 0 || index >= len(w.entries) || expression == "" || expression == w.entries[index].expression {
		return
	}
	d.vars.takePending(w.entries[index].pending)
	d.vars.clearWatchTree(w.entries[index])
	w.entries[index] = &debugWatchEntry{expression: expression}
	w.rememberExpression(expression)
	if d.activeSession() != nil && d.state == "paused" {
		a.evaluateDebugWatch(p, index)
	}
}

// refreshDebugWatches evaluates every watch against the selected frame.
func (a *App) refreshDebugWatches(p *project) {
	d := &p.debug
	if d.activeSession() == nil || d.state != "paused" || len(d.watch.entries) == 0 || len(d.frames) == 0 {
		return
	}
	for index := range d.watch.entries {
		a.evaluateDebugWatch(p, index)
	}
}

// evaluateDebugWatch evaluates one watch with the DAP "watch" context at the selected frame.
func (a *App) evaluateDebugWatch(p *project, index int) {
	d := &p.debug
	if index < 0 || index >= len(d.watch.entries) || d.resumingRFrame() {
		return
	}
	entry := d.watch.entries[index]
	d.vars.takePending(entry.pending)
	d.vars.clearWatchTree(entry)
	if entry.earlier {
		entry.value, entry.typeName, entry.failure, entry.earlier = "", "", "", false
	}
	entry.pending = a.evaluateDebugExpression(p, entry, "watch", func(value core.DebugVariable, failure string) {
		entry.pending = ""
		entry.value, entry.typeName, entry.failure = value.Value, value.Type, failure
		if !entry.earlier && failure == "" && value.VariablesReference > 0 && d.pausedRFrame() {
			entry.tree = &debugVarNode{
				name: entry.watchTreeTitle(a.language()), ref: value.VariablesReference,
				named: value.NamedVariables, indexed: value.IndexedVariables, scope: true, resultOf: entry,
			}
		}
	})
	entry.request = entry.pending
	entry.rowID = 0
}

// All entry points use the same validation before issuing one DAP request.
// A local rejection never started an operation or changed a binding.
func (a *App) evaluateDebugExpression(p *project, entry *debugWatchEntry, dapContext string, done func(core.DebugVariable, string)) string {
	d := &p.debug
	if d.activeSession() == nil || len(d.frames) == 0 {
		return ""
	}
	expression := entry.expression
	if d.activeSession().adapterID == integrations.R.DebugAdapterID {
		code, printCommand := strings.CutPrefix(expression, "/print ")
		// Generated lookups run their control flow in a private environment.
		// Their labels and history apply only to an exact, unedited source.
		if entry.label == "" && d.watch.historyLabels[expression] == "" {
			var ok bool
			code, ok = rcode.PausedExpression(code)
			if !ok {
				done(core.DebugVariable{}, i18n.Shared(a.language(), "desktop.science.debug.frameControl"))
				return ""
			}
		}
		expression = code
		if printCommand || entry.printed != nil {
			expression = "/print " + code
		}
	}
	frameIndex := d.vars.frame
	if frameIndex < 0 || frameIndex >= len(d.frames) {
		frameIndex = 0
	}
	frameID := d.frames[frameIndex].ID
	repl := dapContext == "repl"
	finish := func(value core.DebugVariable, failure string, transport bool) {
		done(value, failure)
		if !repl || !d.pausedRFrame() {
			return
		}
		// A watch started before this command could still be waiting
		// for its reply. A late answer must keep the same warning.
		for _, entry := range d.watch.entries {
			if entry.request != "" {
				entry.earlier = true
				d.vars.clearWatchTree(entry)
			}
		}
		// Even a failed R expression can have changed a binding before
		// raising an error. A transport failure does not warrant a retry.
		if !transport && d.vars.refreshLocals == nil {
			d.vars.refreshLocals = func() { a.refreshScienceDebugLocals(p, true) }
		}
		if refresh := d.vars.refreshLocals; refresh != nil && d.queuedResume == nil {
			refresh()
		}
	}
	return a.debugOperation(p, "evaluate", func(ctx context.Context, session *debugSession, operationID string) (core.DebugUpdate, error) {
		return a.kernel.InspectDebug(ctx, core.DebugInspectRequest{
			SessionID:   session.id,
			OperationID: operationID,
			Kind:        "evaluate",
			FrameID:     &frameID,
			Expression:  expression,
			Context:     dapContext,
		})
	}, debugOperationHandlers{repl: repl, done: func(a *App, result core.DebugOperationResult) {
		if result.Kind != "evaluate" || result.Variable == nil {
			finish(core.DebugVariable{}, a.text.Debug.EvaluateFailed, false)
			return
		}
		finish(*result.Variable, "", false)
	}, failed: func(_ *App, message string, transport bool) {
		finish(core.DebugVariable{}, message, transport)
	}})
}

// debugEvaluateField declares the field over the variables, IntelliJ IDEA's: Enter evaluates
// the expression at the selected frame and Primary+Shift+Enter adds it as a watch. The
// expressions of this session are offered beside it, and the last result is shown under it.
func (a *App) debugEvaluateField(c ui.C, p *project) {
	w := &p.debug.watch
	evaluate, watch := shortcuts.Keycaps(debugEvaluateChord), shortcuts.Keycaps(debugAddWatchChord)
	placeholder := i18n.SharedFormat(a.language(), "desktop.debug.evaluatePlaceholder", map[string]string{
		"evaluate": evaluate,
		"watch":    watch,
	})
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(6).PadX(8).Children(func() {
		field := ui.TextField(c.Key("watchInput"), &w.input, placeholder, placeholder).Grow(1).MinWidth(0)
		if w.historyLabels[w.input] != "" {
			field.Tooltip(w.input)
		}
		w.fieldID = field.N().ID
		a.debugLocalChoices(c, p, field)
		field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			if event.Release || !isDebugAddWatch(event) {
				return gfx.EventResult{}
			}
			a.addDebugWatch(p)
			return gfx.EventResult{Handled: true, Repaint: true}
		})
		if field.Submitted() && !p.debug.resumingRFrame() {
			current, input := a.debugViewActionGuard(p), w.input
			c.After(func() {
				if current() && w.input == input {
					a.evaluateDebugInput(p)
				}
			})
		}
		if len(w.history) > 0 {
			// The recent expressions of this session: choosing one fills the field, to be
			// evaluated as typed.
			history := ui.Select(c.Key("watchHistory"), &w.pick, w.history, func(expression string) string {
				// Distinguish a generated lookup from typing the same path
				// as ordinary R code. The picker still inserts the exact source.
				if label := w.historyLabels[expression]; label != "" {
					return label + " · " + a.text.Debug.Watches
				}
				return expression
			}).
				Label(a.text.Debug.Watches).Width(140).Shrink(0)
			if p.debug.currentRFrame() {
				history.Placeholder(i18n.Shared(a.language(), "native.history")).Width(100)
			}
			if w.pick != "" {
				w.completion = nil
				w.recall = nil
				w.input, w.pick = w.pick, ""
			}
		}
		// The header is declared before this field consumes typing or a
		// history pick. Refresh the print action and its draft identity
		// together, even if the pointer never moves after the edit.
		if p.debug.pausedRFrame() && w.printDraft != w.input {
			a.invalidator.Invalidate()
		}
	})
	if entry := w.evaluated; entry != nil {
		// The result is read once, so it is shown whole: a long value or reason, such as the
		// debugger saying it ran the expression in another language, wraps over more lines.
		session := p.debug.rWatchSession()
		result := func() {
			row := ui.Row(c.Key("evaluated")).FillWidth().MinHeight(debugRowHeight).Shrink(0).Items(ui.Start).Gap(6).PadX(10)
			if session != nil {
				row.HitWith(ui.ID(c.Key("evaluation-copy")), entry.expression, gfx.HitOptions{SkipFocus: true})
			}
			row.Children(func() {
				if p.debug.pendingRExpression(entry) {
					ui.Spinner(c).Size(treelist.Icon, treelist.Icon).Shrink(0).MarginTop(debugIconInset)
				} else {
					icon, tint := icons.Variable, a.colors.Accent
					if session != nil && entry.typeName != "" && entry.failure == "" && entry.printed == nil {
						icon, tint = a.debugRTypeIcon(entry.typeName)
					}
					ui.Icon(c, icon).Size(treelist.Icon, treelist.Icon).Shrink(0).MarginTop(debugIconInset).Color(tint)
				}
				a.debugWatchText(c, &p.debug, entry, true)
				if entry.printed != nil {
					title := i18n.Shared(a.language(), "desktop.science.debug.printedOutput")
					if ui.Button(c.Part("printed"), title).Ghost().Icon(icons.ScrollText).IconOnly().Size(20, 20).Shrink(0).Tooltip(title).Clicked() {
						entry.printed.open = true
					}
				}
			})
			if session != nil {
				a.debugEvaluationMenu(c, row, p, entry)
			}
		}
		if session == nil {
			result()
		} else {
			// The next evaluation starts at its own first line.
			ui.Scroll(c.Key("r-result-" + entry.request)).Scrollbars().
				FillWidth().MaxHeight(debugRowHeight * 2).Shrink(1).Children(result)
			if entry.printed != nil && entry.printed.open {
				a.debugSciencePrintDialog(c, p, entry)
			}
		}
	}
}

func (d *debugState) rWatchSession() *debugSession {
	if session := d.activeSession(); session != nil && session.adapterID == integrations.R.DebugAdapterID {
		return session
	}
	return nil
}

// An outstanding evaluation can belong to a different input or to an
// earlier value of the same expression. Only mark the displayed request.
func (d *debugState) pendingRExpression(entry *debugWatchEntry) bool {
	return entry.request != "" && d.rWatchSession() != nil && d.vars.pending[entry.request] != nil
}

// debugEvaluateChord evaluates the expression in the field once.
var debugEvaluateChord = keymap.Chord{Key: gfx.KeyEnter}

// debugAddWatchChord adds the evaluate field's expression as a watch: ⇧⌘↵ on macOS, as in
// IntelliJ IDEA, and Ctrl+Shift+Enter elsewhere.
var debugAddWatchChord = keymap.Chord{Modifiers: keymap.Primary | gfx.ModifierShift, Key: gfx.KeyEnter}

// isDebugAddWatch reports whether event presses debugAddWatchChord.
func isDebugAddWatch(event gfx.KeyEvent) bool {
	chord, ok := keymap.FromEvent(event)
	return ok && chord.Key == gfx.KeyEnter &&
		chord.Modifiers&(gfx.ModifierShift|gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierMeta) == debugAddWatchChord.Modifiers
}

// A watch row starts its items at the top so a reason or value that wraps grows it down, and
// places them where a one-line row of debugRowHeight centres them: the icon debugIconInset
// down, and each line of text debugTextLeading tall, debugTextInset down.
const (
	debugTextLeading = 18
	debugTextInset   = (debugRowHeight - debugTextLeading) / 2
	debugIconInset   = (debugRowHeight - treelist.Icon) / 2
)

// debugRowText sets a text of a watch row on the lines debugTextLeading lays out.
func debugRowText(text ui.Box) ui.Box {
	return text.FontSize(12.5).LineHeight(debugTextLeading).MarginY(debugTextInset)
}

// debugWatchText declares an expression with its result as IntelliJ IDEA writes it,
// "expression = {type} value", or with the reason it has none. The reason always wraps to be
// read whole; whole wraps the value too, where watches keep theirs to one line as IntelliJ
// IDEA does.
func (a *App) debugWatchText(c ui.C, d *debugState, entry *debugWatchEntry, whole bool) {
	rSession := d.rWatchSession() != nil
	if entry.label != "" {
		if entry.tooltip == "" {
			entry.tooltip = entry.label + "\n" + entry.expression
		}
		debugRowText(ui.Text(c, entry.label)).MaxWidth(180).Shrink(1).Ellipsis().OverflowTooltip(entry.tooltip).
			Color(treelist.Text(a.colors.Dark)).Weight(gfx.WeightMedium)
	} else if rSession {
		// Keep a long or multiline expression from pushing its value and
		// the remove button outside the pane. Leave the hit label, edit
		// field, clipboard and tooltip on the full expression.
		name := debugExpressionPreview(entry.expression)
		label := debugRowText(ui.Text(c, name)).MaxWidth(180).MinWidth(0).Shrink(2).Ellipsis().
			Color(treelist.Text(a.colors.Dark)).Weight(gfx.WeightMedium)
		if name != entry.expression {
			label.OverflowTooltip(entry.expression)
		} else {
			label.EllipsisTooltip(true)
		}
	} else {
		debugRowText(ui.Text(c, entry.expression)).Shrink(0).Color(treelist.Text(a.colors.Dark)).Weight(gfx.WeightMedium)
	}
	switch {
	case d.pendingRExpression(entry):
		debugRowText(ui.Text(c, i18n.Shared(a.language(), "desktop.science.debug.evaluating"))).
			Shrink(0).Color(a.colors.Subtle)
	case entry.printed != nil:
		// Format the full table or model only in the read-only viewer.
		// A long printout must not crowd out the action that reopens it.
		tint := a.colors.Text
		if entry.failure != "" {
			tint = a.theme.Danger
		}
		debugRowText(ui.Text(c, debugExpressionPreview(entry.printedText()))).
			Grow(1).MinWidth(0).Shrink(1).Color(tint).Mono().Ellipsis()
	case entry.failure != "":
		debugRowText(ui.Wrap(c, entry.failure)).Grow(1).Shrink(1).Color(a.theme.Danger)
	case entry.value != "" || entry.typeName != "":
		debugRowText(ui.Text(c, "=")).Shrink(0).Color(a.colors.Subtle)
		if label := debugTypeCaption(entry.typeName, entry.value, rSession); label != "" {
			kind := debugRowText(ui.Text(c, label)).Shrink(0).Color(a.colors.Subtle)
			if rSession {
				kind.MaxWidth(110).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			}
		}
		if whole {
			debugRowText(ui.Wrap(c, entry.value)).Grow(1).Shrink(1).Color(a.colors.Text).Mono()
			return
		}
		value := debugRowText(ui.Text(c, entry.value)).Shrink(1).Color(a.colors.Text).Ellipsis().Mono()
		if rSession {
			// Give a short result priority over the expression and type.
			// In particular, a stale result should remain readable beside
			// the refresh action. Avoid measuring long values a second time.
			width := float32(48)
			if len(entry.value) <= 24 {
				width = min(width, c.Canvas().TextWidthStyle(entry.value, gfx.TextStyle{Size: 12.5, Mono: true})+1)
			}
			value.MinWidth(width).EllipsisTooltip(true)
		}
	}
}

// Editing and removing watches are valid while running too. Validate
// the exact entry, since another watch can move into its slot before
// the callback runs, even one with an identical expression.
func (a *App) debugWatchAction(p *project, index int, action func()) func() {
	w := &p.debug.watch
	current, entry := a.debugViewActionGuard(p), w.entries[index]
	return func() {
		if current() && index < len(w.entries) && w.entries[index] == entry {
			action()
		}
	}
}

func (e *debugWatchEntry) refreshLabel(lang i18n.Language, menu bool) string {
	name := e.label
	if name == "" {
		name = e.expression
	}
	if menu {
		name = debugExpressionPreview(name)
	}
	return i18n.SharedFormat(lang, "desktop.science.debug.refreshWatch", map[string]string{"expression": name})
}

func (a *App) refreshEarlierRWatch(p *project, index int) func() {
	return a.refreshRWatch(p, index, surfaceButton)
}

// The button only applies to earlier results. The menu can also retry a
// failed expression or refresh one watch without running its neighbours.
func (a *App) refreshRWatch(p *project, index int, surface actionSurface) func() {
	d := &p.debug
	entry := d.watch.entries[index]
	current, request := a.debugVariableActionGuard(p, false), entry.request
	ready := d.currentRFrame() && p.trust.allowed() && entry.pending == ""
	return func() {
		if !ready || !current() || !d.currentRFrame() || !p.trust.allowed() || index >= len(d.watch.entries) ||
			d.watch.entries[index] != entry || entry.pending != "" || entry.request != request || surface == surfaceButton && !entry.earlier {
			return
		}
		a.performed("debug.watch.refresh", surface)
		entry.value, entry.typeName, entry.failure, entry.earlier = "", "", "", false
		a.evaluateDebugWatch(p, index)
	}
}

// debugWatchView declares the watches over the variables, each with its value at the current
// stop: a double click edits one in place and its button removes it.
func (a *App) debugWatchView(c ui.C, p *project) {
	t, d := a.text.Debug, &p.debug
	w := &d.watch
	if d.activeSession() == nil {
		w.endEdit()
	}
	if len(w.entries) == 0 {
		return
	}
	session := d.rWatchSession()
	var rows ui.Box
	if session != nil {
		// The frame's locals still need space when several watches have
		// been added or one reports a long reason.
		rows = ui.Scroll(c.Key("r-watches-" + session.id)).Scrollbars().
			FillWidth().MaxHeight(debugRowHeight*3 + 4).Shrink(1)
		if w.revealAdded {
			rows.ScrollState().ScrollToEnd()
			w.revealAdded = false
		}
	} else {
		rows = ui.Column(c).FillWidth().Shrink(0)
	}
	rows.Children(func() {
		for index := range w.entries {
			if w.editOpen && w.editIndex == index {
				ui.Row(c.Key("watchEditRow")).FillWidth().Height(debugRowHeight + 4).Shrink(0).Items(ui.Center).PadX(8).Children(func() {
					a.debugWatchEditField(c, p)
				})
				continue
			}
			entry := w.entries[index]
			key := index
			if session != nil {
				// A press belongs to this displayed result, even if an
				// identical expression moves into its slot before release.
				// A watch added while running has no operation ID yet.
				if entry.rowID == 0 {
					d.vars.nextID++
					entry.rowID = d.vars.nextID
				}
				key = entry.rowID
			}
			// Continue may still be queued or declined. As long as the
			// old value is on screen, retain its warning. busyRLocals
			// separately prevents replaying it during the transition.
			earlier := entry.earlier && entry.pending == "" && d.pausedRFrame()
			var row ui.Box
			if earlier {
				row = ui.Container(c.KeyInt(key)).Row()
			} else {
				row = ui.Row(c.KeyInt(key))
			}
			row.FillWidth().MinHeight(debugRowHeight).Shrink(0).Items(ui.Start).Gap(6).PadX(10).
				Hover(ui.Look{}.Background(a.colors.Hover))
			row.Children(func() {
				row.HitWith(ui.ID(c.Part("watch")), entry.expression, gfx.HitOptions{SkipFocus: true})
				if session != nil && entry.draft != nil {
					label := i18n.Shared(a.language(), "desktop.science.debug.resumeWatchEdit")
					if a.runToolButton(c.Part("resumeEdit"), label, icons.Pencil, a.colors.Accent, false) {
						c.After(a.debugWatchAction(p, index, func() {
							a.performed("debug.watch.edit", surfaceButton)
							w.beginEdit(index)
						}))
					}
				}
				if earlier {
					label := entry.refreshLabel(a.language(), false)
					if a.runToolButton(c.Part("refresh"), label, icons.RefreshCw, a.colors.Warning, d.busyRLocals()) {
						c.After(a.refreshEarlierRWatch(p, index))
					}
				} else if d.pendingRExpression(entry) {
					ui.Spinner(c).Size(treelist.Icon, treelist.Icon).Shrink(0).MarginTop(debugIconInset)
				} else if session != nil && entry.tree != nil {
					a.debugWatchTreeToggle(c.Part("tree"), p, index)
				} else {
					icon, tint := icons.Eye, a.colors.Subtle
					if session != nil && entry.typeName != "" && entry.failure == "" {
						icon, tint = a.debugRTypeIcon(entry.typeName)
					}
					ui.Icon(c, icon).Size(treelist.Icon, treelist.Icon).Shrink(0).MarginTop(debugIconInset).Color(tint)
				}
				status := func() {
					debugRowText(ui.Text(c, i18n.Shared(a.language(), "desktop.science.debug.earlierWatch"))).
						Shrink(0).Color(a.colors.Warning)
				}
				result := func() { a.debugWatchText(c, d, entry, false) }
				if earlier && !c.AtLeast(ui.Width(280)) {
					// At the split pane's minimum width, an inline warning
					// leaves only an ellipsis for the expression.
					ui.Column(c.Part("details")).Grow(1).MinWidth(0).Shrink(1).Children(func() {
						status()
						ui.Row(c).FillWidth().Items(ui.Start).Gap(4).Children(result)
					})
				} else {
					if earlier {
						status()
					}
					result()
					ui.Spacer(c)
				}
				if _, clicked := a.toolIconButton(c.Key("remove"), t.RemoveWatch, icons.X, false, false); clicked {
					c.After(a.debugWatchAction(p, index, func() { a.removeDebugWatch(p, index) }))
				}
			})
			if row.DoubleClicked() {
				c.After(a.debugWatchAction(p, index, func() {
					a.performed("debug.watch.edit", surfaceButton)
					w.beginEdit(index)
				}))
			}
			a.debugWatchMenu(c, row, p, index)
		}
	})
	ui.Divider(c)
}

func (a *App) submitDebugWatchEdit(p *project) func() {
	w := &p.debug.watch
	index, number, draft := w.editIndex, w.editNumber, w.edit.Text()
	r, trust := p.debug.rWatchSession() != nil, p.trust.revision
	ready := !p.debug.resumingRFrame() && (!r || p.trust.allowed())
	return a.debugWatchAction(p, index, func() {
		if w.editOpen && w.editIndex == index && w.editNumber == number && w.edit.Text() == draft {
			if !ready || r && (!p.trust.allowed() || p.trust.revision != trust) {
				w.editFocused = false
				return
			}
			a.commitDebugWatchEdit(p)
		}
	})
}

// Enter commits and Escape cancels. An R watch can change the user's
// session. Clicking the console or the Evaluate field must not run it.
func (a *App) debugWatchEditField(c ui.C, p *project) {
	w := &p.debug.watch
	id := ui.ID(c.Key("watchEdit"))
	canvas := c.Canvas()
	w.editExplicit = p.debug.rWatchSession() != nil
	switch {
	case w.editFocus:
		canvas.RequestFocus(id)
		w.editFocus = false
	case canvas.Focused() == id:
		w.editFocused = true
	case w.editFocused:
		w.editFocused = false
		if !w.editExplicit {
			c.After(a.submitDebugWatchEdit(p))
		}
	}
	label := i18n.Shared(a.language(), "native.editWatch")
	field := ui.TextField(c, &w.edit, label, a.text.Debug.WatchPlaceholder, ui.WithID(id)).FillWidth()
	if w.editExplicit {
		field.Tooltip(i18n.Shared(a.language(), "desktop.science.debug.watchEditHint"))
	}
	field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
		if event.Key != gfx.KeyEscape || w.edit.GetEditor().CompositionActive() {
			return gfx.EventResult{}
		}
		w.endEdit()
		return gfx.EventResult{Handled: true, Repaint: true}
	})
	if field.Submitted() && !w.edit.GetEditor().CompositionActive() {
		c.After(a.submitDebugWatchEdit(p))
	}
}
