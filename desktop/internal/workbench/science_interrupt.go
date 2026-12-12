package workbench

import (
	"context"
	"errors"
	"os"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceInterruptButton(c ui.C, p *project) {
	s := &p.science
	handle := s.interrupt
	if !s.busy || handle == nil {
		return
	}
	lang := a.language()
	hint := i18n.Shared(lang, "desktop.science.interruptHint")
	icon := icons.CircleSlash
	if s.interrupting {
		hint, icon = i18n.Shared(lang, "desktop.science.interrupting"), icons.LoaderCircle
	}
	if _, clicked := a.iconButtonWithTooltip(c, i18n.Shared(lang, "desktop.science.interrupt"), hint, icon, false, s.interrupting); clicked {
		c.After(func() { a.interruptScience(p, handle, surfaceButton) })
	}
}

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
	s := &p.science
	if p != a.project || !s.busy || s.interrupting || handle == nil || s.interrupt != handle {
		return
	}
	a.performed("science.interrupt", surface)
	s.interrupting = true
	a.background(p, 0, func(ctx context.Context) func(*App) {
		err := handle.Send(ctx)
		// log-exempt: 用户取消：关闭项目或进程退出后没有待中断的计算。
		if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return func(a *App) {
			if s.interrupt != handle {
				return
			}
			s.interrupting = false
			a.operationFailed("science_interrupt", err)
			a.notifyError(i18n.Shared(a.language(), "desktop.science.interruptFailed"))
		}
	})
}
