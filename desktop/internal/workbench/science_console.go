package workbench

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

type scienceConsoleSuggestions struct {
	frameCurrent      func() bool
	members           *debugConsoleMembers
	ark               *scienceConsoleArk
	open, acceptEnter bool
	list              ui.ListState
	// pendingRow is a positive row requested before Viva knows the new
	// list length. Zero uses the current row, or the first when unpainted.
	pendingRow int
	edits      integrations.ConsoleSuggestions
	draft      string
	caret      int
	// inputGen changes when the draft, caret, or prompt changes, and again
	// when a completion or signatureHelp request is issued for that input.
	inputGen uint64
	// signature is the usage line returned for this draft. It is empty when
	// the language service is not attached.
	signature consoleSignature
}

// consoleSignature is one signatureHelp answer. Label and documentation are
// the service's text. prefix, highlighted and suffix split label on the
// parameter span that answer already carried. They stay empty when the
// answer names no parameter, and the popup then draws label as one line.
// candidate is the function the answer belongs to. miss is a function that
// was asked and returned no signature, so the static formals table is not
// substituted and the question is not repeated for this list.
type consoleSignature struct {
	consoleSignatureDetails
	pending         *scienceConsoleArk
	shown           bool
	draft           string
	caret           int
	candidate, miss string
}

func (m *scienceConsoleSuggestions) close() {
	if request := m.members; request != nil {
		m.members = nil
		request.cancel()
	}
	if m.ark != nil {
		m.ark.cancel()
		m.ark = nil
	}
	m.clearSignature()
	m.frameCurrent = nil
	m.signature.miss = ""
	m.open, m.acceptEnter = false, false
	m.pendingRow = 0
	m.edits = integrations.ConsoleSuggestions{}
	m.draft = ""
}

func (m *scienceConsoleSuggestions) clearSignature() {
	if m.signature.pending != nil {
		if cancel := m.signature.pending.cancel; cancel != nil {
			cancel()
		}
		m.signature.pending = nil
	}
	m.signature.hide()
}

func (sig *consoleSignature) hide() {
	sig.shown = false
	sig.consoleSignatureDetails = consoleSignatureDetails{}
	sig.draft = ""
	sig.caret = 0
	sig.candidate = ""
}

func (sig *consoleSignature) current(editor *text.Editor) bool {
	return editor != nil && !editor.CompositionActive() &&
		editor.Selection().Start == editor.Selection().End &&
		editor.Caret() == sig.caret && editor.String() == sig.draft
}

// Check the draft before applying the edit. A space after a comma should
// refresh a visible or in-flight call, never a candidate's preview.
func (m *scienceConsoleSuggestions) signatureInsert(editor *text.Editor, event app.TextEvent) bool {
	if event.Kind != app.TextInsert || editor.CompositionActive() {
		return false
	}
	switch event.Text {
	case "(", ",":
		return true
	case " ":
		sig := &m.signature
		if m.open || sig.candidate != "" {
			return false
		}
		if sig.pending != nil {
			return sig.pending.fresh(m, editor, editor.String())
		}
		return sig.shown && sig.current(editor)
	}
	return false
}

// consoleCandidateFunction is the callable name of a function candidate.
// Names that are not plain identifiers, or pkg::name, are left alone: this
// does not parse formals or invent a call.
func consoleCandidateFunction(item integrations.ConsoleSuggestion) (string, bool) {
	if item.Kind != integrations.ConsoleFunction {
		return "", false
	}
	name := strings.TrimSuffix(item.Label, "()")
	if name == "" || len(name) > 512 || !utf8.ValidString(name) {
		return "", false
	}
	for _, r := range name {
		if r == ':' || r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		return "", false
	}
	return name, true
}

func (m *scienceConsoleSuggestions) current(editor *text.Editor) bool {
	return m.open && m.matches(editor)
}

func (m *scienceConsoleSuggestions) inCurrentFrame() bool {
	return m.frameCurrent == nil || m.frameCurrent()
}

func (m *scienceConsoleSuggestions) matches(editor *text.Editor) bool {
	return m.inCurrentFrame() && editor != nil && !editor.CompositionActive() &&
		editor.Selection().Start == editor.Selection().End &&
		editor.Caret() == m.caret && editor.String() == m.draft
}

