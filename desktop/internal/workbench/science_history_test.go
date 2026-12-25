package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceHistoryNarrowDock(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	s.panels.remember("head(mtcars)")
	s.panels.remember("summary(iris)")
	a.selectScienceTool(p, itemScienceHelp)
	a.layout.right = shellPanelMin
	h.redraw()
	h.settleChain()
	if topic := h.hitLabeled(h.shared("desktop.science.panels.topic")); topic.Width < 48 {
		t.Fatalf("help field squeezed out of the dock, %+v", topic)
	}
	if lookup := h.hitLabeled(h.shared("desktop.science.panels.lookup")); lookup.Width != shellHideSize {
		t.Fatalf("open topic is not an icon in the narrow dock, %+v", lookup)
	}
	a.reduceChrome(core.MoveChrome(itemScienceHistory, core.ZoneRightBottom, ""))
	a.selectScienceTool(p, itemScienceHistory)
	h.redraw()
	h.settleChain()
	field := h.shared("desktop.science.console.historySearch")
	h.clickLabeled(field)
	h.typeText("iris")
	h.settleChain()
	search := h.hitLabeled(field)
	reset := h.hitLabeled(h.shared("desktop.science.history.clearSearch"))
	if search.Width < 100 || reset.Width != shellHideSize || search.X+search.Width > reset.X ||
		reset.Y > center(search).Y || reset.Y+reset.Height < center(search).Y ||
		s.panels.historyPane.query != "iris" || len(s.panels.historyPane.depths) != 1 {
		t.Fatalf("typed history filter clipped or ineffective: search=%+v reset=%+v", search, reset)
	}
	var textWidth float32
	snapshot := h.driver.Snapshot()
	for i, hit := range snapshot.Hits {
		if hit.Role == gfx.RoleTextField && hit.Label == field {
			if geometry, ok := snapshot.HitTextAt(i); ok {
				textWidth = geometry.Bounds.Width
			}
		}
	}
	if textWidth < 56 {
		t.Fatalf("no room for the entered history query: %v", textWidth)
	}
	var previous gfx.Rect
	for _, key := range []string{"loadFile", "saveFile", "clear"} {
		button := h.hitLabeled(h.shared("desktop.science.history." + key))
		if button.Y < search.Y+search.Height || button.Width != shellHideSize || previous.X+previous.Width > button.X {
			t.Fatalf("history file action %s overlaps or was clipped, %+v after %+v", key, button, previous)
		}
		previous = button
	}
	h.click(center(reset))
	h.settleChain()
	if s.panels.historyPane.query != "" || len(s.panels.historyPane.depths) != 2 || !slices.Equal(s.panels.history, []string{"head(mtcars)", "summary(iris)"}) {
		t.Fatal("clearing a search must restore the whole history")
	}
	previous = gfx.Rect{}
	for _, key := range []string{"recall", "insert", "copy", "run"} {
		button := h.hitLabeled(h.shared("desktop.science.history." + key))
		if button.Width != shellHideSize || previous.X+previous.Width > button.X {
			t.Fatalf("history %s overlaps or was clipped, %+v after %+v", key, button, previous)
		}
		previous = button
	}
	var picker gfx.Rect
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCombobox && hit.Value == a.text.Tools.ScienceHistory && hit.Bounds.Width >= 64 {
			picker = hit.Bounds
			break
		}
	}
	if picker.Width == 0 {
		t.Fatal("narrow history dock has no usable tab picker")
	}
	h.click(center(picker))
	h.settleChain()
	// The stripe has a separate Help button with the same accessible
	// name. Only an option in the open picker should receive this click.
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleOption && hit.Label == a.text.Tools.ScienceHelp {
			h.click(center(hit.Bounds))
			h.settleChain()
			if !a.chrome.isOpen(catalogIndex[itemScienceHelp]) || s.client != nil {
				t.Fatalf("help selection left open tabs %v, started R=%v", a.chrome.open, s.client != nil)
			}
			return
		}
	}
	t.Fatal("narrow tab picker did not offer Help")
}

func TestScienceHistoryShortDock(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	s.panels.remember("head(mtcars)")
	s.panels.remember("summary(iris)")
	s.panels.prompt.SetText("draft")
	a.selectScienceTool(p, itemScienceVariables)
	a.reduceChrome(core.MoveChrome(itemScienceHistory, core.ZoneRightBottom, ""))
	a.selectScienceTool(p, itemScienceHistory)
	a.layout.right = shellPanelMin
	resize := func(height float32) {
		h.app.layout.rightLower = height
		h.redraw()
		h.settleChain()
		h.redraw()
	}
	resize(shellPanelHeightMin)
	h.clickShared("desktop.science.console.historySearch")
	h.typeText("iris")
	h.settleChain()
	search := h.hitLabeled(h.shared("desktop.science.console.historySearch"))
	action := h.hitLabeled(h.shared("desktop.science.history.details"))
	reset := h.hitLabeled(h.shared("desktop.science.history.clearSearch"))
	row := h.hit(s.panels.historyPane.list.RowID(0))
	if search.Width < 76 || search.X+search.Width > reset.X || reset.X+reset.Width > action.X ||
		action.Width != shellHideSize || row.Height < 20 || row.Y < action.Y+action.Height {
		t.Fatalf("minimum history layout: search=%+v reset=%+v actions=%+v row=%+v", search, reset, action, row)
	}
	h.click(center(action))
	h.settleChain()
	for _, key := range []string{"loadFile", "saveFile", "clear", "recall", "insert", "copy", "run"} {
		btn := h.hitLabeled(h.shared("desktop.science.history." + key))
		if btn.Width < shellHideSize || btn.Height < shellHideSize {
			t.Fatalf("%s was clipped: %+v", key, btn)
		}
	}
	if s.panels.historyPane.preview.source != "summary(iris)" || s.panels.prompt.Text() != "draft" || s.client != nil {
		t.Fatal("opening details must only preview the selected command")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	h.clickShared("desktop.science.history.clearSearch")
	resize(110)
	h.clickShared("desktop.science.history.details")
	h.settleChain()
	h.clickShared("desktop.science.history.clear")
	h.settleChain()
	if !s.panels.historyPane.confirming || len(s.panels.history) != 2 {
		t.Fatal("missing clear confirmation")
	}
	h.clickShared("ui.cancel")
	h.settleChain()
	resize(shellColumnLowerDefault)
	if b := h.hitLabeled(h.shared("desktop.science.history.loadFile")); b.Y <= search.Height || len(s.panels.history) != 2 || s.client != nil {
		t.Fatalf("regular history layout not restored: %+v", b)
	}
}

func TestScienceHistoryPane(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	v.remember("x <- iris\nsummary(x)")
	v.remember("print(1)")
	v.prompt.SetText("draft")
	a.selectScienceTool(p, itemScienceHistory)
	h.redraw()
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
	h.redraw()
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
