package workbench

import (
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

func TestDebugRConsoleDraft(t *testing.T) {
	for _, width := range []string{"wide", "narrow"} {
		t.Run(width, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d, s := h.app, &p.debug, &p.science
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			openDebugRLocalScript(t, h, "score.R", "localA\n")
			debugLocalFixture(d)
			d.section, d.vars.frame, d.watch.input = debugSectionConsole, 1, "watch"
			s.client = datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(func() { s.client.Close(); s.client, s.debugging, s.busy = nil, nil, false })
			a.ensureScienceLayout(p)
			a.selectScienceTool(p, itemScience)
			if width == "narrow" {
				dockNarrowScienceConsole(t, h)
			}
			v := &s.panels
			const prefix = "stop('不要执行')\n"
			const selected = "localA + 1"
			const source = prefix + selected
			v.prompt.SetText(source)
			editor := v.prompt.GetEditor()
			if _, ok := a.consoleDraftTarget(p); ok {
				t.Fatal("an independent debugger captured the ordinary R prompt")
			}
			s.busy, s.debugging = true, d.activeSession()
			s.debugging.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
			begin, end := utf8.RuneCountInString(prefix), editor.RuneCount()
			v.prompt.Select(begin-1, begin)
			if _, ok := a.consoleDraftTarget(p); ok {
				t.Fatal("a blank selection enabled the whole draft")
			}
			v.prompt.Select(end, end)
			all, ok := a.consoleDraftTarget(p)
			if !ok || all.expression != source {
				t.Fatal("missing full-draft target")
			}
			editor.SetMarkedText("编", text.Range{})
			if _, ok := a.consoleDraftTarget(p); ok {
				t.Fatal("composition enabled evaluation")
			}
			a.evaluateConsoleDraft(p, all)
			editor.CancelComposition()
			v.prompt.Select(end, begin)
			h.redraw()
			h.settleChain()
			shown, ok := a.consoleDraftTarget(p)
			if !ok || shown.expression != selected || shown.caret != begin || shown.frameID != 33 {
				t.Fatalf("wrong draft target: %+v", shown)
			}
			a.evaluateConsoleDraft(p, all)
			d.vars.frame = 0
			a.evaluateConsoleDraft(p, shown)
			d.vars.frame = 1
			d.vars.loading = true
			a.evaluateConsoleDraft(p, shown)
			d.vars.loading = false
			d.vars.selection++
			a.evaluateConsoleDraft(p, shown)
			h.redraw()
			title := i18n.SharedFormat(a.language(), "desktop.science.debug.session.evaluateSelection", map[string]string{"number": "2"})
			button := h.hitLabeled(title)
			field := h.topHit(v.fieldID)
			caption := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": "2"})
			if button.Width < 20 || field.Width < 90 || (width == "narrow" && button.Y < field.Bottom()) || (width == "wide" && (!h.shows(caption) || button.X < field.Right()-1)) {
				t.Fatalf("the console draft and action overlap: %+v / %+v", field, button)
			}
			at := center(button)
			if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			v.prompt.SetText(prefix + "localA + 2")
			v.prompt.Select(end, begin)
			h.redraw()
			h.settle()
			v.prompt.SetText(prefix + "localB + 2")
			v.prompt.Select(end, begin)
			h.redraw()
			if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if d.watch.evaluated != nil || len(k.inspections) != 0 || d.section != debugSectionConsole {
				t.Fatal("a stale action executed the replacement draft")
			}
			v.prompt.SetText(source)
			v.prompt.Select(end, begin)
			h.redraw()
			current, ok := a.consoleDraftTarget(p)
			if !ok {
				t.Fatal("the updated binding was not available")
			}
			h.click(center(h.hitLabeled(title)))
			a.evaluateConsoleDraft(p, current)
			request := k.request(t, h, "evaluate")
			if request.Expression != selected || request.Context != "repl" || request.FrameID == nil || *request.FrameID != 33 || d.section != debugSectionConsole {
				t.Fatalf("wrong frame, execution context or section: %+v", request)
			}
			d.vars.reset()
			d.vars.frame = 0
			deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "late"}})
			h.settle()
			if a.consoleFrameResult(p) != nil || d.watch.evaluated != nil && d.watch.evaluated.value == "late" || len(k.inspections) != 0 {
				t.Fatal("a reply from the old frame reached the new one")
			}
			if v.prompt.Text() != source || editor.Caret() != begin || editor.Selection() != current.span || len(v.history) != 0 || d.watch.input != "watch" {
				t.Fatal("evaluation changed the draft, selection, watch input or ordinary history")
			}
		})
	}
}
