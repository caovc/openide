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

// Ark reports no evaluateName for these locals. A symbol can look like a
// call, start with two dots, or shadow a global in just one of the frames.
func TestVisualScienceDebugRLocalWatchMenu(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "locals.R", `assign("..1", 910)
only_here <- 910
touched <- FALSE
dispatch <- function() { touched <<- TRUE; -1 }
inner <- function() {
  assign("..1", 20)
  assign("dispatch()", 12)
  only_here <- 42
  browser()
  invisible(NULL)
}
outer <- function() {
  assign("..1", 30)
  assign("dispatch()", 13)
  inner()
}
outer()
stopifnot(!touched)
cat("no call was made")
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
	wait("the R document", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("the local symbols", func() bool {
		_, ok := h.findPageHit("dispatch() = 12")
		return ok && d.state == "paused" && len(d.frames) > 1 && strings.Contains(d.frames[1].Name, "outer")
	})
	choose := func(row, key string) {
		t.Helper()
		at := center(h.pageHit(row).Bounds)
		if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		choice := center(h.popupHit(h.shared(key)))
		if err := h.driver.Click(choice.X, choice.Y); err != nil {
			t.Fatal(err)
		}
	}
	d.watch.input = "unfinished +"
	choose("dispatch() = 12", "native.copyExpression")
	wait("the quoted R symbol", func() bool { return h.driver.Clipboard() == "`dispatch()`" })
	if len(d.watch.entries) != 0 || d.watch.evaluated != nil {
		t.Fatal("copying a symbol evaluated it")
	}
	choose("dispatch() = 12", "native.addToWatches")
	wait("the symbol's value", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "12" })
	choose("..1 = 20", "native.addToWatches")
	wait("the second value", func() bool { return len(d.watch.entries) == 2 && d.watch.entries[1].value == "20" })
	choose("only_here = 42", "native.addToWatches")
	values := func(first, second, third string) bool {
		return len(d.watch.entries) == 3 && d.watch.entries[0].value == first &&
			d.watch.entries[1].value == second && d.watch.entries[2].value == third
	}
	wait("the inner bindings", func() bool { return values("12", "20", "42") })
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	// In the narrow variables pane, the long R lookup used to push the
	// value and remove button past the right edge of the row.
	snap := h.driver.Snapshot()
	for _, entry := range d.watch.entries {
		row := h.pageHit(entry.expression).Bounds
		var name, value, remove bool
		for _, label := range snap.Labels {
			pt := center(label.Bounds)
			if pointInRect(row, pt.X, pt.Y) {
				name = name || label.Value == entry.label
				value = value || label.Value == entry.value
			}
		}
		for _, hit := range snap.Hits {
			pt := center(hit.Bounds)
			if pointInRect(row, pt.X, pt.Y) && hit.Label == a.text.Debug.RemoveWatch && hit.Bounds.Right() <= row.Right() {
				remove = true
			}
		}
		if !name || !value || !remove {
			t.Fatalf("watch %q in %+v: visible name %v, value %v, remove %v", entry.label, row, name, value, remove)
		}
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-local-watches.png")); err != nil {
			t.Fatal(err)
		}
	}
	if d.watch.input != "unfinished +" {
		t.Fatal("adding a variable replaced the draft in the evaluation field")
	}
	a.selectDebugFrame(p, 1)
	wait("the outer frame without only_here", func() bool {
		return values("13", "30", "") && d.watch.entries[2].failure != ""
	})
	a.selectDebugFrame(p, 0)
	wait("the original bindings", func() bool { return values("12", "20", "42") && d.watch.entries[2].failure == "" })
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "no call was made") || !values("", "", "") {
		t.Fatal("the menu ran a function or kept stale values")
	}
}
