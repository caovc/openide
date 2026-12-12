package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRejectForeignRequestsBeforeApproval(t *testing.T) {
	ctx, root := isolate(t)
	var calls atomic.Int32
	s := startBridge(t, ctx, root, func(context.Context, Call) (any, error) { calls.Add(1); return nil, nil })
	e := s.http.Handler.(*endpoint)
	data, _ := json.Marshal(status())
	for _, modify := range []func(*http.Request){
		func(r *http.Request) { r.Header.Del("Authorization") },
		func(r *http.Request) { r.Header.Set("Authorization", "Bearer fake") },
		func(r *http.Request) { r.Header.Set("Origin", "null") },
		func(r *http.Request) { r.Header.Set("Referer", "") },
		func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") },
		func(r *http.Request) { r.Header.Set("X-Forwarded-Host", "127.0.0.1") },
		func(r *http.Request) { r.Host = "localhost" },
		func(r *http.Request) { r.Method = "GET" },
		func(r *http.Request) { r.RequestURI = callPath + "?token=fake" },
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
		func(r *http.Request) { r.ContentLength = maxRequest + 1 },
		func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(`{"name":"r_execute","arguments":{}}`)) },
	} {
		req := httptest.NewRequest("POST", callPath, bytes.NewReader(data))
		req.Host = e.host
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", e.token)
		modify(req)
		w := httptest.NewRecorder()
		e.ServeHTTP(w, req)
		if w.Code < 400 || w.Body.Len() != 0 {
			t.Fatal("invalid request accepted or leaked details", w.Code)
		}
	}
	if calls.Load() != 0 {
		t.Errorf("received %d calls", calls.Load())
	}
}

func TestReusedPortDoesNotReceiveSecrets(t *testing.T) {
	ctx, root := isolate(t)
	s := startBridge(t, ctx, root, func(context.Context, Call) (any, error) { return nil, nil })
	d := readEndpoint(t, s)
	var calls atomic.Int32
	other := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	other.Config.ErrorLog = log.New(io.Discard, "", 0)
	other.StartTLS()
	defer other.Close()
	d.Port = other.Listener.Addr().(*net.TCPAddr).Port
	if _, err := d.post(ctx, callPath, []byte("private code")); err != ErrUnavailable || calls.Load() != 0 {
		t.Fatal("an unrelated service at a recycled port received a request")
	}
}

func TestResponseSizeAndErrorRedaction(t *testing.T) {
	ctx, root := isolate(t)
	startBridge(t, ctx, root, func(_ context.Context, c Call) (any, error) {
		switch c.Name {
		case "session_status":
			return strings.Repeat("!", maxResult), nil
		case "r_objects":
			return nil, io.ErrUnexpectedEOF
		default:
			return nil, ErrDenied
		}
	})
	target, err := Discover(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]error{"session_status": ErrTooLarge, "r_objects": ErrFailed, "r_packages": ErrDenied} {
		if data, err := Invoke(ctx, target, Call{name, json.RawMessage("{}")}); err != want || data != nil {
			t.Errorf("%s failure was not sanitized, got %v", name, err)
		}
	}
}
