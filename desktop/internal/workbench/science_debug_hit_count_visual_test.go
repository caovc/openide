//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVisualScienceDebugRHitCountAndLog(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "counts.R", `caller <- function() {
  marker <- 7
  browser()
  for (i in 1:8) {
    marker <- marker + i
  }
  cat("sum =", marker, "\n")
}
caller()
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.openToolWindow(itemDebug)
	wait("the R editor and adapter", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened && d.loaded
	})
	a.toggleBreakpointAt(p, doc.path, 5)
	a.openBreakpointEdit(p, doc.path, 5)
	edit := &d.breakpointEdit
	edit.condition, edit.hitCondition, edit.logMessage = "i %% 2 == 0", "3", "iteration {i}"
	a.invalidator.Invalidate()
	wait("the R hit count rule", func() bool { return h.showsWrapped(h.shared("desktop.science.debug.hitCountHint")) })
	capture("openide-r-hit-count.png")
	at := center(h.pageHit(a.text.Debug.Breakpoint.Save).Bounds)
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("the log point to be saved", func() bool { return !edit.open })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("browser() without a breakpoint on its line", func() bool { return debugExecutionLine(d, doc.path) == 2 })
	editor := h.topHit(doc.hit)
	if err := h.driver.Move(editor.X+16, doc.view.LineTop(4)+doc.view.LineHeight()/2); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	titles := a.text.Debug.Breakpoint
	want := h.shared("desktop.debug.breakpoint.verified") + "\n" + titles.Condition + " · i %% 2 == 0\n" +
		titles.HitCondition + " ≥ 3\n" + titles.LogMessage + " · iteration {i}"
	wait("the conditional log point preview", func() bool { return visibleDebugBreakpointStatus(h, want) })
	capture("openide-r-log-point-details.png")
	d.watch.input = "marker"
	a.addDebugWatch(p)
	wait("the browser's frame", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "7" })
	a.continueDebug(p)
	wait("the log points to run through", func() bool { return d.activeSession() == nil })
	output := strings.Join(d.output, "\n")
	if strings.Count(output, "iteration ") != 2 || !strings.Contains(output, "counts.R#5  iteration 6") ||
		!strings.Contains(output, "counts.R#5  iteration 8") || !strings.Contains(output, "sum = 43") ||
		strings.ContainsAny(output, "\a\x1b") {
		t.Fatalf("unexpected log point output: %q", output)
	}
	d.section = debugSectionConsole
	a.invalidator.Invalidate()
	wait("the console log", func() bool { return h.shows("iteration 8") })
	capture("openide-r-log-points.png")
}

func TestVisualScienceDebugRBreakpointAfterLoad(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d := &p.debug
	doc := openAgentContextFile(t, h, "score.R", "score <- function(x) {\n  a <- 1\n  b <- 2\n  z <- x + a + b\n  print(z)\n}\nscore(8)\n")
	wait("the editor and Ark debugger", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.toggleBreakpointAt(p, doc.path, 2)
	a.debugCurrentRSession(p, doc)
	wait("the first bound statement", func() bool {
		return d.currentRFrame() && !d.busyRLocals() && debugExecutionLine(d, doc.path) == 1 && d.activeSession().bindings.reports[doc.path][2].Verified
	})
	s := d.activeSession()
	a.toggleBreakpointAt(p, doc.path, 5)
	wait("the adapter's late breakpoint reply", func() bool {
		return s.bindings.reports[doc.path][5].RequestedLine != nil
	})
	// A later Ark may activate the newly installed point immediately.
	// Never suggest rerunning a line it has already verified.
	want := h.shared("desktop.science.debug.breakpointAfterLoad")
	if s.bindings.reports[doc.path][5].Verified {
		want = h.shared("desktop.debug.breakpoint.verified")
	}
	p.panels.breakpointsOpen = true
	a.invalidator.Invalidate()
	wait("the binding status in the breakpoint dialog", func() bool {
		hit, ok := h.findPageHit("score.R:5")
		return ok && strings.Contains(hit.Hint, want)
	})
	if text := a.debugBreakpointHover(p, doc, 4); text != want || !d.currentRFrame() || d.activeSession() != s {
		t.Fatalf("a late binding changed the session or lost its guidance: %q", text)
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-late-breakpoint.png")); err != nil {
			t.Fatal(err)
		}
	}
	p.panels.breakpointsOpen = false
	a.continueDebug(p)
	wait("script exit or the new breakpoint", func() bool {
		return d.activeSession() == nil || d.currentRFrame() && debugExecutionLine(d, doc.path) == 4
	})
	if d.activeSession() != nil {
		a.continueDebug(p)
		wait("script exit", func() bool { return d.activeSession() == nil })
	}
	wait("the original console", func() bool { return !p.science.busy && p.science.debugging == nil })
}
