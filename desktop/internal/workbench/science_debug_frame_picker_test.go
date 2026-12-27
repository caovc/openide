package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/text"
)

func TestDebugRConsoleFramePicker(t *testing.T) {
	for _, scenario := range []string{"wide", "narrow", "watch"} {
		t.Run(scenario, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d, s := h.app, &p.debug, &p.science
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			openDebugRLocalScript(t, h, "score.R", "localA\n")
			debugLocalFixture(d)
			d.section = debugSectionConsole
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			if scenario == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			if scenario == "watch" {
				d.watch.entries = []*debugWatchEntry{{expression: "localB", value: "old"}}
			}
			v := &s.panels
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			v.focusConsole = true
			h.redraw()
			h.settleChain()
			empty, evaluate := a.consoleDraftTarget(p)
			if evaluate || !a.canSwitchConsoleFrame(p, empty) {
				t.Fatal("an empty prompt should allow frame selection only")
			}
			v.prompt.SetText("localA\nstop('不要执行')")
			v.prompt.Select(6, 0)
			a.switchConsoleFrame(p, empty, 1, 33)
			shown, _ := a.consoleDraftTarget(p)
			shown.editor.SetMarkedText("编", text.Range{})
			ime, _ := a.consoleDraftTarget(p)
			a.switchConsoleFrame(p, ime, 1, 33)
			shown.editor.CancelComposition()
			v.prompt.Select(6, 0)
			d.vars.selection++
			a.switchConsoleFrame(p, shown, 1, 33)
			shown, _ = a.consoleDraftTarget(p)
			a.switchConsoleFrame(p, shown, 1, 55)
			if d.vars.frame != 0 || len(k.inspections) != 0 {
				t.Fatal("a stale or composing menu request changed frames")
			}
			h.redraw()
			picker := h.hitLabeled(i18n.SharedFormat(a.language(), "desktop.science.debug.session.selectFrame", map[string]string{"number": "1"}))
			run := h.hitLabeled(i18n.SharedFormat(a.language(), "desktop.science.debug.session.evaluateSelection", map[string]string{"number": "1"}))
			field := h.topHit(v.fieldID)
			if field.Width < 90 || picker.Width < 20 || picker.X < field.Right()-1 || (run.Y < picker.Bottom() && run.X < picker.Right()-1) {
				t.Fatalf("frame picker overlaps the prompt or evaluation: %+v %+v %+v", field, picker, run)
			}
			h.click(center(picker))
			h.popupClick(i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": "2"}) + " · outer()")
			if scenario == "watch" {
				// Frame selection refreshes the existing watch, never the
				// selected draft. Scope and watch requests may arrive in either order.
				h.settle()
				if len(k.inspections) != 2 {
					t.Fatalf("expected a watch and scopes, got %+v", k.inspections)
				}
				watch, scope := k.inspections[0], k.inspections[1]
				if watch.Kind == "scopes" {
					watch, scope = scope, watch
				}
				if watch.Kind != "evaluate" || watch.Context != "watch" || watch.Expression != "localB" || watch.FrameID == nil || *watch.FrameID != 33 {
					t.Fatalf("expected only the existing watch on the caller frame, got %+v", watch)
				}
				k.inspections = []core.DebugInspectRequest{scope}
				deliverInspection(h, p, watch, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Type: "<integer>", Value: "8L"}})
			}
			request := k.request(t, h, "scopes")
			if request.FrameID == nil || *request.FrameID != 33 {
				t.Fatalf("wrong frame: %+v", request)
			}
			deliverInspection(h, p, request, core.DebugOperationResult{Kind: "scopes"})
			h.settleChain()
			if scenario == "watch" && (len(d.watch.entries) != 1 || d.watch.entries[0].value != "8L") {
				t.Fatal("the caller frame's watch did not refresh")
			}
			after, ok := a.consoleDraftTarget(p)
			if !ok || after.frame != 1 || after.expression != "localA" || after.source != shown.source || after.span != shown.span ||
				after.caret != 0 || h.driver.Snapshot().Focused != v.fieldID || d.section != debugSectionConsole ||
				len(k.inspections) != 0 || d.watch.evaluated != nil || len(v.history) != 0 {
				t.Fatalf("frame selection must only retarget the draft: target=%+v focused=%t", after, h.driver.Snapshot().Focused == v.fieldID)
			}
		})
	}
}
