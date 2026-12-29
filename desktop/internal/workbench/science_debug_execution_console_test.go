package workbench

import (
	"reflect"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRConsoleExecutionDocumentSwitch(t *testing.T) {
	for _, mode := range []string{"to-R", "from-R"} {
		t.Run(mode, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, s, d := h.app, &p.science, &p.debug
			source := openDebugRLocalScript(t, h, "score.R", "localA\n")
			other := openDebugRLocalScript(t, h, "notes.txt", "notes\n")
			target := source
			action := a.text.Debug.StepOver
			if mode == "from-R" {
				a.selectDocument(p, source.id)
				target = other
				action = h.shared("desktop.science.debug.showPaused")
			}
			debugLocalFixture(d)
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			s.debugging.breakpointWrites = 1
			a.ensureScienceLayout(p)
			dockNarrowScienceConsole(t, h)
			h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
			if a.selectedEditorDocument() == target || h.showsControl(h.shared("desktop.science.debug.session.launch")) {
				t.Fatal("expected a shared stop with no second launcher")
			}
			row := h.pageHit(action)
			at := center(row.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			a.selectDocument(p, target.id)
			a.invalidator.Invalidate()
			h.settle()
			if a.selectedEditorDocument() != target || h.showsControl(h.shared("desktop.science.debug.session.launch")) {
				t.Fatal("switching editor added an unavailable launcher")
			}
			if current, ok := h.findPageHit(action); ok && current.ID == row.ID && current.Bounds != row.Bounds {
				t.Fatal("pressed command moved while switching files")
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if d.activeSession() != s.debugging || s.debugging == nil || s.debugging.stopped.Load() || d.queuedResume != nil && (mode != "to-R" || d.queuedResume.command != "next") {
				t.Fatal("release targeted a different debug command")
			}
			d.cancelQueuedResume()
		})
	}
}

func TestDebugRConsoleExecutionButtons(t *testing.T) {
	for _, mode := range []string{"wide", "narrow"} {
		t.Run(mode, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, d, s := h.app, &p.debug, &p.science
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			openDebugRLocalScript(t, h, "score.R", "localA\n")
			debugLocalFixture(d)
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			if mode == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			s.panels.prompt.SetText("keep <- TRUE")
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			s.debugging.breakpointWrites = 1
			h.redraw()
			h.settleChain()
			actions := a.scienceSessionButtons(p)
			if len(actions) < 4 || actions[0].part != shortcuts.Continue || actions[1].part != shortcuts.StepOver ||
				actions[2].part != shortcuts.StepInto || actions[3].part != shortcuts.StepOut || reflect.DeepEqual(actions[0].icon, icons.Play) {
				t.Fatal("debug actions must replace and be distinct from Run")
			}
			// A delayed release after a different stop must not resume it.
			d.vars.selection++
			for _, action := range actions[:4] {
				action.run()
			}
			if d.queuedResume != nil {
				t.Fatal("a stale activation advanced the script")
			}
			h.redraw()
			point := func(label string) gfx.Point {
				t.Helper()
				hits := scienceConsoleHeaderHits(t, h)
				if mode == "narrow" {
					h.click(center(hits[h.shared("desktop.science.panelOptions")].Bounds))
					return center(h.popupHit(label))
				}
				hit, ok := hits[label]
				if !ok || hit.Disabled || hit.Hint == "" {
					t.Fatalf("expected a live control: %+v", hit)
				}
				return center(hit.Bounds)
			}
			for _, step := range []struct{ title, command string }{
				{a.text.Debug.StepOver, "next"}, {a.text.Debug.StepInto, "stepIn"}, {a.text.Debug.StepOut, "stepOut"},
			} {
				h.click(point(step.title))
				if d.queuedResume == nil || d.queuedResume.command != step.command || d.canStep() || d.canContinue() {
					t.Fatalf("%s did not reserve its step", step.command)
				}
				actions = a.scienceSessionButtons(p)
				for _, action := range actions[:4] {
					if !action.disabled {
						t.Fatalf("%s remained live while %s was pending", action.part, step.command)
					}
				}
				if actions[len(actions)-1].part != "stop-debug" || actions[len(actions)-1].disabled {
					t.Fatal("Stop must remain available")
				}
				d.cancelQueuedResume()
				h.redraw()
			}
			h.click(point(a.text.Debug.Continue))
			if d.queuedResume == nil || d.queuedResume.command != "continue" || s.panels.prompt.Text() != "keep <- TRUE" || len(s.panels.history) != 0 {
				t.Fatal("Continue did not preserve the console or targeted the wrong operation")
			}
			d.cancelQueuedResume()
		})
	}
}

func TestDebugRConsoleMenuWhileResuming(t *testing.T) {
	for _, tc := range []struct {
		name              string
		selected, pending bool
	}{
		{"queue", false, false}, {"reject", false, true}, {"selection-queue", true, false}, {"selection-reject", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, p, _ := deferredDebugInspections(t)
			a, s, d := h.app, &p.science, &p.debug
			doc := openDebugRLocalScript(t, h, "score.R", "localA\n")
			if tc.selected {
				doc.view.SetSelection(0, 6)
			}
			debugLocalFixture(d)
			d.section = debugSectionConsole
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			s.debugging.breakpointWrites = 1
			a.ensureScienceLayout(p)
			dockNarrowScienceConsole(t, h)
			label, next := h.shared("desktop.science.debug.showPaused"), a.text.Debug.Stop
			if tc.pending {
				a.continueDebug(p)
				label, next = next, label
				h.redraw()
			}
			if _, ok := a.debugMenuSelection(p); ok != tc.selected || d.resumingRFrame() != tc.pending {
				t.Fatal("incorrect selection or resume fixture")
			}
			h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
			row := h.pageHit(label)
			at := center(row.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if tc.pending {
				d.cancelQueuedResume()
			} else {
				a.continueDebug(p)
			}
			a.invalidator.Invalidate()
			h.settle()
			if d.resumingRFrame() == tc.pending {
				t.Fatal("resume state did not change")
			}
			if hit, ok := h.findPageHit(next); ok && hit.ID == row.ID {
				t.Fatal("Show and Stop shared a menu row identity")
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settle()
			if s.debugging == nil || d.activeSession() != s.debugging || s.debugging.stopped.Load() || d.section != debugSectionConsole {
				t.Fatal("a held press stopped the script or revealed another debugger view")
			}
			d.cancelQueuedResume()
		})
	}
}
