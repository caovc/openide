//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// Ark can stop in code sourced from a project file or from a temporary
// file. Follow the user's caller in the latter case and keep the actual
// throwing frame available for inspection.
func TestVisualScienceDebugRConditionFrames(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	inside := filepath.Join(p.root, "inside.R")
	if err := os.WriteFile(inside, []byte(`project_step <- function() {
  marker <- 13
  warning("inside warning")
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	doc := openAgentContextFile(t, h, "caller.R", `caller <- function() {
  marker <- 7
  source("inside.R", local = TRUE, keep.source = TRUE)
  project_step()
  ext <- tempfile(fileext = ".R")
  writeLines(c("external_step <- function() {", "  marker <- 77", "  stop('outside error')", "}"), ext)
  source(ext, local = TRUE, keep.source = TRUE)
  external_step()
}
caller()
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R editor", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	a.toggleBreakpointAt(p, doc.path, 2)
	// Use the editor menu's Current File action, with the language
	// server still attached to the visible R document.
	at := center(h.topHit(doc.hit))
	if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	label := i18n.SharedFormat(a.language(), "desktop.contextMenu.debugFile", map[string]string{"name": doc.name})
	choice := center(h.popupHit(label))
	if err := h.driver.Click(choice.X, choice.Y); err != nil {
		t.Fatal(err)
	}
	stopped := func() bool { return d.state == "paused" && debugExecutionLine(d, doc.path) == 1 }
	wait("the initial R breakpoint", stopped)
	first := d.activeSession()
	a.setDebugException(p, "warning", true)
	a.setDebugException(p, "error", true)
	a.rerunDebug(p)
	wait("the configured session", func() bool { return d.activeSession() != first && stopped() })
	a.continueDebug(p)
	wait("the warning in the project helper", func() bool {
		return d.showingException() && d.exceptionStop.Description == "inside warning" && debugExecutionLine(d, inside) == 2
	})
	d.watch.input = "marker"
	a.addDebugWatch(p)
	watched := func(value string) bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == value }
	hasMarker := func(value string) bool {
		for _, node := range d.vars.flatten() {
			if node.name == "marker" && node.value == value {
				return watched(value)
			}
		}
		return false
	}
	wait("the helper's marker", func() bool { return hasMarker("13") })
	// The selected frame should reveal the helper without a click even
	// though the file had no tab or breakpoint when the session began.
	wait("the helper's execution line", func() bool {
		helper := p.docs.byPath(inside)
		if helper == nil || a.selectedEditorDocument() != helper || helper.debugGutter.execution != 2 {
			return false
		}
		line, _ := helper.view.Caret()
		return line == 2
	})
	helper := p.docs.byPath(inside)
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
	capture("openide-r-helper-source.png")
	clickFrame := func(path string, line int, marker string) {
		t.Helper()
		for i, frame := range d.frames {
			if frame.SourcePath != path || frame.Line != int64(line) {
				continue
			}
			at := center(h.pageHit(frame.Name).Bounds)
			if err := h.driver.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			wait("the clicked frame's source, locals and watch", func() bool {
				target := p.docs.byPath(path)
				if target == nil {
					return false
				}
				row, col := target.view.Caret()
				return d.vars.frame == i && a.selectedEditorDocument() == target && target.debugGutter.execution == row &&
					row == line-1 && col == int(max(1, frame.Column)-1) && hasMarker(marker)
			})
			return
		}
		t.Fatalf("missing frame for %s:%d", filepath.Base(path), line)
	}
	clickFrame(doc.path, 4, "7")
	a.closeDocument(p, helper.id)
	wait("the unmodified helper to close", func() bool { return p.docs.byPath(inside) == nil })
	clickFrame(inside, 3, "13")
	if p.docs.byPath(inside) == helper {
		t.Fatal("the unchanged helper did not reopen")
	}
	helper = p.docs.byPath(inside)
	a.post(func(a *App) {
		if !helper.view.ApplyEdit(editorview.Edit{Text: "# shifted\n"}, true) {
			t.Error("helper edit refused")
		}
	})
	wait("the obsolete helper location to disappear", func() bool {
		return helper.dirty() && helper.debugGutter.execution < 0 && h.showsFitted(h.shared("desktop.debug.breakpoint.changed"))
	})
	if !watched("13") || d.activeSession().sourceEdited(doc) {
		t.Fatal("editing a helper changed the running frame or invalidated its caller")
	}
	capture("openide-r-helper-edited.png")
	a.continueDebug(p)
	wait("the project caller of the external error", func() bool {
		return d.showingException() && d.exceptionStop.Description == "outside error" &&
			a.selectedEditorDocument() == doc && doc.debugGutter.execution == 7 && watched("7")
	})
	external := -1
	for i, f := range d.frames {
		if strings.Contains(f.Name, "external_step") {
			external = i
			break
		}
	}
	if external < 0 {
		t.Fatal("lost the frame that raised the error")
	}
	a.selectDebugFrame(p, external)
	wait("the external frame's own marker", func() bool { return watched("77") })
	a.continueDebug(p)
	wait("the failed script to exit", func() bool { return d.activeSession() == nil })
	if d.exceptionStop != nil || !watched("") {
		t.Fatal("the finished session retained a condition or a value")
	}
}
