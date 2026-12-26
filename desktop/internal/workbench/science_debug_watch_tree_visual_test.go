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

func TestVisualScienceDebugRWatchTree(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	d := &p.debug
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "watch.R", `probe <- function() {
  calls <- 0L
  count <- function() {
    calls <<- calls + 1L
    list(scores = data.frame("净 额" = 85L, check.names = FALSE), iteration = calls)
  }
  browser()
  cat("calls=", calls, "!\n", sep = "")
}
probe()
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
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the initial counter", func() bool { return visible("calls = 0L") })
	add := func(expression string) *debugWatchEntry {
		t.Helper()
		index := len(d.watch.entries)
		d.watch.input = expression
		a.addDebugWatch(p)
		wait("the collapsed watch "+expression, func() bool {
			if len(d.watch.entries) <= index {
				return false
			}
			entry := d.watch.entries[index]
			if entry.failure != "" {
				t.Fatalf("watch %s: %s", expression, entry.failure)
			}
			return entry.tree != nil && visible(entry.watchTreeAction(a.language(), false))
		})
		return d.watch.entries[index]
	}
	first := add("count()")
	second := add("list(other = 7L)")
	if first.tree.container != nil || second.tree.container != nil || len(d.vars.watchRoots) != 0 {
		t.Fatal("reading a watch summary fetched its children")
	}
	d.watch.input = "unsent"
	toggle := func(entry *debugWatchEntry) {
		t.Helper()
		clickPausedDebugControl(t, h, entry.watchTreeAction(a.language(), entry.tree.expanded))
	}
	toggle(second)
	wait("the second watch", func() bool { return visible("other = 7L") })
	expand := func() {
		t.Helper()
		toggle(first)
		wait("the first watch", func() bool { return visible("scores = <data.frame>") })
		clickPausedDebugControl(t, h, "scores = <data.frame>")
		h.key(gfx.KeyRight)
		wait("the nested data frame", func() bool { return visible("净 额 = 85L") })
	}
	expand()
	if len(d.vars.watchRoots) != 2 || !second.tree.expanded || d.watch.evaluated != nil || d.watch.input != "unsent" {
		t.Fatal("opening a watch discarded another one or replaced the input")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-watch-tree.png")); err != nil {
			t.Fatal(err)
		}
	}
	toggle(first)
	wait("the second watch on its own", func() bool { return !visible("净 额 = 85L") && visible("other = 7L") })
	toggle(first)
	wait("the cached fields", func() bool { return visible("净 额 = 85L") })
	a.refreshScienceDebugLocals(p, false)
	wait("refreshed locals", func() bool { return visible("calls = 1L") && len(d.vars.watchRoots) == 0 && !d.busyRLocals() })
	expand()
	a.continueDebug(p)
	wait("the script to exit", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); !strings.Contains(out, "calls=1!") || len(d.vars.watchRoots) != 0 {
		t.Fatalf("expanding or refreshing the watch replayed R or left stale fields: %s", out)
	}
}
