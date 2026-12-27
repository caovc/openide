//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRCurrentSessionToolbar(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	client := s.client
	a.sendScience(p, datasession.Request{Op: "execute", Code: "toolbar_pid <- Sys.getpid()"})
	wait("the console seed", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "model.R", `# %% Model
score <- function(x) {
  y <- mean(x)
  browser()
  round(y, 2)
}
# %% Results
average <- score(1:5)
toolbar_same <- identical(toolbar_pid, Sys.getpid())
`)
	wait("the active R file", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	capture := func(name string) {
		t.Helper()
		dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-script-debug-"+name+".png")); err != nil {
			t.Fatal(err)
		}
	}
	const launch = "desktop.science.debug.session.launch"
	bar := func(name string) (gfx.Hit, bool) {
		t.Helper()
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.Label == name && !hit.IsLabel && !hit.ID.IsZero() && hit.Bounds.Y < h.topHit(doc.hit).Y {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	wide := func(name string) gfx.Hit {
		t.Helper()
		title := h.shared(launch)
		wait("the current-session button", func() bool {
			hit, ok := bar(title)
			return ok && !hit.Disabled && hit.Hint == h.shared("desktop.science.debug.session.hint") && h.shows(title)
		})
		button, _ := bar(title)
		insert, ok := bar(h.shared("desktop.science.rScript.insertCell"))
		if !ok || button.Bounds.Width < 100 || button.Bounds.Right() > insert.Bounds.X {
			t.Fatalf("the shared debugger button is clipped or overlaps Insert Cell: %+v / %+v", button.Bounds, insert.Bounds)
		}
		capture(name)
		return button
	}
	wide("dark-zh")
	a.setLanguage("en")
	a.setTheme(themeChoice("light"))
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	button := wide("light-en")
	h.sendClick(center(button.Bounds))
	paused := func() bool { return d.currentRFrame() && !d.busyRLocals() && s.debugging == d.activeSession() }
	wait("the shared script breakpoint", paused)
	session := d.activeSession()
	d.section = debugSectionConsole
	a.selectScienceTool(p, itemScience)
	a.invalidator.Invalidate()
	wait("the editor frame shortcut", func() bool { b, ok := bar(h.shared("desktop.science.debug.showPaused")); return ok && !b.Disabled })
	show, _ := bar(h.shared("desktop.science.debug.showPaused"))
	capture("paused-en")
	h.sendClick(center(show.Bounds))
	wait("return to the paused frame", func() bool {
		return a.chrome.isOpen(catalogIndex[itemDebug]) && d.section == debugSectionThreads && d.activeSession() == session
	})
	a.continueDebug(p)
	done := func() bool { return d.activeSession() == nil && s.debugging == nil && !s.busy }
	wait("the original console", done)
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("toolbar=",toolbar_same,"/",average,";",sep="")`})
	wait("the ordinary session result", func() bool { return !s.busy })
	if s.client != client || !strings.Contains(s.console, "toolbar=TRUE/3;") {
		t.Fatal("the script did not run in the original R process")
	}
	a.setLanguage("zh-Hans")
	a.setTheme(themeChoice("dark"))
	if err := h.driver.Resize(980, 780); err != nil {
		t.Fatal(err)
	}
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	title := h.shared(launch)
	if _, ok := bar(title); ok {
		t.Fatal("the full label squeezed a narrow script bar")
	}
	open := h.shared("desktop.science.rScript.actions")
	if _, ok := bar(open); !ok {
		open = h.shared("desktop.science.rSections.open")
	}
	button, ok := bar(open)
	if !ok {
		t.Fatal("the narrow editor lost its script menu")
	}
	h.sendClick(center(button.Bounds))
	wait("the shared action in the compact script menu", func() bool { row, ok := h.findPageHit(title); return ok && !row.Disabled })
	capture("narrow-zh")
	clickPausedDebugControl(t, h, title)
	wait("a second shared run from the menu", paused)
	a.endDebugSession(p, d.activeSession())
	wait("return after stopping the second run", done)
	if s.client != client {
		t.Fatal("stopping the script closed the console")
	}
}
