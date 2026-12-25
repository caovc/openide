//go:build linux && vivagtk && !vivahead

package webpreview

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// This opt-in test opens an actual GTK window. The only script injected
// into WebKit is the test driver below; production pages have no bridge.
func TestShinyPreviewNativeGTK(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_SHINY_GTK") != "1" {
		t.Skip("requires a display, WebKitGTK, Ark and shiny")
	}
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if !filepath.IsAbs(adapter) {
		t.Fatal("provide an absolute path to the Ark adapter")
	}
	client := widgetSession(t, adapter)
	demo, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "development", "openide-shiny-demo.R"))
	if err != nil {
		t.Fatal(err)
	}
	// Save only the demo's app object. Its standalone launch call would
	// select a system browser, while this test exercises the viewer command.
	const assign = "app <- "
	_, body, ok := strings.Cut(string(demo), assign+"shiny::shinyApp(")
	source, _, found := strings.Cut(body, "shiny::runApp(app,")
	if !ok || !found {
		t.Fatal("missing demo app")
	}
	source = "shiny::shinyApp(" + strings.Replace(source, `shiny::stopApp("stopped")`,
		`stopifnot(input$n == 21); shiny::stopApp("stopped")`, 1)
	target := filepath.Join(t.TempDir(), "app.R")
	if err := os.WriteFile(target, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	live, stop := context.WithCancel(ctx)
	defer stop()
	endpoint := make(chan string, 1)
	done := make(chan error, 1)
	req := datasession.Request{Op: "execute", Code: datasession.ShinyCommand(target, false), MergeConsole: true}
	if client.PrepareInterrupt(&req) == nil {
		t.Fatal("missing interrupt")
	}
	go func() {
		reply, err := client.DoShiny(ctx, req, nil, func(string) {}, nil, func(address string) { endpoint <- address })
		stop()
		if err == nil && !reply.OK {
			err = fmt.Errorf("Shiny did not stop from the page: %s", reply.Error)
		}
		done <- err
	}()
	var address string
	select {
	case address = <-endpoint:
	case err := <-done:
		t.Fatalf("Shiny stopped before publishing its address: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	site, err := OpenShinySite(live, address)
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	if err := runShinyWindow(ctx, site, done); err != nil {
		t.Fatal(err)
	}
	reply, err := client.Do(ctx, datasession.Request{Op: "execute", Code: "stopifnot(widget_pid == Sys.getpid()); cat(6*7)"})
	if err != nil || !reply.OK || strings.TrimSpace(reply.Output) != "42" {
		t.Fatalf("R console after stopping the app: %v %s", err, reply.Error)
	}
	t.Log("WebKitGTK: 20 → 40, 21 → 42, stopped the app, resumed the same R console")
}

func runShinyWindow(ctx context.Context, site *ShinySite, done <-chan error) error {
	var result error
	completed := false
	err := app.RunApplication(func(application *app.Application) error {
		var host app.WebHost
		var wake app.Invalidator
		var page *Page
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
		host.OnReady = func() {
			var err error
			page, err = Open(Config{
				Host: &host, Page: ShinyPage, Shiny: site,
				OnProcessFailed: func(f app.WebProcessFailure) {
					wake.Post(func() { finish(errors.New(f.String())) })
				},
				OnLoad: func(load app.WebLoad) {
					if load.Phase != app.WebLoadFinished || page == nil {
						return
					}
					if load.Code != app.WebLoadNoError {
						wake.Post(func() { finish(errors.New(load.Code.String())) })
						return
					}
					page.view.Eval(shinyDemoDriver)
				},
			})
			if err != nil {
				wake.Post(func() { finish(err) })
				return
			}
			wake.Invalidate()
		}
		_, err := ui.OpenWindow(application, app.Config{
			Title: "OpenIDE Shiny", Width: 840, Height: 580, Web: &host, Invalidator: &wake,
		}, ui.PageConfig{View: func(c ui.C) {
			if page != nil {
				ui.Slot(c).Fill().NativeView(page.ID())
			}
		}})
		if err != nil {
			return err
		}
		go func() {
			select {
			case err := <-done:
				wake.Post(func() { finish(err) })
			case <-ctx.Done():
				wake.Post(func() { finish(ctx.Err()) })
			}
		}()
		return nil
	})
	if err != nil {
		return err
	}
	if !completed {
		return errors.New("WebKit closed before Shiny finished")
	}
	return result
}

const shinyDemoDriver = `(() => {
  let edited = false;
  const observe = new MutationObserver(check);
  function check() {
    const input = document.getElementById("n");
    const result = document.getElementById("result");
    if (!input || !result) return;
    if (!edited && input.value === "20" && result.textContent.trim() === "40") {
      edited = true;
      input.value = "21";
      input.dispatchEvent(new Event("input", {bubbles: true}));
      input.dispatchEvent(new Event("change", {bubbles: true}));
    } else if (edited && result.textContent.trim() === "42") {
      observe.disconnect();
      document.getElementById("stop").click();
    }
  }
  observe.observe(document.body, {childList: true, characterData: true, subtree: true});
  check();
})()`
