package webpreview

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func widgetFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func widgetBrowser(t *testing.T, ctx context.Context, path string) *WidgetBrowser {
	t.Helper()
	b, err := OpenWidgetBrowser(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return b
}

func widgetRequest(t *testing.T, address, method, host string, headers map[string]string, status int) (http.Header, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("status %d, want %d", res.StatusCode, status)
	}
	if status >= 400 && len(body) != 0 {
		t.Fatal("rejected request disclosed a response body")
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "" || res.Header.Get("Cache-Control") != "no-store" ||
		res.Header.Get("Referrer-Policy") != "no-referrer" || res.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" ||
		res.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("unexpected response policy %v", res.Header)
	}
	return res.Header, string(body)
}

func TestWidgetBrowserDependencies(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "widget-demo")
	const document = `<script src="index_files/pkg/main.js"></script><div class="html-widget"></div>`
	path := widgetFile(t, dir, "index.html", document)
	files := map[string]string{
		"pkg/main.js": "text/javascript", "pkg/table.css": "text/css",
		"pkg/font.woff2": "font/woff2", "pkg/data #1.json": "application/json",
		"pkg/logo.svg": "image/svg+xml", "pkg/plot.wasm": "application/wasm",
	}
	for name := range files {
		widgetFile(t, dir, "index_files/"+name, name)
	}
	b := widgetBrowser(t, t.Context(), path)
	u, err := url.Parse(b.URL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || !strings.HasSuffix(u.Path, "/index.html") {
		t.Fatal("expected a loopback document URL")
	}
	h, body := widgetRequest(t, b.URL, "GET", "", map[string]string{"Sec-Fetch-Site": "none"}, 200)
	if body != document || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatal("wrong document")
	}
	h, body = widgetRequest(t, b.URL, "HEAD", "", nil, 200)
	if body != "" || h.Get("Content-Length") != strconv.Itoa(len(document)) {
		t.Fatal("incorrect HEAD response")
	}
	for name, kind := range files {
		asset := u.ResolveReference(&url.URL{Path: "index_files/" + name, RawQuery: "v=1"})
		h, body := widgetRequest(t, asset.String(), "GET", "", map[string]string{
			"Origin": "http://" + u.Host, "Sec-Fetch-Site": "same-origin",
		}, 200)
		if body != name || !strings.HasPrefix(h.Get("Content-Type"), kind) {
			t.Errorf("%s received %q (%s)", name, body, h.Get("Content-Type"))
		}
	}
	_, body = widgetRequest(t, b.URL, "GET", "", map[string]string{"Range": "bytes=1-6"}, 206)
	if body != document[1:7] {
		t.Fatal("incorrect range response")
	}
}

func TestWidgetBrowserScope(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "widget-scope")
	path := widgetFile(t, dir, "index.html", "widget")
	widgetFile(t, dir, "secret.txt", "private")
	widgetFile(t, dir, "index_files/lib/.hidden", "private")
	b := widgetBrowser(t, t.Context(), path)
	other := widgetBrowser(t, t.Context(), path)
	u, _ := url.Parse(b.URL)
	v, _ := url.Parse(other.URL)
	if u.Host == v.Host || u.Path == v.Path || u.Path == "/index.html" {
		t.Fatal("shared listener or URL token")
	}
	prefix := strings.TrimSuffix(b.URL, "index.html")
	for _, route := range []string{"", "secret.txt", "index_files/", "index_files/lib", "index_files/lib/.hidden",
		"index_files/../secret.txt", "index_files/%2e%2e/secret.txt", "index_files/..%5Csecret.txt", "index_files//secret.txt"} {
		widgetRequest(t, prefix+route, "GET", "", nil, 404)
	}
	for _, route := range []string{"/index.html", "/favicon.ico", v.Path} {
		widgetRequest(t, "http://"+u.Host+route, "GET", "", nil, 404)
	}
	widgetRequest(t, b.URL, "GET", "localhost:"+u.Port(), nil, 404)
	widgetRequest(t, b.URL, "GET", "", map[string]string{"Origin": "http://" + v.Host}, 404)
	widgetRequest(t, b.URL, "GET", "", map[string]string{"Sec-Fetch-Site": "cross-site"}, 404)
	widgetRequest(t, b.URL, "GET", "", map[string]string{"Sec-Fetch-Site": "same-site"}, 404)
	h, _ := widgetRequest(t, b.URL, "POST", "", nil, 405)
	if h.Get("Allow") != "GET, HEAD" {
		t.Error("unexpected allowed methods")
	}
}

