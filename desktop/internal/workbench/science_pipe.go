package workbench

import (
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/settingswindow"
	"github.com/vivaui/viva/ui"
)

func (a *App) sciencePipeOperator() string {
	if a.settings.UseMagrittrPipe {
		return "%>%"
	}
	return "|>"
}

func (a *App) setUseMagrittrPipe(enabled bool) {
	state := a.settingsSaveState()
	state.Lock()
	current := a.settings.UseMagrittrPipe
	if state.magrittrPipe != nil {
		current = *state.magrittrPipe
	}
	if current != enabled {
		state.magrittrPipe = &enabled
		state.pendingPipe = true
	}
	state.Unlock()
	a.applyUseMagrittrPipe(enabled)
	if current == enabled {
		return
	}
	a.saveSettings()
	state.invalidate()
}

func (a *App) applyUseMagrittrPipe(enabled bool) {
	if a.settings.UseMagrittrPipe == enabled {
		return
	}
	a.settings.UseMagrittrPipe = enabled
	if a.settingsWindow != nil {
		a.settingsWindow.MagrittrPipeChanged(enabled)
	}
}

func (a *App) sciencePipeMenu(c ui.C, menu *ui.MenuItems) {
	lang := a.language()
	menu.Sub(i18n.Shared(lang, "desktop.science.pipe.label"), func(sub *ui.MenuItems) {
		for _, magrittr := range []bool{false, true} {
			if sub.Item(settingswindow.RPipeLabel(lang, magrittr)).Checked(magrittr == a.settings.UseMagrittrPipe).Clicked() {
				c.After(func() { a.setUseMagrittrPipe(magrittr) })
			}
		}
	})
}
