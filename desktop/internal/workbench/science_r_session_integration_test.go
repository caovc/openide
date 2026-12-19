package workbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceRSessionConcurrentArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	// The merged startup warning comes before the normal welcome text.
	if err := os.WriteFile(filepath.Join(p.root, "warning.Rproj"), []byte("Encoding: UTF-8\nnot a field\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ready := func() *datasession.Client {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "Ark handshake", func() bool { return !s.busy })
		if !s.rStarted || s.client == nil || s.client.ArkDirectory() == "" || s.activeRRecord().version == "" {
			t.Fatalf("missing Ark session or version: %.480s", s.console)
		}
		_, version := s.client.ArkInstallation()
		title, _, _ := s.activeRRecord().menuText(a.language(), s)
		header := a.rSessionHeader(a.language(), s, h.shared("desktop.science.running"))
		warning := strings.Index(s.console, "Malformed .Rproj")
		if warning < 0 || strings.Index(s.console, "The R Foundation") <= warning || version == "" ||
			!strings.Contains(title, version) || !strings.Contains(header, version) {
			t.Fatalf("missing startup warning or version %q in %q / %q: %.480s", version, title, header, s.console)
		}
		return s.client
	}
	a.sendScience(p, datasession.Request{Op: "start"})
	first := ready()
	firstDir := first.ArkDirectory()
	launcher, firstVersion := first.ArkInstallation()
	if !filepath.IsAbs(launcher) {
		t.Fatal("the running kernel did not identify Rscript")
	}
	alternate := os.Getenv("OPENIDE_TEST_R_ALTERNATE")
	if alternate != "" {
		if !filepath.IsAbs(alternate) {
			t.Fatal("OPENIDE_TEST_R_ALTERNATE must be the absolute path of a different Rscript")
		}
		launcher = alternate
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `value <- 11L
answer <- readline("First? ")
cat("A", answer, value, sep = ":")`})
	awaitStateWithin(t, h, 30*time.Second, "input in the first session", func() bool {
		return !s.busy || s.live != nil && s.live.input != nil
	})
	if !s.busy || s.live == nil || s.live.input == nil {
		t.Fatal("first session did not reach readline")
	}
	// The second session must honor its launch choice even if the saved
	// default no longer exists. The first process waits for input throughout.
	a.settings.Science.Rscript = filepath.Join(t.TempDir(), "missing")
	a.startScienceRSession(p, launcher)
	if s.rActive != 1 || !s.busy {
		t.Fatal("could not start a new session while another was waiting for input")
	}
	second := ready()
	secondDir := second.ArkDirectory()
	_, secondVersion := second.ArkInstallation()
	if alternate != "" && firstVersion == secondVersion {
		t.Fatalf("the selected R installation reused version %s", firstVersion)
	}
	t.Logf("concurrent Ark kernels running R %s and R %s", firstVersion, secondVersion)
	if secondDir == firstDir || first.ArkDirectory() != firstDir || s.launcher != launcher || s.live != nil {
		t.Fatal("new session took over the first process, launcher or prompt")
	}
	// A relocated second installation can start with the right R version
	// while loading jsonlite from the first installation's site library.
	checkSite := ""
	if alternate != "" {
		checkSite = `local({
  pkg <- file.path(R.home(), "site-library", "jsonlite")
  if (file.exists(file.path(pkg, "DESCRIPTION"))) {
    stopifnot(identical(normalizePath(system.file(package = "jsonlite")), normalizePath(pkg)))
  }
})
`
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: checkSite + `value <- 22L
cat("B", value, sep = ":")
graphics::plot(value)`})
	awaitStateWithin(t, h, 30*time.Second, "second session calculation", func() bool { return !s.busy })
	if len(s.plotPaths) != 1 || !strings.Contains(s.console, "B:22") || strings.Contains(s.console, "First?") {
		t.Fatalf("unexpected second console or plot count: %d %.1000s", len(s.plotPaths), s.console)
	}
	if !a.switchScienceRSession(p, 0) || s.client != first || s.activeRRecord().version != firstVersion ||
		s.live == nil || s.live.input == nil || len(s.plotPaths) != 0 {
		t.Fatal("lost the first session's question or displayed another session's plot")
	}
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	in := s.live.input
	in.field.SetText("confirmed")
	a.sendRInput(p, in)
	if !in.sending || !a.switchScienceRSession(p, 1) {
		t.Fatal("could not leave the session while its answer was in flight")
	}
	awaitStateWithin(t, h, 30*time.Second, "first session completion in the background", func() bool {
		return !s.rSessions[0].away.busy
	})
	if s.client != second || s.activeRRecord().version != secondVersion || len(s.plotPaths) != 1 || strings.Contains(s.console, "A:confirmed:11") ||
		!a.switchScienceRSession(p, 0) || s.client != first || !strings.Contains(s.console, "A:confirmed:11") ||
		strings.Contains(s.console, "B:22") || s.live != nil || len(s.plotPaths) != 0 {
		t.Fatal("a reply, value or plot crossed consoles")
	}
	a.applyProjectTrust(p, false)
	if first.ArtifactContext().Err() == nil || second.ArtifactContext().Err() == nil || s.client != nil || len(s.rSessions) != 0 {
		t.Fatal("revoking trust did not close both kernels")
	}
	awaitStateWithin(t, h, 15*time.Second, "both Ark directories removed", func() bool {
		_, firstErr := os.Stat(firstDir)
		_, secondErr := os.Stat(secondDir)
		return errors.Is(firstErr, os.ErrNotExist) && errors.Is(secondErr, os.ErrNotExist)
	})
}
