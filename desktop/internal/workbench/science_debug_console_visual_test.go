//go:build vivahead && lithevisual

package workbench

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

// Use the approved bundled adapter so the editor can attach to the ordinary
// console while a separate Ark process debugs a script in the same project.
func scienceDebugConsoleHarness(t *testing.T) (*harness, *headless.Session, func(string, func() bool)) {
	t.Helper()
	if os.Getenv("OPENIDE_TEST_R") == "" {
		t.Skip("set OPENIDE_TEST_R with Rscript and jsonlite available")
	}
	h, window := scienceArkHarness(t, true)
	a, p := h.app, h.app.project
	a.switchScienceProfile(p, &integrations.R)
	s, d := &p.science, &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("console %q, debugger %q, stack %+v", s.console, d.output, d.frames)
		}
	})
	wait("the ordinary R console and its language server", func() bool {
		if failed := a.lspStatusFailedServer(); failed != nil {
			t.Fatalf("Ark startup failed: %s", failed.message)
		}
		if !p.scienceLayout.rStartQueued && !s.busy && s.client == nil {
			t.Fatal("the ordinary console did not start with Ark")
		}
		server := a.lspStatusServer()
		return s.rStarted && !s.busy && p.scienceArkDirectory() != "" && server != nil && server.isReady()
	})
	return h, window, wait
}

func TestVisualScienceDebugRConsoleIsolation(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, editor := s.client, a.lspStatusServer()
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 91"})
	wait("the ordinary console assignment", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "models/fit.R", `score <- function(x) {
  round(x)
}
fit <- function(x) {
  score(x - 1)
}
fit(3)
`)
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		server, found := a.semanticServer(doc)
		t.Logf("R editor language=%q current=%t opened=%t syncing=%t generation=%d plugin=%q server=%t ready=%t sameServer=%t sameClient=%t repository=%q",
			doc.languageID, p.docs.byPath(doc.path) == doc, doc.sync.opened, doc.sync.running, doc.sync.generation, doc.sync.pluginID,
			found, found && server.isReady(), server == editor, s.client == client, p.git.status.RepositoryRoot)
	})
	wait("R editor synchronization", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server == editor && server.isReady() && doc.sync.opened
	})
	a.toggleBreakpointAt(p, doc.path, 2)
	if !a.debugScienceFile(p, doc) {
		t.Fatal("the script did not use the R debugger")
	}
	wait("score inside fit", func() bool {
		return d.state == "paused" && len(d.frames) > 1 && strings.Contains(d.frames[0].Name, "score") && strings.Contains(d.frames[1].Name, "fit")
	})
	d.watch.input = "x"
	a.addDebugWatch(p)
	wait("score's argument", func() bool {
		return len(d.watch.entries) == 1 && d.watch.entries[0].value == "2"
	})
	a.selectDebugFrame(p, 1)
	wait("fit's argument", func() bool { return d.watch.entries[0].value == "3" })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("ordinary=", x, "\n", sep="")`})
	wait("the ordinary console while paused", func() bool { return !s.busy })
	if s.client != client || !strings.Contains(s.console, "ordinary=91") || d.activeSession() == nil || len(d.frames) < 2 ||
		d.vars.frame != 1 || d.watch.entries[0].value != "3" {
		t.Fatal("selecting a frame and using the console mixed the two R environments")
	}
	// Use the ordinary console's shortcut back to this frame. Neither
	// input draft is a command, even if the debugger last showed output.
	session := d.activeSession()
	s.panels.prompt.SetText("print(x)")
	d.watch.input = "x + 1"
	d.section = debugSectionConsole
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	frame := a.debugFrameLabel(session, 1, d.frames[1].Name)
	show := h.shared("desktop.science.debug.showPaused")
	wait("the paused debugger in the ordinary console toolbar", func() bool {
		button, ok := h.findPageHit(show)
		return ok && !button.Disabled && button.Hint == frame
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-paused.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, show)
	wait("the separate debug session and caller label", func() bool {
		return d.section == debugSectionThreads && h.shows(frame)
	})
	if d.activeSession() != session || s.client != client || s.busy || d.watch.entries[0].value != "3" ||
		d.watch.input != "x + 1" || s.panels.prompt.Text() != "print(x)" || d.localInputPending() {
		t.Fatal("returning to the caller changed the sessions, drafts or watched value")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-debug.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("debugger exit", func() bool { return d.activeSession() == nil })
	if s.client != client || !s.rStarted || editor != a.lspStatusServer() || !editor.isReady() ||
		len(d.watch.entries) != 1 || d.watch.entries[0].expression != "x" || d.watch.entries[0].value != "" {
		t.Fatal("debugger exit replaced the console or left a stale watch result")
	}
}

// Exercise the real adapter deadline. An indirect browser() inside a
// previously defined function cannot be identified from the submitted text.
func TestVisualScienceDebugRNestedPauseTimeout(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R_TIMEOUT") == "" {
		t.Skip("set OPENIDE_TEST_R_TIMEOUT for the real Ark inspection deadline")
	}
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, editor := s.client, a.lspStatusServer()
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 91"})
	wait("the ordinary console assignment", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "nested.R", `nested <- function() {
  browser()
  42
}
outer <- function() {
  marker <- 9
  browser()
  marker + 1
}
outer()
`)
	wait("the nested script in the ordinary R editor", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server == editor && server.isReady() && doc.sync.opened
	})
	t.Cleanup(func() {
		if d.activeSession() != nil {
			a.stopDebugByUser(p)
		}
	})
	start := func() {
		t.Helper()
		if !a.debugScienceFile(p, doc) {
			t.Fatal("the script did not use the R debugger")
		}
		wait("the outer R frame", func() bool {
			return d.hasLocalFrame() && d.vars.source == nil && strings.Contains(d.frames[d.vars.frame].Name, "outer")
		})
	}
	start()
	session := d.activeSession()
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText("nested()")
	h.key(gfx.KeyEnter)
	wait("the Ark timeout and recovery options", func() bool {
		return d.rTimeoutID != "" && !d.vars.loading && len(d.vars.pending) == 0 && h.showsWrapped(a.scienceDebugTimeoutHint())
	})
	if d.activeSession() != session || h.pageHit(a.text.Debug.Stop).Disabled {
		t.Fatal("the timeout closed the session or disabled Stop")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-timeout.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, a.text.Debug.Stop)
	wait("the stopped debugger and its cleanup", func() bool {
		if d.activeSession() != nil || d.state != "idle" || d.rTimeoutID != "" {
			return false
		}
		select {
		case <-session.cleanupDone:
			return true
		default:
			return false
		}
	})
	if session.cleanupErr != nil {
		t.Fatal(session.cleanupErr)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("ordinary=", x, "\n", sep="")`})
	wait("the original console binding", func() bool { return !s.busy && strings.Contains(s.console, "ordinary=91") })
	if s.client != client || editor != a.lspStatusServer() || !editor.isReady() {
		t.Fatal("stopping the debugger replaced the console or its language server")
	}
	start()
	if d.activeSession() == session || d.rTimeoutID != "" || h.showsWrapped(a.scienceDebugTimeoutHint()) {
		t.Fatal("a fresh session inherited the old Ark timeout")
	}
	a.continueDebug(p)
	wait("the new debugger's normal exit", func() bool { return d.activeSession() == nil })
}

