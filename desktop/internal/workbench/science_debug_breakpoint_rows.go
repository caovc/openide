package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// The requested line belongs to the user even if the runtime moves its
// executable location. The row goes to that request. Only an explicit
// removal action (including the context menu) may drop its conditions.
func (r debugBreakpointRow) ark(p *project) bool {
	return (debugBreakpointEdit{path: r.path}).usesArk(p)
}

func (r debugBreakpointRow) current(p *project) bool {
	points := p.debug.breakpoints[r.path]
	i, ok := breakpointIndex(points, r.breakpoint.line)
	return ok && points[i] == r.breakpoint
}

// Keep pressed row and delete targets separate across a re-sort, a
// source edit, a replaced condition or a change of debugger.
func bindBreakpointRows(c ui.C, p *project, list *ui.ListState, rows []debugBreakpointRow) {
	state := ui.State[struct {
		rows []debugBreakpointRow
		base uint32
		ark  bool
	}](c, "breakpoint-rows")
	session := p.debug.activeSession()
	ark := session == nil || session.adapterID == integrations.R.DebugAdapterID
	if state.ark != ark || !slices.Equal(state.rows, rows) {
		state.ark, state.rows, state.base = ark, rows, scienceRowKeys(len(rows))
	}
	base := state.base
	list.Key = func(i int) int { return scienceRowKey(base, i) }
}

func (a *App) goToRBreakpoint(p *project, r debugBreakpointRow, surface actionSurface) {
	if a.project != p || a.closingProject || !p.panels.breakpointsOpen || p.debug.breakpointEdit.open || !r.ark(p) || !r.current(p) {
		return
	}
	p.panels.breakpointsOpen = false
	a.performed("debug.breakpoint.jumpToSource", surface)
	a.openFileAtPosition(p, r.path, int(max(r.breakpoint.line-1, 0)), 0)
}

func (a *App) debugRRemoveBreakpoint(row ui.ListRow, p *project, r debugBreakpointRow, location string) {
	label := i18n.Shared(a.language(), "debugger.removeBreakpoint") + " · " + location
	hit := row.C.Canvas().Tree().Feature("r-breakpoint-remove").At(row.Key)
	if ui.Button(row.C.Part("remove"), label).Hit(hit, label).Small().Ghost().Icon(icons.Trash2).
		IconOnly().Size(20, 20).Shrink(0).Color(a.colors.Subtle).Tooltip(label).Clicked() {
		row.C.After(func() {
			if a.project == p && !a.closingProject && p.panels.breakpointsOpen && !p.debug.breakpointEdit.open && r.ark(p) && r.current(p) {
				a.performed("debug.breakpoint.remove", surfaceButton)
				a.removeBreakpoint(p, r.path, r.breakpoint.line)
			}
		})
	}
}
