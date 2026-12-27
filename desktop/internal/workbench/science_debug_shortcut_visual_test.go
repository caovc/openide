//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceDebugRCurrentSelectionShortcut(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	const source = `counter <- 100
probe <- function() {
  counter <- 0
  browser()
# counter <- counter + 1
  recorded <<- counter
}
probe()
`
	const code = "counter <- counter + 1"
	doc := openAgentContextFile(t, h, "selection.R", source)
	wait("the R editor", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the shared local frame", func() bool {
		return d.currentRFrame() && !d.busyRLocals() && h.showsControl("counter = 0")
	})
	from := strings.Index(source, code)
	doc.view.SetSelection(from, from+len(code))
	a.focusDocument(doc.id)
	a.invalidator.Invalidate()
	wait("the selected assignment in the source editor", func() bool {
		return a.focusedDocument(h.driver.Snapshot().Focused) == doc.view && doc.view.SelectedText() == code
	})
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	wait("one local assignment", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.expression == code && !d.busyRLocals() && h.showsControl("counter = 1")
	})
	if doc.view.SelectedText() != code || len(d.watch.entries) > 0 || d.watch.input != "" {
		t.Fatal("the shortcut advanced the selection or replaced a debugger draft")
	}
	openDebugRSelectionMenu(t, h, doc, from, from+len(code), 4)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-selection-shortcut.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyEscape)
	// Evaluate only the right-hand side from Find Action. It must read
	// the updated local, without assigning it again or reading global 100.
	const rhs = "counter + 1"
	at := from + strings.Index(code, rhs)
	doc.view.SetSelection(at, at+len(rhs))
	shown, ok := a.debugMenuSelection(p)
	if !ok {
		t.Fatal("the shared frame lost its selection")
	}
	title := shown.label(a.language())
	a.openFindAction()
	wait("Find Action keyboard focus", func() bool { return h.driver.Snapshot().Focused == everywhereQueryID })
	h.typeText(title)
	wait("the selected frame in Find Action", func() bool {
		return h.driver.Snapshot().Focused == everywhereQueryID && a.everywhereView.query.Text() == title &&
			a.everywhereView.actionCount == 1 && h.shows(title)
	})
	h.key(gfx.KeyEnter)
	wait("Find Action reading the local counter", func() bool {
		entry := d.watch.evaluated
		return !a.everywhereView.open && entry != nil && entry.expression == rhs && entry.value == "2" && !d.busyRLocals()
	})
	// Hold a second Run Selection press until after the script exits.
	a.focusDocument(doc.id)
	a.invalidator.Invalidate()
	wait("return to the source editor", func() bool { return a.focusedDocument(h.driver.Snapshot().Focused) == doc.view })
	doc.view.SetSelection(from, from+len(code))
	press := gfx.KeyEvent{Target: h.driver.Snapshot().Focused, Key: gfx.KeyEnter, Modifiers: ui.Primary}
	if !a.scienceKey(press).Handled {
		t.Fatal("editor did not handle raw Run Selection")
	}
	wait("a new physical press assigning to the local counter", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.expression == code && !d.busyRLocals() && h.showsControl("counter = 2")
	})
	press.Repeat = true
	if !a.scienceKey(press).Handled || d.busyRLocals() {
		t.Fatal("holding Run Selection submitted a third local assignment")
	}
	a.continueDebug(p)
	wait("the released kernel", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("selection=", recorded, "/", counter, ";", sep="")`})
	wait("the local and global counter values", func() bool { return !s.busy })
	if !strings.Contains(s.console, "selection=2/100;") {
		t.Fatal("the held key repeated or touched a global binding")
	}
	a.focusDocument(doc.id)
	a.invalidator.Invalidate()
	wait("the R editor after release", func() bool { return a.focusedDocument(h.driver.Snapshot().Focused) == doc.view })
	doc.view.SetSelection(from, from+len(code))
	press.Target = h.driver.Snapshot().Focused
	if !a.scienceKey(press).Handled || s.busy || doc.view.SelectedText() != code {
		t.Fatal("holding Run Selection submitted the local assignment globally")
	}
	// Some backends do not expose key-up. A new non-repeating press must
	// still run exactly once through the ordinary global path.
	press.Repeat = false
	if !a.scienceKey(press).Handled || !s.busy {
		t.Fatal("a new press did not execute the selection normally")
	}
	wait("the new global assignment", func() bool { return !s.busy })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("fresh=", recorded, "/", counter, ";", sep="")`})
	wait("the unchanged local and updated global", func() bool { return !s.busy })
	if !strings.Contains(s.console, "fresh=2/101;") {
		t.Fatal("the held and fresh presses did not have distinct targets")
	}
}
