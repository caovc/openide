package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceConsoleContinuation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	h.typeText("mean(c(1,")
	h.key(gfx.KeyEnter)
	h.settleChain()
	if v.prompt.Text() != "mean(c(1,\n  " || len(v.history) != 0 || s.client != nil {
		t.Fatalf("Return sent or changed a partial draft %q", v.prompt.Text())
	}
	input := h.hitLabeled(h.shared("desktop.science.panels.input"))
	hasPlus := false
	for _, label := range h.driver.Snapshot().Texts {
		if label.Value == "+" && label.Bounds.X < input.X && label.Bounds.Y > input.Y && label.Bounds.Y < input.Y+input.Height {
			hasPlus = true
		}
	}
	if !hasPlus {
		t.Fatal("missing continuation marker outside the textarea")
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if v.prompt.Text() != "mean(c(1," {
		t.Fatalf("undo split continuation from its indentation %q", v.prompt.Text())
	}

	// The title bar also has a Run action. Click the one next to the prompt.
	for _, hit := range h.driver.Snapshot().Hits {
		if !hit.IsLabel && hit.Label == h.shared("workbench.run") && hit.Bounds.X >= input.X+input.Width-1 &&
			hit.Bounds.Y >= input.Y-1 && hit.Bounds.Y < input.Y+input.Height {
			h.click(center(hit.Bounds))
			break
		}
	}
	h.settleChain()
	if v.prompt.Text() != "mean(c(1,\n  " || s.client != nil || len(v.history) != 0 {
		t.Fatalf("Run failed to continue the draft %q", v.prompt.Text())
	}
	h.typeText("2))")
	if v.prompt.Text() != "mean(c(1,\n  2))" {
		t.Fatalf("Run did not return focus to the continuation %q", v.prompt.Text())
	}
}

func TestScienceConsoleContinuationPasteAndShiftEnter(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	const pasted = "z <- 1\nprint(z)\n"
	h.driver.SetClipboard(pasted)
	scienceConsoleChord(t, h, ui.Primary, 'v')
	if got := v.prompt.Text(); got != pasted || s.client != nil || len(v.history) != 0 {
		t.Fatalf("multiline paste should be an edit only %q", got)
	}
	if err := h.driver.SelectText(6, 6); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Key(gfx.KeyEnter, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if got := v.prompt.Text(); got != "z <- 1\n\nprint(z)\n" || v.editor.Caret() != 7 || s.client != nil {
		t.Fatalf("Shift+Enter should edit at the selection %q, caret %d", got, v.editor.Caret())
	}
	v.prompt.SetText("值 <- if (TRUE) {")
	h.redraw()
	if err := h.driver.Key(gfx.KeyEnter, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if got := v.prompt.Text(); got != "值 <- if (TRUE) {\n  " || s.client != nil {
		t.Fatalf("Shift+Enter lost indentation %q", got)
	}
	h.typeText("mea")
	h.key(gfx.KeyDown)
	if err := h.driver.Key(gfx.KeyEnter, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if got := v.prompt.Text(); !strings.HasSuffix(got, "  mea\n  ") || v.suggestions.open || s.client != nil {
		t.Fatalf("Shift+Enter chose a suggestion or submitted %q", got)
	}
}

func TestScienceConsoleContinuationNativeCommands(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	input := h.app.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
	event := func(e app.TextEvent) {
		t.Helper()
		if _, err := input.OnEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	event(app.TextEvent{Kind: app.TextInsert, Text: "cars |>"})
	event(app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertNewline})
	event(app.TextEvent{Kind: app.TextInsert, Text: "head()"})
	event(app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertLineBreak})
	if got := v.prompt.Text(); got != "cars |>\n  head()\n  " || s.client != nil || len(v.history) != 0 {
		t.Fatalf("native continuation or manual line break %q", got)
	}
	v.prompt.SetText("mean(")
	s.busy = true
	event(app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertNewline})
	s.busy = false
	if v.prompt.Text() != "mean(" {
		t.Fatal("busy Enter changed the draft")
	}
	s.provider = &integrations.SAS
	event(app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertLineBreak})
	if got := v.prompt.Text(); got != "mean(\n" {
		t.Fatalf("R indentation leaked into SAS %q", got)
	}
}

func TestScienceConsoleRecoverError(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	p := h.app.project
	const code = "花 <- 1\n\t花 + )"
	v.remember(code)
	h.typeText("draft <- 42")
	h.app.receiveScience(p, datasession.Request{Op: "execute", Code: code}, datasession.Response{
		Error: "<text>:2:13: unexpected ')'",
	}, nil)
	h.redraw()
	h.settleChain()
	if v.prompt.Text() != "draft <- 42" || v.console.failure == nil {
		t.Fatalf("a reply replaced a newer draft or failed to offer recovery %q", v.prompt.Text())
	}
	h.clickLabeled(h.shared("desktop.science.console.recover"))
	h.settleChain()
	if v.prompt.Text() != code || v.editor.Caret() != utf8.RuneCountInString(code)-1 ||
		s.client != nil || v.console.failure != nil || !slices.Equal(v.history, []string{code}) {
		t.Fatalf("recovery lost source, position or history %q, caret %d", v.prompt.Text(), v.editor.Caret())
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if v.prompt.Text() != "draft <- 42" {
		t.Fatal("recovering the command must be undoable")
	}
	req := datasession.Request{Op: "execute", Code: code}
	s.noteConsoleReply(req, datasession.Response{Error: "object not found"}, nil)
	v.console.clear(&s.console)
	if v.console.failure != nil {
		t.Fatal("clearing the transcript kept the failed command")
	}
	s.noteConsoleReply(req, datasession.Response{Interrupted: true, Error: "interrupted"}, nil)
	if v.console.failure != nil {
		t.Fatal("interrupt offered error recovery")
	}
}

func TestScienceConsoleContinuationRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 to exercise the R parser and execution")
	}
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	t.Cleanup(func() { h.app.closeScience(p) })
	h.typeText("mean(c(1,")
	h.key(gfx.KeyEnter)
	if s.client != nil || len(s.panels.history) != 0 {
		t.Fatal("started R for an incomplete expression")
	}
	h.typeText("3))")
	h.key(gfx.KeyEnter)
	h.await("mean result", func() bool { return !s.busy })
	if s.client == nil || !slices.Equal(s.panels.history, []string{"mean(c(1,\n  3))"}) ||
		strings.Count(s.console, "> mean(c(1,") != 1 || strings.Count(s.console, "[1] 2") != 1 {
		t.Fatalf("expected one combined command and one result %q", s.console)
	}
	h.typeText("1 + )")
	h.key(gfx.KeyEnter)
	h.await("R parse diagnostic", func() bool { return !s.busy })
	fail := s.panels.console.failure
	if fail == nil || fail.line != 1 || fail.column != 5 {
		t.Fatalf("missing parser location %q", s.console)
	}
	h.clickLabeled(h.shared("desktop.science.console.recover"))
	h.settleChain()
	if s.panels.prompt.Text() != "1 + )" || s.panels.editor.Caret() != 4 || s.busy {
		t.Fatal("failed to retrieve the command at the syntax error")
	}
	h.key(gfx.KeyDelete)
	h.typeText("6")
	h.key(gfx.KeyEnter)
	h.await("corrected R command", func() bool { return !s.busy })
	if !strings.Contains(s.console, "[1] 7") || s.panels.console.failure != nil {
		t.Fatalf("corrected command did not execute %q", s.console)
	}
}
