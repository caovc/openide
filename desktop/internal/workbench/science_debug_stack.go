package workbench

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/core"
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

// Classify the cached locations once per stack, never during a list paint.
// R library calls, virtual sources and unlocated calls can be folded
// without discarding branches of the original DAP stack or reading files.
func (d *debugState) classifyRFrames(root string) {
	d.frameExternal = nil
	if !d.foldRExternal {
		return
	}
	s := d.activeSession()
	d.frameExternal = make([]bool, len(d.frames))
	for i, frame := range d.frames {
		_, local := s.rStackLocation(root, frame)
		d.frameExternal[i] = !local
	}
}

func (s *debugSession) rStackLocation(root string, frame core.DebugStackFrame) (string, bool) {
	path := frame.SourcePath
	if frame.SourceReference != nil || path == "" || len(path) > 4096 || frame.Line <= 0 || s.ambiguousSource(path) != "" {
		return "", false
	}
	return debugScriptRelative(root, path)
}

func (a *App) toggleDebugRFrameFolding(p *project) func() {
	d := &p.debug
	current := a.debugRStackGuard(p)
	return func() {
		if !current() {
			return
		}
		a.performed("debug.frame.foldNonProject", surfaceMenu)
		d.foldRExternal, d.framesExpanded = !d.foldRExternal, false
		d.frameView = debugFrameViewport{}
		d.classifyRFrames(p.root)
	}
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
		if d.foldedFrame(i) {
			continue
		}
		location := unavailable
		path := frame.SourcePath
		if relative, local := session.rStackLocation(p.root, frame); local {
			switch {
			case session.sourcePathEdited(p, path):
				location = relative + " · " + edited
			case frame.Column > 0:
				location = debugFrameLocation(relative, frame)
			default:
				location = relative + ":" + strconv.FormatInt(frame.Line, 10)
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
