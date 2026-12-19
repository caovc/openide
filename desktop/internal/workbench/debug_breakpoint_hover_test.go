package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestDebugBreakpointHoverReplacesPendingSymbolHover(t *testing.T) {
	k := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	f := openSemanticFixtureLanguage(t, newHarness(t, k), k, "score <- function(x) round(x)\nscore(4)\n", "r")
	h, a, doc := f.h, f.h.app, f.d
	a.post(func(a *App) {
		a.semantics.hoverDelay = -1
		f.p.debug.breakpoints = map[string][]debugBreakpoint{doc.path: {{line: 1}}}
		doc.view.GoToNavigation(0, 2, false)
	})
	h.settle()
	caret, ok := doc.view.CaretRect()
	if !ok {
		t.Fatal("no caret on score")
	}
	var editor gfx.Rect
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.ID == doc.hit {
			editor = hit.Bounds
		}
	}
	if editor.Width == 0 {
		t.Fatal("no editor")
	}
	pointAtSymbol := func(count int) {
		t.Helper()
		if err := h.driver.Move(caret.X+2, caret.Y+2); err != nil {
			t.Fatal(err)
		}
		f.waitForRequests(t, count)
		if k.request(count-1).Operation != pluginSemanticHover {
			t.Fatal("the symbol did not request language help")
		}
	}
	pointAtSymbol(1)
	if err := h.driver.Move(editor.X+16, doc.view.LineTop(0)+doc.view.LineHeight()/2); err != nil {
		t.Fatal(err)
	}
	h.settle()
	f.deliver(t, "op-1", pluginMethodHover, hoverResult(t, "obsolete symbol help"))
	if k.requestCount() != 1 || a.semantics.candidate.active || a.semantics.hover.open ||
		!doc.actionPanel.hoverOpen || doc.actionPanel.hoverSlot != breakpointHoverSlot {
		t.Fatalf("hovering the breakpoint kept a symbol request: %d requests, %+v", k.requestCount(), doc.actionPanel)
	}
	pointAtSymbol(2)
	f.deliver(t, "op-2", pluginMethodHover, hoverResult(t, "current symbol help"))
	if doc.actionPanel.hoverOpen || !h.shows("current symbol help") {
		t.Fatal("the breakpoint interfered with the next symbol hover")
	}
}
