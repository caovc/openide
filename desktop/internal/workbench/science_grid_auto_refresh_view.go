package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (a *App) gridRefreshChoice(menu *ui.MenuItems, g *scienceGrid) {
	if !gridRefreshable(g.page) || g.stale || !a.gridProfileCanRead() || a.project.science.active() != &integrations.R {
		return
	}
	hint := i18n.Shared(g.language, "desktop.science.grid.refresh.occupies")
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.refresh.enable")).Description(hint).Checked(g.auto.enabled).Toggled() {
		g.auto.set(!g.auto.enabled)
	}
}

func (g *scienceGrid) lastRefresh() string {
	if g.auto.last.IsZero() {
		return ""
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.refresh.last", map[string]string{"time": g.auto.last.Format("15:04:05")})
}

func (a *App) gridRefreshButton(c ui.C, g *scienceGrid) bool {
	label := i18n.Shared(g.language, "ui.refresh")
	if !g.auto.enabled {
		_, clicked := a.toolIconButton(c, label, icons.RefreshCw, false, false)
		return clicked
	}
	hint := label + "\n" + i18n.Shared(g.language, "desktop.science.grid.refresh.enabled")
	hint += " " + i18n.Shared(g.language, "desktop.science.grid.refresh.occupies")
	if last := g.lastRefresh(); last != "" {
		hint += "\n" + last
	}
	_, clicked := a.iconButtonWithTooltip(c, label, hint, icons.RefreshCw, true, false)
	return clicked
}

func (g *scienceGrid) refreshNotice(fallback string) string {
	if !g.stale || !g.auto.enabled {
		return fallback
	}
	if r := g.auto.pending; r != nil {
		if r.sent {
			return i18n.Shared(g.language, "desktop.science.grid.refresh.reading")
		}
		return i18n.Shared(g.language, "desktop.science.grid.refresh.waiting")
	}
	if g.refreshFailed && g.auto.failed {
		fallback = i18n.Shared(g.language, "desktop.science.grid.refresh.failed")
	}
	if last := g.lastRefresh(); last != "" {
		return fallback + "  ·  " + last
	}
	return fallback
}
