package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

func TestScienceHelpExampleDraft(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	v := &s.panels
	doc := scienceHelpTopicSample()
	page := &scienceHelpPage{document: doc}
	page.topicState.prepare(doc)
	s.showHelpPage(page)
	const draft = "拟合 <- '不执行'\n"
	v.prompt.SetText(draft)
	e := v.prompt.GetEditor()
	e.MoveTo(1, false)
	e.MoveTo(4, true)
	v.history = []string{"stop('not the draft')"}
	v.recall(1)
	example, ok := a.helpExampleTarget(p, 4)
	if !ok {
		t.Fatal("example unavailable in an idle R project")
	}
	if _, ok := a.helpExampleTarget(p, 0); ok {
		t.Fatal("non-example sections are not executable samples")
	}
	s.busy = true
	a.appendHelpExample(p, example)
	s.busy = false
	s.rGeneration++
	a.appendHelpExample(p, example)
	if v.depth != 1 || v.prompt.Text() != v.history[0] {
		t.Fatal("a busy or replaced session modified a historical entry")
	}
	example, _ = a.helpExampleTarget(p, 4)
	s.showHelpPage(&scienceHelpPage{document: doc})
	a.appendHelpExample(p, example)
	if v.depth != 1 || v.prompt.Text() != v.history[0] {
		t.Fatal("a different document consumed the held press")
	}
	s.showHelpPage(page)
	a.appendHelpExample(p, example)
	want := draft + "\n" + strings.TrimRight(doc.Sections[4].Text, "\r\n")
	if v.prompt.Text() != want || v.depth != 0 || !v.focusConsole || s.busy || len(v.history) != 1 {
		t.Fatalf("draft=%q history=%q", v.prompt.Text(), v.history)
	}
	if !e.Undo() || v.prompt.Text() != draft {
		t.Fatal("one Undo must restore the entire original draft")
	}
	e.MoveTo(2, false)
	e.MoveTo(5, true)
	a.appendHelpExample(p, example)
	if v.prompt.Text() != want || !e.Undo() || v.prompt.Text() != draft {
		t.Fatal("appending overwrote the draft selection")
	}
}

func TestScienceHelpExampleRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires a real R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.layout.right, a.layout.rightLower = 355, 415
	scienceHelpBrowserConsole(t, h, "?stats::median")
	page := scienceHelpBrowserPage(t, h, "topic", "stats", "median")
	v := &s.panels
	const draft = "结果 <- '保留'"
	v.prompt.SetText(draft)
	client, history, output := s.client, slices.Clone(v.history), s.console
	found := false
	for index, row := range page.topicState.rows {
		if row.kind != helpTopicSection || page.document.Sections[row.index].Kind != "examples" {
			continue
		}
		page.topicState.list.ScrollTo(index, ui.ListStart)
		h.redraw()
		h.settleChain()
		h.clickLabeled(h.shared("desktop.science.helpTopic.appendExample"))
		h.settleChain()
		body := strings.TrimRight(page.document.Sections[row.index].Text, "\r\n")
		if body == "" || v.prompt.Text() != draft+"\n\n"+body || !a.chrome.isOpen(catalogIndex[itemScience]) {
			t.Fatalf("unavailable example or wrong draft: %q", v.prompt.Text())
		}
		if s.client != client || s.busy || s.console != output || !slices.Equal(history, v.history) || v.docs.scienceHelpPage != page {
			t.Fatal("an edit executed code or changed the help document")
		}
		found = true
		break
	}
	if !found {
		t.Fatal("stats::median examples missing")
	}
}

func TestScienceHelpProtectExample(t *testing.T) {
	const raw = "  ## Not run: \r\n# Old comment\n.Last <- function() {\n  stop('示例')\n}\nquit('yes')\n## End(Not run) \n## Not run: install.packages('demo')\nmean(1:4)"
	const want = "  ## Not run: \r\n# Old comment\n# .Last <- function() {\n#   stop('示例')\n# }\n# quit('yes')\n## End(Not run) \n## Not run: install.packages('demo')\nmean(1:4)"
	if code := helpDraftExample(raw); code != want || helpDraftExample(code) != want {
		t.Fatalf("protected example: %q", code)
	}
	if got := helpDraftExample("## Not run:\nstop()\n\nquit()"); got != "## Not run:\n# stop()\n\n# quit()" {
		t.Fatalf("unterminated example: %q", got)
	}
}
