package workbench

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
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

func TestScienceRExecutionPress(t *testing.T) {
	for _, part := range []string{"runExpression", "runCell"} {
		t.Run(part, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			if err := h.driver.Resize(1440, 900); err != nil {
				t.Fatal(err)
			}
			a := h.app
			const source = "# %% A\nx <- 1\n# %% B\ny <- 2\n# %% C\nz <- 3\n"
			p, d := openSyncDocumentText(t, h, a.project.root, "press.R", source)
			a.applyProjectTrust(p, false)
			label := h.shared("desktop.science.rExecution." + part)
			move := func(text string, delta int) gfx.Hit {
				t.Helper()
				offset := strings.Index(source, text) + delta
				d.view.SetSelection(offset, offset)
				h.redraw()
				h.settle()
				row := h.pageHit(label)
				if row.Disabled || row.ID.IsZero() {
					t.Fatalf("unavailable action %q", part)
				}
				return row
			}
			origin := move("x <-", 0)
			if same := move("x <-", 2); same.ID != origin.ID || same.Hint != origin.Hint {
				t.Fatal("moving within an expression reset the action or its tooltip")
			}
			hold := func(row gfx.Hit, change func()) {
				t.Helper()
				at := center(row.Bounds)
				if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				change()
				h.redraw()
				h.settle()
				if h.pageHit(label).ID == row.ID {
					t.Fatal("a new source or session reused the held control")
				}
				if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				h.settleChain()
				if p.trust.asking || p.science.busy || len(a.prompts.queue) != 0 {
					t.Fatal("ran replacement code")
				}
			}
			hold(origin, func() {
				move("y <-", 0)
				move("z <-", 0)
			})
			hold(h.pageHit(label), func() {
				p.science.rGeneration++
				h.redraw()
				h.settle()
				p.science.rGeneration++
			})
			client := datasession.NewWithArk(p.ctx, p.root, "", nil)
			t.Cleanup(client.Close)
			p.science.client = client
			h.redraw()
			h.settle()
			hold(h.pageHit(label), func() { p.science.client = nil })
			h.click(center(h.pageHit(label).Bounds))
			if !p.trust.asking {
				t.Fatal("fresh execution did not reach trust")
			}
		})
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
