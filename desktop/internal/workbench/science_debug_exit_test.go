package workbench

import "testing"

func TestDebugRExitUsesOnlyNaturalScriptFailures(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	s := d.activeSession()
	s.adapter = conditionAdapter()
	s.adapterID = s.adapter.Declaration.AdapterID
	d.section = debugSectionThreads
	d.addOutput("failed")
	p.panels.consoleSeen = 3
	code, zero := int64(1), int64(0)
	quiet := func(reason string, value *int64) {
		t.Helper()
		a.recordRScriptExit(p, s, value)
		if d.rExitCode != 0 || d.section != debugSectionThreads || p.panels.consoleSeen != 3 {
			t.Fatalf("%s changed the error view", reason)
		}
	}
	quiet("unknown exit", nil)
	quiet("successful exit", &zero)
	s.stopped.Store(true)
	quiet("stopped", &code)
	s.stopped.Store(false)
	s.drainOnStop.Store(true)
	quiet("stop in progress", &code)
	s.drainOnStop.Store(false)
	s.adapter.PluginID = "other"
	quiet("other adapter", &code)
	s.adapter = conditionAdapter()
	s.console = &scienceDebugConsole{}
	quiet("different R console", &code)
	s.console = nil
	other := &debugSession{id: "active"}
	d.addSession(other)
	restore := d.bindSession(s)
	quiet("background adapter", &code)
	restore()
	d.removeSession(other)
	a.recordRScriptExit(p, s, &code)
	if d.rExitCode != 1 || d.section != debugSectionConsole || p.panels.consoleSeen != 0 {
		t.Fatal("did not reveal failed script output")
	}
	p.panels.consoleSeen = 5
	a.recordRScriptExit(p, s, &code)
	if p.panels.consoleSeen != 5 {
		t.Fatal("reset a console the user was reading")
	}
	d.rExitCode, d.section, d.output = 0, debugSectionThreads, nil
	a.recordRScriptExit(p, s, &code)
	if d.rExitCode != 1 || d.section != debugSectionThreads {
		t.Fatal("switched to a blank console")
	}
}
