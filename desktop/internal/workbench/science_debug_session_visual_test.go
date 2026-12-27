//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// A real Ark kernel, editor and debugger share one project. Use the same
// script in both modes so a leaked breakpoint or global cannot go unnoticed.
func TestVisualScienceDebugRCurrentSession(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	command := func(code, output string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		wait(output, func() bool { return !s.busy && strings.Contains(s.console, output) })
		if s.client != client || a.lspStatusServer() != server || !server.isReady() {
			t.Fatal("debugging replaced the original R console or language server")
		}
	}
	command(`seed <- 40
cat("before=", Sys.getpid(), "; ready=", seed, ";", sep="")`, "; ready=40;")
	doc := openAgentContextFile(t, h, "analysis.R", `stage <- if (exists("seed", inherits=FALSE)) seed + 1 else 0
probe <- function(x) {
  answer <- x + 1
  answer
}
recorded <- probe(stage)
`)
	ready := func() bool {
		editor, ok := a.semanticServer(doc)
		return ok && editor == server && doc.sync.opened && a.canDebugCurrentRSession(p, doc)
	}
	wait("the current-session action on a synchronized R script", ready)
	catalog := &s.panels.objects
	a.selectScienceEnvironment(p, "package:stats")
	wait("the attached stats package", func() bool {
		return !s.busy && catalog.environment == "package:stats" && len(catalog.packageObjects) > 0
	})
	previousPackage := &catalog.packageObjects[0]
	a.toggleBreakpointAt(p, doc.path, 4)
	paused := func() bool {
		return d.currentRFrame() && debugExecutionLine(d, doc.path) == 3 &&
			strings.Contains(d.frames[d.vars.frame].Name, "probe") && !d.busyRLocals()
	}
	evaluate := func(code string) string {
		t.Helper()
		d.watch.input = code
		a.evaluateDebugInput(p)
		wait(code, func() bool {
			result := d.watch.evaluated
			if result == nil || result.expression != code {
				return false
			}
			if result.failure != "" {
				t.Fatalf("%s: %s", code, result.failure)
			}
			return result.value != "" && !d.busyRLocals()
		})
		return d.watch.evaluated.value
	}
	debugPID := func() string {
		t.Helper()
		value := strings.Trim(evaluate("as.character(Sys.getpid())"), `"`)
		if n, err := strconv.Atoi(value); err != nil || n <= 0 {
			t.Fatalf("invalid debug PID %q", value)
		}
		return value
	}
	finished := func() bool {
		return d.activeSession() == nil && !d.preparing && s.debugging == nil && !s.busy
	}
	hasObject := func(name string) bool {
		for _, item := range s.objects {
			if item.Name == name {
				return true
			}
		}
		return false
	}
	// The context menu must select the shared mode, even though the
	// adjacent Debug File command still launches an isolated process.
	at := center(h.topHit(doc.hit))
	if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	clickPausedDebugControl(t, h, h.shared("desktop.science.debug.session.launch"))
	wait("the shared breakpoint", paused)
	if s.debugging != d.activeSession() || a.canDebugCurrentRSession(p, doc) {
		t.Fatal("the running debugger did not reserve the console")
	}
	pid := debugPID()
	if !strings.Contains(s.console, "before="+pid+";") || evaluate("answer") != "42" {
		t.Fatal("the debugger did not read the ordinary console's PID and binding")
	}
	// A package tree is a snapshot while the debugger owns the console.
	// Its shortcut must reveal the live frame without changing environments.
	d.section = debugSectionConsole
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	show := h.shared("desktop.science.debug.session.showLocals")
	wait("the package snapshot and its local variables shortcut", func() bool {
		button, ok := h.findPageHit(show)
		return paused() && s.debugging == d.activeSession() && ok && !button.Disabled &&
			button.Hint == a.debugFrameLabel(s.debugging, d.vars.frame, d.frames[d.vars.frame].Name)+" · analysis.R:4" &&
			h.shows(h.shared("desktop.science.debug.session.snapshot")) && catalog.environment == "package:stats"
	})
	clickPausedDebugControl(t, h, show)
	wait("the current session label and refreshed locals", func() bool {
		return paused() && len(d.vars.pending) == 0 && h.showsControl("answer = 42") &&
			h.shows(a.debugFrameLabel(s.debugging, d.vars.frame, d.frames[d.vars.frame].Name))
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-current-session.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the completed script and refreshed global environment", func() bool {
		return finished() && hasObject("recorded")
	})
	if catalog.environment != "package:stats" || len(catalog.packageObjects) == 0 || &catalog.packageObjects[0] == previousPackage {
		t.Fatal("debugger did not refresh the selected package after updating the global catalog")
	}
	a.selectScienceEnvironment(p, "")
	if catalog.environment != "" || !hasObject("recorded") {
		t.Fatal("switching back to global lost the assignment made while debugging")
	}
	command(`cat("continued=", Sys.getpid(), "/", recorded, ";", sep="")
rm(recorded)
seed <- 90`, "continued="+pid+"/42;")

	// Stop while inside the call. Earlier changes should survive, but
	// the pending assignment must not run when the debugger detaches.
	wait("the same script ready to debug again", ready)
	a.debugCurrentRSession(p, doc)
	wait("the original breakpoint on a second run", paused)
	if s.debugging != d.activeSession() || debugPID() != pid || evaluate("answer") != "92" {
		t.Fatal("a second debug launch lost the original console environment")
	}
	clickPausedDebugControl(t, h, a.text.Debug.Stop)
	wait("Stop released the R console", finished)
	if hasObject("recorded") {
		t.Fatal("Stop completed the interrupted assignment")
	}
	command(`cat("stopped=", Sys.getpid(), "/", stage, "/", exists("recorded", inherits=FALSE), ";", sep="")`, "stopped="+pid+"/91/FALSE;")

	// The ordinary file command must still allow console work on the
	// original kernel while its own independent debugger is paused.
	if !a.debugScienceFile(p, doc) {
		t.Fatal("the standalone R launch was not accepted")
	}
	wait("the independent debugger at the same line", paused)
	if s.debugging != nil || h.showsControl(show) || debugPID() == pid || evaluate("answer") != "1" {
		t.Fatal("the independent debugger shared a PID, console lock or global binding")
	}
	command(`cat("independent=", Sys.getpid(), "/", seed, ";", sep="")`, "independent="+pid+"/90;")
	if !paused() {
		t.Fatal("the ordinary console disturbed the independent debugger")
	}
	a.continueDebug(p)
	wait("the independent debugger exit", finished)
}

