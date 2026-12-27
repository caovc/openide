//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceDebugRConsolePause(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	client := s.client
	doc := openAgentContextFile(t, h, "long.R", `before <- Sys.getpid()
completed <- FALSE
bounded <- function() {
  limit <- proc.time()[3] + 45
  marker <- 7
  cat("loop ready\n")
  while (proc.time()[3] < limit) {
    invisible(marker)
  }
}
bounded()
completed <- TRUE
`)
	wait("a synchronized R script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the running loop", func() bool { return d.canPause() && strings.Contains(strings.Join(d.output, ""), "loop ready") })
	s.panels.prompt.SetText("completed <- TRUE")
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	wait("the running console", func() bool { return h.showsControl(h.shared("desktop.science.panels.input")) })
	click := func(label string) {
		t.Helper()
		hit, ok := scienceConsoleHeaderHits(t, h)[label]
		if !ok || hit.Disabled {
			t.Fatalf("missing console control %q", label)
		}
		h.sendClick(center(hit.Bounds))
	}
	click(a.text.Debug.Pause)
	wait("the local marker in the interrupted user frame", func() bool {
		if s.debugging != nil && s.debugging.pause.failure != "" {
			t.Fatal(s.debugging.pause.failure)
		}
		if !d.hasLocalFrame() || !strings.Contains(d.frames[d.vars.frame].Name, "bounded") {
			return false
		}
		for _, n := range d.localBindings {
			if n.name == "marker" && n.value == "7" {
				return true
			}
		}
		return false
	})
	hits := scienceConsoleHeaderHits(t, h)
	if _, ok := hits[a.text.Debug.Pause]; ok {
		t.Fatal("Pause remained after the stop")
	}
	if hit, ok := hits[a.text.Debug.Continue]; !ok || hit.Disabled {
		t.Fatal("the console did not switch to the paused actions")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-interrupted.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(a.text.Debug.Stop)
	wait("the same interactive console", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	if s.client != client || s.panels.prompt.Text() != "completed <- TRUE" {
		t.Fatal("the stopped loop lost its console or draft")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("paused=",before==Sys.getpid(),":",completed,";",sep="")`})
	wait("the original PID and skipped assignment", func() bool { return !s.busy && strings.Contains(s.console, "paused=TRUE:FALSE;") })
}
