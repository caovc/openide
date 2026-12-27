//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRWatchEditDraft(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	a.sendScience(p, datasession.Request{Op: "execute", Code: "x <- 91"})
	wait("the ordinary R session", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "edit.R", `calls <- 0L
touch <- function(x) {
  calls <<- calls + 1L
  x + calls
}
inner <- function(x) {
  force(x)
  browser()
}
outer <- function(x) {
  inner(x - 1)
}
outer(3)
cat("calls=", calls, "!", sep = "")
`)
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start the debugger")
	}
	wait("the nested call", func() bool {
		return d.state == "paused" && len(d.frames) > 1 && strings.Contains(d.frames[1].Name, "outer") && d.hasLocalFrame()
	})
	w := &d.watch
	const committed = "x + 0"
	w.input = committed
	a.addDebugWatch(p)
	visible := func(name string) bool { _, ok := h.findPageHit(name); return ok }
	wait("the committed watch", func() bool { return len(w.entries) == 1 && w.entries[0].value == "2" && visible(committed) })
	at := center(h.pageHit(committed).Bounds)
	if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	edit := h.shared("native.editWatch")
	wait("the Edit Watch menu action", func() bool { return h.showsControl(edit) })
	clickPausedDebugControl(t, h, edit)
	focusEditor := func() {
		t.Helper()
		name := h.shared("native.editWatch")
		wait("the watch editor", func() bool { return w.editOpen && visible(name) })
		clickPausedDebugControl(t, h, name)
		wait("keyboard focus in the watch editor", func() bool { field, ok := h.findPageHit(name); return ok && h.driver.Snapshot().Focused == field.ID })
	}
	t.Cleanup(func() {
		if t.Failed() {
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-watch-edit-failure.png")); err != nil {
					t.Logf("screenshot unavailable: %v", err)
				}
			}
			t.Logf("watch editor open=%t requested=%t active=%t draft=%q watch=%+v frame=%d", w.editOpen, w.editFocus, w.editFocused, w.edit.Text(), w.entries, d.vars.frame)
		}
	})
	focusEditor()
	w.edit.SetText("")
	h.typeText("touch(x)")
	wait("the unsent edit", func() bool { return w.edit.Text() == "touch(x)" })
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	wait("the separate evaluation field", func() bool { return h.driver.Snapshot().Focused == w.fieldID })
	if !w.editOpen || w.entries[0].expression != committed || w.entries[0].value != "2" {
		t.Fatal("changing fields submitted the watch edit")
	}
	s.panels.prompt.SetText("print(x)")
	w.input = "unsent"
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	show := h.shared("desktop.science.debug.showPaused")
	wait("the paused script shortcut", func() bool { return visible(show) })
	clickPausedDebugControl(t, h, show)
	wait("the unsubmitted watch", func() bool { return visible(h.shared("native.editWatch")) && w.editOpen && w.edit.Text() == "touch(x)" })
	clickPausedDebugControl(t, h, p.panels.frames.Label(1))
	resume := h.shared("desktop.science.debug.resumeWatchEdit")
	wait("the caller's original watch", func() bool { return d.vars.frame == 1 && !w.editOpen && w.entries[0].value == "3" && visible(resume) })
	if w.entries[0].expression != committed || w.input != "unsent" || s.panels.prompt.Text() != "print(x)" {
		t.Fatal("the view change mixed or submitted drafts")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-watch-draft.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, resume)
	focusEditor()
	if w.edit.Text() != "touch(x)" {
		t.Fatal("the draft disappeared")
	}
	h.key(gfx.KeyEnter)
	wait("the edited watch", func() bool { return !w.editOpen && w.entries[0].expression == "touch(x)" && w.entries[0].value == "4" })
	a.continueDebug(p)
	wait("the completed script", func() bool { return d.activeSession() == nil })
	if s.client != client || !strings.Contains(strings.Join(d.output, ""), "calls=1!") {
		t.Fatal("the draft ran more than once or replaced the console")
	}
}
