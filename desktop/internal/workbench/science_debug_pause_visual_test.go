//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The R adapter may report an ordinary step for a user-initiated pause.
// Confirm the stopped stack, not a particular name for that event.
func TestVisualScienceDebugRExecutionControl(t *testing.T) {
	for _, tc := range []struct {
		name, script string
	}{
		{"pause", `bounded <- function() {
  limit <- proc.time()[3] + 30
  marker <- 7
  cat("loop ready\n")
  while (proc.time()[3] < limit) {
    invisible(marker)
  }
  cat("loop ended\n")
}
bounded()
`},
		{"error", `score <- function() {
  marker <- 7
  stop("score rejected")
}
score()
`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, window := scienceArkHarness(t, false)
			a, p := h.app, h.app.project
			a.ensureScienceLayout(p)
			d := &p.debug
			doc := openAgentContextFile(t, h, tc.name+".R", tc.script)
			output := func() string { return strings.Join(d.output, "") }
			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("debugger %s, output %q, frames %+v", d.state, output(), d.frames)
				}
			})
			wait := func(what string, ready func() bool) {
				t.Helper()
				awaitStateWithin(t, h, 40*time.Second, what, func() bool {
					if d.failure != "" {
						t.Fatalf("%s: %s", what, d.failure)
					}
					if s := d.activeSession(); s != nil && s.pause.failure != "" {
						t.Fatalf("%s: %s", what, s.pause.failure)
					}
					return ready()
				})
			}
			click := func(label string) {
				t.Helper()
				if err := h.driver.Pump(); err != nil {
					t.Fatal(err)
				}
				hit := h.pageHit(label)
				if hit.Disabled {
					t.Fatalf("disabled control %q", label)
				}
				at := center(hit.Bounds)
				if err := h.driver.Click(at.X, at.Y); err != nil {
					t.Fatal(err)
				}
			}
			wait("R document synchronization", func() bool {
				server, ok := a.semanticServer(doc)
				return ok && server.isReady() && doc.sync.opened
			})
			if tc.name == "error" {
				a.toggleBreakpointAt(p, doc.path, 2)
			}
			click(h.shared("desktop.science.debug"))
			if tc.name == "pause" {
				wait("confirmed R execution", func() bool {
					return d.state == "running" && strings.Contains(output(), "loop ready")
				})
				click(a.text.Debug.Pause)
				wait("the interrupted R loop and its local frame", func() bool {
					if d.state != "paused" || d.vars.frame < 0 || d.vars.frame >= len(d.frames) {
						return false
					}
					f := d.frames[d.vars.frame]
					line, _ := doc.view.Caret()
					return f.SourcePath == doc.path && strings.Contains(f.Name, "bounded") &&
						f.Line >= 4 && f.Line <= 7 && line == int(f.Line-1) && doc.debugGutter.execution == line
				})
			} else {
				stopped := func() bool { return d.state == "paused" && debugExecutionLine(d, doc.path) == 1 }
				wait("the bootstrap breakpoint", stopped)
				before := d.activeSession()
				click(h.shared("native.viewBreakpoints"))
				wait("the negotiated exception filters", func() bool { return p.panels.breakpointsOpen && d.capabilities != nil })
				for _, filter := range []struct{ label, hint string }{
					{"desktop.problems.severity.error", "desktop.science.debug.errorHint"},
					{"desktop.problems.severity.warning", "desktop.science.debug.warningHint"},
					{"desktop.science.debug.interrupts", "desktop.science.debug.interruptHint"},
				} {
					hit := h.pageHit(h.shared(filter.label))
					if hit.Disabled || hit.Hint != h.shared(filter.hint) {
						t.Fatalf("missing filter or description: %q, %q", hit.Label, hit.Hint)
					}
				}
				errors := h.shared("desktop.problems.severity.error")
				click(errors)
				wait("enabled error stops", func() bool { return d.exceptions.enabled["error"] && h.pageHit(errors).Checked })
				if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					if err := window.Screenshot(filepath.Join(dir, "openide-r-condition-filters.png")); err != nil {
						t.Fatal(err)
					}
				}
				click(h.shared("ui.done"))
				wait("the breakpoint dialog to close", func() bool { return !p.panels.breakpointsOpen })
				// Relaunch to apply the selected filters during configuration,
				// independently of a live change reaching the old process.
				a.rerunDebug(p)
				wait("the configured R session", func() bool { return d.activeSession() != before && stopped() })
				click(a.text.Debug.Continue)
				wait("the uncaught error and its user frame", func() bool {
					return d.state == "paused" && d.showingException() && d.exceptionStop.Description == "score rejected" &&
						debugExecutionLine(d, doc.path) == 2 && h.shows("score rejected")
				})
			}
			d.watch.input = "marker"
			a.addDebugWatch(p)
			wait("the selected frame's local and watched marker", func() bool {
				if len(d.watch.entries) != 1 || d.watch.entries[0].value != "7" {
					return false
				}
				for _, node := range d.vars.flatten() {
					if node.name == "marker" && node.value == "7" {
						return true
					}
				}
				return false
			})
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "pause" {
				click(a.text.Debug.Stop)
				wait("Stop to release the paused program", func() bool { return d.activeSession() == nil })
				if strings.Contains(output(), "loop ended") {
					t.Fatal("the interrupted loop ran to completion")
				}
			} else {
				program := d.activeSession()
				click(a.text.Debug.Continue)
				wait("the error to propagate", func() bool {
					return d.activeSession() == nil && strings.Contains(output(), "score rejected")
				})
				if code := program.exitCode.Load(); code == nil || *code != 1 {
					t.Fatal("the uncaught R error did not preserve exit status 1")
				}
			}
		})
	}
}

// Change the warning filter and resume in the same window turn, so the
// test cannot depend on a dialog close giving the worker time to write.
func TestVisualScienceDebugRLiveWarningFilter(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	d := &p.debug
	doc := openAgentContextFile(t, h, "warnings.R", `score <- function() {
  marker <- 7
  warning("first warning")
  warning("second warning")
  cat("score finished")
}
score()
`)
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R document", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	a.toggleBreakpointAt(p, doc.path, 2)
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("the initial breakpoint", func() bool {
		return d.capabilities != nil && debugExecutionLine(d, doc.path) == 1 && !d.vars.loading
	})
	session := d.activeSession()
	a.setDebugException(p, "warning", true)
	a.continueDebug(p)
	wait("the first warning in the original session", func() bool {
		if d.activeSession() != session {
			t.Fatalf("missed the live warning change: %q", d.output)
		}
		_, local := h.findPageHit("marker = 7")
		return local && d.showingException() && d.exceptionStop.Description == "first warning" &&
			debugExecutionLine(d, doc.path) == 2 && h.shows("first warning")
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-live-warning.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.setDebugException(p, "warning", false)
	a.continueDebug(p)
	wait("the script to finish without another stop", func() bool {
		if d.showingException() && d.exceptionStop.Description == "second warning" {
			t.Fatal("disabling warning stops took effect too late")
		}
		return d.activeSession() == nil
	})
	output := strings.Join(d.output, "")
	if !strings.Contains(output, "score finished") || !strings.Contains(output, "second warning") {
		t.Fatalf("expected both normal completion and the propagated warning: %q", output)
	}
}
