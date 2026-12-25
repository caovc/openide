package workbench

import (
	"context"
	"errors"
	"os"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// Completion and history consume Escape first. The console alone owns this
// shortcut. Leave copy, composing text and all other focus targets untouched.
func (a *App) scienceInterruptKey(event gfx.KeyEvent) bool {
	p := a.project
	if event.Key != gfx.KeyEscape || event.Release || event.Modifiers != 0 || event.Target.IsZero() || p == nil {
		return false
	}
	s, v := &p.science, &p.science.panels
	if !s.busy || s.interrupt == nil || event.Target != v.fieldID || v.editor == nil || v.editor.CompositionActive() ||
		v.search.open || v.suggestions.open || !a.chrome.isOpen(catalogIndex[itemScience]) || a.root.Overlay() {
		return false
	}
	a.interruptScience(p, s.interrupt, surfaceShortcut)
	return true
}

func (a *App) interruptScience(p *project, handle *datasession.Interrupt, surface actionSurface) {
	if a.beginScienceInterrupt(p, handle) {
		a.performed("science.interrupt", surface)
	}
}

// A superseded search also stops its own scan, without recording a button click.
func (a *App) beginScienceInterrupt(p *project, handle *datasession.Interrupt) bool {
	s := &p.science
	if p != a.project || !s.busy || s.interrupting || handle == nil || s.interrupt != handle {
		return false
	}
	s.live.closeShinyPage()
	s.interrupting = true
	a.background(p, 0, func(ctx context.Context) func(*App) {
		err := handle.Send(ctx)
		// log-exempt: 用户取消：关闭项目或进程退出后没有待中断的计算。
		if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return func(a *App) {
			a.failedScienceInterrupt(p, handle, err)
		}
	})
	return true
}

func (a *App) failedScienceInterrupt(p *project, handle *datasession.Interrupt, err error) {
	if a.project != p {
		return
	}
	s := &p.science
	message := i18n.Shared(a.language(), "desktop.science.interruptFailed")
	if s.interrupt == handle {
		s.interrupting = false
		a.operationFailed("science_interrupt", err)
		a.notifyError(message)
		return
	}
	for _, rec := range s.rSessions {
		if away := rec.away; away != nil && away.interrupt == handle {
			away.interrupting = false
			a.operationFailed("science_interrupt", err)
			scienceAppend(&away.console, "! "+message, i18n.Shared(a.language(), "desktop.science.truncated"))
			return
		}
	}
}
