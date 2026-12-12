package workbench

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Keep the submission before the first R frame. Escape should put the UI
// into its pending state even during startup, without blocking the window.
func prepareScienceInterrupt(t *testing.T, h *harness) *scienceState {
	t.Helper()
	p := h.app.project
	s := &p.science
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(s.client.Close)
	s.busy = true
	s.interrupt = s.client.PrepareInterrupt(&datasession.Request{Op: "execute"})
	h.redraw()
	return s
}

func TestScienceInterruptConsole(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	s := prepareScienceInterrupt(t, h)
	label := h.shared("desktop.science.interrupt")
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		if h.controlNamed(label) {
			t.Fatal("interrupt exposed without platform support")
		}
		return
	}
	h.hitLabeled(label)
	v := &s.panels
	h.typeText("mea")
	h.popupHit("mean()")
	h.key(gfx.KeyEscape)
	if s.interrupting || v.suggestions.open {
		t.Fatal("Escape did not dismiss suggestions first")
	}
	if err := h.driver.Compose("字"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if h.app.scienceKey(gfx.KeyEvent{Key: gfx.KeyEscape, Target: v.fieldID}).Handled || s.interrupting {
		t.Fatal("interrupt intercepted composition")
	}
	h.key(gfx.KeyEnter)
	if h.app.scienceKey(gfx.KeyEvent{Key: gfx.KeyEscape, Target: v.suggestions.list.RowID(0)}).Handled {
		t.Fatal("interrupt intercepted another control")
	}
	h.key(gfx.KeyEscape)
	if !s.interrupting || !s.busy || !h.controlNamed(h.shared("desktop.science.stop")) {
		t.Fatal("Escape did not leave a pending interrupt and the stop command")
	}
	// Complete the request independently of the click and check that no
	// late callback can rearm it or change the draft.
	s.client.Close()
	h.app.receiveScience(h.app.project, datasession.Request{Op: "execute"}, datasession.Response{Interrupted: true}, nil)
	h.redraw()
	if s.busy || s.interrupt != nil || s.interrupting || v.prompt.Text() != "mea字" ||
		!strings.Contains(s.console, h.shared("desktop.science.interrupted")) || h.controlNamed(label) {
		t.Fatalf("invalid recovery, draft %q and console %q", v.prompt.Text(), s.console)
	}
}

func TestScienceInterruptRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || (runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		t.Skip("OPENIDE_TEST_R=1 exercises the R toolbar on Linux and macOS")
	}
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	t.Cleanup(func() { h.app.closeScience(p) })
	h.typeText("demo <- iris")
	h.key(gfx.KeyEnter)
	h.await("the original data frame", func() bool { return !s.busy })
	client := s.client
	if client == nil || len(s.objects) != 1 {
		t.Fatalf("missing R session or data frame: %s", s.console)
	}
	h.typeText("Sys.sleep(15)")
	h.key(gfx.KeyEnter)
	h.sendNamed(h.shared("desktop.science.interrupt"))
	h.await("R to return an interrupt response", func() bool { return !s.busy })
	if s.interrupting || s.client != client || !strings.Contains(s.console, h.shared("desktop.science.interrupted")) {
		t.Fatalf("session failed to recover: %s", s.console)
	}
	h.sendNamed(h.shared("desktop.science.panels.input"))
	h.typeText("nrow(demo)")
	h.key(gfx.KeyEnter)
	h.await("R to print nrow(demo)", func() bool { return !s.busy })
	if s.client != client || !strings.Contains(s.console, "[1] 150") {
		t.Fatalf("state lost after interrupt: %s", s.console)
	}
}
