package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestDebugRExceptionFiltersAfterExit(t *testing.T) {
	d := debugState{}
	owner := debugExceptionOwner{plugin: scienceArkID, version: "0.2.15", adapter: integrations.R.DebugAdapterID}
	d.exceptions.owner = owner
	if d.arkFiltersForNextRun() {
		t.Fatal("announced filters without negotiation")
	}
	d.capabilities = &core.DebugCapabilities{ExceptionBreakpointFilters: []core.DebugExceptionFilter{{Filter: "error"}}}
	if !d.arkFiltersForNextRun() {
		t.Fatal("missing last-run filters")
	}
	for _, other := range []debugExceptionOwner{
		{plugin: "other", version: owner.version, adapter: owner.adapter},
		{plugin: owner.plugin, version: owner.version, adapter: "other"},
		{plugin: owner.plugin, adapter: owner.adapter},
	} {
		d.exceptions.owner = other
		if d.arkFiltersForNextRun() {
			t.Fatal("offered settings for an unrelated adapter")
		}
	}
	d.exceptions.owner = owner
	d.sessions = []*debugSession{{id: "active"}}
	if d.arkFiltersForNextRun() {
		t.Fatal("replaced the active adapter with last-run filters")
	}
}
