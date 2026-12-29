package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Ark installs breakpoints when the script is sourced. Start a new
// debug run with the extra point. Do not offer a late "Continue to
// here" that could silently resume past an already loaded statement.
type debugRUntil struct {
	point   debugRGutterPoint
	console scienceDebugConsole
}

func (a *App) debugRUntilAt(p *project, d *document, point *debugRGutterPoint) *debugRUntil {
	if point == nil || point.original.line != 0 || !point.current(a, p) || !a.canDebugCurrentRSession(p, d) {
		return nil
	}
	row := int(point.line) - 1
	text := d.view.TextSnapshot()
	from, to := text.LineSpan(row)
	// Do not tokenize the whole script on the window thread. Filter
	// obvious non-statements, leaving binding to the actual interpreter.
	prefix, _ := text.Substring(from, min(from+512, to))
	prefix = strings.TrimLeft(prefix, " \t\f\r")
	if prefix == "" || strings.ContainsAny(prefix[:1], "#{}") {
		return nil
	}
	return &debugRUntil{point: *point, console: scienceDebugConsole{client: p.science.client, generation: p.science.rGeneration, trust: p.trust.revision}}
}

func (until *debugRUntil) current(a *App, p *project, d *document) bool {
	if until == nil {
		return true
	}
	return d != nil && !p.debug.muted && until.console.matches(p) && until.point.original.line == 0 &&
		until.point.path == d.path && until.point.current(a, p) && a.canDebugCurrentRSession(p, d)
}

func (a *App) debugRUntilItem(c ui.C, menu *ui.MenuItems, p *project, until *debugRUntil) {
	if until == nil {
		return
	}
	d := p.docs.byPath(until.point.path)
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.session.until", map[string]string{"line": strconv.FormatInt(until.point.line, 10)})
	hint := i18n.Shared(a.language(), "desktop.science.debug.session.untilHint")
	if p.debug.muted {
		hint = i18n.Shared(a.language(), "desktop.science.debug.session.untilMuted")
	}
	if menu.Item(label).Icon(icons.Bug).Description(hint).Disabled(!until.current(a, p, d)).Clicked() {
		c.After(func() {
			if until.current(a, p, d) {
				a.performed("debug.gutter.until", surfaceContextMenu)
				a.debugCurrentRSessionAt(p, d, until)
			}
		})
	}
}

// The temporary request doesn't belong in the permanent breakpoint
// list. Preserve Ark's refusal or relocation in this run's output.
func (s *debugSession) reportDebugRUntil(a *App, p *project, b *core.DebugBreakpoint) bool {
	if s.until == nil || b == nil || b.RequestedLine == nil || b.SourcePath != s.until.point.path || *b.RequestedLine != s.until.point.line {
		return false
	}
	line := *b.RequestedLine
	message := ""
	if !b.Verified {
		message = strings.TrimSpace(b.Message)
	} else if b.Line != nil && *b.Line > 0 && *b.Line != line {
		message = i18n.SharedFormat(a.language(), "desktop.debug.breakpoint.moved", map[string]string{"line": strconv.FormatInt(*b.Line, 10)})
	}
	if message != "" && !p.debug.muted && !s.sourcePathEdited(p, b.SourcePath) {
		p.debug.addOutput(p.debugBreakpointFile(b.SourcePath, nil) + ":" + strconv.FormatInt(line, 10) + "  " + message)
	}
	return true
}
