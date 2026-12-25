package webpreview

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const shinyPageLimit = 24

type shinyPreview struct {
	net.Listener
	ctx    context.Context
	stop   context.CancelFunc
	slots  chan struct{}
	host   string
	target *url.URL
	proxy  *httputil.ReverseProxy
	done   chan struct{}
}

func openShinyPreview(ctx context.Context, address string) (*shinyPreview, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port < 1024 || address != "http://127.0.0.1:"+strconv.FormatUint(port, 10)+"/" {
		return nil, errors.New("expected a local Shiny listener")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	var key [16]byte
	rand.Read(key[:])
	ctx, cancel := context.WithCancel(ctx)
	page := &shinyPreview{Listener: listener, ctx: ctx, stop: cancel, slots: make(chan struct{}, shinyPageLimit),
		host: "shiny-" + hex.EncodeToString(key[:]) + ".invalid", target: u, done: make(chan struct{})}
	// A fresh transport has no environment or system proxy. Even an
	// unexpected request URL cannot change the pinned TCP destination.
	t := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if addr != u.Host || page.ctx.Err() != nil {
				return nil, net.ErrClosed
			}
			dial := &net.Dialer{Timeout: 4 * time.Second}
			return dial.DialContext(ctx, "tcp4", u.Host)
		},
		MaxConnsPerHost: shinyPageLimit, IdleConnTimeout: 15 * time.Second, ResponseHeaderTimeout: 20 * time.Second,
	}
	page.proxy = &httputil.ReverseProxy{Transport: t, Rewrite: page.rewrite, ModifyResponse: page.restrict,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, _ error) {
			w.WriteHeader(http.StatusBadGateway)
		}}
	server := &http.Server{Handler: page, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 64 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	// Server.Close does not close upgraded connections. Accept ties those
	// sockets to the same lifetime, including while they are handshaking.
	context.AfterFunc(ctx, func() { _ = server.Close() })
	go func() {
		defer close(page.done)
		defer cancel()
		defer t.CloseIdleConnections()
		_ = server.Serve(page)
	}()
	return page, nil
}

func (s *shinyPreview) origin() string { return "http://" + s.host }
func (s *shinyPreview) close()         { s.stop(); <-s.done }

func (s *shinyPreview) Accept() (net.Conn, error) {
	for {
		c, err := s.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case s.slots <- struct{}{}:
			return &shinyConn{Conn: c, host: s.host, release: func() { <-s.slots }, stop: context.AfterFunc(s.ctx, func() { _ = c.Close() })}, nil
		default:
			_ = c.Close()
		}
	}
}

type shinyConn struct {
	net.Conn
	host    string
	once    sync.Once
	release func()
	stop    func() bool
}

func (c *shinyConn) Close() error {
	c.once.Do(func() { c.stop(); c.release() })
	return c.Conn.Close()
}

func (c *shinyConn) Read(p []byte) (int, error) {
	if c.host != "" {
		host := c.host
		c.host = ""
		if !shinyHandshake(c.Conn, host) {
			_ = c.Close()
			return 0, net.ErrClosed
		}
	}
	return c.Conn.Read(p)
}

// The SOCKS endpoint only accepts the per-page opaque domain on port 80.
// It never resolves a name or connects to a browser-supplied destination.
func shinyHandshake(c net.Conn, host string) bool {
	var buf [260]byte
	read := func(n int) bool { _, err := io.ReadFull(c, buf[:n]); return err == nil }
	if !read(2) || buf[0] != 5 || buf[1] == 0 {
		return false
	}
	n := int(buf[1])
	if !read(n) || bytes.IndexByte(buf[:n], 0) < 0 {
		return false
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return false
	}
	if !read(5) || buf[0] != 5 || buf[1] != 1 || buf[2] != 0 || buf[3] != 3 || int(buf[4]) != len(host) ||
		!read(len(host)+2) || string(buf[:len(host)]) != host || binary.BigEndian.Uint16(buf[len(host):]) != 80 {
		_, _ = c.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return false
	}
	_, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	return err == nil
}

func (s *shinyPreview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	upgrade := r.Header.Get("Upgrade")
	if s.ctx.Err() != nil || r.Host != s.host || !strings.HasPrefix(r.RequestURI, "/") || strings.HasPrefix(r.RequestURI, "//") ||
		r.URL.IsAbs() || (origin != "" && origin != s.origin()) || len(r.Header.Values("Origin")) > 1 || len(r.Header.Values("Upgrade")) > 1 ||
		(r.Method != "GET" && r.Method != "HEAD" && r.Method != "POST") ||
		(upgrade != "" && (!strings.EqualFold(upgrade, "websocket") || origin != s.origin() || r.Method != "GET" || r.URL.Path != "/websocket/")) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	s.proxy.ServeHTTP(w, r)
}

func (s *shinyPreview) rewrite(p *httputil.ProxyRequest) {
	p.SetURL(s.target)
	if p.In.Header.Get("Origin") != "" {
		p.Out.Header.Set("Origin", "http://"+s.target.Host)
	}
	p.Out.Header.Del("Authorization")
	p.Out.Header.Del("Referer")
}

func (s *shinyPreview) restrict(r *http.Response) error {
	if r.StatusCode == http.StatusSwitchingProtocols {
		return nil
	}
	if r.StatusCode >= 300 && r.StatusCode < 400 && r.StatusCode != http.StatusNotModified {
		return errors.New("Shiny redirect refused")
	}
	for _, h := range []string{"Refresh", "Link", "Alt-Svc", "Access-Control-Allow-Origin", "Report-To", "NEL"} {
		r.Header.Del(h)
	}
	r.Header.Set("Cache-Control", "no-store")
	r.Header.Set("Referrer-Policy", "no-referrer")
	r.Header.Set("X-DNS-Prefetch-Control", "off")
	r.Header.Set("X-Content-Type-Options", "nosniff")
	r.Header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), display-capture=(), usb=()")
	r.Header.Add("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws://"+s.host+"; "+
		"script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; "+
		"img-src 'self' data: blob:; font-src 'self' data:; frame-ancestors 'none'; object-src 'none'; "+
		"worker-src 'none'; frame-src 'none'; base-uri 'self'; form-action 'self'")
	return nil
}
