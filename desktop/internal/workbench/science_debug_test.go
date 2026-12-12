package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/pluginservice"
)

func TestScienceDebugFileRequiresTrustedRAdapter(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.debug.loaded = true
	p.debug.adapters = []debugAdapter{{Declaration: pluginservice.DebugAdapterDeclaration{AdapterID: "other", Requests: []string{"launch"}}}}
	d := openAgentContextFile(t, h, "example.R", "answer <- 42\n")
	if !a.debugScienceFile(p, d) || p.debug.failure != h.shared("desktop.science.debugMissing") || p.debug.activeSession() != nil {
		t.Fatal("a missing R adapter should explain how to install it and never start an unrelated adapter")
	}
	p.debug.failure = ""
	p.trust.codeAllowed.Store(false)
	if !a.debugScienceFile(p, d) || !p.trust.asking {
		t.Fatal("a script in safe mode must prompt before launching")
	}
	h.settle()
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settle()
	if p.debug.activeSession() != nil || p.debug.failure != "" {
		t.Fatal("cancelling trust must cancel the debug action")
	}
	if a.debugScienceFile(p, openAgentContextFile(t, h, "other.txt", "hello")) {
		t.Fatal("unrelated file routed to science debugger")
	}
}
