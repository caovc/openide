//go:build darwin && cgo && !ios && !vivahead

package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/macmenu"
)

func (a *App) arrangeApplicationMenu() {
	lang := a.language()
	macmenu.Arrange(
		i18n.Shared(lang, "desktop.menu.file"),
		i18n.Shared(lang, "desktop.menu.help"),
		i18n.Shared(lang, "desktop.menu.about"),
		i18n.Shared(lang, "desktop.settings.updates.row"),
		a.text.Commands.Settings,
		i18n.Shared(lang, "native.services"),
	)
}
