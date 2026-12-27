package workbench

import (
	"runtime"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Several panes have an options button. Check each action against the
// console's own header so neither a stripe nor an editor button can match.
func scienceConsoleHeaderHits(t *testing.T, h *harness) map[string]gfx.Hit {
	t.Helper()
	title := h.app.toolTitle(catalog[catalogIndex[itemScience]])
	hits := h.driver.Snapshot().Hits
	var header gfx.Rect
	for _, hit := range hits {
		if hit.Label == h.shared("desktop.panel.header") && hit.Value == title {
			header = hit.Bounds
			break
		}
	}
	if header.Width == 0 {
		t.Fatalf("no header for %q", title)
	}
	out := make(map[string]gfx.Hit)
	for _, hit := range hits {
		pt := center(hit.Bounds)
		if hit.IsLabel || hit.ID.IsZero() || pt.X < header.X || pt.X >= header.Right() || pt.Y < header.Y || pt.Y >= header.Bottom() {
			continue
		}
		out[hit.Label] = hit
	}
	return out
}

func scienceConsoleActions(t *testing.T, h *harness, keys ...string) {
	t.Helper()
	hits := scienceConsoleHeaderHits(t, h)
	var end float32
	for _, key := range keys {
		hit, ok := hits[h.shared("desktop.science."+key)]
		if !ok || hit.Disabled || hit.Bounds.Width != shellHideSize || hit.Bounds.X < end {
			t.Fatalf("missing, clipped or overlapping console control %s at %+v", key, hit.Bounds)
		}
		end = hit.Bounds.Right()
	}
}

func scienceCompactConsolePicker(t *testing.T, h *harness, hits map[string]gfx.Hit) gfx.Rect {
	t.Helper()
	title := h.app.toolTitle(catalog[catalogIndex[itemScience]])
	var picker, status gfx.Rect
	for _, hit := range hits {
		if hit.Role == gfx.RoleCombobox && hit.Value == title {
			picker = hit.Bounds
		}
		if hit.Role == gfx.RoleStatus && hit.Label != "" {
			status = hit.Bounds
		}
	}
	menu := hits[h.shared("desktop.science.panelOptions")].Bounds
	if picker.Width < 56 || status.Width < 13 || picker.Right() > status.X || status.Right() > menu.X {
		t.Fatalf("unusable console picker %+v, status %+v or menu %+v", picker, status, menu)
	}
	return picker
}

// Moving a pane directly does not wake the test window. Post the change
// so the narrow header is laid out even when the project is otherwise idle.
func dockNarrowScienceConsole(t *testing.T, h *harness) {
	t.Helper()
	h.app.post(func(a *App) {
		a.layout.right = shellPanelMin
		a.reduceChrome(core.MoveChrome(itemScience, core.ZoneRightBottom, ""))
		a.selectScienceTool(a.project, itemScience)
	})
	h.settleChain()
	if h.app.chrome.zoneOf(catalogIndex[itemScience]) != zoneRightBottom || h.app.layout.right != shellPanelMin {
		t.Fatal("the console did not move to the minimum-width right dock")
	}
}

func pausedConsoleDebugger(t *testing.T, h *harness) *debugSession {
	t.Helper()
	a, p := h.app, h.app.project
	a.applyProjectTrust(p, true)
	d := &p.debug
	session := &debugSession{id: "paused", adapterID: integrations.R.DebugAdapterID, generation: d.generation, ctx: p.ctx}
	d.addSession(session)
	d.state, d.section = "paused", debugSectionConsole
	d.frames = []core.DebugStackFrame{{ID: 1, Name: "score()"}, {ID: 2, Name: "fit()"}}
	d.vars.frame = 1
	t.Cleanup(func() { d.removeSession(session) })
	a.invalidator.Invalidate()
	h.settle()
	return session
}

func TestSciencePausedDebuggerActionsAreBoundToBothSessions(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	session := pausedConsoleDebugger(t, h)
	d, s := &p.debug, &p.science
	button := func() (func(), bool) {
		for _, action := range a.scienceSessionButtons(p) {
			if action.pausedFrame {
				return action.run, true
			}
		}
		return nil, false
	}
	p.scienceLayout.expanded = itemScience
	s.panels.prompt.SetText("draft <- 91")
	d.watch.input = "draft + 1"
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"resume", func() { d.state = "running" }},
		{"frame", func() { d.vars.reset() }},
		{"debugger", func() {
			other := &debugSession{id: "other", adapterID: integrations.R.DebugAdapterID, ctx: p.ctx}
			d.addSession(other)
			d.removeSession(other)
		}},
		{"console", func() { s.rGeneration++ }},
		{"trust", func() { p.trust.revision++ }},
		{"closing", func() { a.closingProject = true }},
		{"adapter", func() { session.adapterID = "other" }},
		{"profile", func() { p.scienceLayout.profile = &integrations.SAS }},
		{"language", func() { s.provider = &integrations.SAS }},
	} {
		run, ok := button()
		if !ok {
			t.Fatalf("%s: missing paused R action without an active document", tc.name)
		}
		tc.change()
		run()
		if d.section != debugSectionConsole || p.scienceLayout.expanded != itemScience || s.client != nil {
			t.Fatalf("%s: a stale click affected the new view", tc.name)
		}
		if tc.name == "language" || tc.name == "adapter" || tc.name == "profile" || tc.name == "resume" {
			if _, ok := button(); ok {
				t.Fatalf("%s: unrelated session offered the paused R action", tc.name)
			}
		}
		s.provider, p.scienceLayout.profile = &integrations.R, &integrations.R
		a.closingProject, session.adapterID, d.state = false, integrations.R.DebugAdapterID, "paused"
	}
	run, ok := button()
	if !ok {
		t.Fatal("no way back to the same paused debugger")
	}
	run()
	if !a.chrome.isOpen(catalogIndex[itemDebug]) || p.scienceLayout.expanded != "" ||
		d.section != debugSectionThreads || s.client != nil || s.panels.prompt.Text() != "draft <- 91" || d.watch.input != "draft + 1" {
		t.Fatal("showing the paused frame started a console, lost a draft or kept the console expanded")
	}
}

