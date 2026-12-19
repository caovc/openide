package webpreview

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
)

// TestWidgetInteractions checks real R output twice. The first browser receives
// the same index and assets as SitePage (transport adapted for headless testing).
// The second navigates directly to the external browser's production endpoint.
// Neither fixture substitutes for native web-view focus or navigation tests.
func TestWidgetInteractions(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_WIDGETS") != "1" {
		t.Skip("OPENIDE_TEST_WIDGETS=1 requires R packages and Playwright")
	}
	root := filepath.Join("..", "..", "..")
	demo, err := os.ReadFile(filepath.Join(root, "docs", "development", "openide-widgets-demo.R"))
	if err != nil {
		t.Fatal(err)
	}
	driver := filepath.Join(root, "integrations", "r", "session", "widget-browser.cjs")
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	session := widgetSession(t, adapter)
	for _, kind := range []string{"dt", "plotly", "ggplotly", "dygraphs", "networkD3"} {
		t.Run(kind, func(t *testing.T) {
			code := fmt.Sprintf("%s\nw <- openide_widget(%q)\nw", demo, kind)
			if adapter != "" {
				code = "stopifnot(interactive(), identical(widget_pid, Sys.getpid()))\n" + code
			}
			ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
			defer cancel()
			reply, err := session.Do(ctx, datasession.Request{Op: "execute", Code: code})
			if err != nil || !reply.OK || reply.Widget == "" {
				t.Fatalf("%s R output failed: %v %s %s", kind, err, reply.Error, reply.Diagnostics)
			}
			check := func(t *testing.T, address string) {
				t.Helper()
				ctx, cancel := context.WithTimeout(t.Context(), 50*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", driver, kind, address)
				cmd.WaitDelay = 3 * time.Second
				if out := os.Getenv("OPENIDE_WIDGET_SCREENSHOTS"); out != "" {
					cmd.Env = append(os.Environ(), "OPENIDE_WIDGET_SCREENSHOTS="+filepath.Join(out, filepath.Base(t.Name())))
				}
				data, err := cmd.CombinedOutput()
				// The browser reports a URL on navigation failure. Keep
				// ephemeral session addresses out of diagnostic logs.
				log := strings.ReplaceAll(string(data), address, "[widget]")
				if err != nil {
					t.Fatalf("browser interaction failed: %v\n%s", err, log)
				}
				t.Log(strings.TrimSpace(log))
			}
			t.Run("viewer", func(t *testing.T) {
				check(t, widgetTestSite(t, reply.Widget))
			})
			t.Run("external", func(t *testing.T) {
				server, err := OpenWidgetBrowser(t.Context(), reply.Widget)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := server.Close(); err != nil {
						t.Error(err)
					}
				}()
				check(t, server.URL)
			})
		})
	}
}

func widgetSession(t *testing.T, adapter string) *datasession.Client {
	t.Helper()
	var session *datasession.Client
	if adapter == "" {
		session = datasession.New(t.Context(), &integrations.R, t.TempDir())
	} else {
		if !filepath.IsAbs(adapter) {
			t.Fatal("OPENIDE_TEST_ARK_ADAPTER must point to an absolute path")
		}
		session = datasession.NewWithArk(t.Context(), t.TempDir(), "", func(ctx context.Context) (string, error) {
			return adapter, ctx.Err()
		})
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := session.Wait(ctx); err != nil {
			t.Error(err)
		}
	})
	if adapter != "" {
		ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
		defer cancel()
		start, err := session.Do(ctx, datasession.Request{Op: "start"})
		if err != nil || !start.OK || session.ArkDirectory() == "" {
			t.Fatalf("start Ark: %v %s", err, start.Error)
		}
		ready, err := session.Do(ctx, datasession.Request{Op: "execute", Code: "stopifnot(interactive()); widget_pid <- Sys.getpid()"})
		if err != nil || !ready.OK {
			t.Fatalf("interactive R session: %v %s", err, ready.Error)
		}
		t.Logf("Ark with R %s", start.RVersion)
	}
	return session
}

// Adapt the private scheme to HTTP for Chromium. The root and the lookup
// callback are intentionally the same as those of scienceWidgetPage.
func widgetTestSite(t *testing.T, path string) string {
	t.Helper()
	kernel, root := core.NewClient(), filepath.Dir(path)
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	site, err := kernel.HTMLPreviewSite(ctx, path, root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	page := testPage(t, Config{Page: SitePage, Address: site.Address,
		Request: func(ctx context.Context, route string) (core.HTMLPreviewResource, error) {
			return kernel.ResolveHTMLPreviewRequest(ctx, path, root, route)
		}})
	page.SetDocument(doc, site.MIME)
	// A browser issues concurrent subresource requests. Like the UI thread,
	// serialize only scheme dispatch. File reads run on the page's workers.
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != r.Context().Value(http.LocalAddrContextKey).(net.Addr).String() || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		done := make(chan app.WebResponse, 1)
		mu.Lock()
		page.serveSite(app.WebRequest{Path: r.URL.Path}, func(response app.WebResponse) { done <- response })
		mu.Unlock()
		select {
		case res := <-done:
			for key, value := range res.Headers {
				w.Header().Set(key, value)
			}
			if res.MIME != "" {
				w.Header().Set("Content-Type", res.MIME)
			}
			if res.Status > 0 {
				w.WriteHeader(res.Status)
			}
			if _, err := w.Write(res.Data); err != nil && r.Context().Err() == nil {
				t.Error(err)
			}
		case <-r.Context().Done():
		case <-time.After(waitLimit):
			http.Error(w, "widget resource timed out", http.StatusGatewayTimeout)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + "/" + site.Address
}
