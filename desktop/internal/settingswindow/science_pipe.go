package settingswindow

import (
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// RPipeLabel names the same choices in the editor settings and the R console.
func RPipeLabel(lang i18n.Language, magrittr bool) string {
	if magrittr {
		return i18n.Shared(lang, "desktop.science.pipe.magrittr")
	}
	return i18n.Shared(lang, "desktop.science.pipe.native")
}

func (w *window) rPipeRow(c ui.C, lang i18n.Language) {
	title := i18n.Shared(lang, "desktop.science.pipe.label")
	w.settingsRow(c, title, i18n.Shared(lang, "desktop.science.pipe.help"), func() {
		current := w.sess.values.UseMagrittrPipe
		if ui.Select(c, &current, []bool{false, true}, func(value bool) string {
			return RPipeLabel(lang, value)
		}).Width(selectWidth).Label(title).Changed() {
			w.setUseMagrittrPipe(current)
		}
	})
}

func (w *window) setUseMagrittrPipe(value bool) {
	if w.sess.finished.Load() || w.sess.values.UseMagrittrPipe == value {
		return
	}
	w.sess.values.UseMagrittrPipe = value
	if set := w.ctrl.opts.SetUseMagrittrPipe; set != nil {
		set(value)
	}
}

// MagrittrPipeChanged delivers console changes on the settings window's thread.
func (c *Controller) MagrittrPipeChanged(value bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current != nil {
		c.current.magrittrPipeChanged.Store(&value)
		c.current.inv.Invalidate()
	}
}
