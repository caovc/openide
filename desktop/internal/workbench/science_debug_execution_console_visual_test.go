//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceDebugRConsoleExecution(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	doc := openAgentContextFile(t, h, "score.R", `score <- function() {
  x <- 40
  y <- x + 2
  y
}
recorded <- score()
`)
	wait("synchronized source", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.toggleBreakpointAt(p, doc.path, 3)
	a.debugCurrentRSession(p, doc)
	wait("breakpoint before the addition", func() bool { return d.currentRFrame() && !d.busyRLocals() && debugExecutionLine(d, doc.path) == 2 })
	s.panels.prompt.SetText("recorded <- -1")
	a.layout.right = 475
	a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
	a.selectScienceTool(p, itemScience)
	a.openToolWindow(itemDebug)
	a.invalidator.Invalidate()
	paired := func() bool {
		for _, label := range []string{a.text.Debug.Continue, a.text.Debug.StepOver} {
			count := 0
			for _, hit := range h.driver.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == label && !hit.Disabled && !hit.ID.IsZero() {
					count++
				}
			}
			if count < 2 {
				return false
			}
		}
		return true
	}
	wait("enabled Continue and Step Over in both docks", paired)
	click := func(label string) {
		t.Helper()
		button, ok := scienceConsoleHeaderHits(t, h)[label]
		if !ok || button.Disabled {
			t.Fatalf("console button %q unavailable", label)
		}
		h.sendClick(center(button.Bounds))
	}
	click(a.text.Debug.StepOver)
	wait("a single step in the shared R session", func() bool {
		_, local := h.findPageHit("y = 42")
		return local && d.currentRFrame() && !d.busyRLocals() && debugExecutionLine(d, doc.path) == 3 && paired()
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-step.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(a.text.Debug.Continue)
	wait("the active R prompt", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	if s.client != client || s.panels.prompt.Text() != "recorded <- -1" {
		t.Fatal("Continue discarded the original console or draft")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("stepped=",recorded,";",sep="")`})
	wait("the unwound result", func() bool { return !s.busy && strings.Contains(s.console, "stepped=42;") })
}
