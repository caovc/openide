package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestDebugRDisassemblyTabFollowsTheSession(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	session := d.activeSession()
	debugLocalFixture(d)
	d.section = debugSectionDisassembly
	check := func(want bool) {
		t.Helper()
		h.app.invalidator.Invalidate()
		h.settle()
		if got := h.showsControl(h.app.text.Debug.Disassembly); got != want {
			t.Fatalf("Disassembly available = %t, want %t", got, want)
		}
	}
	// The picker still names the next adapter. Opening an R session
	// must leave the user on a usable section with no DAP reads.
	d.capabilities = nil
	check(false)
	if d.section != debugSectionThreads || len(k.inspections) != 0 {
		t.Fatal("R debugger retained an unavailable tab or requested a disassembly")
	}
	d.capabilities = &core.DebugCapabilities{SupportsReadMemoryRequest: true}
	check(false)
	if !h.showsControl(h.app.text.Debug.Memory) {
		t.Fatal("hiding Disassembly removed the independent Memory tab")
	}
	d.capabilities.SupportsDisassembleRequest = true
	check(true)
	d.capabilities = nil
	d.adapters[d.selectedAdapter].Declaration.AdapterID = integrations.R.DebugAdapterID
	session.adapterID = "other"
	check(true)
}

func TestDebugRDisassemblyHiddenBeforeLaunch(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	d := &p.debug
	d.adapters[d.selectedAdapter].Declaration.AdapterID = integrations.R.DebugAdapterID
	h.app.invalidator.Invalidate()
	h.settle()
	if h.showsControl(h.app.text.Debug.Disassembly) {
		t.Fatal("the inactive Ark adapter advertised a disassembly")
	}
}
