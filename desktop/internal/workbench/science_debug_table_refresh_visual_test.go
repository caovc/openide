//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// Exercise the ordinary table editor against a real shared Ark debugger.
// The last page stays visible until the owning tab can do a guarded read.
func TestVisualScienceDebugRTableRefresh(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	execute := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		wait("the console command", func() bool { return !s.busy })
	}
	execute("calls <- 0L; demo <- data.frame(id=1:3, score=c(5,10,20))")
	a.sendScience(p, datasession.Request{Op: "table", Name: "demo", SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{{Column: 2, Op: "ge", Value: "10"}}})
	wait("the filtered table", func() bool {
		tab := s.tables.recent
		return !s.busy && tab != nil && gridRefreshable(tab.page) && tab.grid.page == tab.page && h.showsControl(h.shared("desktop.scienceGrid.actions"))
	})
	tab := s.tables.recent
	g := &tab.grid
	h.sendNamed(h.shared("desktop.scienceGrid.actions"))
	h.sendNamed(h.shared("desktop.science.grid.refresh.enable"))
	h.key(gfx.KeyEscape)
	if !g.auto.enabled || g.actionsOpen || tab.page.Total != 2 {
		t.Fatal("automatic refresh was not enabled on the filtered page")
	}
	debug := func(path, code, stop, expected string) {
		t.Helper()
		doc := openAgentContextFile(t, h, path, code)
		wait("the next R script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
		before := tab.page
		a.debugCurrentRSession(p, doc)
		wait("the shared pause", func() bool { return d.currentRFrame() && !d.busyRLocals() && s.debugging == d.activeSession() })
		if !g.stale || g.auto.pending != nil || tab.page != before {
			t.Fatal("the table tried to refresh while the debugger still owned the kernel")
		}
		switch stop {
		case "button":
			clickPausedDebugControl(t, h, a.text.Debug.Stop)
		case "shortcut":
			key := keymap.Chord{Key: gfx.KeyF2, Modifiers: gfx.ModifierControl}
			a.settings.Keymap = shortcuts.Overrides{shortcuts.Stop: {shortcuts.Encode(key)}}
			if err := h.driver.Key(key.Key, key.Modifiers); err != nil {
				t.Fatal(err)
			}
		default:
			a.continueDebug(p)
		}
		wait("the post-debug object catalog", func() bool { return !s.busy && s.debugging == nil && d.activeSession() == nil })
		if s.client != client || !g.stale || tab.page != before || g.auto.pending == nil || g.auto.pending.sent || g.auto.pending.timer != nil {
			t.Fatal("a hidden table lost its queued refresh or read before activation")
		}
		if !a.selectScienceTable(p, tab) {
			t.Fatal("the original table tab is missing")
		}
		a.invalidator.Invalidate()
		wait("the automatic refresh", func() bool {
			return !s.busy && g.auto.pending == nil && g.page == tab.page && (!g.stale || g.refreshFailed)
		})
		if expected == "" {
			if !g.stale || !g.refreshFailed || tab.page != before {
				t.Fatal("replacing a table with an active binding discarded its prior snapshot")
			}
			return
		}
		if g.stale || g.refreshFailed || tab.page.Total != 3 || g.raw(0, 2) == nil || *g.raw(0, 2) != expected ||
			!g.request.Descending || g.request.SortColumn != 2 || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "10" {
			t.Fatalf("%s: expected score %s and the original filter and sort, got %+v", path, expected, g.request)
		}
	}
	debug("continue.R", "demo$score[1] <- 25\nbrowser()\ndemo$score[1] <- 30\n", "", "30")
	debug("button.R", "demo$score[1] <- 45\nbrowser()\ndemo$score[1] <- 60\n", "button", "45")
	debug("key.R", "demo$score[1] <- 55\nbrowser()\ndemo$score[1] <- 70\n", "shortcut", "55")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Move(1, 1); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-refreshed-table.png")); err != nil {
			t.Fatal(err)
		}
	}
	debug("active.R", "browser()\nrm(demo)\nmakeActiveBinding('demo', function() { calls <<- calls + 1L; data.frame(id=99, score=999) }, .GlobalEnv)\n", "", "")
	g.auto.set(false)
	execute("cat('getter=', calls, ';', sep='')")
	if !strings.Contains(s.console, "getter=0;") {
		t.Fatal("automatic refresh invoked an active binding")
	}
}
