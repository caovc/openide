package workbench

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

func scienceConsoleHelpDraft(t *testing.T, h *harness, s *scienceState) func() {
	t.Helper()
	const prefix = "无效 <- stop('do not run')\n中文结果 <- stats::med"
	const draft = prefix + "ian(x, na.rm = TRUE)"
	editor := s.panels.editor
	s.panels.prompt.SetText(draft)
	caret := utf8.RuneCountInString(prefix)
	editor.MoveTo(caret, false)
	h.redraw()
	history, console := len(s.panels.history), s.console
	return func() {
		t.Helper()
		if s.panels.prompt.Text() != draft || editor.Caret() != caret || len(s.panels.history) != history || s.console != console {
			t.Fatalf("help modified console: caret=%d, history=%d, console=%q", editor.Caret(), len(s.panels.history), s.console)
		}
	}
}

func TestScienceConsoleHelpGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	p.trust.codeAllowed.Store(false)
	unchanged := scienceConsoleHelpDraft(t, h, s)
	v := &s.panels
	event := gfx.KeyEvent{Key: gfx.KeyF1, Target: v.fieldID}
	check := func(what string) {
		t.Helper()
		if a.scienceRShortcut(event) || p.trust.asking || s.client != nil || v.topic != "" {
			t.Fatalf("%s caused a help lookup", what)
		}
		unchanged()
	}
	event.Release = true
	check("release")
	event.Release = false
	event.Modifiers = gfx.ModifierControl
	check("modified F1")
	event.Modifiers = 0
	v.editor.SetMarkedText("编", text.Range{})
	marked := v.editor.String()
	if !v.editor.CompositionActive() || a.scienceRShortcut(event) || p.trust.asking || s.client != nil ||
		v.topic != "" || !v.editor.CompositionActive() || v.editor.String() != marked {
		t.Fatal("F1 interrupted the console input method or queried an unfinished topic")
	}
	v.editor.CancelComposition()
	unchanged()
	v.search.open = true
	check("history")
	v.search.open = false
	v.console.find.open = true
	check("output search")
	v.console.find.open = false
	s.live = &scienceRExecution{input: &scienceRInput{}}
	check("input prompt")
	s.live = nil
	s.provider = &integrations.SAS
	check("SAS")
	s.provider = &integrations.R
	s.busy = true
	h.key(gfx.KeyF1)
	h.settle()
	if p.trust.asking || v.topic != "" || s.client != nil {
		t.Fatal("busy session tried to open a new help request")
	}
	unchanged()
	s.busy = false
	canceled, signature := false, false
	v.suggestions.ark = &scienceConsoleArk{cancel: func() { canceled = true }}
	v.suggestions.signature.pending = &scienceConsoleArk{cancel: func() { signature = true }}
	if !a.scienceRShortcut(event) || !canceled || !signature || v.suggestions.ark != nil || v.suggestions.signature.pending != nil {
		t.Fatal("lookup failed to detach the console completion and signature")
	}
	if !p.trust.asking || s.client != nil || v.topic != "stats::median" || !a.chrome.isOpen(catalogIndex[itemScienceHelp]) {
		t.Fatalf("trust boundary: asking=%t topic=%q", p.trust.asking, v.topic)
	}
	unchanged()
}

func TestScienceConsoleHelpArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("requires packaged Ark and R")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 1:3"})
	h.settleChain()
	client := s.client
	if client == nil {
		t.Fatal("no active R session")
	}
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	unchanged := scienceConsoleHelpDraft(t, h, s)
	h.key(gfx.KeyF1)
	page := scienceHelpBrowserPage(t, h, "topic", "stats", "median")
	if client != s.client || !strings.Contains(page.text, "median") {
		t.Fatal("lookup did not use the current R session")
	}
	unchanged()
}
