//go:build linux && vivagtk && !vivahead

package webpreview

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

//go:embed testdata/widget-gtk.js
var widgetGTKDriver string

type widgetGTKPage struct {
	kind, path, address, mime string
	document                  []byte
}

// Exercise the production private scheme and ephemeral web views, including
// replacing the page while keeping the host window and the R process alive.
func TestWidgetPreviewNativeGTK(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_WIDGETS_GTK") != "1" {
		t.Skip("requires a GTK display, WebKitGTK, Ark and the example R packages")
	}
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if !filepath.IsAbs(adapter) {
		t.Fatal("provide an absolute path to the Ark adapter")
	}
	client := widgetSession(t, adapter)
	demo, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "development", "openide-widgets-demo.R"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	kernel := core.NewClient()
	var pages []widgetGTKPage
	for _, kind := range []string{"dt", "plotly", "ggplotly", "dygraphs", "networkD3"} {
		src := fmt.Sprintf("stopifnot(interactive(), identical(widget_pid, Sys.getpid()))\n%s\nopenide_widget(%q)", demo, kind)
		reply, err := client.Do(ctx, datasession.Request{Op: "execute", Code: src})
		if err != nil || !reply.OK || reply.Widget == "" {
			t.Fatalf("generate %s: %v %s", kind, err, reply.Error)
		}
		path := reply.Widget
		site, err := kernel.HTMLPreviewSite(ctx, path, filepath.Dir(path))
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, widgetGTKPage{kind, path, site.Address, site.MIME, data})
	}
	if err := runWidgetWindow(ctx, t, kernel, pages); err != nil {
		t.Fatal(err)
	}
	reply, err := client.Do(ctx, datasession.Request{Op: "execute", Code: "stopifnot(interactive(), identical(widget_pid, Sys.getpid())); cat(21*2)"})
	if err != nil || !reply.OK || strings.TrimSpace(reply.Output) != "42" {
		t.Fatalf("Ark did not survive closing the viewer: %v %s", err, reply.Error)
	}
}

func runWidgetWindow(ctx context.Context, t *testing.T, kernel *core.Client, pages []widgetGTKPage) error {
	result := errors.New("closed before checking all widgets")
	var stopTimer func() bool
	err := app.RunApplication(func(application *app.Application) error {
		var host app.WebHost
		var wake app.Invalidator
		var page *Page
		var index int
		completed := false
		finish := func(err error) {
			if completed {
				return
			}
			completed, result = true, err
			if page != nil {
				page.Close()
				page = nil
			}
			application.Quit()
		}
		var openNext func()
		openNext = func() {
			if index == len(pages) {
				finish(nil)
				return
			}
			current := index
			sample := pages[current]
			checked := func(reason string) {
				wake.Post(func() {
					if completed || current != index {
						return
					}
					if reason != "ok" {
						finish(fmt.Errorf("%s: %s", sample.kind, reason))
						return
					}
					t.Logf("WebKitGTK %s interaction passed", sample.kind)
					index++
					page.Close()
					page = nil
					openNext()
				})
			}
			started := false
			var err error
			page, err = Open(Config{
				Host: &host, Page: SitePage, Address: sample.address,
				Request: func(ctx context.Context, route string) (core.HTMLPreviewResource, error) {
					// The test reports via a local image request. The viewer's bridge
					// keeps ignoring messages from the document.
					if status, ok := strings.CutPrefix(route, "__openide_gtk_test__/"); ok {
						checked(status)
						return core.HTMLPreviewResource{Kind: "directory"}, nil
					}
					return kernel.ResolveHTMLPreviewRequest(ctx, sample.path, filepath.Dir(sample.path), route)
				},
				OnProcessFailed: func(f app.WebProcessFailure) { checked(f.String()) },
				OnLoad: func(load app.WebLoad) {
					if completed || current != index || started || page == nil || load.Phase != app.WebLoadFinished {
						return
					}
					if load.Code != app.WebLoadNoError {
						checked(load.Code.String())
						return
					}
					started = true
					page.view.Eval(fmt.Sprintf("(%s)(%q)", widgetGTKDriver, sample.kind))
				},
			})
			if err != nil {
				wake.Post(func() { finish(err) })
				return
			}
			page.SetDocument(sample.document, sample.mime)
			wake.Invalidate()
		}
		host.OnReady = openNext
		_, err := ui.OpenWindow(application, app.Config{Title: "OpenIDE HTML widgets", Width: 860, Height: 580, Web: &host, Invalidator: &wake}, ui.PageConfig{View: func(c ui.C) {
			if page != nil {
				ui.Slot(c).Fill().NativeView(page.ID())
			}
		}})
		if err != nil {
			return err
		}
		stopTimer = context.AfterFunc(ctx, func() { wake.Post(func() { finish(ctx.Err()) }) })
		return nil
	})
	if stopTimer != nil {
		stopTimer()
	}
	if err != nil {
		return err
	}
	return result
}
