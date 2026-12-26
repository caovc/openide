//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRReturnToSource(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	d := &p.debug
	a.ensureScienceLayout(p)
	note := openAgentContextFile(t, h, "inspect.R", "other <- 0\n")
	doc := openAgentContextFile(t, h, "model.R", `inner <- function() {
  marker <- 7L
  browser()
  marker
}
outer <- function() {
  marker <- 99L
  inner()
}
outer()
`)
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("both scripts in Ark", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened && note.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("the R script did not start")
	}
	wait("the inner frame", func() bool {
		return d.hasLocalFrame() && d.vars.source == nil && len(d.frames) > 1 && strings.Contains(d.frames[0].Name, "inner")
	})
	caller := -1
	for i, frame := range d.frames {
		if strings.Contains(frame.Name, "outer") && frame.SourcePath == doc.path {
			caller = i
			break
		}
	}
	if caller < 1 {
		t.Fatalf("missing caller in %+v", d.frames)
	}
	a.selectDebugFrame(p, caller)
	wait("the selected caller", func() bool {
		return d.hasLocalFrame() && d.vars.frame == caller && a.debugRReturnToSource(p) != nil
	})
	d.watch.input = "marker"
	a.addDebugWatch(p)
	wait("the caller's marker", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "99L" })
	d.watch.input = "unsent"
	selection := d.vars.selection
	a.selectDocument(p, note.id)
	a.invalidator.Invalidate()
	wait("the other editor", func() bool {
		return a.focusedDocument(h.driver.Snapshot().Focused) == note.view && a.debugRReturnToSource(p) != nil
	})
	at := openDebugReturnMenu(t, h, note, caller)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-return-source.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	atSource := func() bool {
		line, _ := doc.view.Caret()
		return a.selectedEditorDocument() == doc && a.focusedDocument(h.driver.Snapshot().Focused) == doc.view &&
			d.vars.source == nil && line == int(d.frames[caller].Line-1)
	}
	wait("the selected caller's source", atSource)
	a.stepNavigation(p, false)
	wait("Back to the previous script", func() bool {
		return a.selectedEditorDocument() == note && a.focusedDocument(h.driver.Snapshot().Focused) == note.view
	})
	// Find Action posts its focus request. A visible result alone does
	// not mean that Enter will be delivered to the query field.
	a.openFindAction()
	wait("Find Action to receive keyboard focus", func() bool {
		return h.driver.Snapshot().Focused == everywhereQueryID
	})
	title := debugReturnTitle(h, caller)
	h.typeText(title)
	wait("the source action in Find Action", func() bool {
		return h.driver.Snapshot().Focused == everywhereQueryID && a.everywhereView.query.Text() == title &&
			a.everywhereView.actionCount == 1 && h.shows(title)
	})
	h.key(gfx.KeyEnter)
	if a.everywhereView.open {
		t.Fatalf("Enter left Find Action open with focus in %q", h.focusedName())
	}
	wait("the source from Find Action", atSource)
	if d.vars.frame != caller || d.vars.selection != selection || d.watch.input != "unsent" ||
		len(d.watch.entries) != 1 || d.watch.entries[0].value != "99L" || d.watch.evaluated != nil || p.science.client != nil {
		t.Fatal("source navigation changed the paused frame, watch, input draft or console")
	}
	a.continueDebug(p)
	wait("the script to exit", func() bool { return d.activeSession() == nil })
}
