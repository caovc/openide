//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisualScienceDebugRBreakpointOverlap(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	doc := openAgentContextFile(t, h, "score.R", `score <- function(x) {

  total <- sum(
    x,
    1
  )
  round(total)
}
observed <- score(8)
`)
	wait("the script in the current session", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	for _, line := range []int64{2, 4, 7} {
		a.toggleBreakpointAt(p, doc.path, line)
	}
	for _, point := range []debugBreakpoint{{line: 2, logMessage: "first={x}"}, {line: 4, logMessage: "second={x}"}} {
		a.openBreakpointEdit(p, doc.path, point.line)
		d.breakpointEdit.logMessage.SetText(point.logMessage)
		a.saveBreakpointEdit(p)
	}
	a.debugCurrentRSession(p, doc)
	warning := a.rBreakpointOverlap(3)
	wait("both verified logpoints and the separate stop", func() bool {
		if !d.currentRFrame() || debugExecutionLine(d, doc.path) != 6 {
			return false
		}
		return strings.Count(strings.Join(d.output, "\n"), warning) == 1
	})
	for _, point := range d.breakpoints[doc.path][:2] {
		hint := a.debugBreakpointHover(p, doc, int(point.line)-1)
		if !strings.Contains(hint, warning) || !strings.Contains(hint, "2 / 4") || !strings.Contains(hint, point.logMessage) {
			t.Fatalf("incomplete overlap status: %q", hint)
		}
	}
	editor := h.topHit(doc.hit)
	if err := h.driver.Move(editor.X+16, doc.view.LineTop(3)+doc.view.LineHeight()/2); err != nil {
		t.Fatal(err)
	}
	wait("the overlapping logpoint hint", func() bool { return visibleDebugBreakpointStatus(h, a.debugBreakpointHover(p, doc, 3)) })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-log-overlap.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.setBreakpointEnabled(p, doc.path, 2, false)
	if strings.Contains(a.debugBreakpointHover(p, doc, 3), warning) {
		t.Fatal("kept a stale warning after disabling the other point")
	}
	a.continueDebug(p)
	wait("the original session after resolving the overlap", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	if points := d.breakpoints[doc.path]; len(points) != 3 || !points[0].disabled || points[0].logMessage != "first={x}" || points[1].logMessage != "second={x}" {
		t.Fatal("modified the requested points or templates")
	}
}
