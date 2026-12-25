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
