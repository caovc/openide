//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceDebugRConsoleOutput(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	doc := openAgentContextFile(t, h, "score.R", `score <- function() {
  amount <- 42
  marker <- amount + 1
  result <- marker * 2
  result
}
observed <- score()
`)
	wait("synchronized R source", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.toggleBreakpointAt(p, doc.path, 3)
	a.openBreakpointEdit(p, doc.path, 3)
	d.breakpointEdit.logMessage.SetText("metric {amount}")
	a.saveBreakpointEdit(p)
	a.toggleBreakpointAt(p, doc.path, 4)
	a.debugCurrentRSession(p, doc)
	const visible = "score.R#3  metric 42"
	wait("the real Ark log point and pause", func() bool {
		return d.currentRFrame() && !d.busyRLocals() && debugExecutionLine(d, doc.path) == 3 && strings.Contains(strings.Join(d.output, "\n"), visible)
	})
	session := d.activeSession()
	draft := "unsent <- 1"
	s.panels.prompt.SetText(draft)
	d.section = debugSectionConsole
	a.invalidator.Invalidate()
	wait("plain-text log row", func() bool { return h.showsControl(visible) })
	saved, copied := treeCopyText, ""
	treeCopyText = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { treeCopyText = saved })
	clickPausedDebugControl(t, h, visible)
	if err := h.driver.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	all := h.shared("desktop.science.debug.copyOutput")
	wait("accessible copy menu", func() bool { return h.showsControl(all) })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-copy.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, all)
	wait("the visible debug transcript", func() bool { return copied != "" })
	if !strings.Contains(copied, visible) || strings.ContainsAny(copied, "\a\x1b") || strings.Contains(copied, p.root) || strings.Contains(copied, draft) || strings.Contains(copied, "file://") {
		t.Fatal("copy included undisplayed link metadata or input")
	}
	if d.activeSession() != session || !d.currentRFrame() || s.panels.prompt.Text() != draft {
		t.Fatal("copy changed the stop or console")
	}
	a.continueDebug(p)
	wait("script completion", func() bool { return d.activeSession() == nil && s.debugging == nil && !s.busy })
}
