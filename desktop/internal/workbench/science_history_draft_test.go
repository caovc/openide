package workbench

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
)

func TestScienceHistoryDraftExternal(t *testing.T) {
	var v sciencePanels
	const draft = "数据 <- iris\nhead(数据)"
	v.remember("previous()")
	v.prompt.SetText(draft)
	v.prompt.Select(2, 2)
	v.recall(1)
	v.remember("from_document()")
	for _, skipped := range []string{"from_document()", "   ", strings.Repeat("x", 65537)} {
		v.remember(skipped)
	}
	if v.depth != 2 || len(v.history) != 2 || v.prompt.Text() != "previous()" || v.draft != draft {
		t.Fatal("an external command displaced the recalled input or its draft")
	}
	v.recall(v.depth - 1)
	if v.prompt.Text() != "from_document()" {
		t.Fatal("Down skipped the new command")
	}
	v.recall(v.depth - 1)
	if v.prompt.Text() != draft || v.prompt.GetEditor().Caret() != 2 {
		t.Fatal("Down did not restore the multiline draft at its original caret")
	}
}

func TestScienceHistoryDraftRollOver(t *testing.T) {
	var v sciencePanels
	for i := range 100 {
		v.remember(strconv.Itoa(i))
	}
	v.prompt.SetText("unsent")
	v.recall(100)
	v.remember("100")
	v.remember("101")
	if len(v.history) != 100 || v.prompt.Text() != "0" {
		t.Fatal("eviction mutated the visible console line")
	}
	v.recall(v.depth - 1)
	if v.prompt.Text() != "2" {
		t.Fatal("Down skipped the oldest retained command")
	}
	v.recall(0)
	if v.prompt.Text() != "unsent" {
		t.Fatal("evicting the recalled command discarded the unsent draft")
	}
}

func TestScienceHistoryDraftIME(t *testing.T) {
	var v sciencePanels
	v.remember("previous()")
	v.prompt.SetText("draft")
	v.recall(1)
	editor := v.prompt.GetEditor()
	editor.SetMarkedText("编", text.Range{})
	before := editor.String()
	v.remember("from_editor()")
	if !editor.CompositionActive() || before != editor.String() || v.draft != "draft" {
		t.Fatal("an external command interrupted the marked input")
	}
	editor.CancelComposition()
	v.recall(0)
	if v.prompt.Text() != "draft" {
		t.Fatal("the hidden input did not survive composition cancellation")
	}
}

func TestScienceHistoryDraftNativeComposition(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	input := h.app.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.prompt.GetEditor()})
	if input == nil || input.OnEvent == nil {
		t.Fatal("missing console input handler")
	}
	send := func(event app.TextEvent) {
		t.Helper()
		if _, err := input.OnEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	for _, end := range []app.TextEvent{{Kind: app.TextUnmark}, {Kind: app.TextInsert, Text: "数"}, {Kind: app.TextCancelComposition}} {
		v.remember("previous()")
		v.prompt.SetText("draft")
		v.recall(1)
		send(app.TextEvent{Kind: app.TextSetMarked, Text: "数"})
		v.remember("from_editor()")
		send(end)
		if end.Kind == app.TextCancelComposition {
			if v.depth != 2 || v.draft != "draft" || v.prompt.Text() != "previous()" {
				t.Fatal("cancelling marked text discarded the original recall")
			}
			v.clearHistory()
			if v.prompt.Text() != "draft" {
				t.Fatal("the original draft was not reachable after cancellation")
			}
			continue
		}
		v.recall(v.depth - 1)
		v.clearHistory()
		if !strings.Contains(v.prompt.Text(), "数") || v.depth != 0 {
			t.Fatal("committed input was treated as unedited history")
		}
	}
}

func TestScienceHistoryDraftClear(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	v.remember("mean(iris$Sepal.Length)")
	v.prompt.SetText("unsent")
	v.prompt.Select(3, 3)
	v.recall(1)
	editor := v.prompt.GetEditor()
	editor.SetMarkedText("标", text.Range{})
	v.clearHistory()
	if !editor.CompositionActive() || v.depth != 1 || len(v.history) != 1 {
		t.Fatal("clear interrupted an active composition")
	}
	editor.CancelComposition()
	a.selectScienceTool(p, itemScienceHistory)
	h.redraw()
	h.settleChain()
	h.clickShared("desktop.science.history.clear")
	h.settleChain()
	if !v.historyPane.confirming {
		t.Fatal("clear did not prompt for confirmation")
	}
	h.clickFront(h.shared("desktop.science.history.clear"))
	h.settleChain()
	if len(v.history) != 0 || v.depth != 0 || v.prompt.Text() != "unsent" || editor.Caret() != 3 || s.client != nil {
		t.Fatal("clearing history discarded the draft, changed its caret or ran a command")
	}
}

func TestScienceHistoryDraftArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	t.Cleanup(func() { a.closeScience(p) })
	v.remember("print(11)")
	v.prompt.SetText("unfinished <- ")
	v.recall(1)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "print(42)", Complete: true})
	h.settleChain()
	if s.client == nil || s.client.ArkDirectory() == "" || v.prompt.Text() != "print(11)" || v.depth != 2 {
		t.Fatal("external execution changed the active recall")
	}
	if !a.addScienceRSession(p, "") || !a.switchScienceRSession(p, 0) {
		t.Fatal("could not restore the original console")
	}
	v.recall(0)
	if v.prompt.Text() != "unfinished <- " {
		t.Fatal("switching sessions lost the draft after external execution")
	}
	v.recall(1)
	a.submitSciencePrompt(p)
	h.settleChain()
	if s.client == nil || v.depth != 0 || v.prompt.Text() != "" || v.draft != "" || len(v.history) != 2 {
		t.Fatal("submitting a recalled console line did not finish history navigation")
	}
}
