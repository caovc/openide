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
				wait("the interrupted R loop", func() bool {
					if d.state != "paused" {
						return false
					}
					for _, f := range d.frames {
						if f.SourcePath == doc.path && strings.Contains(f.Name, "bounded") {
							return true
						}
					}
					return false
				})
				for i, f := range d.frames {
					if f.SourcePath == doc.path && strings.Contains(f.Name, "bounded") {
						if i != d.vars.frame {
							click(f.Name)
						}
						break
					}
				}
			} else {
				stopped := func() bool { return d.state == "paused" && debugExecutionLine(d, doc.path) == 1 }
				wait("the bootstrap breakpoint", stopped)
				before := d.activeSession()
				click(h.shared("native.viewBreakpoints"))
				wait("the negotiated exception filters", func() bool { return p.panels.breakpointsOpen && d.capabilities != nil })
				labels := make(map[string]string)
				for _, filter := range d.capabilities.ExceptionBreakpointFilters {
					labels[filter.Filter] = filter.Label
				}
				for _, name := range []string{"error", "warning", "interrupt"} {
					if labels[name] == "" || h.pageHit(labels[name]).Disabled {
						t.Fatalf("no negotiated %s filter", name)
					}
				}
				click(labels["error"])
				wait("enabled error stops", func() bool { return d.exceptions.enabled["error"] })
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