// Exercise the AppKit router in the headless workbench. It reconstructs
// commands when invoked, unlike the compact menu that retains its command.
func launchScienceDebugMenu(t *testing.T, h *harness, stale command, old nativeMenuItem) {
	t.Helper()
	a, p := h.app, h.app.project
	menu := nativeMenuBar{ready: true, sessions: a.sessions, catalog: (*App).desktopMenus}
	cmd := desktopMenuCommand(t, a, debugConsoleCommandID)
	item := a.nativeMenuItem(cmd)
	if !cmd.runnable() || item.disabled || item.title != h.shared("desktop.science.debug.session.launch") {
		t.Fatal("the desktop menu does not expose current-session debugging")
	}
	if !stale.runnable() || menu.selectItem(old).Handled {
		t.Fatal("a native menu from another script launched the selected one")
	}
	stale.runFrom(surfaceMenu)
	var code nativeMenuCode
	ready := a.nativeMenuState(&code)
	reject := func(reason string) {
		t.Helper()
		if ready == a.nativeMenuState(&code) || menu.selectItem(item).Handled {
			t.Fatalf("a native callback survived %s", reason)
		}
		cmd.runFrom(surfaceMenu)
		if p.debug.preparing || p.debug.activeSession() != nil || p.science.debugging != nil {
			t.Fatalf("an old compact menu launched a script after %s", reason)
		}
	}
	p.trust.revision++
	reject("a trust change")
	p.trust.revision--
	p.science.rGeneration++
	reject("a console switch")
	p.science.rGeneration--
	if !menu.selectItem(item).Handled {
		t.Fatal("the current menu could not start the selected script")
	}
}

