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
	a.continueDebug(p)
	wait("the released kernel", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("selection=", recorded, "/", counter, ";", sep="")`})
	wait("the local and global counter values", func() bool { return !s.busy })
	if !strings.Contains(s.console, "selection=1/100;") {
		t.Fatal("the shortcut ran twice or touched a global binding")
	}
}
