package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

// Ark's language server sees the innermost environment throughout a
// browser() stop, even when DAP has selected a caller. Only the top frame
// can use those completions and signature help.
func (a *App) consoleDebugFrame(p *project) bool {
	s, d := &p.science, &p.debug
	return s.debugging != nil && a.hasPausedRDebugger(p) && !p.trust.asking && s.debugging == d.activeSession() &&
		s.debugging.console.matches(p) && !d.busyRLocals()
}

// Never show or accept an answer requested in a different frame. The same
// server and draft can survive a step, a reselection or a return to frame 0.
func (a *App) bindConsoleDebugFrame(p *project) {
	s, d := &p.science, &p.debug
	if s.debugging == nil {
		return
	}
	m := &s.panels.suggestions
	if !m.open && m.ark == nil && m.members == nil && m.signature.pending == nil {
		return
	}
	current := a.debugVariableActionGuard(p, d.vars.frame != 0)
	frame := d.vars.frame
	m.frameCurrent = func() bool {
		return current() && d.vars.frame == frame && a.consoleDebugFrame(p)
	}
}

func (a *App) suggestDebugConsole(p *project, explicit bool) {
	m, d := &p.science.panels.suggestions, &p.debug
	if !a.consoleDebugFrame(p) || !d.hasLocalFrame() {
		m.close()
		return
	}
	editor := p.science.panels.editor
	if explicit && m.members != nil && m.members.generation == m.inputGen && m.matches(editor) {
		return
	}
	// Resolve only exact names in the selected caller. Capture the
	// parsed receiver here but never ask the interpreter while typing.
	var receiver []string
	m.suggestFrom(&integrations.R, editor, explicit, integrations.ConsoleScope{
		Variables: d.localNames, Fields: func(path []string) integrations.ConsoleNames {
			names := d.localFields(path)
			if names == nil {
				names = d.cachedConsoleMembers(path)
			}
			if names == nil && explicit && d.vars.frame > 0 {
				receiver = path
			}
			return names
		},
	})
	if len(receiver) > 0 && !m.open {
		a.requestDebugConsoleMembers(p, receiver)
		return
	}
	a.showDebugConsoleSuggestions(p)
}

func (a *App) showDebugConsoleSuggestions(p *project) {
	m, d := &p.science.panels.suggestions, &p.debug
	if !m.open {
		return
	}
	frame := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": strconv.Itoa(d.vars.frame + 1)})
	for i := range m.edits.Items {
		item := &m.edits.Items[i]
		switch item.Kind {
		case integrations.ConsoleVariable:
			item.Source = frame
		case integrations.ConsoleColumn:
			item.Source = frame + " · " + item.Source
		}
	}
	a.bindConsoleDebugFrame(p)
}
