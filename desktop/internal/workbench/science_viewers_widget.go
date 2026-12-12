package workbench

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/1lck/Lithe-IDEA/desktop/internal/webpreview"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// A saved widget consists of one HTML document and its sibling assets. Give
// Core just that folder as the site root, even when it lies inside a project.
type scienceWidgetPreview struct {
	path                      string
	site                      *core.HTMLPreviewSite
	document                  []byte
	loading, failed, tooLarge bool
	entry                     *previewPage
}

func (a *App) setScienceWidget(p *project, path string) {
	if path != "" {
		p.science.widgetPreview = &scienceWidgetPreview{path: path}
	}
}

func readScienceWidget(path string) ([]byte, bool, error) {
	file, err := os.OpenInRoot(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > htmlPreviewMaxBytes {
		return nil, true, nil
	}
	data, err := io.ReadAll(io.LimitReader(file, htmlPreviewMaxBytes+1))
	if len(data) > htmlPreviewMaxBytes {
		return nil, true, nil
	}
	return data, false, err
}

func (a *App) scienceWidgetPage(p *project, w *scienceWidgetPreview) *previewPage {
	kernel, ok := a.kernel.(htmlKernel)
	if !ok || !a.previewWeb() || a.previews.siteFailed || w.loading || w.failed || w.tooLarge {
		return nil
	}
	if w.entry != nil && !w.entry.closed {
		return w.entry
	}
	path, root := w.path, filepath.Dir(w.path)
	if w.site == nil {
		w.loading = true
		a.background(p, kernelCallTimeout, func(ctx context.Context) func(*App) {
			site, err := kernel.HTMLPreviewSite(ctx, path, root)
			var data []byte
			var tooLarge bool
			if err == nil {
				data, tooLarge, err = readScienceWidget(path)
			}
			return func(a *App) {
				if p.science.widgetPreview != w {
					return
				}
				w.loading, w.failed, w.tooLarge = false, err != nil, tooLarge
				if err != nil {
					a.operationFailed("science_widget_preview", documentLogError(err))
					return
				}
				w.site, w.document = &site, data
			}
		})
		return nil
	}

	// Hiding this pane keeps the live page, including brushes, selections and
	// zoom, under the editor's normal preview budget. Replacing the widget or
	// stopping the session makes the old page ineligible for reuse.
	var entry *previewPage
	alive := func() bool {
		return a.project == p && p.science.widgetPreview == w && w.entry == entry && entry != nil && !entry.closed && a.previewWeb() && !a.previews.siteFailed
	}
	entry = a.openPreviewPage(webpreview.Config{
		Page:    webpreview.SitePage,
		Address: w.site.Address,
		Request: func(ctx context.Context, route string) (core.HTMLPreviewResource, error) {
			return kernel.ResolveHTMLPreviewRequest(ctx, path, root, route)
		},
		Follow: func(address string) {
			if alive() {
				a.followDocumentLink(p, path, address, nil)
			}
		},
		OnProcessFailed: func(failure app.WebProcessFailure) {
			if alive() && isWebProcessHostGone(failure) {
				entry.close()
			}
			a.invalidator.Invalidate()
		},
	}, alive)
	w.entry = entry
	if entry != nil {
		entry.view.SetDocument(w.document, w.site.MIME)
	}
	return entry
}

func (a *App) drawScienceWidget(c ui.C, p *project) {
	w, lang := p.science.widgetPreview, a.language()
	ui.Column(c.Key("science-widget")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		if w == nil {
			a.panelMessage(c, i18n.Shared(lang, "desktop.science.noWidget"), a.colors.Subtle)
			return
		}
		entry := a.scienceWidgetPage(p, w)
		name := filepath.Base(w.path)
		a.viewerToolbar(c, viewerBar{name: name, info: siteBarInfo(entry, name), actions: func() {
			a.siteNavActions(c, entry, w.tooLarge)
			if ui.Button(c.Part("browser"), i18n.Shared(lang, "desktop.science.browser")).Icon(icons.ExternalLink).Ghost().Small().Shrink(0).Clicked() {
				c.After(func() { a.browserOpen(w.path, surfaceButton) })
			}
		}})
		switch {
		case w.loading:
			ui.Row(c).Fill().Center().Children(func() { ui.Spinner(c) })
		case w.tooLarge:
			a.panelMessage(c, i18n.Shared(lang, "desktop.htmlPreview.tooLarge"), a.colors.Subtle)
		case w.failed:
			a.panelMessage(c, i18n.Shared(lang, "desktop.htmlPreview.failed"), a.colors.Subtle)
		case entry == nil:
			a.panelMessage(c, i18n.Shared(lang, "desktop.science.external"), a.colors.Subtle)
		default:
			a.showSiteBody(c, entry, func() {
				if p.science.widgetPreview == w && w.entry == entry {
					entry.close()
					a.invalidator.Invalidate()
				}
			})
		}
	})
}
