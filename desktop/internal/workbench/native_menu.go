package workbench

import (
	"maps"
	"slices"

	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// nativeMenuBar belongs to the window, not to its first project. The only
// references installed in the OS are to this router and menu item identities.
// In particular no command closure retains a project, selection or interpreter.
type nativeMenuBar struct {
	sessions *windowSessions
	set      func([]app.Menu) error
	catalog  func(*App) []desktopMenu
	ready    bool
	inactive bool
	dirty    bool
	state    nativeMenuState
	code     nativeMenuCode
	keys     shortcuts.Overrides
	items    []nativeMenuItem
}

// bindNativeMenu wraps the main window only on macOS. The system app and
// Window menus remain Viva's, including when another window takes focus.
func (s *windowSessions) bindNativeMenu(config *app.Config, set func([]app.Menu) error) *nativeMenuBar {
	m := &nativeMenuBar{sessions: s, set: set, catalog: (*App).desktopMenus}
	paint, lost, activate, closed := config.Paint, config.OnFocusLost, config.OnActivate, config.OnClosed
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		paint(canvas, size)
		// The frame has now resolved keyboard focus, overlays and the visible tab.
		m.refresh()
	}
	config.OnFocusLost = func() gfx.EventResult {
		m.inactive = true
		result := lost()
		m.refresh()
		return result
	}
	config.OnActivate = func() {
		activate()
		m.inactive = false
		m.refresh()
	}
	config.OnClosed = func() {
		m.inactive = true
		m.refresh()
		m.ready = false
		closed()
	}
	return m
}

func (m *nativeMenuBar) start() {
	m.ready = true
	m.refresh()
}

func (m *nativeMenuBar) active() *App {
	a := m.sessions.active
	if !m.ready || m.inactive || m.sessions.closing || a == nil || a.windowInactive {
		return nil
	}
	return a
}

func (m *nativeMenuBar) refresh() {
	a := m.active()
	var next nativeMenuState
	var keys shortcuts.Overrides
	if a != nil {
		next = a.nativeMenuState(&m.code)
		keys = a.settings.Keymap
	} else {
		m.code = nativeMenuCode{}
	}
	if !m.dirty && m.state == next && maps.EqualFunc(m.keys, keys, slices.Equal[[]string]) {
		return
	}
	m.dirty = false
	m.state, m.keys = next, cloneSettingsBindings(keys)
	var items []nativeMenuItem
	if a != nil {
		for _, menu := range m.catalog(a) {
			items = append(items, nativeMenuItem{heading: true, title: systemTitle(menu.title)})
			for _, c := range menu.items {
				items = append(items, a.nativeMenuItem(c))
			}
		}
	}
	// e.g. two different project tabs can have exactly the same commands.
	// Replacing the AppKit menu hierarchy in that case would disturb tracking.
	if slices.Equal(items, m.items) {
		return
	}
	if err := m.set(m.render(items)); err != nil {
		m.sessions.active.operationFailed("native_menu_bar", err)
		return
	}
	m.items = items
	if a != nil && a.application != nil {
		a.arrangeApplicationMenu()
	}
}

// A flat, comparable snapshot includes the command ID even if two plugin
// actions have the same visible title. Empty IDs are separators or headings.
type nativeMenuItem struct {
	id, title    string
	heading      bool
	disabled     bool
	checked      bool
	shortcut     keymap.Chord
	consoleDebug debugConsoleTarget
}

func (a *App) nativeMenuItem(c command) nativeMenuItem {
	item := nativeMenuItem{id: c.id, title: systemTitle(c.title)}
	if c.id == "" {
		return item
	}
	item.disabled = !c.runnable() || a.closingProject || a.overlay.trappedFocus
	switch c.id {
	case "theme.light", "theme.dark", "theme.system", "language.en", "language.zh":
		item.checked = !c.enabled
	case "window.fullscreen":
		item.checked = a.fullscreen
	case debugSelectionCommandID:
		if !item.disabled {
			shown, ok := a.debugMenuSelection(a.project)
			if !ok || a.project.debug.busyRLocals() {
				item.disabled = true
				break
			}
			item.consoleDebug = debugConsoleIdentity(a.project, shown.doc)
			item.consoleDebug.selection = shown.controlKey()
		}
	case debugConsoleCommandID:
		if !item.disabled {
			item.consoleDebug = a.debugConsoleTarget(a.project, a.selectedEditorDocument())
			item.disabled = item.consoleDebug.kernel == ""
		}
	case "editor.vimMode":
		item.checked = a.settings.VimMode
	case "science.layoutR", "science.layoutSAS":
		item.checked = a.scienceProfileChecked(c.id)
	case sciencework.CommandScript, sciencework.CommandNotebook:
		item.checked = a.scienceWorkChecked(c.id)
	}
	if mods, key := desktopEditorChord(c.id); key != "" {
		// A search field, console or terminal may own the keyboard while a
		// document is visible. Never redirect its edits into that document.
		d := a.selectedEditorDocument()
		item.disabled = item.disabled || d == nil || d.id != a.editorFocus || d.view == nil || d.caretView().IsComposing()
		item.shortcut, _ = keymap.Parse(mods, key)
	} else if key := a.scienceRScriptKey(c.id); c.shortcut != "" && key.Char != 0 {
		// Keep script-only accelerators out of other text inputs.
		if d := a.selectedEditorDocument(); scienceRScriptDocument(a.project, d) && a.editorFocus == d.id && !d.view.IsComposing() {
			item.shortcut = key
		}
	} else if digit, ok := sciencework.FocusCommandDigit(c.id); ok {
		if chord, parsed := keymap.Parse(gfx.ModifierControl, digit); parsed {
			item.shortcut = chord
		}
	} else if action, ok := shortcuts.Find(c.id); ok {
		// Viva routes a menu chord to the focused control before OnSelect.
		// Named keys and mouse gestures stay with the normal handlers.
		for _, chord := range a.settings.Keymap.Effective(action) {
			if chord.Char != 0 {
				item.shortcut = chord
				break
			}
		}
	}
	if item.disabled {
		item.shortcut = keymap.Chord{}
	}
	return item
}

func (m *nativeMenuBar) render(items []nativeMenuItem) []app.Menu {
	var menus []app.Menu
	for _, item := range items {
		if item.heading {
			menus = append(menus, app.Menu{Title: item.title})
			continue
		}
		row := app.MenuBarItem{Title: item.title, Separator: item.id == "", Disabled: item.disabled,
			Checked: item.checked, Shortcut: item.shortcut}
		if !row.Separator && !row.Disabled {
			row.OnSelect = func() gfx.EventResult { return m.selectItem(item) }
		}
		menu := &menus[len(menus)-1]
		menu.Items = append(menu.Items, row)
	}
	return menus
}

func (m *nativeMenuBar) selectItem(item nativeMenuItem) gfx.EventResult {
	a := m.active()
	if a == nil || a.overlay.trappedFocus || a.closingProject || item.disabled || item.id == "" {
		return gfx.EventResult{}
	}
	// Reload even if the appearance is unchanged. For example, an indexed
	// editor action can now have a new title, or Stop a new session handle.
	for _, menu := range m.catalog(a) {
		for _, c := range menu.items {
			if c.id != item.id || a.nativeMenuItem(c) != item {
				continue
			}
			// The command can change a pending state before the corresponding
			// UI change is visible, e.g. requesting all doc comments rendered.
			m.dirty = true
			a.within(operation{}, func(a *App) { a.runCommand(c, surfaceMenu) })
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	return gfx.EventResult{}
}
