//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

// The debugger starts its own Ark. Neither opening the list nor accepting a
// name may force a promise, call an active binding or consult an R console.
func TestVisualScienceDebugRLocalCompletion(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "names.R", `touched <- FALSE
local_global <- 99
inner <- function(local_argument) {
  local_value <- 42
  delayedAssign("local_later", { touched <<- TRUE; 7 })
  makeActiveBinding("local_active", function() { touched <<- TRUE; 8 }, environment())
  browser()
  invisible(NULL)
}
outer <- function() {
  local_outer <- 9
  inner({ touched <<- TRUE; 6 })
}
outer()
stopifnot(!touched)
cat("bindings untouched")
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
		t.Fatal("could not start the R debugger")
	}
	wait("the inner frame", func() bool {
		_, shown := h.findPageHit("local_value = 42")
		return shown && len(d.frames) > 1 && strings.Contains(d.frames[1].Name, "outer")
	})
	click := func(name string) {
		t.Helper()
		point := center(h.popupHit(name))
		if err := h.driver.Click(point.X, point.Y); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	open := func() {
		t.Helper()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name string) {
		t.Helper()
		if names := debugCompletionLabels(d.watch.completion); !slices.Equal(names, []string{name}) {
			var loaded []string
			for local := range d.localNames {
				loaded = append(loaded, local)
			}
			if editor := a.debugLocalEditor(d.watch.fieldID); editor != nil {
				t.Logf("editor %q at %d, selection %+v", editor.String(), editor.Caret(), editor.Selection())
			}
			t.Fatalf("expected only %s, got %q for %q (open %v, focused %v, frame %d, locals %q)", name, names, d.watch.input,
				d.watch.completion != nil, h.driver.Snapshot().Focused == d.watch.fieldID, d.vars.frame, loaded)
		}
		h.popupHit(name)
	}
	click(debugEvaluateLabel(a))
	h.typeText("1 + loc")
	open()
	expect("local_value")
	h.typeText("al_")
	expect("local_value")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-local-completion.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyEscape)
	if d.watch.completion != nil || d.watch.input != "1 + local_" {
		t.Fatal("Escape changed the expression")
	}
	open()
	expect("local_value")
	// Change frames with the list still open. The draft survives, the
	// previous frame's candidates do not.
	a.selectDebugFrame(p, 1)
	wait("the outer frame", func() bool {
		_, shown := h.findPageHit("local_outer = 9")
		return d.vars.frame == 1 && shown
	})
	if d.watch.completion != nil || d.watch.input != "1 + local_" {
		t.Fatal("the old frame's popup or draft was retained incorrectly")
	}
	click(h.shared("desktop.science.debug.completeLocal"))
	expect("local_outer")
	click("local_outer")
	if d.watch.input != "1 + local_outer" || d.watch.completion != nil || d.watch.evaluated != nil || len(d.watch.history) > 0 || len(d.watch.entries) > 0 {
		t.Fatalf("completion changed more than the draft: %q", d.watch.input)
	}
	h.key(gfx.KeyEnter)
	wait("one explicit evaluation in the selected frame", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.value == "10"
	})
	a.continueDebug(p)
	wait("the debug session to end", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "bindings untouched") || p.science.live != nil {
		t.Fatal("completion forced an R binding or started a console")
	}
}
