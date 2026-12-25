package workbench

import (
	"strings"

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

func (d *debugState) hasLocalFrame() bool {
	session := d.activeSession()
	return session != nil && session.adapterID == integrations.R.DebugAdapterID &&
		d.state == "paused" && d.vars.frame >= 0 && d.vars.frame < len(d.frames) &&
		!d.vars.loading && d.vars.failure == "" && len(d.vars.scopes) > 0
}

// Do not descend into objects or ask the adapter for another page. Ark
// reports unevaluated arguments as the underlying call or symbol.
func (d *debugState) localNames(yield func(string, string) bool) {
	for _, scope := range d.vars.scopes {
		if !scope.scope || !scope.locals || scope.ref <= 0 || scope.container == nil ||
			scope.container.ref != scope.ref || scope.container.failure != "" {
			continue
		}
		for _, n := range scope.container.nodes {
			if n.scope || n.moreFor != nil || n.parentRef != scope.ref || n.depth != 1 {
				continue
			}
			typ := n.typeName
			switch strings.ToLower(strings.Trim(typ, "<> ")) {
			case "promise", "lazy promise", "active binding", "call", "symbol", "language":
				continue
			case "function", "closure":
				// A completion names the binding. It never inserts a call.
				typ = ""
			}
			if !yield(n.name, typ) {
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
	edits := integrations.R.ConsoleSuggestions(draft, editor.ByteOffset(caret), true, integrations.ConsoleScope{Variables: d.localNames})
	items := edits.Items[:0]
	for _, item := range edits.Items {
		if item.Kind == integrations.ConsoleVariable {
			item.Insert = scienceObjectRootIn(item.Label, "base::environment()")
			items = append(items, item)
		}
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
	d.watch.input = editor.String()
	return true
}

func (a *App) debugLocalEditor(id gfx.ID) *text.Editor {
	if input := a.root.TextInput(app.TextInputContext{ID: id}); input != nil {
		return input.Editor
	}
	return nil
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
	if !trigger && (offered == nil || offered.field != id || event.Modifiers != 0) {
		return false
	}
	editor := a.debugLocalEditor(id)
	if editor == nil || editor.CompositionActive() {
		return false
	}
	if trigger {
		return d.openLocalCompletion(id, editor)
	}
	switch event.Key {
	case gfx.KeyEscape:
		d.watch.completion = nil
		return true
	case gfx.KeyEnter, gfx.KeyTab:
		d.insertLocalCompletion(offered, editor, offered.choices.list.Selected())
		return true
	}
	return offered.current(d) && scienceConsoleNavigate(event.Key, &offered.choices.list, len(offered.choices.edits.Items))
}

func (a *App) debugLocalChoices(c ui.C, p *project, field ui.Box) {
	d := &p.debug
	session := d.activeSession()
	if session == nil || session.adapterID != integrations.R.DebugAdapterID {
		return
	}
	id := field.N().ID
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
				return icons.Variable, item.Label, item.Type
			}, func(index int) {
				if a.project == p && d.insertLocalCompletion(m, editor, index) {
					c.Canvas().RequestFocus(id)
					c.Canvas().RequestFrame()
				}
			}, consoleSnapshotPreview{})
		})
	}) {
		d.watch.completion = nil
	}
}
