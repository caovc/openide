//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// Losing the original script between the breakpoint and Rerun must not
// let the next console command replay a recorded R expression.
func TestVisualScienceDebugRCurrentSessionRerunMissing(t *testing.T) {
	h, _, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	a.sendScience(p, datasession.Request{Op: "execute", Code: "marker <- 0L"})
	wait("the console counter", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "removed.R", `plot(1:4)
recordGraphics({ assign("marker", marker+1L, envir=.GlobalEnv); points(2,1) }, list(), .GlobalEnv)
View(data.frame(marker))
browser()
marker <- 99L
`)
	wait("the original script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the first pause after recordGraphics", func() bool { return d.currentRFrame() && !d.busyRLocals() && s.debugging == d.activeSession() })
	generation := d.generation
	if err := os.Rename(doc.path, doc.path+".moved"); err != nil {
		t.Fatal(err)
	}
	clickPausedDebugControl(t, h, h.shared("native.rerun"))
	awaitStateWithin(t, h, 45*time.Second, "the rejected restart", func() bool {
		if d.generation != generation {
			t.Fatal("a missing script started a second adapter")
		}
		return d.activeSession() == nil && !d.preparing && s.debugging == nil && s.debugRerun == nil && !s.busy
	})
	if s.client != client || !s.rStarted || len(s.plotPaths) != 0 || !strings.Contains(s.console, h.shared("desktop.science.debug.plotSkipped")) ||
		s.tables.recent == nil || !s.tables.recent.pendingOpen || s.openTableCount() != 0 {
		t.Fatal("Rerun did not safely collect the stopped script before checking its path")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "par(mar=c(3,3,3,3)); points(2,2)"})
	awaitStateWithin(t, h, 45*time.Second, "an ordinary graphics command", func() bool { return !s.busy })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "cat('calls=',marker,';',sep='')"})
	awaitStateWithin(t, h, 45*time.Second, "the final callback counter", func() bool { return !s.busy })
	if !strings.Contains(s.console, "calls=1;") || s.client != client || d.generation != generation {
		t.Fatal("the unfinished script or its graphics callback ran again")
	}
}
