package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/vivaui/viva/gfx"
)

func TestScienceConsoleRunPress(t *testing.T) {
	for _, mode := range []string{"wide", "narrow"} {
		t.Run(mode, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
			h.open(t.TempDir())
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			a, p := h.app, h.app.project
			a.settings.DisableAutoSave = true
			a.applyProjectTrust(p, false)
			a.ensureScienceLayout(p)
			middle := openDebugRLocalScript(t, h, "X.R", "x <- 0\ny <- 3\n")
			notes := openDebugRLocalScript(t, h, "notes.txt", "not an R program\n")
			other := openDebugRLocalScript(t, h, "B.R", "x <- 2\ny <- 3\n")
			doc := openDebugRLocalScript(t, h, "A.R", "x <- 1\ny <- 3\n")
			a.selectScienceTool(p, itemScience)
			if mode == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			h.settleChain()
			action := func(name string) gfx.Hit {
				t.Helper()
				label := h.shared("desktop.science." + name)
				hits := scienceConsoleHeaderHits(t, h)
				if mode == "narrow" {
					if p.scienceLayout.menu != itemScience {
						h.click(center(hits[h.shared("desktop.science.panelOptions")].Bounds))
					}
					return h.pageHit(label)
				}
				return hits[label]
			}
			for _, tc := range []struct {
				name, part string
				change     func()
			}{
				{"file", "runFile", func() { a.selectDocument(p, other.id) }},
				{"line", "run", func() { a.selectDocument(p, other.id) }},
				{"double-switch", "runFile", func() {
					a.selectDocument(p, middle.id)
					h.redraw()
					h.settle()
					a.selectDocument(p, other.id)
				}},
				{"reappear", "runFile", func() {
					a.selectDocument(p, notes.id)
					h.redraw()
					h.settle()
					a.selectDocument(p, other.id)
				}},
				{"double-selection", "run", func() {
					doc.view.SetSelection(7, 13)
					h.redraw()
					h.settle()
					doc.view.SetSelection(7, 12)
				}},
				{"selection", "run", func() { doc.view.SetSelection(7, 13) }},
				{"session", "run", func() { p.science.rGeneration++ }},
				{"edit", "runFile", func() {
					if !doc.view.ApplyEdit(editorview.Edit{StartLine: 0, EndLine: 0, EndColumn: 1, Text: "z"}, true) {
						t.Fatal("could not change the source")
					}
					doc.view.SetSelection(0, 6)
				}},
			} {
				a.selectDocument(p, doc.id)
				doc.view.SetSelection(0, 6)
				h.redraw()
				h.settleChain()
				buttons := a.scienceSessionButtons(p)
				row := action(tc.part)
				if row.ID.IsZero() || row.Disabled || len(buttons) < 2 {
					t.Fatalf("%s: missing %s control: %+v", tc.name, tc.part, row)
				}
				at := center(row.Bounds)
				if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				tc.change()
				a.invalidator.Invalidate()
				h.settle()
				if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				// A callback already deferred at the time of a switch must also
				// recheck the source before it can ask for trust.
				buttons[0].run()
				buttons[1].run()
				if p.trust.asking || p.science.busy || p.science.client != nil {
					t.Fatalf("%s: ran a replacement command", tc.name)
				}
				if p.scienceLayout.menu == itemScience {
					h.key(gfx.KeyEscape)
					h.settleChain()
				}
			}
			h.click(center(action("run").Bounds))
			if !p.trust.asking {
				t.Fatal("a fresh Run press did not reach the trust check")
			}
		})
	}
}

func TestScienceConsoleRunPressFromIndependentDebugger(t *testing.T) {
	for _, name := range []string{"restart", "stop"} {
		t.Run(name, func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			doc := openDebugRLocalScript(t, h, "B.R", "x <- 2\n")
			openDebugRLocalScript(t, h, "notes.txt", "notes\n")
			pausedConsoleDebugger(t, h)
			client := datasession.NewWithArk(p.ctx, p.root, "", nil)
			s.client = client
			t.Cleanup(func() { client.Close(); s.client = nil })
			dockNarrowScienceConsole(t, h)
			h.click(center(scienceConsoleHeaderHits(t, h)[h.shared("desktop.science.panelOptions")].Bounds))
			row := h.pageHit(h.shared("desktop.science." + name))
			at := center(row.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			a.selectDocument(p, doc.id)
			a.invalidator.Invalidate()
			h.settle()
			if a.selectedEditorDocument() != doc || !a.hasPausedRDebugger(p) {
				t.Fatal("independent frame or source missing")
			}
			for _, item := range a.scienceSessionButtons(p) {
				if item.part == "run-line" || item.part == "run-file" {
					if hit, ok := h.findPageHit(item.label); ok && hit.ID == row.ID {
						t.Fatal("a Run command reused a pressed session row")
					}
				}
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if s.busy || s.client != client || s.console != "" || len(s.panels.history) != 0 || len(a.prompts.queue) != 0 {
				t.Fatal("source activation redirected a session action")
			}
		})
	}
}

func TestScienceConsolePressStaysWithSession(t *testing.T) {
	for _, part := range []string{"start", "restart", "stop"} {
		t.Run(part, func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { a.closeScience(p) })
			if part != "start" {
				s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			} else {
				a.applyProjectTrust(p, false)
			}
			h.redraw()
			h.settleChain()
			var delayed func()
			for _, action := range a.scienceSessionButtons(p) {
				if action.part == part {
					delayed = action.run
				}
			}
			label := h.shared("desktop.science." + part)
			row := scienceConsoleHeaderHits(t, h)[label]
			if delayed == nil || row.Disabled || row.ID.IsZero() {
				t.Fatal("expected an available session action")
			}
			at := center(row.Bounds)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if !a.addScienceRSession(p, "") {
				t.Fatal("could not switch to a new R session")
			}
			if part != "start" {
				s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			}
			client := s.client
			a.invalidator.Invalidate()
			h.settle()
			next := scienceConsoleHeaderHits(t, h)[label]
			if next.ID.IsZero() || next.ID == row.ID || next.Disabled {
				t.Fatal("the replacement session reused the pressed action")
			}
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			delayed()
			if s.client != client || p.trust.asking || s.busy || len(a.prompts.queue) != 0 {
				t.Fatal("press targeted another session")
			}
			if part != "start" {
				h.click(center(next.Bounds))
				if len(a.prompts.queue) == 0 {
					t.Fatal("a new press did not ask for confirmation")
				}
			}
		})
	}
}