// noteInputChange retires every completion and signatureHelp request that was
// issued for an older draft, caret, or prompt.
func (m *scienceConsoleSuggestions) noteInputChange() {
	m.inputGen++
}

func (v *sciencePanels) dropSuggestionsIfPromptChanged(before string, beforeCaret int) {
	editor := v.prompt.GetEditor()
	if editor == nil || (editor.String() == before && editor.Caret() == beforeCaret) {
		return
	}
	v.suggestions.noteInputChange()
	v.suggestions.close()
}

// Only named pages expose columns. Never associate the title of an
// expression preview with a global variable that happens to have that name.
func (v *scienceTables) consoleTables(yield func(string, integrations.ConsoleNames) bool) {
	visit := func(tab *scienceTableTab) bool {
		if tab == nil || tab.page == nil || tab.page.PreviewID != "" {
			return true
		}
		page := tab.page
		return yield(page.Name, func(yieldColumn func(string, string) bool) {
			for _, column := range page.Columns {
				if !yieldColumn(column.Name, column.Type) {
					break
				}
			}
		})
	}
	for _, tab := range v.open {
		if !visit(tab) {
			return
		}
	}
	// A recently closed page stays available through Reopen.
	if tab := v.recent; tab != nil && v.open[tab.member] != tab {
		visit(tab)
	}
}

func (s *scienceState) suggest(explicit bool) {
	v := &s.panels
	s.suggestRInput(&v.suggestions, v.editor, explicit, v.history)
}

func (s *scienceState) suggestRInput(m *scienceConsoleSuggestions, editor *text.Editor, explicit bool, history []string) {
	scope := integrations.ConsoleScope{
		Index:   s.consoleIndex,
		History: history,
		Tables:  s.tables.consoleTables,
		Variables: func(yield func(string, string) bool) {
			for i := range s.objects {
				if !yield(s.objects[i].Name, s.objects[i].Type) {
					break
				}
			}
		},
	}
	m.suggestFrom(s.active(), editor, explicit, scope)
}

func (m *scienceConsoleSuggestions) suggestFrom(provider *integrations.Provider, editor *text.Editor, explicit bool, scope integrations.ConsoleScope) {
	m.close()
	if editor == nil || editor.CompositionActive() || editor.Selection().Start != editor.Selection().End {
		return
	}
	draft, caret := editor.String(), editor.Caret()
	edits := provider.ConsoleSuggestions(draft, editor.ByteOffset(caret), explicit, scope)
	if len(edits.Items) > 0 || explicit && edits.End > 0 {
		m.open, m.draft, m.caret, m.edits = len(edits.Items) > 0, draft, caret, edits
		m.acceptEnter = explicit && m.open
		m.list.Select(0)
		m.list.ScrollTo(0, ui.ListStart)
	}
}

// A Darwin input client can deliver Tab as either a key or an editing
// command. Only consume it for a completion. Empty prompts, indentation,
// selections and composition retain Viva's normal text behavior.
func (s *scienceState) consoleTab(a *App) bool {
	v := &s.panels
	m, editor := &v.suggestions, v.editor
	if s.active() != &integrations.R || editor == nil || editor.CompositionActive() || editor.Selection().Start != editor.Selection().End {
		return false
	}
	if m.current(editor) {
		a.pickConsoleSuggestion(s, m.selectedSuggestion())
		return true
	}
	if !scienceCompletionPrefix(editor) {
		return false
	}
	a.refreshScienceSuggestions(s, true)
	return m.open || m.ark != nil || m.members != nil
}

func scienceCompletionPrefix(editor *text.Editor) bool {
	before := editor.String()[:editor.ByteOffset(editor.Caret())]
	last, _ := utf8.DecodeLastRuneInString(before)
	return unicode.IsLetter(last) || unicode.IsDigit(last) || last == '.' || last == '_' || last == '$' || last == '@' || strings.HasSuffix(before, "::")
}

// Manual Return accepts the selected candidate, including while that request
// is still waiting. An automatic list leaves Return to run the draft.
func (s *scienceState) suggestionEnter(a *App) bool {
	v := &s.panels
	m := &v.suggestions
	if m.acceptEnter && m.current(v.editor) {
		a.pickConsoleSuggestion(s, m.selectedSuggestion())
		return true
	}
	return (m.ark != nil && m.ark.manual || m.members != nil) && m.matches(v.editor)
}

