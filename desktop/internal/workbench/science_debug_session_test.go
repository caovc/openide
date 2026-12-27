package workbench

import (
	"errors"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/pluginhost"
	"github.com/caovc/openide/integrations/bridge"
)

func TestDebugRCurrentSessionAdapter(t *testing.T) {
	adapter := conditionAdapter()
	adapter.Declaration.Requests = []string{"launch"}
	for version, want := range map[string]bool{"0.2.13": false, "0.2.14": false, "0.2.15-rc.1": false, "0.2.15": true, "0.2.16": true, "dev": false} {
		adapter.Version = version
		if adapter.supportsConsoleDebug() != want {
			t.Errorf("unexpected session capability for %q", version)
		}
	}
	adapter.Version = "0.2.15"
	for _, change := range []func(*debugAdapter){
		func(a *debugAdapter) { a.PluginID = "other" },
		func(a *debugAdapter) { a.Declaration.AdapterID = "other" },
		func(a *debugAdapter) { a.Declaration.Transport = "tcpAnnounced" },
		func(a *debugAdapter) { a.Declaration.Requests = []string{"attach"} },
		func(a *debugAdapter) { a.Declaration.LaunchKind = pluginhost.LaunchSystemCommand },
	} {
		other := adapter
		change(&other)
		if other.supportsConsoleDebug() {
			t.Error("allowed an unrelated adapter to reserve the console")
		}
	}
}

func TestDebugRCurrentSessionOwnership(t *testing.T) {
	p := &project{ctx: t.Context(), root: t.TempDir()}
	p.trust.codeAllowed.Store(true)
	a := &App{project: p}
	s := &p.science
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	defer s.client.Close()
	b := &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	if !b.matches(p) {
		t.Fatal("lost fresh binding")
	}
	s.rGeneration++
	if b.matches(p) {
		t.Fatal("binding survived console switch")
	}
	s.rGeneration--
	p.trust.revision++
	if b.matches(p) {
		t.Fatal("binding survived trust change")
	}
	p.trust.revision--
	s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
	defer s.client.Close()
	if b.matches(p) {
		t.Fatal("binding followed a restarted kernel")
	}
	s.busy, s.debugging = true, &debugSession{}
	a.releaseDebugConsole(p, &debugSession{console: b})
	if !s.busy || s.debugging == nil {
		t.Fatal("old cleanup unlocked new reservation")
	}
	h := &scienceAgentHost{ctx: p.ctx, root: p.root}
	p.scienceAgent.host = h
	call := &scienceAgentCall{ctx: p.ctx, host: h}
	if err := a.checkScienceAgent(p, call); !errors.Is(err, bridge.ErrBusy) {
		t.Fatalf("agent during shared debug: %v", err)
	}
	s.busy, s.debugging = false, nil
	if err := a.checkScienceAgent(p, call); err != nil {
		t.Fatalf("agent after shared debug: %v", err)
	}
}
