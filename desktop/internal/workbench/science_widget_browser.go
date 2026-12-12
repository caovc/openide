package workbench

import (
	"context"
	"errors"
	"slices"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/webpreview"
)

// A browser tab outlives the embedded page. Retain its address while the
// widget is in this session's bounded history. Never start a listener just
// because a script produced output or the user switched history entries.
type scienceBrowserSite struct {
	cancel context.CancelFunc
	url    string
}

func (v *scienceViewers) closeWidgetBrowser(path string) {
	if site := v.widgetBrowsers[path]; site != nil {
		delete(v.widgetBrowsers, path)
		site.cancel()
	}
}

func (v *scienceViewers) closeWidgetBrowsers() {
	for path := range v.widgetBrowsers {
		v.closeWidgetBrowser(path)
	}
}

func (a *App) openWidgetBrowser(p *project, w *scienceWidgetPreview) {
	if p == nil || a.project != p || !p.trust.allowed() || w == nil ||
		p.science.widgetPreview != w || !p.science.active().Widgets {
		return
	}
	v, path := &p.science.scienceViewers, w.path
	if !slices.Contains(v.widgetPaths, path) {
		return
	}
	parent := p.ctx
	if client := p.science.client; client != nil {
		parent = client.ArtifactContext()
	}
	if parent.Err() != nil {
		v.closeWidgetBrowser(path)
		a.notifyError(i18n.Shared(a.language(), "desktop.science.widgetSiteFailed"))
		return
	}
	if site := v.widgetBrowsers[path]; site != nil {
		if site.url != "" {
			a.launchWidgetBrowser(site.url)
		}
		return
	}
	if v.widgetBrowsers == nil {
		v.widgetBrowsers = make(map[string]*scienceBrowserSite)
	}
	// The lifetime belongs to the project and widget, not the background
	// operation that prepares the address. Clear and stop also cancel startup.
	ctx, cancel := context.WithCancel(parent)
	site := &scienceBrowserSite{cancel: cancel}
	v.widgetBrowsers[path] = site
	a.background(p, 0, func(context.Context) func(*App) {
		server, err := webpreview.OpenWidgetBrowser(ctx, path)
		return func(a *App) {
			if v.widgetBrowsers[path] != site {
				return
			}
			if ctx.Err() != nil || !p.trust.allowed() || v.widgetPreview != w {
				v.closeWidgetBrowser(path)
				return
			}
			if err != nil {
				v.closeWidgetBrowser(path)
				a.operationFailed("science_widget_site", documentLogError(err))
				a.notifyError(i18n.Shared(a.language(), "desktop.science.widgetSiteFailed"))
				return
			}
			site.url = server.URL
			if !a.launchWidgetBrowser(site.url) {
				v.closeWidgetBrowser(path)
			}
		}
	})
}

func (a *App) launchWidgetBrowser(address string) bool {
	if err := openURL(address); err != nil {
		// Platform errors may include the private address and its token.
		a.operationFailed("science_widget_browser", errors.New("browser launch failed"))
		a.notifyError(i18n.Shared(a.language(), "desktop.science.widgetBrowserFailed"))
		return false
	}
	a.performed("science.openWidgetBrowser", surfaceButton)
	return true
}