// The previous stop must finish detaching before Rerun opens a new stream.
// Keep one side effect before the breakpoint and another after it to detect
// a completed first run, duplicate invocation or a fallback to a new kernel.
func TestVisualScienceDebugRCurrentSessionRerun(t *testing.T) {
	h, _, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	a.sendScience(p, datasession.Request{Op: "execute", Code: `owner <- Sys.getpid()
attempt <- 0
completed <- numeric()
unexpected <- FALSE`})
	wait("the console counters", func() bool { return !s.busy })
	a.selectScienceEnvironment(p, "package:stats")
	wait("the selected package before Rerun", func() bool { return !s.busy && len(s.panels.objects.packageObjects) > 0 })
	firstPackage := &s.panels.objects.packageObjects[0]
	firstDoc := openAgentContextFile(t, h, "old.R", "stop('stale menu')")
	wait("an idle menu for the first script", func() bool {
		return firstDoc.sync.opened && a.canDebugCurrentRSession(p, firstDoc)
	})
	stale := desktopMenuCommand(t, a, debugConsoleCommandID)
	old := a.nativeMenuItem(stale)
	doc := openAgentContextFile(t, h, "rerun.R", `attempt <- attempt + 1; if (attempt==1) View(data.frame(id=attempt), "before rerun")
probe <- function(value) {
  index <- value
  index
}
completed <- c(completed, probe(attempt))
`)
	wait("the original R script", func() bool {
		return doc.sync.opened && a.canDebugCurrentRSession(p, doc)
	})
	a.toggleBreakpointAt(p, doc.path, 4)
	const draft = "unexpected <- TRUE"
	s.panels.prompt.SetText(draft)
	launchScienceDebugMenu(t, h, stale, old)
	paused := func() bool {
		return d.currentRFrame() && debugExecutionLine(d, doc.path) == 3 && !d.busyRLocals()
	}
	wait("the first paused run", paused)
	first := d.activeSession()
	if !s.busy || s.debugging != first || desktopMenuCommand(t, a, debugConsoleCommandID).runnable() {
		t.Fatal("the first pause left the console available")
	}
	// Console submissions made while debugging must never run later,
	// even during the gap between detaching and the next launch.
	a.submitSciencePrompt(p)
	clickPausedDebugControl(t, h, h.shared("native.rerun"))
	wait("the same breakpoint in the next run", func() bool {
		return d.activeSession() != first && paused()
	})
	select {
	case <-first.cleanupDone:
		if first.cleanupErr != nil {
			t.Fatal(first.cleanupErr)
		}
	default:
		t.Fatal("Rerun started before the first stream finished detaching")
	}
	if !s.busy || s.debugging != d.activeSession() || s.client != client || s.panels.prompt.Text() != draft {
		t.Fatal("Rerun lost the console reservation, draft or original client")
	}
	if tab := s.tables.recent; tab == nil || !tab.pendingOpen || tab.page.Name != "before rerun" || tab.page.PreviewID == "" || s.openTableCount() != 0 ||
		s.debugRerun != nil || d.preparing || len(s.panels.objects.packageObjects) == 0 || &s.panels.objects.packageObjects[0] == firstPackage {
		t.Fatal("Rerun bypassed the first catalog or activated its preview")
	}
	clickPausedDebugControl(t, h, a.text.Debug.Continue)
	wait("Rerun released the console", func() bool {
		return d.activeSession() == nil && !s.busy && s.debugging == nil
	})
	if s.panels.prompt.Text() != draft || s.client != client || a.lspStatusServer() != server || !server.isReady() {
		t.Fatal("Rerun replaced the console, its draft or its language server")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("attempts=", attempt, "/", length(completed), "/", completed[1], "/", unexpected, "/", owner==Sys.getpid(), ";", sep="")`})
	wait("the counters after Rerun", func() bool { return !s.busy })
	if !strings.Contains(s.console, "attempts=2/1/2/FALSE/TRUE;") {
		t.Fatal("Rerun completed the first call, lost a side effect, ran a queued command or switched R processes")
	}
}

// A user who switches from Debug to the console must be able to stop
// just the script, without tearing down the underlying R session.
func TestVisualScienceDebugRCurrentSessionConsoleStop(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	doc := openAgentContextFile(t, h, "interrupt.R", "owner_debug_039 <- Sys.getpid()\ncompleted <- FALSE\nbrowser()\ncompleted <- TRUE\n")
	wait("the R file ready to debug", func() bool {
		return doc.sync.opened && a.canDebugCurrentRSession(p, doc)
	})
	const draft = "completed <- TRUE"
	s.panels.prompt.SetText(draft)
	a.debugCurrentRSession(p, doc)
	wait("the script in the current R session", func() bool {
		return d.currentRFrame() && s.debugging == d.activeSession() && !d.busyRLocals()
	})
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	wait("the console's debugging indicator and Stop action", func() bool {
		stop, ok := h.findPageHit(a.text.Debug.Stop)
		return ok && !stop.Disabled && h.shows(h.shared("desktop.science.debug.session.active")) &&
			h.showsControl(h.shared("desktop.science.debug.showPaused")) &&
			h.shows(h.shared("desktop.science.debug.session.refresh"))
	})
	if h.showsControl(h.shared("desktop.science.stop")) || h.showsControl(h.shared("desktop.science.restart")) {
		t.Fatal("the console offered destructive session actions while debugging")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-debug-current.png")); err != nil {
			t.Fatal(err)
		}
	}
	history := len(s.panels.history)
	h.sendNamed(h.shared("desktop.science.panels.input"))
	h.key(gfx.KeyEnter)
	if len(a.notifications.list) == 0 || a.notifications.list[0].text != h.shared("desktop.science.debug.session.draft") ||
		s.panels.prompt.Text() != draft || len(s.panels.history) != history || !d.currentRFrame() {
		t.Fatal("Enter did not explain and preserve the draft during debugging")
	}
	// A native backend can deliver repeated raw Enter events, including
	// after Stop has unlocked the console. Keep the original draft intact.
	press := gfx.KeyEvent{Target: s.panels.fieldID, Key: gfx.KeyEnter}
	if !a.scienceKey(press).Handled {
		t.Fatal("the console did not handle raw Enter")
	}
	press.Repeat = true
	notices := len(a.notifications.list)
	if !a.scienceKey(press).Handled || len(a.notifications.list) != notices {
		t.Fatal("repeating Enter showed another notification")
	}
	clickPausedDebugControl(t, h, a.text.Debug.Stop)
	wait("the normal console toolbar after Stop", func() bool {
		return d.activeSession() == nil && s.debugging == nil && !s.busy && h.showsControl(h.shared("desktop.science.stop"))
	})
	if h.showsControl(h.shared("desktop.science.debug.session.showLocals")) || h.shows(h.shared("desktop.science.debug.session.refresh")) {
		t.Fatal("the variables pane still shows a debug snapshot after Stop")
	}
	if s.panels.prompt.Text() != draft || s.client != client || a.lspStatusServer() != server || !server.isReady() {
		t.Fatal("Stop discarded the draft, console client or language server")
	}
	if !a.scienceKey(press).Handled || s.busy || s.panels.prompt.Text() != draft || len(s.panels.history) != history {
		t.Fatal("held Enter submitted the draft after Stop")
	}
	press.Release, press.Repeat = true, false
	if a.scienceKey(press).Handled || s.debugEnterHeld {
		t.Fatal("the key-up did not clear the held key")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("same=", owner_debug_039 == Sys.getpid(), "/", completed, ";", sep="")`})
	wait("a command in the released session", func() bool { return !s.busy })
	if !strings.Contains(s.console, "same=TRUE/FALSE;") {
		t.Fatal("the script resumed or Stop replaced the kernel")
	}
	press.Release = false
	if !a.scienceKey(press).Handled || !s.busy || s.panels.prompt.Text() != "" {
		t.Fatal("a new press did not run the retained draft")
	}
	wait("the draft after a fresh press", func() bool { return !s.busy })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("fresh=", completed, ";", sep="")`})
	wait("the effect of the retained draft", func() bool { return !s.busy })
	if !strings.Contains(s.console, "fresh=TRUE;") {
		t.Fatal("the preserved draft did not execute on a fresh press")
	}
	// Keep local suggestions out of the answer. Ctrl+Space must still
	// reach the same Ark language service after debugger detachment.
	objects, index := s.objects, s.consoleIndex
	s.objects, s.consoleIndex = nil, integrations.ConsoleIndex{}
	defer func() { s.objects, s.consoleIndex = objects, index }()
	assertScienceArkAnswer(t, h, "owner_debu", "owner_debug_039")
}

// An indirect browser() cannot be recognized from the name of a user
// function. If Ark cannot confirm detach, the editor must not continue
// publishing variables from that frame. Recovery is an explicit restart.
func TestVisualScienceDebugRCurrentSessionFailedDetach(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R_TIMEOUT") == "" {
		t.Skip("set OPENIDE_TEST_R_TIMEOUT for the real Ark detach deadline")
	}
	h, _, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	doc := openAgentContextFile(t, h, "inner.R", `inner <- function() {
  nested_marker <- 15
  browser()
  nested_marker
}
outer <- function() {
  marker <- 9
  browser()
  marker + 1
}
outer()
`)
	wait("the current R script", func() bool {
		return doc.sync.opened && a.canDebugCurrentRSession(p, doc)
	})
	t.Cleanup(func() {
		if d.activeSession() != nil {
			a.stopDebugByUser(p)
		}
	})
	a.debugCurrentRSession(p, doc)
	wait("the outer frame of the shared session", func() bool {
		return d.currentRFrame() && strings.Contains(d.frames[d.vars.frame].Name, "outer") && !d.busyRLocals()
	})
	d.watch.input = "inner()"
	a.evaluateDebugInput(p)
	wait("the nested evaluation deadline", func() bool { return d.rTimeoutID != "" })
	a.stopDebugByUser(p)
	awaitStateWithin(t, h, 45*time.Second, "failed detach and disconnected language service", func() bool {
		return d.activeSession() == nil && s.debugging == nil && !s.busy && client.ArkDebugFailed() &&
			a.lspStatusServer() != server
	})
	if p.scienceArkDirectory() != "" || s.rStarted || s.arkClient != nil || a.consoleArkService(p) != nil ||
		p.notebookConnected(doc) || a.canDebugCurrentRSession(p, doc) || s.client != client ||
		d.failure != h.shared("desktop.science.debug.session.cleanup") {
		t.Fatal("a failed debugger still owns a language service, lost the preserved client or hid the recovery action")
	}
	a.changeScience(p, &integrations.R, func() { a.sendScience(p, datasession.Request{Op: "start"}) })
	if len(a.prompts.queue) != 1 {
		t.Fatal("restart did not request confirmation")
	}
	yes := 1
	a.answerPrompt(&yes)
	awaitStateWithin(t, h, 45*time.Second, "a fresh console and reattached R language service", func() bool {
		editor, ok := a.semanticServer(doc)
		return s.client != nil && s.client != client && ok && editor != server && editor.isReady() &&
			s.arkClient == s.client && p.scienceArkDirectory() != "" && a.canDebugCurrentRSession(p, doc)
	})
}
