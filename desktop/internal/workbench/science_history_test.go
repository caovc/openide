package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

func TestScienceHistoryPane(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	v.remember("x <- iris\nsummary(x)")
	v.remember("print(1)")
	v.prompt.SetText("draft")
	a.selectScienceTool(p, itemScienceHistory)
	h.settleChain()
	h.click(center(h.hit(v.historyPane.list.RowID(1))))
	h.settleChain()
	if v.historyPane.preview.source != v.history[0] || v.prompt.Text() != "draft" || s.client != nil {
		t.Fatal("selection must only preview a command")
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	var copied string
	treeCopyText = func(text string) error { copied = text; return nil }
	h.clickShared("desktop.science.history.copy")
	if copied != v.history[0] {
		t.Fatalf("copied %q", copied)
	}
	h.clickShared("desktop.science.history.recall")
	h.settleChain()
	if v.prompt.Text() != v.history[0] || !a.chrome.isOpen(catalogIndex[itemScience]) || s.client != nil {
		t.Fatal("recall failed")
	}
	v.recall(0)
	a.reduceChrome(core.MoveChrome(itemScienceHistory, core.ZoneBottomRight, ""))
	a.selectScienceTool(p, itemScienceHistory)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.console.historySearch"))
	h.typeText("PRINT")
	h.settleChain()
	if len(v.historyPane.depths) != 1 || v.historyPane.preview.source != "print(1)" || !a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("detached history or search failed")
	}
	h.clickShared("desktop.science.history.insert")
	h.settleChain()
	if v.prompt.Text() != "draftprint(1)" || s.client != nil {
		t.Fatalf("insert changed draft incorrectly: %q", v.prompt.Text())
	}
	h.clickShared("desktop.science.history.clear")
	h.settleChain()
	if !v.historyPane.confirming || len(v.history) != 2 {
		t.Fatal("clear skipped confirmation")
	}
	h.clickShared("ui.cancel")
	h.settleChain()
	if v.historyPane.confirming || len(v.history) != 2 {
		t.Fatal("cancel cleared history")
	}
	s.provider = &integrations.SAS
	h.redraw()
	h.settleChain()
	if h.controlNamed(h.shared("desktop.science.history.run")) {
		t.Fatal("R history actions visible for SAS")
	}
}

func TestScienceHistoryPaneRollover(t *testing.T) {
	v := sciencePanels{}
	for range 50 {
		v.remember("x")
		v.remember("y")
	}
	v.historyPane.query = "X"
	v.historyPane.filter(v.history)
	if v.historyPane.depths[0] != 2 {
		t.Fatal("expected newest matching depth")
	}
	v.remember("x")
	v.historyPane.filter(v.history)
	if v.historyPane.depths[0] != 1 || len(v.historyPane.depths) != 50 {
		t.Fatal("same-length history rollover kept stale entries")
	}
}