func TestWidgetBrowserArtifactBoundary(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{
		widgetFile(t, dir, "index.html", "project"),
		widgetFile(t, dir, "widget-demo/report.html", "report"),
		filepath.Join(dir, "widget-demo", "index.html"),
	} {
		if b, err := OpenWidgetBrowser(t.Context(), path); err == nil {
			b.Close()
			t.Fatal("accepted a non-widget entry point")
		}
	}
	path := widgetFile(t, dir, "widget-demo/index.html", "page")
	large := widgetFile(t, dir, "widget-demo/index_files/large.js", "")
	if err := os.Truncate(large, siteFileBytes+1); err != nil {
		t.Fatal(err)
	}
	b := widgetBrowser(t, t.Context(), path)
	widgetRequest(t, strings.TrimSuffix(b.URL, "index.html")+"index_files/large.js", "GET", "", nil, 413)
}

func TestWidgetBrowserConfinesLinks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "widget-links")
	path := widgetFile(t, dir, "index.html", "page")
	widgetFile(t, dir, "private/data", "private")
	widgetFile(t, dir, "index_files/file", "ok")
	if err := os.Symlink("../private", filepath.Join(dir, "index_files", "alias")); err != nil {
		t.Skipf("creating symlinks requires OS permission: %v", err)
	}
	b := widgetBrowser(t, t.Context(), path)
	widgetRequest(t, strings.TrimSuffix(b.URL, "index.html")+"index_files/alias/data", "GET", "", nil, 404)
	second := filepath.Join(t.TempDir(), "widget-linked")
	linked := widgetFile(t, second, "index.html", "page")
	if err := os.Symlink(filepath.Join(dir, "private"), filepath.Join(second, "index_files")); err != nil {
		t.Fatal(err)
	}
	if b, err := OpenWidgetBrowser(t.Context(), linked); err == nil {
		b.Close()
		t.Fatal("accepted a linked dependency root")
	}
	third := filepath.Join(t.TempDir(), "widget-entry")
	widgetFile(t, third, "other.html", "private")
	entry := filepath.Join(third, "index.html")
	if err := os.Symlink("other.html", entry); err != nil {
		t.Fatal(err)
	}
	if b, err := OpenWidgetBrowser(t.Context(), entry); err == nil {
		b.Close()
		t.Fatal("accepted a linked entry file")
	}
}

func TestWidgetBrowserLifetime(t *testing.T) {
	path := widgetFile(t, t.TempDir(), "widget-demo/index.html", "standalone")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b := widgetBrowser(t, ctx, path)
	widgetRequest(t, b.URL, "GET", "", nil, 200)
	u, _ := url.Parse(b.URL)
	// A partially sent request cannot keep the listener alive on session stop.
	conn, err := net.DialTimeout("tcp4", u.Host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\n"); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		t.Fatal("cancellation did not stop the listener")
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("pending request remained connected: %v", err)
	}
	if _, err := OpenWidgetBrowser(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("starting after cancellation: %v", err)
	}
	other := widgetBrowser(t, t.Context(), path)
	results := make(chan error, 4)
	for range cap(results) {
		go func() { results <- other.Close() }()
	}
	timeout := time.After(5 * time.Second)
	for range cap(results) {
		select {
		case err := <-results:
			if err != nil {
				t.Error(err)
			}
		case <-timeout:
			t.Fatal("concurrent close did not complete")
		}
	}
}
