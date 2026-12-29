package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// The gutter points at a line under the mouse, independently of the caret.
// Keep the original line, options and session across the menu and the new
// breakpoint dialog. Never create a temporary unconditional breakpoint.
type debugRGutterPoint struct {
	path               string
	line               int64
	document, revision int
	generation, trust  uint64
	session            *debugSession
	original           debugBreakpoint
}

func debugRGutterAt(p *project, d *document, line int64) *debugRGutterPoint {
	if scienceSource(p, d) != &integrations.R || d.large || d.scratch || !(debugBreakpointEdit{path: d.path}).usesArk(p) {
		return nil
	}
	target := &debugRGutterPoint{path: d.path, line: line, document: d.id, revision: d.view.Revision(),
		generation: p.debug.generation, trust: p.trust.revision, session: p.debug.activeSession()}
	lines := p.debug.breakpoints[d.path]
	if i, ok := breakpointIndex(lines, line); ok {
		target.original = lines[i]
	}
	return target
}

func (r *debugRGutterPoint) current(a *App, p *project) bool {
	if r == nil {
		return true
	}
	d := p.docs.byPath(r.path)
	if a.project != p || a.closingProject || p.debug.preparing || p.trust.asking || d == nil || p.selectedDocument(d.group) != d ||
		d.view == nil || d.editorComposing() || r.line <= 0 || r.line > int64(d.view.TextSnapshot().LineCount()) ||
		r.session != nil && r.session.stopped.Load() {
		return false
	}
	now := debugRGutterAt(p, d, r.line)
	return now != nil && *now == *r
}

func (a *App) addRGutterPoint(c ui.C, menu *ui.MenuItems, p *project, r *debugRGutterPoint) {
	label := i18n.Shared(a.language(), "desktop.science.debug.addPoint")
	if menu.Item(label).Icon(icons.CircleDot).Disabled(!r.current(a, p)).Clicked() {
		c.After(func() {
			if !r.current(a, p) || p.debug.breakpointEdit.open || r.original.line != 0 {
				return
			}
			a.performed("debug.gutter.addRBreakpoint", surfaceContextMenu)
			p.debug.breakpointEdit = debugBreakpointEdit{open: true, path: r.path, line: r.line, newPoint: r}
		})
	}
}

func (edit *debugBreakpointEdit) canSave(a *App, p *project) bool {
	if !edit.open || !edit.validHitCount(p) {
		return false
	}
	for _, field := range []*ui.Field{&edit.condition, &edit.hitCondition, &edit.logMessage} {
		if editor := field.GetEditor(); editor != nil && editor.CompositionActive() {
			return false
		}
	}
	if edit.newPoint == nil {
		lines := p.debug.breakpoints[edit.path]
		at, found := breakpointIndex(lines, edit.line)
		return found && lines[at] == edit.original
	}
	r := edit.newPoint
	return r.original.line == 0 && r.line == edit.line && r.path == edit.path && r.current(a, p) &&
		(strings.TrimSpace(edit.condition.Text()) != "" || strings.TrimSpace(edit.hitCondition.Text()) != "" || strings.TrimSpace(edit.logMessage.Text()) != "")
}
