package workbench

import (
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugTerminationLetsStdioAdapterFinish(t *testing.T) {
	h := debugHarness(t)
	root := t.TempDir()
	writeDebugMarker(t, root, "debug")
	p := openDebugPanel(t, h, root)
	pauseDebugFixture(t, h, p)
	s := p.debug.activeSession()
	process := s.process.Load()
	if process == nil || s.hosted != nil {
		t.Fatal("expected an owned stdio adapter")
	}
	previous := buildprocess.StopGrace()
	t.Cleanup(func() { buildprocess.SetStopGrace(previous) })
	buildprocess.SetStopGrace(5 * time.Second)
	// The adapter fixture returns success when the host closes stdin.
	// The debuggee's failure must not send a process-group signal that
	// interrupts the adapter while it is releasing its own children.
	code := int64(1)
	h.app.applyDebugUpdate(p, s, core.DebugUpdate{State: "terminated", Events: []core.DebugEvent{{
		Type: "terminated", ExitCode: &code,
	}}})
	if p.debug.activeSession() != nil || s.exitCode.Load() == nil || *s.exitCode.Load() != 1 {
		t.Fatal("the debuggee did not end immediately with its own status")
	}
	awaitDebugSessionDone(t, s)
	if err := process.Wait(); err != nil {
		t.Fatalf("interrupted the adapter's own shutdown: %v", err)
	}
}