func TestSciencePausedDebuggerReleasedAfterExit(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	openAgentContextFile(t, h, "run.R", "print(91)\n")
	session := pausedConsoleDebugger(t, h)
	dockNarrowScienceConsole(t, h)
	h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
	row := h.pageHit(h.shared("desktop.science.debug.showPaused"))
	point := center(row.Bounds)
	if err := h.driver.Press(point.X, point.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	p.debug.removeSession(session)
	a.invalidator.Invalidate()
	h.settle()
	if launch, ok := h.findPageHit(h.shared("desktop.science.debug")); ok && launch.ID == row.ID {
		t.Fatal("the launch command reused the pressed row")
	}
	if err := h.driver.Release(point.X, point.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if a.chrome.isOpen(catalogIndex[itemDebug]) || p.debug.failure != "" || p.debug.preparing || p.debug.activeSession() != nil {
		t.Fatal("release over the replacement menu launched a new debug session")
	}
}

func TestScienceRunningConsoleReleaseAfterExit(t *testing.T) {
	for _, name := range []string{"debug", "interrupt", "independent"} {
		t.Run(name, func(t *testing.T) {
			h, _ := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			s := prepareScienceInterrupt(t, h)
			label := h.shared("desktop.science.interrupt")
			if name == "debug" {
				s.interrupt = nil
				s.debugging = pausedConsoleDebugger(t, h)
				p.debug.state = "running"
				label = a.text.Debug.Stop
			} else if s.interrupt == nil {
				t.Skip("the platform does not expose R interruption")
			} else if name == "independent" {
				pausedConsoleDebugger(t, h)
			}
			dockNarrowScienceConsole(t, h)
			h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
			if name == "independent" && !a.hasPausedRDebugger(p) {
				t.Fatal("expected an independent paused frame")
			}
			row := h.pageHit(label)
			at := center(row.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if s.debugging != nil {
				p.debug.removeSession(s.debugging)
			}
			s.debugging, s.interrupt, s.busy = nil, nil, false
			a.invalidator.Invalidate()
			h.settle()
			if restart, ok := h.findPageHit(h.shared("desktop.science.restart")); ok && restart.ID == row.ID {
				t.Fatal("Restart reused the pressed menu row")
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if len(a.prompts.queue) != 0 || s.client == nil || s.busy || s.interrupting {
				t.Fatal("releasing a completed operation affected the idle console")
			}
		})
	}
}

func TestSciencePausedDebuggerWideReleasedAfterExit(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	if err := h.driver.Resize(1440, 900); err != nil {
		t.Fatal(err)
	}
	a.ensureScienceLayout(p)
	openAgentContextFile(t, h, "run.R", "print(91)\n")
	a.selectScienceTool(p, itemScience)
	h.settleChain()
	session := pausedConsoleDebugger(t, h)
	scienceConsoleActions(t, h, "debug.showPaused")
	row := scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.debug.showPaused")]
	at := center(row.Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	p.debug.removeSession(session)
	a.invalidator.Invalidate()
	h.settle()
	launch, ok := scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.debug")]
	if !ok || launch.Disabled || row.ID == launch.ID || center(launch.Bounds) != at {
		t.Fatalf("expected a new launch action at the same point, show=%+v launch=%+v", row, launch)
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if a.chrome.isOpen(catalogIndex[itemDebug]) || p.debug.failure != "" || p.debug.preparing || p.debug.activeSession() != nil {
		t.Fatal("release over the wide replacement button launched a debug session")
	}
}

func TestDebugRToolbarKeepsPressInSession(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	session := d.activeSession()
	debugLocalFixture(d)
	a.invalidator.Invalidate()
	h.settle()
	replace := func(action, next string, change func()) {
		t.Helper()
		button := h.pageHit(action)
		at := center(button.Bounds)
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		change()
		a.invalidator.Invalidate()
		h.settle()
		current := h.pageHit(next)
		if current.ID == button.ID || current.Disabled || center(current.Bounds) != at {
			t.Fatalf("expected a different action at the same point, original=%+v current=%+v", button, current)
		}
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		h.settle()
	}
	other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation, breakpointWrites: 1}
	replace(a.text.Debug.Continue, a.text.Debug.Continue, func() {
		d.addSession(other)
		debugLocalFixture(d)
	})
	if d.activeSession() != other || d.queuedResume != nil {
		t.Fatal("release resumed the replacement session")
	}
	d.removeSession(other)
	a.invalidator.Invalidate()
	h.settle()
	replace(a.text.Debug.Stop, a.text.Debug.Start, func() { d.removeSession(session) })
	if d.activeSession() != nil || d.preparing || d.failure != "" {
		t.Fatal("release of Stop started a replacement process")
	}
}

func TestScienceDebugConsoleButtonsAndNarrowMenu(t *testing.T) {
	for _, tc := range []struct {
		provider   *integrations.Provider
		file, code string
	}{{&integrations.R, "fit.R", "round(3.5)\n"}, {&integrations.SAS, "fit.sas", "proc print; run;\n"}} {
		t.Run(tc.provider.Name, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			a.switchScienceProfile(p, tc.provider)
			if p.science.active() != tc.provider {
				a.changeScience(p, tc.provider, nil)
			}
			a.selectScienceTool(p, itemScience)
			h.settleChain()
			scienceConsoleActions(t, h, "start", "panelOptions")
			empty := scienceConsoleHeaderHits(t, h)
			for _, key := range []string{"runFile", "debug"} {
				if _, ok := empty[h.shared("desktop.science."+key)]; ok {
					t.Fatal("an empty editor offered a file action")
				}
			}
			openAgentContextFile(t, h, tc.file, tc.code)
			a.selectScienceTool(p, itemScience)
			h.settleChain()
			action := "start"
			if tc.provider == &integrations.R {
				scienceConsoleActions(t, h, "runFile", "debug", "start", "panelOptions")
				action = "debug"
			} else {
				// The SAS console has a preview layout on every platform.
				// Only Windows registers its source runner.
				hits := scienceConsoleHeaderHits(t, h)
				if runtime.GOOS == "windows" {
					scienceConsoleActions(t, h, "runFile", "start", "panelOptions")
					action = "runFile"
				} else {
					scienceConsoleActions(t, h, "start", "panelOptions")
					if _, ok := hits[h.shared("desktop.science.runFile")]; ok {
						t.Fatal("the SAS preview offered an unavailable file action")
					}
				}
				if _, ok := hits[h.shared("desktop.science.debug")]; ok {
					t.Fatal("the SAS header offered the R debugger")
				}
			}
			a.applyProjectTrust(p, false)
			h.redraw()
			label := h.shared("desktop.science." + action)
			refuse := func() {
				t.Helper()
				h.settleChain()
				if !p.trust.asking || p.science.client != nil || p.debug.activeSession() != nil {
					t.Fatal("the console action must ask for trust before starting")
				}
				h.clickShared("desktop.trust.stayInSafeMode")
				h.settleChain()
				if p.trust.asking || p.science.client != nil || p.debug.activeSession() != nil {
					t.Fatal("declining trust started a session")
				}
			}
			h.click(center(scienceConsoleHeaderHits(t, h)[label].Bounds))
			refuse()
			dockNarrowScienceConsole(t, h)
			narrow := scienceConsoleHeaderHits(t, h)
			if _, ok := narrow[label]; ok {
				t.Fatal("the action should move into the narrow console menu")
			}
			scienceConsoleActions(t, h, "panelOptions")
			scienceCompactConsolePicker(t, h, narrow)
			h.click(center(narrow[h.shared("desktop.science.panelOptions")].Bounds))
			h.popupClick(label)
			refuse()
			if tc.provider == &integrations.R {
				h.click(center(scienceCompactConsolePicker(t, h, scienceConsoleHeaderHits(t, h))))
				h.settleChain()
				for _, hit := range h.driver.Snapshot().Hits {
					if hit.Role == gfx.RoleOption && hit.Label == a.text.Tools.ScienceHelp {
						h.click(center(hit.Bounds))
						h.settleChain()
						break
					}
				}
				if !a.chrome.isOpen(catalogIndex[itemScienceHelp]) || p.science.client != nil {
					t.Fatal("the compact console picker did not open Help independently of R")
				}
			}
		})
	}
}
