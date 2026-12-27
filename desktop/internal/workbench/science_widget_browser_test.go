package workbench

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestScienceViewersWidgetBrowser(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	opened := replaceOpenURL(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	path := scienceWidgetFixture(t, t.TempDir(), "widget-first")
	a.setScienceWidget(p, path)
	a.openToolWindow(itemScienceViewer)
	h.settleChain()
	if len(p.science.widgetBrowsers) != 0 {
		t.Fatal("displaying a widget opened an external listener")
	}
	open := func(want int) string {
		t.Helper()
		h.clickLabeled(h.shared("desktop.science.browser"))
		h.settleChain()
		if len(*opened) != want {
			t.Fatalf("opened %d sites, expected %d, notices %v", len(*opened), want, noticeTexts(a))
		}
		return (*opened)[want-1]
	}
	first := open(1)
	addr, err := url.Parse(first)
	if err != nil || addr.Scheme != "http" || addr.Hostname() != "127.0.0.1" || addr.Port() == "" || strings.Contains(first, path) {
		t.Fatal("expected an isolated local widget address")
	}
	if open(2) != first {
		t.Fatal("reopened the same widget at a different address")
	}
	transport := &http.Transport{DisableKeepAlives: true}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
	read := func(target, want string) {
		t.Helper()
		res, err := client.Get(target)
		if err != nil {
			t.Fatal("local widget unavailable")
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 || !strings.Contains(string(body), want) {
			t.Fatalf("widget resource status %d, expected %q", res.StatusCode, want)
		}
	}
	read(first, "index_files/chart.js")
	asset := addr.ResolveReference(&url.URL{Path: "index_files/chart.js"})
	read(asset.String(), "window.chart")
	second := scienceWidgetFixture(t, t.TempDir(), "widget-next")
	before := h.pageHit(h.shared("desktop.science.browser")).ID
	a.setScienceWidget(p, second)
	// This test changes the page outside a UI event. Paint the new button
	// before pressing it. A held click on the old button must be cancelled.
	h.redraw()
	h.settleChain()
	if h.pageHit(h.shared("desktop.science.browser")).ID == before {
		t.Fatal("browser button retained the previous preview identity")
	}
	secondURL := open(3)
	if secondURL == first {
		t.Fatal("two widgets shared the same address")
	}
	read(first, "index_files/chart.js")
	// Fill the history with one response and retire only the first page.
	previous := make([]string, scienceWidgetLimit-2)
	for i := range previous {
		previous[i] = scienceWidgetFixture(t, t.TempDir(), "more")
	}
	p.science.recordWidgets(previous, scienceWidgetFixture(t, t.TempDir(), "latest"), false)
	if len(p.science.widgetBrowsers) != 1 || p.science.widgetIndex != 0 || p.science.widgetPreview.path != second {
		t.Fatal("batch eviction lost the selected browser site or kept the evicted one")
	}
	read(secondURL, "index_files/chart.js")
	h.await("eviction to revoke the first browser address", func() bool {
		resp, err := client.Get(first)
		if err != nil {
			return true
		}
		resp.Body.Close()
		return false
	})
	a.setScienceWidget(p, "")
	if len(p.science.widgetBrowsers) != 0 {
		t.Fatal("clearing history retained a browser site")
	}
	h.await("clear to revoke the browser address", func() bool {
		resp, err := client.Get(secondURL)
		if err != nil {
			return true
		}
		resp.Body.Close()
		return false
	})
}

func TestScienceWidgetBrowserCancellation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	opened := replaceOpenURL(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	defer a.closeScience(p)
	path := scienceWidgetFixture(t, t.TempDir(), "widget-start")
	start := func() {
		a.setScienceWidget(p, path)
		a.openWidgetBrowser(p, p.science.widgetPreview)
	}
	start()
	a.closeScience(p)
	h.settleChain()
	if len(*opened) != 0 || len(p.science.widgetBrowsers) != 0 {
		t.Fatal("completion after session stop launched a stale address")
	}
	openURL = func(string) error { return errors.New("browser refused a private URL") }
	start()
	h.settleChain()
	if len(p.science.widgetBrowsers) != 0 || !strings.Contains(strings.Join(noticeTexts(a), " "), h.shared("desktop.science.widgetBrowserFailed")) {
		t.Fatal("failed browser launch left a listener or did not explain the failure")
	}
	a.applyProjectTrust(p, false)
	start()
	if len(p.science.widgetBrowsers) != 0 {
		t.Fatal("untrusted project opened a listener")
	}
}