func (a *App) pickConsoleSuggestion(s *scienceState, index int) {
	if a.project == nil || &a.project.science != s || a.closingProject {
		return
	}
	v := &s.panels
	trigger, ask := v.suggestions.signatureAfterCompletion(index)
	if !v.suggestions.insert(v.editor, index) {
		return
	}
	v.depth, v.draft, v.focusConsole = 0, "", true
	if ask && !a.settings.Science.DisableRConsoleSuggestions {
		// Ask about the edited draft. A signature preview for the selected
		// name alone can miss the namespace or a function defined above it.
		a.requestConsoleSignature(s, trigger)
	}
}

// A reply can be accepted before the first paint. Viva does not know the
// list length yet, so the initial Select(0) can still report no selection.
func (m *scienceConsoleSuggestions) selectedSuggestion() int {
	if m.pendingRow > 0 && m.pendingRow < len(m.edits.Items) {
		return m.pendingRow
	}
	return max(0, m.list.Selected())
}

func (m *scienceConsoleSuggestions) navigate(key gfx.Key) bool {
	next, ok := scienceConsoleNext(key, m.selectedSuggestion(), len(m.edits.Items))
	if ok && next >= 0 {
		m.list.Select(next)
		m.list.ScrollIntoView(next)
		m.pendingRow = 0
		if m.list.Selected() != next {
			m.pendingRow = next
		}
	}
	return ok
}

// A previously empty or shorter list clamps Select until ui.List has
// received the new count. Reconcile it once and repaint the highlight.
func (m *scienceConsoleSuggestions) syncSelection(c ui.C) {
	if m.pendingRow > 0 {
		row := m.selectedSuggestion()
		m.pendingRow = 0
		m.list.Select(row)
		m.list.ScrollIntoView(row)
		c.Canvas().RequestFrame()
	}
}

func (m *scienceConsoleSuggestions) signatureAfterCompletion(index int) (string, bool) {
	if index < 0 || index >= len(m.edits.Items) {
		return "", false
	}
	item := m.edits.Items[index]
	if item.InsideCall {
		return "(", true
	}
	// An existing "=" leaves the caret by the name, outside the value.
	return "", item.Kind == integrations.ConsoleArgument && strings.HasSuffix(item.Insert, " = ")
}

func (m *scienceConsoleSuggestions) insert(editor *text.Editor, index int) bool {
	defer m.close()
	if !m.current(editor) || index < 0 || index >= len(m.edits.Items) {
		return false
	}
	item := m.edits.Items[index]
	start, end := m.edits.Start, m.edits.End
	if item.ReplaceSpan {
		start, end = item.ReplaceFrom, item.ReplaceTo
	}
	current := editor.String()
	if start < 0 || end < start || end > len(current) {
		return false
	}
	// ReplaceRange preserves the pre-edit caret in Viva's native undo record.
	target := text.Range{Start: editor.RuneIndex(start), End: editor.RuneIndex(end)}
	editor.ReplaceRange(target, item.Insert)
	if item.InsideCall {
		editor.MoveTo(editor.Caret()-1, false)
	}
	return true
}

type scienceConsoleSearch struct {
	open   bool
	id     gfx.ID
	input  app.TextInput
	field  ui.Field
	list   ui.ListState
	query  string
	depths []int
}

func (v *sciencePanels) openHistory() {
	v.suggestions.close()
	h := &v.search
	h.field.SetText("")
	h.field.GetEditor().ClearHistory()
	h.open, h.depths = true, nil
	v.filterHistory()
}

func (v *sciencePanels) filterHistory() {
	h := &v.search
	query := h.field.Text()
	if h.depths != nil && query == h.query {
		return
	}
	h.query = query
	query = strings.ToLower(strings.TrimSpace(query))
	h.depths = h.depths[:0]
	for depth := 1; depth <= len(v.history); depth++ {
		if query == "" || strings.Contains(strings.ToLower(v.history[len(v.history)-depth]), query) {
			h.depths = append(h.depths, depth)
		}
	}
	h.list.Select(0)
	h.list.ScrollTo(0, ui.ListStart)
}

