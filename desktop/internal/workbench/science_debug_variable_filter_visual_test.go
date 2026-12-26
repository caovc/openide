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

func TestVisualScienceDebugRVariableFilter(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "filter.R", `touched <- 0
inspect <- function() {
  model <- list("拟合 甲" = list("净 额" = 34, cost = 12), count = 4L)
  delayedAssign("pending", { touched <<- touched + 1; 21 })
  makeActiveBinding("unknown", function() { touched <<- touched + 1; 20 }, environment())
  browser()
  cat("touched=", touched, "\n", sep="")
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
	wait("the R script", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	for _, parent := range []string{"model = <list>", "拟合 甲 = <list>"} {
		wait(parent, func() bool { return visible(parent) })
		clickPausedDebugControl(t, h, parent)
		h.key(gfx.KeyRight)
	}
	wait("the loaded list fields", func() bool { return visible("净 额 = 34") && visible("cost = 12") })
	d.watch.input = "unsent"
	at := debugRMoreMenuPoint(t, h)
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("the debugger menu", func() bool { return p.panels.debugMoreOpen })
	clickPausedDebugControl(t, h, h.shared("desktop.science.debug.filterVariables"))
	label := h.shared("desktop.science.debug.filterNameOrType")
	wait("the filter focus", func() bool {
		field, ok := h.findPageHit(label)
		return ok && h.driver.Snapshot().Focused == field.ID
	})
	h.typeText("净")
	wait("the matching field and its parents", func() bool {
		return len(d.vars.rows) == 4 && visible("model = <list>") && visible("拟合 甲 = <list>") && visible("净 额 = 34") && !visible("cost = 12")
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-variable-filter.png")); err != nil {
			t.Fatal(err)
		}
	}
	if d.watch.input != "unsent" || d.watch.evaluated != nil {
		t.Fatal("the filter edited or submitted the evaluation draft")
	}
	a.continueDebug(p)
	wait("the cleared stop", func() bool { return d.activeSession() == nil && d.vars.filter == nil })
	if !strings.Contains(strings.Join(d.output, ""), "touched=0") || p.science.client != nil {
		t.Fatal("the filter read a lazy or active binding or started another console")
	}
}
