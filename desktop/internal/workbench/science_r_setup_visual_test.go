//go:build vivahead && lithevisual

package workbench

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceRSetup(t *testing.T) {
	adapter, dir := os.Getenv("OPENIDE_TEST_ARK_ADAPTER"), os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if adapter == "" || dir == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER and LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	home := t.TempDir()
	for _, k := range []string{"HOME", "R_USER", "USERPROFILE"} {
		t.Setenv(k, home)
	}
	lib := filepath.Join(home, "个人包库", "4.5")
	t.Setenv("R_LIBS_USER", lib)
	t.Setenv("R_LIBS", home)
	t.Setenv("R_LIBS_SITE", home)
	a.arkAdapter = func(ctx context.Context) (string, error) { return adapter, ctx.Err() }
	a.openToolWindow(itemScience)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "was_replayed <- 1L"})
	awaitStateWithin(t, h, 30*time.Second, "missing jsonlite result", func() bool { return !s.busy })
	if s.rStarted && s.client != nil {
		t.Skip("jsonlite already present in R's base library")
	}
	if target := s.activeRRecord().dependency; target == nil || filepath.Clean(target.Library()) != lib {
		t.Fatalf("missing target: %.480s", s.console)
	}
	capture := func(name string) {
		t.Helper()
		h.redraw()
		if err := window.Screenshot(filepath.Join(dir, "science-setup-"+name+".png")); err != nil {
			t.Fatal(err)
		}
	}
	capture("missing")
	action := h.shared("desktop.science.setup.action")
	if !h.shows(action) {
		t.Fatal("full-width console needs a visible install label")
	}
	h.clickLabeled(action)
	if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, "个人包库") {
		t.Fatal("missing installation details")
	}
	capture("review")
	h.clickLabeled(h.shared("ui.cancel"))
	if _, err := os.Stat(lib); !os.IsNotExist(err) {
		t.Fatal("cancel created a package library")
	}
	if repo := os.Getenv("OPENIDE_TEST_JSONLITE_REPO"); repo != "" {
		mirror := httptest.NewTLSServer(http.FileServer(http.Dir(repo)))
		defer mirror.Close()
		cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: mirror.Certificate().Raw})
		path := filepath.Join(home, "mirror.pem")
		if err := os.WriteFile(path, cert, 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CURL_CA_BUNDLE", path)
		t.Setenv("SSL_CERT_FILE", path)
		t.Setenv("NO_PROXY", "127.0.0.1")
		t.Setenv("no_proxy", "127.0.0.1")
		a.settings.Science.CRANMirror = mirror.URL
		h.clickLabeled(action)
		if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, mirror.URL) {
			t.Fatal("wrong mirror")
		}
		h.clickLabeled(h.shared("desktop.science.setup.install"))
		awaitStateWithin(t, h, 80*time.Second, "installation and restart", func() bool { return !s.busy && s.setup == nil })
		if s.client == nil || !s.rStarted || s.activeRRecord().dependency != nil {
			t.Fatalf("retry failed: %.500s", s.console)
		}
		a.sendScience(p, datasession.Request{Op: "execute", Code: "if (interactive() && !exists('was_replayed')) cat('fresh', 'session')"})
		awaitStateWithin(t, h, 20*time.Second, "interactive check", func() bool { return !s.busy })
		if !strings.Contains(s.console, "fresh session") {
			t.Fatal("console was not interactive or replayed a submission")
		}
		capture("running")
	}
}