func (v *sciencePanels) pickHistory(index int, insert bool) {
	h := &v.search
	if !h.open || index < 0 || index >= len(h.depths) || h.field.GetEditor().CompositionActive() {
		return
	}
	depth := h.depths[index]
	editor := v.prompt.GetEditor()
	if editor == nil || editor.CompositionActive() {
		return
	}
	before, beforeCaret := editor.String(), editor.Caret()
	if insert {
		editor.ReplaceRange(editor.Selection(), v.history[len(v.history)-depth])
		v.depth, v.draft = 0, ""
	} else {
		v.recall(depth)
	}
	v.dropSuggestionsIfPromptChanged(before, beforeCaret)
	h.open, v.focusConsole = false, true
}

// Keep Viva's multiline editing, IME, paste and native undo. Native windows
// can deliver Return as a text command instead of a key event.
func (a *App) scienceConsoleInput(id gfx.ID, original *app.TextInput) *app.TextInput {
	p := a.project
	if p == nil || p.scienceProfile() != p.science.active() || !a.chrome.isOpen(catalogIndex[itemScience]) || id.IsZero() || original == nil || original.Editor == nil {
		return original
	}
	v := &p.science.panels
	if h := &v.search; h.open && id == h.id {
		h.input = *original
		h.input.NavigationKeys = true
		return &h.input
	}
	if id != v.fieldID {
		return original
	}
	editor := original.Editor
	v.editor, v.input = editor, *original
	v.input.NavigationKeys = true
	v.input.Editor = nil
	v.input.State = app.TextStateOf(editor)
	v.input.OnEvent = func(event app.TextEvent) (app.TextState, error) {
		m := &v.suggestions
		command := event.Kind == app.TextCommandEvent && !editor.CompositionActive()
		switch {
		case command && event.Command == app.TextInsertTab && p.science.consoleTab(a):
		case command && event.Command == app.TextInsertNewline:
			if !p.science.suggestionEnter(a) {
				a.submitSciencePrompt(p)
			}
		case command && event.Command == app.TextInsertLineBreak && p.science.active() == &integrations.R:
			v.insertConsoleBreak(false)
		default:
			before, beforeCaret := editor.String(), editor.Caret()
			composing := editor.CompositionActive()
			signature := m.signatureInsert(editor, event)
			event.Apply(editor)
			changed := before != editor.String()
			if changed || beforeCaret != editor.Caret() {
				m.noteInputChange()
			}
			// Unmark can commit without changing the latest marked text.
			// Cancellation changes it back. Compare with the recalled line
			// from before the IME started, even if history has rolled over.
			if editor.CompositionActive() {
				if !composing && v.depth > 0 {
					v.markedRecall = before
				}
			} else {
				if composing && v.markedRecall != "" {
					before = v.markedRecall
				}
				v.markedRecall = ""
				if before != editor.String() {
					v.depth, v.draft = 0, ""
				}
			}
			inserted := event.Kind == app.TextInsert && !strings.ContainsAny(event.Text, "\r\n")
			backspace := command && event.Command == app.TextDeleteBackward && m.open
			if changed && !a.settings.Science.DisableRConsoleSuggestions && (inserted || backspace) {
				if signature && a.consoleArkService(p) != nil {
					a.requestConsoleSignature(&p.science, event.Text)
				} else {
					a.refreshScienceSuggestions(&p.science, false)
				}
			} else {
				m.close()
			}
		}
		state := app.TextStateOf(editor)
		state.Redraw = true
		return state, nil
	}
	return &v.input
}

func scienceConsoleNext(key gfx.Key, current, count int) (int, bool) {
	delta := 1
	switch key {
	case gfx.KeyUp:
		delta = -1
	case gfx.KeyDown:
	case gfx.KeyPageUp:
		delta = -scienceConsoleVisibleRows
	case gfx.KeyPageDown:
		delta = scienceConsoleVisibleRows
	default:
		return -1, false
	}
	if count == 0 {
		return -1, true
	}
	return (current + delta%count + count) % count, true
}

