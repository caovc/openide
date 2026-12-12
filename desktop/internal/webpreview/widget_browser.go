package webpreview

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WidgetBrowser serves a single R session artifact to the system browser.
// URL is private to this preview. Do not record it in diagnostics.
type WidgetBrowser struct {
	URL string

	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// OpenWidgetBrowser expects the absolute widget-*/index.html path validated
// by datasession. R owns these temporary files. The browser only holds read
// handles until ctx is cancelled or Close is called, and writes nothing.
func OpenWidgetBrowser(ctx context.Context, path string) (*WidgetBrowser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if !filepath.IsAbs(path) || filepath.Base(path) != "index.html" || !strings.HasPrefix(filepath.Base(dir), "widget-") {
		return nil, fs.ErrInvalid
	}
	// Pin the entry file and its dependency directory separately. In particular,
	// even an in-tree link from index_files back to a sibling cannot expose it.
	root, err := openWidgetRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	index, size, err := openWidgetFile(root, "index.html")
	if err != nil {
		return nil, err
	}
	site := &widgetSite{index: index, size: size, prefix: "/" + rand.Text() + "/"}
	// A standalone widget may have no local dependencies.
	// log-exempt: 预期的缺失：没有外部资源的组件没有 index_files 目录。
	if info, err := root.Lstat("index_files"); err == nil {
		if !info.IsDir() {
			return nil, errors.Join(errNotRegular, index.Close())
		}
		site.assets, err = root.OpenRoot("index_files")
		if err != nil {
			return nil, errors.Join(err, index.Close())
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.Join(err, index.Close())
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, errors.Join(err, site.close())
	}
	site.host = ln.Addr().String()
	server := &http.Server{
		Handler:           site,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    32 << 10,
		// Never let net/http send request or token details to stderr.
		ErrorLog: log.New(io.Discard, "", 0),
	}
	ctx, cancel := context.WithCancel(ctx)
	b := &WidgetBrowser{
		URL:    "http://" + site.host + site.prefix + "index.html",
		cancel: cancel,
		done:   make(chan struct{}),
	}
	stopped := make(chan error, 1)
	context.AfterFunc(ctx, func() { stopped <- server.Close() })
	go func() {
		defer close(b.done)
		err := server.Serve(ln)
		cancel()
		// log-exempt: 用户取消：切换组件或结束会话时主动停止监听。
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		b.err = errors.Join(err, <-stopped, site.close())
	}()
	return b, nil
}

// Close stops the listener and releases the handles. Concurrent calls wait
// for the same cleanup, including one already started by context cancellation.
func (b *WidgetBrowser) Close() error {
	b.cancel()
	<-b.done
	return b.err
}

type widgetSite struct {
	host, prefix string
	index        *os.File
	size         int64
	assets       *os.Root
}

func (s *widgetSite) close() error {
	err := s.index.Close()
	if s.assets != nil {
		err = errors.Join(err, s.assets.Close())
	}
	return err
}

func openWidgetRoot(dir string) (*os.Root, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errNotRegular
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	if opened, err := root.Stat("."); err != nil || !os.SameFile(info, opened) {
		return nil, errors.Join(errNotRegular, err, root.Close())
	}
	return root, nil
}

func openWidgetFile(root *os.Root, name string) (*os.File, int64, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errNotRegular
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, 0, errors.Join(errNotRegular, err, f.Close())
	}
	if opened.Size() > siteFileBytes {
		return nil, 0, errors.Join(errTooLarge, f.Close())
	}
	return f, opened.Size(), nil
}

func (s *widgetSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'none'")

	name, ok := strings.CutPrefix(r.URL.Path, s.prefix)
	origin, source := r.Header.Get("Origin"), r.Header.Get("Sec-Fetch-Site")
	if !ok || r.Host != s.host || r.URL.IsAbs() ||
		(origin != "" && origin != "http://"+s.host) ||
		(source != "" && source != "none" && source != "same-origin") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	f, size := s.index, s.size
	if name != "index.html" {
		asset, ok := strings.CutPrefix(name, "index_files/")
		if !ok || s.assets == nil || !fs.ValidPath(asset) || strings.ContainsAny(asset, "\\:") || strings.Contains(name, "/.") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var err error
		f, size, err = openWidgetFile(s.assets, filepath.FromSlash(asset))
		if errors.Is(err, errTooLarge) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		defer f.Close()
	}
	kind := mimeOf(name)
	if kind == "application/octet-stream" {
		if typ := mime.TypeByExtension(filepath.Ext(name)); typ != "" {
			kind = typ
		}
	}
	h.Set("Content-Type", kind)
	// A separate cursor per request keeps concurrent range reads independent.
	http.ServeContent(w, r, name, time.Time{}, io.NewSectionReader(f, 0, size))
}
