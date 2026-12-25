package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// The debugger in the editor's gutter, as the earlier client's editor showed it: a file's line
// breakpoints are drawn over the line numbers, a press on a line number adds or removes the
// line's breakpoint, and while the debuggee is paused the line of the selected frame is tinted.
// The marks are worked out before each paint, into buffers the document keeps, and handed to the
// view only when they change, so an idle frame allocates nothing for them.

// debugExecutionAlpha is how strongly the paused line is tinted with the accent color.
const debugExecutionAlpha = 0.28

// debugGutter is what the view of one document was last given of the debugger.
type debugGutter struct {
	// shown are the breakpoints handed to the view, next the ones being worked out.
	shown, next []editorview.Breakpoint
	// execution is the zero-based paused line handed to the view, -1 for none, and executionSet
	// says the view has been told anything at all.
	execution    int
	executionSet bool
	// click toggles a line's breakpoint; it is made once for the document.
	click func(line int)
}

func (a *App) debugBreakpointHover(p *project, d *document, line int) string {
	if d.languageID != "r" {
		return ""
	}
	points := p.debug.breakpoints[d.path]
	i, found := breakpointIndex(points, int64(line+1))
	if !found {
		return ""
	}
	text, _ := a.breakpointStatus(p, d.path, points[i])
	if p.debug.muted && !points[i].disabled {
		text = i18n.Shared(a.language(), "desktop.debug.breakpoint.muted")
	}
	return a.debugBreakpointDetails(p, d.path, points[i], text)
}

// applyDebugGutter gives the view of d the file's breakpoints and the paused line when they
// changed, and lets a press on a line number toggle a breakpoint in a file that can have one.
func (a *App) applyDebugGutter(p *project, d *document) {
	g := &d.debugGutter
	syntaxOnly := d.syntaxOnly()
	if d.virtual || p.standalone || syntaxOnly {
		d.view.SetBreakpointClick(nil)
	} else {
		if g.click == nil {
			g.click = func(line int) {
				// A rename keeps this document and its gutter alive.
				if d.syntaxOnly() || d.virtual || p.standalone {
					return
				}
				a.performed("debug.gutter.toggleBreakpoint", surfaceButton)
				a.toggleBreakpointAt(p, d.path, int64(line+1))
			}
		}
		d.view.SetBreakpointClick(g.click)
	}
	g.next = g.next[:0]
	points := p.debug.breakpoints[d.path]
	if syntaxOnly {
		points = nil
	}
	session := p.debug.activeSession()
	edited := session.sourceEdited(d)
	ambiguous := !edited && session.ambiguousSource(d.path) != ""
	var reports map[int64]core.DebugBreakpoint
	if session != nil && !edited {
		reports = session.bindings.reports[d.path]
	}
	for _, point := range points {
		disabled := point.disabled || p.debug.muted
		status := editorview.BreakpointSet
		if !disabled && (session != nil || d.languageID == "r") {
			status = debugBreakpointMark(reports[point.line])
			if ambiguous {
				status = editorview.BreakpointRejected
			}
		}
		g.next = append(g.next, editorview.Breakpoint{
			Line:        int(point.line - 1),
			Disabled:    disabled,
			Status:      status,
			Conditional: point.condition != "" || point.hitCondition != "",
			Log:         point.logMessage != "",
		})
	}
	if !slices.Equal(g.next, g.shown) {
		g.shown, g.next = g.next, g.shown
		d.view.SetBreakpoints(g.shown)
	}
	execution := -1
	if !syntaxOnly && !edited {
		execution = debugExecutionLine(&p.debug, d.path)
	}
	if g.executionSet && execution == g.execution {
		return
	}
	g.execution, g.executionSet = execution, true
	if execution < 0 {
		d.view.SetLineHighlights(nil)
		return
	}
	tint := a.colors.Accent
	tint.Alpha *= debugExecutionAlpha
	d.view.SetLineHighlights([]editorview.LineHighlight{{StartLine: execution, EndLine: execution, Color: tint}})
}

// debugExecutionLine is the zero-based line of path the debuggee is paused at in the selected
// frame, or -1.
func debugExecutionLine(d *debugState, path string) int {
	if d.state != "paused" || len(d.frames) == 0 {
		return -1
	}
	index := d.vars.frame
	if index < 0 || index >= len(d.frames) {
		index = 0
	}
	frame := d.frames[index]
	if frame.SourcePath != path || frame.Line < 1 {
		return -1
	}
	return int(frame.Line - 1)
}