func (a *App) scienceConsoleKey(event gfx.KeyEvent) gfx.EventResult {
	p := a.project
	if p == nil || p.scienceProfile() != p.science.active() || !a.chrome.isOpen(catalogIndex[itemScience]) || event.Release || event.Target.IsZero() {
		return gfx.EventResult{}
	}
	v := &p.science.panels
	m, h := &v.suggestions, &v.search
	handled := gfx.EventResult{Handled: true, Repaint: true}
	if h.open && event.Target == h.id && event.Modifiers == 0 {
		if h.field.GetEditor().CompositionActive() {
			return gfx.EventResult{}
		}
		switch {
		case event.Key == gfx.KeyEscape:
			h.open, v.focusConsole = false, true
		case event.Key == gfx.KeyEnter || event.Key == gfx.KeyTab:
			v.pickHistory(h.list.Selected(), event.Key == gfx.KeyTab)
		default:
			next, ok := scienceConsoleNext(event.Key, h.list.Selected(), len(h.depths))
			if !ok {
				return gfx.EventResult{}
			}
			if next >= 0 {
				h.list.Select(next)
				h.list.ScrollIntoView(next)
			}
		}
		return handled
	}
	if event.Target != v.fieldID || v.editor == nil || v.editor.CompositionActive() {
		return gfx.EventResult{}
	}
	if event.Key == gfx.KeyEnter && (event.Modifiers == 0 || event.Modifiers == ui.Primary) {
		repeated := p.science.active() == &integrations.R && p.science.repeatDebugEnter(event.Repeat)
		if event.Modifiers == ui.Primary && !a.scienceRScriptKey("science.run").Valid() {
			return gfx.EventResult{}
		}
		if repeated {
			return gfx.EventResult{Handled: true}
		}
		// Use the focused prompt's own explicit selection. Plain Return,
		// native newline commands and an unselected draft keep their
		// existing behaviour, even if a source editor has a selection.
		if event.Modifiers == ui.Primary && p.science.debugging != nil {
			draft, ready := a.consoleDraftTarget(p)
			if ready && draft.editor == v.editor && draft.span.Start != draft.span.End {
				a.evaluateConsoleDraft(p, draft)
				return handled
			}
		}
	}
	switch {
	case event.Modifiers == gfx.ModifierControl && strings.EqualFold(event.Text, "r") && len(v.history) > 0:
		v.openHistory()
	case event.Modifiers == gfx.ModifierControl && (event.Key == gfx.KeySpace || event.Text == " ") && p.science.active() == &integrations.R:
		a.manualScienceSuggestions(&p.science)
	case event.Modifiers == primaryModifier() && strings.EqualFold(event.Text, "p") && !h.open &&
		v.editor.Selection().Start == v.editor.Selection().End && a.consoleArkService(p) != nil:
		a.requestConsoleSignature(&p.science, "")
	case (m.open || m.ark != nil || m.members != nil || m.signature.shown || m.signature.pending != nil) && event.Modifiers == 0 && event.Key == gfx.KeyEscape:
		m.close()
	case event.Modifiers == 0 && event.Key == gfx.KeyTab && p.science.consoleTab(a):
	case event.Modifiers == 0 && event.Key == gfx.KeyEnter && p.science.suggestionEnter(a):
	case m.open && event.Modifiers == 0 && m.navigate(event.Key):
		m.acceptEnter = true
		a.requestSelectedCandidateSignature(&p.science)
	case event.Key == gfx.KeyEnter && event.Modifiers == ui.Shift && p.science.active() == &integrations.R:
		v.insertConsoleBreak(false)
	case event.Key == gfx.KeyEnter && (event.Modifiers == 0 || event.Modifiers == ui.Primary):
		a.submitSciencePrompt(p)
	case event.Modifiers == 0 && (event.Key == gfx.KeyUp || event.Key == gfx.KeyDown):
		// Preserve vertical cursor movement within a multiline draft.
		sel := v.editor.Selection()
		cursor := v.editor.ByteOffset(v.editor.Caret())
		code := v.editor.String()
		if sel.Start != sel.End {
			return gfx.EventResult{}
		}
		beforeCaret := v.editor.Caret()
		if event.Key == gfx.KeyUp && !strings.Contains(code[:cursor], "\n") {
			v.recall(v.depth + 1)
			v.dropSuggestionsIfPromptChanged(code, beforeCaret)
		} else if event.Key == gfx.KeyDown && !strings.Contains(code[cursor:], "\n") {
			v.recall(v.depth - 1)
			v.dropSuggestionsIfPromptChanged(code, beforeCaret)
		} else {
			return gfx.EventResult{}
		}
	default:
		return gfx.EventResult{}
	}
	return handled
}
