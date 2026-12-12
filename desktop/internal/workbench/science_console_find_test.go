package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
)

func TestScienceConsoleFindFromPrompt(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	f := &v.console.find
	f.debounce = -1
	s.console = "[1] 第一项 结果\n[2] 结果二\n"
	v.console.sync(s.console, "")
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	// The draft also contains the query. Only output should be searched.
	const draft = "结果 <- mean(c(1, 2))"
	h.typeText(draft)
	scienceConsoleChord(t, h, primaryModifier(), 'f')
	if !f.open || f.queryID.IsZero() || h.driver.Snapshot().Focused != f.queryID {
		t.Fatal("Primary+F in the R prompt did not focus console find")
	}
	h.typeText("结果")
	h.await("two Chinese output matches", func() bool { return !f.pending && len(f.matches) == 2 })
	const from = len("[1] 第一项 ")
	if f.current != 0 || f.matches[0] != (outputFindMatch{line: 0, from: from, to: from + len("结果")}) {
		t.Fatalf("wrong initial UTF-8 match: current=%d matches=%+v", f.current, f.matches)
	}
	for _, step := range []struct {
		mod  gfx.Modifiers
		want int
	}{{0, 1}, {0, 0}, {gfx.ModifierShift, 1}} {
		if err := h.driver.Key(gfx.KeyEnter, step.mod); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		if f.current != step.want || !f.open || h.driver.Snapshot().Focused != f.queryID {
			t.Fatalf("find navigation moved to %d instead of %d, open=%v", f.current, step.want, f.open)
		}
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if f.open || h.driver.Snapshot().Focused != v.fieldID || v.prompt.Text() != draft || len(v.history) != 0 || s.client != nil {
		t.Fatalf("Escape did not restore the untouched draft: open=%v, field=%q, draft=%q", f.open, h.focusedName(), v.prompt.Text())
	}
}

func TestScienceConsoleFindWhileRAsks(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	out := &s.panels.console
	out.find.debounce = -1
	s.console = "status ready\n"
	h.redraw()
	scienceConsoleChord(t, h, primaryModifier(), 'f')
	h.typeText("sta")
	in := &scienceRInput{request: &datasession.InputRequest{Prompt: "Name?"}, focus: true}
	s.busy, s.live = true, &scienceRExecution{input: in}
	h.app.selectScienceTool(h.app.project, itemScience)
	h.redraw()
	h.typeText("tus")
	h.key(gfx.KeyEnter)
	h.settleChain()
	if in.sending || in.field.Text() != "" || out.find.query.Text() != "status" || h.driver.Snapshot().Focused != out.find.queryID {
		t.Fatal("a prompt intercepted the running search")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if out.find.open || in.id.IsZero() || h.driver.Snapshot().Focused != in.id {
		t.Fatal("closing search did not return focus to R's question")
	}
	h.app.closeScience(h.app.project)
}

func TestScienceConsoleFindLongLine(t *testing.T) {
	for _, wrap := range []bool{false, true} {
		h, s := scienceConsoleHarness(t)
		out := &s.panels.console
		out.find.debounce = -1
		out.wrap = wrap
		head := strings.Repeat("中文 e\u0301\tand a long line ", 300)
		s.console = head + "needle\n"
		h.redraw()
		scienceConsoleChord(t, h, primaryModifier(), 'f')
		h.typeText("needle")
		h.await("match beyond first screen", func() bool { return !out.find.pending && len(out.find.matches) == 1 })
		h.settleChain()
		point, ok := out.view.PointOf(textview.Point{Line: 0, Byte: len(head)})
		var area gfx.Rect
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.Label == h.app.toolTitle(catalog[catalogIndex[itemScience]]) && hit.Bounds.Width > area.Width {
				area = hit.Bounds
			}
		}
		if !ok || point.X < area.X || point.X > area.Right() {
			t.Fatalf("match outside viewport wrap=%v point=%+v visible=%v output=%+v reveal=%d/%d", wrap, point, ok, area, out.find.reveal, out.findOrigin.reveal)
		}
		h.key(gfx.KeyEscape)
		h.settleChain()
		first, ok := out.view.PointOf(textview.Point{Line: 0})
		if !wrap && (!ok || first.X < 0) {
			t.Fatalf("failed to restore horizontal position: %+v", first)
		}
	}
}

func TestScienceConsoleFindScroll(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	out := &s.panels.console
	out.find.debounce = -1
	s.console = "needle in the first row\n" + strings.Repeat("ordinary output\n", 200)
	out.view.ScrollToEnd()
	h.redraw()
	h.settleChain()
	for _, follow := range []bool{true, false} {
		if !follow {
			out.view.ScrollTo(100)
			h.redraw()
			h.settleChain()
		}
		top, end := out.view.Visible()
		if top < 1 || follow && end != len(out.lines) {
			t.Fatalf("invalid initial viewport %d..%d", top, end)
		}
		h.clickLabeled(h.shared("desktop.science.panels.input"))
		scienceConsoleChord(t, h, primaryModifier(), 'f')
		h.typeText("needle")
		h.await("the first row to be revealed", func() bool {
			first, _ := out.view.Visible()
			return len(out.find.matches) == 1 && !out.find.pending && first == 0
		})
		h.key(gfx.KeyEscape)
		h.settleChain()
		if first, last := out.view.Visible(); first != top || last != end {
			t.Fatalf("restored viewport %d..%d, expected %d..%d, follow=%v", first, last, top, end, follow)
		}
		s.console += "more output\n"
		h.redraw()
		h.settleChain()
		if first, last := out.view.Visible(); follow && last != len(out.lines) || !follow && first != top {
			t.Fatalf("append changed follow mode: %d..%d, follow=%v", first, last, follow)
		}
	}
}

func TestScienceConsoleFindExpandedOutput(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	p.scienceLayout.expanded = itemScience
	out := &s.panels.console
	f := &out.find
	f.debounce = -1
	setOutput := func(value string) {
		t.Helper()
		s.console = value
		out.sync(s.console, "")
		h.redraw()
	}
	setOutput("[1] Iris first\n[2] iris second\n")
	point := func(at int) gfx.Point {
		t.Helper()
		pt, ok := out.view.PointOf(textview.Point{Line: 0, Byte: at})
		if !ok {
			t.Fatal("first output line is not visible in the expanded console")
		}
		return pt
	}
	h.drag(point(len("[1] ")), point(len("[1] Iris")))
	h.settleChain()
	if out.view.Text() != "Iris" {
		t.Fatalf("unexpected console selection %q", out.view.Text())
	}
	scienceConsoleChord(t, h, primaryModifier(), 'f')
	h.await("selected text in console find", func() bool {
		return f.open && f.query.Text() == "Iris" && !f.pending && len(f.matches) == 2
	})
	if p.scienceLayout.expanded != itemScience {
		t.Fatal("opening find collapsed the maximized R console")
	}
	h.clickNamed(h.shared("native.searchOptions"))
	h.settleChain()
	h.click(center(h.popupHit(h.shared("desktop.editorFind.case"))))
	h.settleChain()
	h.await("case-sensitive output match", func() bool {
		return f.matchCase && !f.pending && len(f.matches) == 1 && f.matches[0].line == 0
	})
	h.click(center(h.hitLabeled(h.shared("desktop.runFind.field"))))
	h.settleChain()
	setOutput(s.console + "[3] Iris appended\n")
	h.await("appended output match", func() bool {
		return !f.pending && len(f.matches) == 2 && f.matches[1].line == 2
	})

	h.clickLabeled(h.shared("desktop.science.panels.input"))
	scienceConsoleChord(t, h, gfx.ModifierControl, 'l')
	if s.console != "" || len(f.matches) != 0 || f.pending || !f.open || f.query.Text() != "Iris" {
		t.Fatalf("clear left %d matches or lost the active search: open=%v query=%q", len(f.matches), f.open, f.query.Text())
	}
	setOutput("Iris again\n")
	h.await("first result after clearing", func() bool {
		return !f.pending && len(f.matches) == 1 && f.matches[0] == (outputFindMatch{line: 0, from: 0, to: len("Iris")})
	})
}
