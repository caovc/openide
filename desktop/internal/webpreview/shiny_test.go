package webpreview

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
)

func TestShinyPreviewEndpoint(t *testing.T) {
	for _, address := range []string{"", "https://127.0.0.1:3000/", "http://localhost:3000/", "http://127.0.0.1:3000", "http://127.0.0.1:03000/", "http://127.0.0.1:80/", "http://127.0.0.1:65536/", "http://127.0.0.1:3000/?q", "http://127.0.0.1:3000/#", "http://127.0.0.1:3000/assets", "http://127.0.0.1:3000@elsewhere.invalid:4000/"} {
		if p, err := openShinyPreview(t.Context(), address); err == nil {
			p.close()
			t.Errorf("accepted %q", address)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if p, err := openShinyPreview(ctx, "http://127.0.0.1:3456/"); err == nil {
		p.close()
		t.Fatal("accepted a completed request")
	}
}

func shinyTestPage(t *testing.T, ctx context.Context, target string) (*shinyPreview, *http.Client) {
	t.Helper()
	p, err := openShinyPreview(ctx, target+"/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.close)
	proxy := &url.URL{Scheme: "socks5", Host: p.Addr().String()}
	transport := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}
	t.Cleanup(transport.CloseIdleConnections)
	return p, &http.Client{Transport: transport, Timeout: 4 * time.Second}
}

func TestShinyPreviewOrigin(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" || r.Header.Get("Forwarded") != "" {
			t.Error("private browser data forwarded")
		}
		if r.URL.Path == "/jump" {
			http.Redirect(w, r, "https://other.invalid/", 302)
			return
		}
		if r.URL.Path != "/assets/style.css" || r.URL.RawQuery != "v=3" {
			t.Errorf("request URI %q", r.RequestURI)
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Alt-Svc", `h2="other.invalid:443"`)
		w.Header().Set("Content-Type", "text/css")
		io.WriteString(w, "body{}")
	}))
	defer server.Close()
	p, browser := shinyTestPage(t, t.Context(), server.URL)
	other, _ := shinyTestPage(t, t.Context(), server.URL)
	if p.host == other.host || p.Addr().String() == other.Addr().String() {
		t.Fatal("shared browser route")
	}
	do := func(path, method, host, origin, upgrade string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, p.origin()+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		req.Header.Set("Authorization", "secret")
		req.Header.Set("Referer", p.origin()+"/")
		req.Header.Set("Forwarded", "for=other.invalid")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if upgrade != "" {
			req.Header.Set("Connection", "Upgrade")
			req.Header.Set("Upgrade", upgrade)
		}
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			body, err := io.ReadAll(resp.Body)
			if err != nil || string(body) != "body{}" || resp.Header.Get("Content-Type") != "text/css" ||
				resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "ws://"+p.host) ||
				resp.Header.Get("Alt-Svc") != "" || resp.Header.Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("unexpected response %v", resp.Header)
			}
		}
		return resp.StatusCode
	}
	if do("/assets/style.css?v=3", "GET", p.host, "", "") != 200 || do("/jump", "GET", p.host, "", "") != 502 {
		t.Fatal("asset or redirect")
	}
	for _, route := range []string{server.URL, other.origin(), "http://other.invalid", "http://" + p.host + ":9000"} {
		if response, err := browser.Get(route); err == nil {
			response.Body.Close()
			t.Errorf("SOCKS route allowed %s", route)
		}
	}
	if do("/", "GET", other.host, "", "") != 403 || do("/", "GET", p.host, other.origin(), "") != 403 ||
		do("/", "PUT", p.host, "", "") != 403 || do("/websocket/", "GET", p.host, other.origin(), "websocket") != 403 ||
		do("/websocket/", "GET", p.host, "", "websocket") != 403 || do("/other", "GET", p.host, p.origin(), "websocket") != 403 ||
		do("/websocket/", "GET", p.host, p.origin(), "h2c") != 403 || calls.Load() != 2 {
		t.Fatalf("unsafe request reached Shiny (%d)", calls.Load())
	}
}

func TestShinyPreviewDisconnect(t *testing.T) {
	peer := make(chan net.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/websocket/" || r.Header.Get("Origin") != "http://"+r.Host {
			t.Errorf("unexpected upgrade %q %q", r.Host, r.Header.Get("Origin"))
		}
		c, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		_ = buf.Flush()
		peer <- c
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p, browser := shinyTestPage(t, ctx, server.URL)
	req, err := http.NewRequestWithContext(t.Context(), "GET", p.origin()+"/websocket/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", p.origin())
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, err := browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 101 {
		t.Fatalf("upgrade %s", resp.Status)
	}
	var socket net.Conn
	select {
	case socket = <-peer:
	case <-time.After(3 * time.Second):
		t.Fatal("upgrade did not reach the Shiny server")
	}
	defer socket.Close()
	pending, err := net.DialTimeout("tcp4", p.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer pending.Close()
	cancel()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		t.Fatal("preview remained open")
	}
	for _, connection := range []net.Conn{socket, pending} {
		_ = connection.SetReadDeadline(time.Now().Add(time.Second))
		var b [1]byte
		_, err := connection.Read(b[:])
		if err == nil || isShinyTimeout(err) {
			t.Fatal("socket remained open")
		}
	}
	if c, err := net.DialTimeout("tcp4", p.Addr().String(), time.Second); err == nil {
		c.Close()
		t.Fatal("listener remained open")
	}
	p.close()
}

func isShinyTimeout(err error) bool {
	e, ok := err.(net.Error)
	return ok && e.Timeout()
}

func TestShinyPreviewWebView(t *testing.T) {
	if _, err := testPage(t, Config{Page: ShinyPage, Address: "http://127.0.0.1:3000/"}).shinyWeb(); err == nil {
		t.Fatal("raw address bypassed the route")
	}
	site, err := OpenShinySite(t.Context(), "http://127.0.0.1:3000/")
	if err != nil {
		t.Fatal(err)
	}
	defer site.Close()
	page := testPage(t, Config{Page: ShinyPage, Shiny: site})
	web, err := page.shinyWeb()
	if err != nil {
		t.Fatal(err)
	}
	defer page.cancel()
	if !web.Ephemeral || web.Proxy != site.page.Addr().String() || web.URL != site.page.origin()+"/" ||
		web.Scheme != nil || web.OnMessage != nil || web.NewWindow != nil || web.Download != nil || web.DownloadDestination != nil ||
		web.Navigate == nil || web.Partition != "" {
		t.Fatal("page gained shared storage, a host bridge, direct access, or a way to open windows")
	}
	for _, nav := range []app.WebNavigation{
		{URL: web.URL, MainFrame: false},
		{URL: site.page.origin() + ".invalid/", MainFrame: true},
		{URL: "http://127.0.0.1:3000/", MainFrame: true},
		{URL: "file:///tmp/app.R", MainFrame: true},
		{URL: "about:blank", MainFrame: true},
		{URL: "data:text/html,<p>no</p>", MainFrame: true},
	} {
		if web.Navigate(nav) {
			t.Fatal("accepted another page", nav)
		}
	}
	nav := app.WebNavigation{URL: web.URL + "#plot", MainFrame: true}
	if !web.Navigate(nav) {
		t.Fatal("rejected local page")
	}
	if _, err := testPage(t, Config{Page: ShinyPage, Shiny: site}).shinyWeb(); err == nil {
		t.Fatal("reused another window's route")
	}
	page.cancel()
	if web.Navigate(nav) {
		t.Fatal("closed route accepted navigation")
	}
}
