package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
)

// Keep the action tied to the frame and editor that were visible when
// the user opened the menu. Moving the caret also invalidates the action.
type debugRSourceReturn struct {
	title   string
	current func() bool
	run     func(actionSurface)
}

func (a *App) debugRReturnToSource(p *project) *debugRSourceReturn {
	if p == nil || !p.debug.currentRFrame() {
		return nil
	}
	r := a.captureScienceDebugSource(p)
	if r == nil || !r.current(a, p) {
		return nil
	}
	r.intent = debugSourceReturn
	d := &p.debug
	index := d.vars.frame
	frame := d.frames[index]
	tab := p.docs.byPath(frame.SourcePath)
	if _, local := r.location(frame); !local || !r.available(p, frame, tab) {
		return nil
	}
	sameStack := a.debugRStackGuard(p)
	current := func() bool {
		return sameStack() && d.vars.frame == index && r.current(a, p) && r.available(p, frame, tab)
	}
	return &debugRSourceReturn{
		title: i18n.SharedFormat(a.language(), "desktop.science.debug.returnToSource", map[string]string{
			"number": strconv.Itoa(index + 1),
		}),
		current: current,
		run: func(surface actionSurface) {
			if !current() {
				return
			}
			a.performed("debug.frame.returnToSource", surface)
			// Reuse the verified source read, including its draft check.
			// Do not reselect the frame or refresh its watches.
			d.vars.cancelSource()
			r.open(a, p)
		},
	}
}
