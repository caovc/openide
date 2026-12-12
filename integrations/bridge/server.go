package bridge

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxRequest  = 512 << 10
	maxResult   = 4 << 20
	callTimeout = 2 * time.Minute
	pingPath    = "/v1/ping"
	callPath    = "/v1/call"
)

type Server struct {
	http   *http.Server
	path   string
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
	err    error
}

// Listen publishes a private endpoint for one trusted project. Cancel ctx on
// trust loss. A handler must obtain explicit user approval for each request
// and respect cancellation while awaiting the decision and runtime response.
func Listen(ctx context.Context, root string, handler func(context.Context, Call) (any, error)) (*Server, error) {
	workspace, err := workspaceID(root)
	if err != nil || handler == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	d := descriptor{Workspace: workspace, Instance: randomHex(16), Token: randomHex(32), Expires: time.Now().Add(lifetime)}
	cert, err := serverCertificate(d.Expires)
	if err != nil {
		return nil, ErrUnavailable
	}
	d.Certificate = cert.Certificate[0]
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, ErrUnavailable
	}
	d.Port = ln.Addr().(*net.TCPAddr).Port
	path, err := d.publish(root)
	if err != nil {
		ln.Close()
		return nil, err
	}

	live, cancel := context.WithDeadline(ctx, d.Expires)
	api := &endpoint{
		host: ln.Addr().String(), token: "Bearer " + d.Token, handle: handler,
		active: make(chan struct{}, 1),
	}
	s := &Server{path: path, cancel: cancel, done: make(chan struct{}), http: &http.Server{
		Handler: api, BaseContext: func(net.Listener) context.Context { return live },
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: callTimeout + 5*time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 8192,
		ErrorLog: log.New(io.Discard, "", 0),
	}}
	context.AfterFunc(live, func() { s.Close() })
	go func() {
		config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
		_ = s.http.Serve(tls.NewListener(ln, config))
		s.Close()
	}()
	return s, nil
}

// Done closes after explicit shutdown, context cancellation or expiry.
func (s *Server) Done() <-chan struct{} { return s.done }

// Close cancels queued approvals and running requests without waiting for
// user interaction. The credential cannot be reused by a subsequent server.
func (s *Server) Close() error {
	s.once.Do(func() {
		s.cancel()
		s.err = s.http.Close()
		if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.err = ErrUnavailable
		}
		close(s.done)
	})
	return s.err
}

// Authenticate the IDE to the plugin before the latter sends any credential
// or source. A crashed IDE's old loopback port can belong to another process.
func serverCertificate(expires time.Time) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Minute), NotAfter: expires,
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:    x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

type endpoint struct {
	host, token string
	handle      func(context.Context, Call) (any, error)
	active      chan struct{}
}

func (e *endpoint) allowed(r *http.Request) bool {
	if r.Method != http.MethodPost || r.Host != e.host || r.Header.Get("Content-Type") != "application/json" ||
		len(r.Header.Values("Authorization")) != 1 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(e.token)) != 1 {
		return false
	}
	for name := range r.Header {
		switch strings.ToLower(name) {
		case "origin", "referer", "forwarded":
			return false
		}
		if strings.HasPrefix(strings.ToLower(name), "sec-fetch-") || strings.HasPrefix(strings.ToLower(name), "x-forwarded-") {
			return false
		}
	}
	return true
}

func (e *endpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !e.allowed(r) || r.Context().Err() != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.ContentLength < 0 || r.ContentLength > maxRequest {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	switch r.RequestURI {
	case pingPath:
		w.WriteHeader(http.StatusNoContent)
		return
	case callPath:
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
	var call Call
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err != nil || !utf8.Valid(raw) || decoder.Decode(&call) != nil || decoder.Decode(new(any)) != io.EOF || Validate(call) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	select {
	case e.active <- struct{}{}:
		defer func() { <-e.active }()
	default:
		w.WriteHeader(http.StatusConflict)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
	defer cancel()
	if ctx.Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	result, err := e.handle(ctx, call)
	switch {
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTimeout):
		w.WriteHeader(http.StatusGatewayTimeout)
	case errors.Is(err, ErrDenied):
		w.WriteHeader(http.StatusForbidden)
	case errors.Is(err, ErrUnavailable):
		w.WriteHeader(http.StatusServiceUnavailable)
	case errors.Is(err, ErrBusy):
		w.WriteHeader(http.StatusConflict)
	case errors.Is(err, ErrTooLarge):
		w.WriteHeader(http.StatusRequestEntityTooLarge)
	case errors.Is(err, ErrInvalid):
		w.WriteHeader(http.StatusBadRequest)
	case err != nil:
		w.WriteHeader(http.StatusInternalServerError)
	default:
		b, err := json.Marshal(result)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if len(b) > maxResult {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}
}