// A slow expression can return a real R error after the inspector gives
// up. Release the response only after the user can see the timeout hint.
func TestVisualScienceDebugRLateEvaluationFailure(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R_TIMEOUT") == "" {
		t.Skip("set OPENIDE_TEST_R_TIMEOUT for the real Ark inspection deadline")
	}
	t.Setenv("no_proxy", "localhost,127.0.0.1,::1")
	h, _, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, editor := s.client, a.lspStatusServer()
	doc := openAgentContextFile(t, h, "slow.R", "probe <- function() {\n  x <- 41L\n  browser()\n  x + 1L\n}\nprobe()\n")
	wait("the slow script in the R editor", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server == editor && server.isReady() && doc.sync.opened
	})
	t.Cleanup(func() {
		if d.activeSession() != nil {
			a.stopDebugByUser(p)
		}
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("the script did not use the R debugger")
	}
	wait("the paused R frame", func() bool { return d.hasLocalFrame() && d.vars.source == nil })
	session := d.activeSession()
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-gate:
			_, _ = w.Write([]byte("ready\n"))
		case <-r.Context().Done():
		}
	}))
	defer host.Close()
	defer release()
	d.watch.input = `x <- x + 1L; readLines("` + host.URL + `"); stop("late model error")`
	a.evaluateDebugInput(p)
	wait("the slow request timeout", func() bool {
		return d.rTimeoutID != "" && h.showsWrapped(a.scienceDebugTimeoutHint())
	})
	release()
	wait("the late error to dismiss the timeout hint", func() bool {
		return d.rTimeoutID == "" && !h.showsWrapped(a.scienceDebugTimeoutHint())
	})
	if d.activeSession() != session || !d.hasLocalFrame() || d.watch.evaluated == nil ||
		d.watch.evaluated.failure != a.text.Debug.TimedOut || d.localInputPending() {
		t.Fatal("the late response changed the original result or ended the session")
	}
	d.watch.input = "x"
	a.evaluateDebugInput(p)
	wait("one increment in the same paused frame", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.value == "42L" && d.hasLocalFrame()
	})
	a.continueDebug(p)
	wait("the recovered debugger's normal exit", func() bool { return d.activeSession() == nil })
	if s.client != client || editor != a.lspStatusServer() || !editor.isReady() {
		t.Fatal("recovering a slow evaluation replaced the console or its language server")
	}
}
