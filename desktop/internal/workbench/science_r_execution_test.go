package workbench

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const rScoreFunction = "score <- function(x) {\n  y <- mean(x)\n  round(y, 2)\n}"
const rScoreSetup = rScoreFunction + "\nvalues <- c(20, 22); scale <- 2"
const rScoreCell = "answer <- values |>\n  score()\nprint(answer * scale)"
const rScoreScript = "# %% Setup\n" + rScoreSetup + "\n# + Report\n" + rScoreCell + "\n# %% Empty\n# %% End\nstop('later')\n"

func TestScienceRExecutionRanges(t *testing.T) {
	text := strings.Repeat("# ignored\n", 3600) + rScoreScript
	for _, at := range []string{"mean", ";", "scale <-", "Report", "score()", "Empty", "End"} {
		caret := strings.Index(text, at)
		got := scienceRTargets(context.Background(), rope.FromString(text), caret, caret)
		if want := rcode.Analyze(text, caret); got != want {
			t.Fatalf("rope leaves changed the ranges at %s: got %+v, want %+v", at, got, want)
		}
	}
	selected := scienceRTargets(context.Background(), rope.FromString("a <- 1; b <- ("), 6, 0)
	if !selected.Expression.Ready() || selected.Expression.Next != -1 || selected.File.Ready() {
		t.Fatalf("reversed selection should isolate the complete statement: %+v", selected)
	}
}

func TestScienceRExecutionGuards(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	const source = "# %% First\nx <- 1\n# %% Next\nprint(x)\n# %% Broken\nmean("
	p, d := openSyncDocumentText(t, h, a.project.root, "cells.R", source)
	a.applyProjectTrust(p, false)
	move := func(part string) {
		at := strings.Index(source, part)
		d.view.SetSelection(at, at)
	}
	move("print")
	old := desktopMenuCommand(t, a, "science.runCellAndAdvance")
	if !old.runnable() || old.shortcut == "" || !desktopMenuCommand(t, a, "science.runCellsAbove").runnable() {
		t.Fatal("complete second cell must support both execution actions")
	}
	move("mean")
	a.runCommand(old, surfaceMenu)
	a.runScience(p, d, false)
	a.runSciencePart(p, d, scienceRunNext)
	if p.trust.asking || len(a.prompts.queue) != 0 || p.science.client != nil || desktopMenuCommand(t, a, "science.runCell").runnable() {
		t.Fatal("an incomplete expression or stale cell action requested trust")
	}
	move("print")
	a.runSciencePart(p, d, scienceRunCell)
	if !p.trust.asking || len(a.prompts.queue) != 1 {
		t.Fatal("a runnable cell bypassed project trust")
	}
	a.answerPrompt(nil)
	if p.trust.allowed() || p.science.client != nil {
		t.Fatal("denying a cell started a session")
	}
	if err := d.view.ApplyEdits([]editorview.TextEdit{{Range: editorview.Range{Start: 0, End: 0}, Text: "# new\n"}}); err != nil {
		t.Fatal(err)
	}
	move("print")
	a.runCommand(old, surfaceMenu)
	if len(a.prompts.queue) != 0 {
		t.Fatal("old cell action survived a document revision")
	}
	_, ordinary := openSyncDocumentText(t, h, p.root, "other.txt", source)
	h.redraw()
	if _, ok := h.findPageHit(h.shared("desktop.science.rExecution.runCell")); ok || ordinary.rRun != nil {
		t.Fatal("a non-R file acquired a script toolbar")
	}
}

func TestScienceRExecutionSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a real R script through editor controls")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "score.R", rScoreScript)
	t.Cleanup(func() { a.closeScience(p) })
	s := &p.science
	move := func(part string) {
		t.Helper()
		at := strings.Index(rScoreScript, part)
		d.view.SetSelection(at, at)
		h.redraw()
		if !d.view.Owns(h.driver.Snapshot().Focused) {
			rect, ok := d.view.CaretRect()
			if !ok {
				t.Fatalf("missing editor caret at %q", part)
			}
			h.click(center(rect))
			d.view.SetSelection(at, at)
			h.redraw()
		}
		if !d.view.Owns(h.driver.Snapshot().Focused) {
			t.Fatalf("editor did not receive focus at %q", part)
		}
	}
	enter := func(mods gfx.Modifiers) {
		t.Helper()
		if err := h.driver.Key(gfx.KeyEnter, mods); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
	}
	check := func(code, next string) {
		t.Helper()
		history := s.panels.history
		if s.busy || len(history) == 0 || history[len(history)-1] != code {
			t.Fatalf("expected %q, history %q, console %q", code, history, s.console)
		}
		if at, _ := d.view.Selection(); next != "" && !strings.HasPrefix(rScoreScript[at:], next) {
			t.Fatalf("caret at %d, want %q", at, next)
		}
	}
	move("mean")
	enter(ui.Primary)
	check(rScoreFunction, "values")
	enter(ui.Primary)
	check("values <- c(20, 22)", "scale")
	move("score()")
	h.clickNamed(h.shared("desktop.science.rExecution.runAbove"))
	check(rScoreSetup, "score()")
	h.clickNamed(h.shared("desktop.science.rExecution.runCell"))
	check(rScoreCell, "score()")
	if !strings.Contains(s.console, "[1] 42") {
		t.Fatalf("cell did not use the setup objects: %s", s.console)
	}
	if !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatal("the run-cell button retained keyboard focus instead of returning it to the editor")
	}
	enter(ui.Shift)
	check(rScoreCell, "# %% Empty")
	before, count := s.console, len(s.panels.history)
	enter(ui.Shift)
	at, _ := d.view.Selection()
	if before != s.console || count != len(s.panels.history) || strings.Contains(s.console, "later") ||
		documentText(d) != rScoreScript || at != strings.Index(rScoreScript, "# %% Empty") {
		t.Fatal("running an empty cell executed its neighbour or changed the document")
	}
}
