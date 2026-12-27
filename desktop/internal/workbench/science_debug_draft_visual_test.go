//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestVisualScienceDebugRConsoleDraft(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client := s.client
	doc := openAgentContextFile(t, h, "probe.R", `counter <- 100
probe <- function() {
  counter <- 0
  browser()
  counter
}
recorded <- probe()
`)
	wait("the draft source", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the shared probe frame", func() bool { return d.currentRFrame() && !d.busyRLocals() && s.debugging == d.activeSession() })
	a.selectScienceTool(p, itemScience)
	const prefix = "# 检查当前栈帧\nunexpected_global <<- TRUE\n"
	const expression = "counter <- counter + 1"
	const source = prefix + expression
	v := &s.panels
	v.prompt.SetText(source)
	editor := v.prompt.GetEditor()
	v.prompt.Select(editor.RuneCount(), utf8.RuneCountInString(prefix))
	span, caret, history := editor.Selection(), editor.Caret(), len(v.history)
	title := i18n.SharedFormat(a.language(), "desktop.science.debug.session.evaluateSelection", map[string]string{"number": strconv.Itoa(d.vars.frame + 1)})
	a.invalidator.Invalidate()
	wait("the frame action beside the console draft", func() bool {
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.Label == title && !hit.IsLabel && !hit.Disabled && !hit.ID.IsZero() {
				return true
			}
		}
		return false
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-draft.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.sendClick(center(h.hitLabeled(title)))
	wait("the local result", func() bool {
		entry := d.watch.evaluated
		if entry != nil && entry.failure != "" {
			t.Fatal(entry.failure)
		}
		return entry != nil && entry.expression == expression && !d.busyRLocals() && h.driver.Snapshot().Focused == v.fieldID
	})
	if v.prompt.Text() != source || editor.Selection() != span || editor.Caret() != caret || len(v.history) != history {
		t.Fatal("evaluation disturbed the console draft or history")
	}
	details := i18n.SharedFormat(a.language(), "desktop.science.debug.session.lastResult", map[string]string{"number": strconv.Itoa(d.vars.frame + 1)})
	entry := a.consoleFrameResult(p)
	if entry == nil || entry.console.scalar {
		t.Fatal("a compound expression must have a details-only result")
	}
	h.sendClick(center(h.hitLabeled(details)))
	wait("the same result in the debugger", func() bool {
		return a.chrome.isOpen(catalogIndex[itemDebug]) && d.section == debugSectionThreads && d.watch.evaluated == entry
	})
	a.continueDebug(p)
	wait("the original prompt", func() bool { return d.activeSession() == nil && s.debugging == nil && !s.busy })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `cat("draft=",recorded,"/",counter,"/",exists("unexpected_global",inherits=FALSE),";",sep="")`})
	wait("the script result", func() bool { return !s.busy })
	if s.client != client || !strings.Contains(s.console, "draft=1/100/FALSE;") || v.prompt.Text() != source || editor.Selection() != span || editor.Caret() != caret {
		t.Fatal("wrong frame, draft replayed or selection lost after resume")
	}
}
