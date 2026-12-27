package workbench

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/webpreview"
	"github.com/vivaui/viva/app"
)

// A saved widget consists of one HTML document and its sibling assets. Give
// Core just that folder as the site root, even when it lies inside a project.
type scienceWidgetPreview struct {
	version                   uint32
	path                      string
	site                      *core.HTMLPreviewSite
	document                  []byte
	loading, failed, tooLarge bool
	entry                     *previewPage
	cancel                    context.CancelFunc
}

// Only paths are kept for inactive widgets. Each visit reconstructs one
// isolated site from that widget's directory and never reruns user code.
func (a *App) setScienceWidget(p *project, path string) {
	v := &p.science.scienceViewers
	if !p.science.active().Widgets || path == "" {
		// SAS selects HTML through the submission list, which can also
		// select a listing with no HTML. It has no separate widget history.
		v.closeWidgetBrowsers()
		v.widgetPaths, v.widgetIndex, v.widgetHistoryVersion = nil, 0, 0
		v.replaceWidget(path)
		return
	}
	v.addWidget(path)
}

func (v *scienceViewers) addWidget(path string) {
	v.recordWidget(path, true)
}

func (v *scienceViewers) recordWidget(path string, show bool) {
	v.recordWidgets(nil, path, show)
}

// Publish one validated response in execution order, changing the selected
// preview at most once. A background cell cannot displace an existing choice
// unless the entire prefix containing that choice has left the history.
func (v *scienceViewers) recordWidgets(previous []string, last string, show bool) {
	if last == "" || len(previous) >= scienceWidgetLimit {
		return
	}
	// A held history row must never select a new page at the same position.
	v.widgetHistoryOpen = false
	v.widgetHistoryVersion = scienceWidgetVersion.Add(1)
	before := len(v.widgetPaths)
	v.widgetPaths = append(v.widgetPaths, previous...)
	v.widgetPaths = append(v.widgetPaths, last)
	evicted := max(0, len(v.widgetPaths)-scienceWidgetLimit)
	for _, path := range v.widgetPaths[:evicted] {
		if !slices.Contains(v.widgetPaths[evicted:], path) {
			v.closeWidgetBrowser(path)
		}
	}
	v.widgetPaths = slices.Delete(v.widgetPaths, 0, evicted)
	switch {
	case show:
		v.selectWidget(len(v.widgetPaths) - 1)
	case before == evicted && v.widgetPreview == nil:
		// A parked session restores its first preview lazily, at the
		// same item that owns the completed cell's link.
		v.widgetIndex = len(v.widgetPaths) - 1
	case v.widgetIndex < evicted && v.widgetPreview != nil:
		v.selectWidget(0)
	default:
		v.widgetIndex = max(0, v.widgetIndex-evicted)
	}
}

func (v *scienceViewers) selectWidget(index int) {
	v.widgetIndex = index
	v.replaceWidget(v.widgetPaths[index])
}

func (v *scienceViewers) replaceWidget(path string) {
	old := v.widgetPreview
	v.widgetPreview, v.widgetHistoryOpen = nil, false
	if old != nil {
		if old.cancel != nil {
			old.cancel()
		}
		if old.entry != nil {
			old.entry.close()
		}
		old.document = nil
	}
	if path != "" {
		v.widgetPreview = &scienceWidgetPreview{path: path, version: scienceWidgetVersion.Add(1)}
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
		w.cancel = a.background(p, kernelCallTimeout, func(ctx context.Context) func(*App) {
			site, err := kernel.HTMLPreviewSite(ctx, path, root)
			var data []byte
			var tooLarge bool
			if err == nil && ctx.Err() == nil {
				data, tooLarge, err = readScienceWidget(path)
			}
			// log-exempt: 用户取消：切换组件或停止会话后不再需要旧页面。
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil
			}
			if err == nil {
				err = ctx.Err()
			}
			return func(a *App) {
				if p.science.widgetPreview != w {
					return
				}
				w.cancel = nil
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
