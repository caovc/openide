package workbench

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
)

// Ark labels can include calls with literal arguments. Copy the function
// name only, keeping argument values and paths out of the stack.
func debugRStackName(label string) string {
	name, args, call := strings.Cut(label, "(")
	if name == "" || len(name) > 512 {
		return "…"
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._:$@<>", r) {
			return "…"
		}
	}
	if !call {
		return name
	}
	if args == ")" {
		return label
	}
	return name + "(…)"
}

// Use only the cached stack of the displayed thread. Do not fetch virtual
// sources, open files, read variables or run traceback() in either R kernel.
func (a *App) debugRStackText(p *project) string {
	d := &p.debug
	session := d.activeSession()
	unavailable := i18n.Shared(a.language(), "desktop.science.debug.noProjectSource")
	edited := i18n.Shared(a.language(), "desktop.debug.breakpoint.changed")
	var out strings.Builder
	for i, frame := range d.frames {
		if frame.IsFiltered && d.hideFiltered && !d.framesExpanded && i != d.vars.frame {
			continue
		}
		location := unavailable
		path := frame.SourcePath
		if frame.SourceReference == nil && path != "" && len(path) <= 4096 && session.ambiguousSource(path) == "" {
			if relative, local := debugScriptRelative(p.root, path); local {
				switch {
				case session.sourcePathEdited(p, path):
					location = relative + " · " + edited
				case frame.Line > 0 && frame.Column > 0:
					location = debugFrameLocation(relative, frame)
				case frame.Line > 0:
					location = relative + ":" + strconv.FormatInt(frame.Line, 10)
				}
			}
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString("#" + strconv.Itoa(i+1) + "  " + debugRStackName(frame.Name) + "  (" + location + ")")
	}
	return out.String()
}

// The condition and stack must belong to the same stop. A pending click
// cannot copy data from a newly displayed thread or another session.
func (a *App) debugRStackGuard(p *project) func() bool {
	d := &p.debug
	current := a.debugViewActionGuard(p)
	frames, trust := d.frames, p.trust.revision
	return func() bool {
		return current() && p.trust.allowed() && p.trust.revision == trust && d.currentRFrame() &&
			len(frames) == len(d.frames) && &frames[0] == &d.frames[0]
	}
}

func (a *App) copyDebugRStack(p *project, dialog *debugRConditionDialog) func() {
	d := &p.debug
	current := a.debugRStackGuard(p)
	return func() {
		if !current() {
			return
		}
		if dialog == nil {
			a.copyDebugText("debug.frame.copyRStack", a.debugRStackText(p))
			return
		}
		if d.conditionDialog == dialog && dialog.open && dialog.stop == d.exceptionStop && d.showingRCondition() {
			a.performed("debug.condition.copyWithStack", surfaceButton)
			_ = app.SetClipboardText(dialog.stop.Description + "\n\n" + a.debugRStackText(p))
		}
	}
}
