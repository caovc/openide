package workbench

import (
	"slices"
	"strconv"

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
	a.revealRBreakpointLine(p, r.path, r.breakpoint.line, surface)
}

func (a *App) revealRBreakpointLine(p *project, path string, line int64, surface actionSurface) {
	p.panels.breakpointsOpen = false
	a.performed("debug.breakpoint.jumpToSource", surface)
	a.openFileAtPosition(p, path, int(max(line-1, 0)), 0)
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

// Pin the report and the source that were under the menu, including when
// the adapter reuses a breakpoint ID after replacing all points in a file.
type debugRBoundLine struct {
	session                   *debugSession
	generation, serial, trust uint64
	script                    debugScriptVersion
	report                    *int64
	id, line                  int64
}

func (a *App) rBoundLine(p *project, r debugBreakpointRow) debugRBoundLine {
	if !a.localScienceBuild(p) || !p.trust.allowed() || p.trust.asking || !p.panels.breakpointsOpen ||
		p.debug.breakpointEdit.open || p.debug.muted || r.breakpoint.disabled || !r.ark(p) || !r.current(p) {
		return debugRBoundLine{}
	}
	d := &p.debug
	s := d.activeSession()
	if s == nil || s.stopped.Load() || s.generation != d.generation || s.ambiguousSource(r.path) != "" {
		return debugRBoundLine{}
	}
	b := s.bindings.reports[r.path][r.breakpoint.line]
	line := verifiedRLine(b, r.breakpoint.line)
	if line <= 0 || line == r.breakpoint.line || b.SourcePath != r.path || b.RequestedLine == nil || *b.RequestedLine != r.breakpoint.line {
		return debugRBoundLine{}
	}
	// Never open an unchecked disk copy for an adapter-supplied position.
	// Normal navigation to the user's requested line is always independent.
	tab := p.docs.byPath(r.path)
	script, known := s.bindings.scripts[r.path]
	if !known || script.closed != nil || tab == nil || tab.view == nil || tab.checking || tab.checkFailed || tab.checkPending ||
		!s.availableSourceLine(p, r.path, line, tab) {
		return debugRBoundLine{}
	}
	return debugRBoundLine{session: s, generation: d.generation, serial: d.vars.sourceSerial, trust: p.trust.revision, script: script, report: b.Line, id: b.ID, line: line}
}

func (a *App) rBoundLineMenu(c ui.C, menu *ui.MenuItems, p *project, r debugBreakpointRow, prior *debugRBoundLine) *debugRBoundLine {
	now := a.rBoundLine(p, r)
	if prior == nil {
		prior = &now
	} else if *prior != now {
		// Do not retarget a held click or insert a new command into this menu.
		*prior = debugRBoundLine{}
	}
	if prior.line == 0 {
		return prior
	}
	menu.Separator()
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.jumpBoundLine", map[string]string{"line": strconv.FormatInt(now.line, 10)})
	if menu.Item(label).Clicked() {
		c.After(func() {
			if a.rBoundLine(p, r) == now {
				a.revealRBreakpointLine(p, r.path, now.line, surfaceContextMenu)
			}
		})
	}
	return prior
}
