//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVisualScienceDebugRLocalHover(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	const expression = "  value <- `净 额` + if (FALSE) active + pending else 1"
	doc := openAgentContextFile(t, h, "hover.R", `touched <- 0
inspect <- function() {
  `+"`净 额`"+` <- 41
  delayedAssign("pending", { touched <<- touched + 1; 21 })
  makeActiveBinding("active", function() { touched <<- touched + 1; 20 }, environment())
  browser()
`+expression+`
  cat("result=",value,",touched=",touched,"\n",sep="")
}
inspect()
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
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the explicit stop", func() bool {
		return d.hasLocalFrame() && debugExecutionLine(d, doc.path) == 5 && d.vars.source == nil
	})
	a.executeDebug(p, "next")
	wait("the loaded local at the execution line", func() bool {
		return d.hasLocalFrame() && debugExecutionLine(d, doc.path) == 6 && d.vars.source == nil && d.debugHoverBinding("净 额") != nil
	})
	a.semantics.hoverDelay = -1
	for _, name := range []string{"active", "pending"} {
		column := utf16Length(expression[:strings.Index(expression, name)])
		if d.debugHoverBinding(name) != nil || a.showScienceDebugHover(p, doc, 6, column, a.semantics.hover.anchor, true) {
			t.Fatal("a lazy binding was offered as a value")
		}
	}
	x, y, _ := editorPointAt(t, h, doc.view, 6, 12)
	if err := h.driver.Move(x, y); err != nil {
		t.Fatal(err)
	}
	wait("the current frame and Chinese binding in the editor", func() bool {
		hover := &a.semantics.hover
		return hover.open && hover.page != nil && hover.page.debugCurrent != nil &&
			strings.Contains(hover.contents, "inspect()") && strings.Contains(hover.contents, "净 额 = 41") && hover.rect.Width > 0
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-local-hover.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("continued execution without a stale local", func() bool {
		return d.activeSession() == nil && (a.semantics.hover.page == nil || a.semantics.hover.page.debugCurrent == nil)
	})
	if !strings.Contains(strings.Join(d.output, ""), "result=42,touched=0") || p.science.client != nil {
		t.Fatal("a hover ran user code or started a console")
	}
}

func TestVisualScienceDebugRWatchSelection(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	const name = "`净 额`"
	const script = `touched <- 0
inspect <- function() {
  ` + name + ` <- 41
  browser()
  ` + name + ` + 1
  rm(list = "净 额")
  makeActiveBinding("净 额", function() { touched <<- touched + 1; 20 }, environment())
  browser()
  cat("touched=", touched, "\n", sep="")
}
inspect()
`
	doc := openAgentContextFile(t, h, "watch.R", script)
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
	wait("the R script", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the initial stop", func() bool {
		return d.hasLocalFrame() && debugExecutionLine(d, doc.path) == 3 && d.vars.source == nil
	})
	a.executeDebug(p, "next")
	wait("the loaded local on the next line", func() bool {
		return d.vars.source == nil && a.debugHoverAt(p, doc, 4) && d.debugHoverBinding("净 额") != nil
	})
	d.watch.input = "unsent"
	from := strings.LastIndex(script, name)
	openDebugRSelectionMenu(t, h, doc, from, from+len(name), 4)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-watch-selection.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, h.shared("desktop.science.debug.watchSelection"))
	wait("the selected name in Watches", func() bool {
		return len(d.watch.entries) == 1 && d.watch.entries[0].value == "41"
	})
	if d.watch.input != "unsent" || d.watch.evaluated != nil || doc.view.SelectedText() != name || d.watch.entries[0].label != "净 额" {
		t.Fatal("adding a watch changed the draft, evaluation or selection")
	}
	openDebugRSelectionMenu(t, h, doc, from, from+len(name), 4)
	if _, duplicate := h.findPageHit(h.shared("desktop.science.debug.watchSelection")); duplicate {
		t.Fatal("the editor offered the same watch twice")
	}
	local := d.debugHoverBinding("净 额")
	if local == nil {
		t.Fatal("the original variable was lost")
	}
	clickPausedDebugControl(t, h, h.shared("desktop.science.debug.revealLocal"))
	wait("the matching local in the variable tree", func() bool {
		_, visible := h.findPageHit(debugVariableLabel(local))
		return visible && d.vars.selected == local && d.section == debugSectionThreads
	})
	if d.watch.input != "unsent" || len(d.watch.entries) != 1 || doc.view.SelectedText() != name || d.watch.evaluated != nil {
		t.Fatal("revealing the variable modified the draft, selection or watches")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-reveal-local.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the active replacement left untouched", func() bool {
		return d.hasLocalFrame() && debugExecutionLine(d, doc.path) == 7 && d.watch.entries[0].value == "NULL"
	})
	a.continueDebug(p)
	wait("the script exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, ""), "touched=0") || p.science.client != nil {
		t.Fatal("the watch ran an active binding or started another R console")
	}
}
