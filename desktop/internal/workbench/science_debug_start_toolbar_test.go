package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
)

func TestDebugRStartButtonNeedsSource(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	p.debug.loaded = true
	p.debug.adapters = []debugAdapter{{Declaration: pluginservice.DebugAdapterDeclaration{
		AdapterID: integrations.R.DebugAdapterID, DisplayName: "R (Posit Ark)", Requests: []string{"launch"},
	}}}
	a.openToolWindow(itemDebug)
	check := func(needSource bool) {
		t.Helper()
		h.redraw()
		hit := h.pageHit(a.text.Debug.Start)
		hint := a.actionTooltip(a.text.Debug.Start, "debug.start")
		if needSource {
			hint = h.shared("desktop.science.debug.scriptRequired")
		}
		if hit.Disabled != needSource || hit.Hint != hint {
			t.Fatalf("R script required %v: disabled %v, tooltip %q", needSource, hit.Disabled, hit.Hint)
		}
	}
	check(true)
	script := openAgentContextFile(t, h, "source.R", "print(1)\n")
	check(false)
	p.debug.rerun = func() {}
	tab := sessionTable(t, a, "demo")
	check(true)
	if h.pageHit(h.shared("native.rerun")).Disabled || s.tables.recent != tab {
		t.Fatal("Rerun has its own target")
	}
	a.selectDocument(p, script.id)
	check(false)
	openAgentContextFile(t, h, "notes.txt", "notes\n")
	check(true)
	p.debug.adapters[0].Declaration.AdapterID = "other"
	check(false)
	p.debug.adapters[0].Declaration.AdapterID = integrations.R.DebugAdapterID
	p.debug.adapters[0].Declaration.Requests = []string{"attach"}
	check(false)
}
