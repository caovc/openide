package webpreview

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// A real Shiny process uses WebSockets and owns its listener. Do not put it
// through the static widget transport. Intercept the Linux desktop launcher
// before it can open a user's browser, then exercise the requested address.
func TestWidgetShinySession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_SHINY") != "1" {
		t.Skip("OPENIDE_TEST_SHINY=1 requires Ark, shiny, Chromium and Playwright")
	}
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if !filepath.IsAbs(adapter) {
		t.Fatal("provide the absolute path to the Ark adapter")
	}
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	capture := filepath.Join(dir, "requested")
	launcher := filepath.Join(dir, "xdg-open")
	err := os.WriteFile(launcher, []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" > \"$OPENIDE_SHINY_CAPTURE\"\n"), 0700)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENIDE_SHINY_CAPTURE", capture)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	session := widgetSession(t, adapter)
	root := filepath.Join("..", "..", "..")
	demo, err := os.ReadFile(filepath.Join(root, "docs", "development", "openide-shiny-demo.R"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(code string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		reply, err := session.Do(ctx, datasession.Request{Op: "execute", Code: code})
		if err != nil || !reply.OK {
			t.Fatalf("session precondition: %v %s", err, reply.Error)
		}
	}
	check("stopifnot(requireNamespace('shiny', quietly=TRUE), " +
		"unname(Sys.which('xdg-open')) == file.path(dirname(Sys.getenv('OPENIDE_SHINY_CAPTURE')), 'xdg-open')); shiny_state <- 42L")
	for _, tc := range []struct {
		name      string
		code      string
		interrupt bool
	}{
		{"shiny-demo", string(demo), false},
		{"shiny-hello", "if (interactive()) shiny::runExample('01_hello')", true},
	} {
		ok := t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 85*time.Second)
			defer cancel()
			req := datasession.Request{Op: "execute", Code: tc.code}
			token := session.PrepareInterrupt(&req)
			if token == nil {
				t.Fatal("missing per-request interrupt")
			}
			var reply datasession.Response
			var execErr error
			done := make(chan struct{})
			go func() {
				defer close(done)
				reply, execErr = session.Do(ctx, req)
			}()
			ticker := time.NewTicker(30 * time.Millisecond)
			defer ticker.Stop()
			var address string
			for address == "" {
				select {
				case <-ctx.Done():
					t.Fatalf("waiting for Shiny launch: %v", ctx.Err())
				case <-done:
					t.Fatalf("Shiny exited before launch: %v %s", execErr, reply.Error)
				case <-ticker.C:
					data, err := os.ReadFile(capture)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						t.Fatal(err)
					}
					if strings.HasSuffix(string(data), "\n") {
						address = strings.TrimSpace(string(data))
					}
				}
			}
			if err := os.Remove(capture); err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(address)
			if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil ||
				(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
				t.Fatal("unexpected Shiny origin")
			}
			driver := filepath.Join(root, "integrations", "r", "session", "widget-browser.cjs")
			cmd := exec.CommandContext(ctx, "node", driver, tc.name, address)
			cmd.WaitDelay = 3 * time.Second
			data, err := cmd.CombinedOutput()
			t.Log(strings.TrimSpace(strings.ReplaceAll(string(data), address, "[Shiny]")))
			if err != nil {
				t.Fatalf("browser: %v", err)
			}
			if tc.interrupt {
				if err := token.Send(ctx); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-done:
			}
			if execErr != nil || reply.Widget != "" || reply.Interrupted != tc.interrupt || reply.OK == tc.interrupt {
				t.Fatalf("stop: err=%v ok=%t interrupted=%t widget=%t error=%q", execErr, reply.OK, reply.Interrupted, reply.Widget != "", reply.Error)
			}
			if !tc.interrupt && !strings.Contains(reply.Output, "OpenIDE Shiny demo stopped") {
				t.Fatal("did not return from runApp after clicking stop")
			}
			dialer := net.Dialer{Timeout: time.Second}
			if conn, err := dialer.DialContext(ctx, "tcp", u.Host); err == nil {
				conn.Close()
				t.Fatal("Shiny listener is still active")
			}
		})
		if !ok {
			return
		}
		check("stopifnot(interactive(), identical(widget_pid, Sys.getpid()), identical(shiny_state, 42L))")
	}
}
