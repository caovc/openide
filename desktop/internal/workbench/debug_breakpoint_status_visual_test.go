//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestVisualScienceDebugBreakpoints(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "score.R", `score <- function(x) {

  total <- sum(
    x,
    1
  )
  round(total)
}
score(8)
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	// The live LSP owns a tracked task. Pump the real window and wait for
	// each action instead of waiting for all background tasks to return.
	click := func(key string) {
		t.Helper()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		at := center(h.pageHit(h.shared(key)).Bounds)
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
	}
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	wait("R document synchronization", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	requested := []int64{2, 4, 6, 7, 8}
	a.post(func(a *App) {
		for _, line := range requested {
			a.toggleBreakpointAt(p, doc.path, line)
		}
		a.setBreakpointEnabled(p, doc.path, 7, false)
	})
	wait("the requested marks to appear", func() bool { return len(doc.debugGutter.shown) == len(requested) })
	if marks := doc.debugGutter.shown; marks[0].Status != editorview.BreakpointPending || !marks[3].Disabled {
		t.Fatalf("before launch expected pending R breakpoints: %+v", marks)
	}
	capture("openide-r-breakpoints-pending.png")
	click("desktop.science.debug")
	wait("Ark to stop on the multiline expression", func() bool {
		return d.state == "paused" && doc.debugGutter.execution == 2 && len(doc.debugGutter.shown) == len(requested)
	})
	click("native.viewBreakpoints")
	moved := func(line string) string {
		return i18n.SharedFormat(a.language(), "desktop.debug.breakpoint.moved", map[string]string{"line": line})
	}
	wait("the executable line and Ark's closing brace refusal", func() bool {
		return h.shows(moved("3")) && h.shows("closing") && h.shows(h.shared("native.disabled.variant2"))
	})
	for i, mark := range doc.debugGutter.shown {
		want := editorview.BreakpointSet
		if requested[i] == 8 {
			want = editorview.BreakpointRejected
		}
		if mark.Line != int(requested[i]-1) || mark.Disabled != (requested[i] == 7) || mark.Status != want {
			t.Fatalf("wrong gutter mark for requested breakpoint %d: %+v", i, mark)
		}
	}
	capture("openide-r-breakpoints.png")
	click("ui.done")
	wait("the breakpoint dialog to close", func() bool { return !p.panels.breakpointsOpen })
	hover := func(line int, text string) {
		t.Helper()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.ID != doc.hit {
				continue
			}
			y := doc.view.LineTop(line-1) + doc.view.LineHeight()/2
			if err := h.driver.Move(hit.Bounds.X+16, y); err != nil {
				t.Fatal(err)
			}
			if err := h.driver.Pump(); err != nil {
				t.Fatal(err)
			}
			wait("the R breakpoint tooltip "+text, func() bool {
				return doc.actionPanel.hoveringBreakpoint() && doc.actionPanel.hoverLine == line-1 && visibleDebugBreakpointStatus(h, text)
			})
			return
		}
		t.Fatal("missing R editor")
	}
	hover(2, moved("3"))
	hover(8, d.activeSession().bindings.reports[doc.path][8].Message)
	capture("openide-r-breakpoint-hover-refused.png")
	// This moves each requested line by one. The stopped frame still
	// describes the unedited file and cannot be highlighted in this one.
	a.post(func(a *App) {
		if !doc.view.ApplyEdit(editorview.Edit{Text: "# shifted\n"}, true) {
			t.Error("the edit was refused")
		}
	})
	edited := h.shared("desktop.debug.breakpoint.changed")
	wait("the stale location to disappear", func() bool {
		return doc.dirty() && doc.debugGutter.execution < 0 && h.shows(edited)
	})
	hover(3, edited)
	click("native.viewBreakpoints")
	wait("edited breakpoints", func() bool { return p.panels.breakpointsOpen && !h.shows(moved("3")) })
	if len(doc.debugGutter.shown) != len(requested) {
		t.Fatalf("editing dropped breakpoints: %+v", doc.debugGutter.shown)
	}
	for i, mark := range doc.debugGutter.shown {
		if mark.Line != int(requested[i]) || mark.Disabled != (requested[i] == 7) || !mark.Disabled && mark.Status != editorview.BreakpointPending {
			t.Fatalf("a relocated mark kept an old binding: %+v", mark)
		}
	}
	capture("openide-r-breakpoints-edited.png")
	click("ui.done")
	wait("the breakpoint dialog to close", func() bool { return !p.panels.breakpointsOpen })
	a.rerunDebug(p)
	wait("the saved script to stop on the new line", func() bool {
		return !doc.dirty() && d.state == "paused" && doc.debugGutter.execution == 3
	})
	hover(3, moved("4"))
	click("native.viewBreakpoints")
	wait("new bindings", func() bool { return h.shows(moved("4")) && h.shows("closing") && !h.shows(edited) })
	capture("openide-r-breakpoints-reloaded.png")
	click("ui.done")
	a.stopDebugByUser(p)
}
