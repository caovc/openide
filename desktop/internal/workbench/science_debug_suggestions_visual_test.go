//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceDebugRConsoleSuggestions(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	v, m := &s.panels, &s.panels.suggestions
	client, server := s.client, a.lspStatusServer()
	a.sendScience(p, datasession.Request{Op: "execute", Code: "frame_probe_global <- 90\nframe_probe_same <- 99"})
	wait("the pre-debug environment", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "scope.R", `inner <- function(){
  frame_probe_same <- 11
  frame_probe_inner <- 37
  browser()
  frame_probe_inner
}
outer <- function(){
  frame_probe_same <- 22
  frame_probe_outer <- 59
  inner()
}
outer()
`)
	wait("the frame selection script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("an inner frame", func() bool {
		return d.currentRFrame() && !d.busyRLocals() && d.vars.frame == 0 && strings.Contains(d.frames[0].Name, "inner")
	})
	show := func() {
		t.Helper()
		a.selectScienceTool(p, itemScience)
		a.invalidator.Invalidate()
		wait("the shared console", func() bool { return h.showsControl(h.shared("desktop.science.panels.input")) })
	}
	show()
	assertScienceArkAnswer(t, h, "frame_probe_in", "frame_probe_inner")
	caller := -1
	for i, f := range d.frames {
		if strings.Contains(f.Name, "outer(") {
			caller = i
			break
		}
	}
	if caller <= 0 {
		t.Fatalf("missing caller: %+v", d.frames)
	}
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	picker := i18n.SharedFormat(a.language(), "desktop.science.debug.session.selectFrame", map[string]string{"number": "1"})
	wait("the stack selector", func() bool { return !m.open && h.showsControl(picker) })
	h.sendClick(center(h.hitLabeled(picker)))
	row := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": strconv.Itoa(caller + 1)}) + " · " + debugExpressionPreview(d.frames[caller].Name)
	wait("the calling frame in the menu", func() bool { return h.showsControl(row) })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-frames.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.sendClick(center(h.popupHit(row)))
	wait("the caller's bindings", func() bool {
		if m.open || m.ark != nil || !d.hasLocalFrame() || d.vars.frame != caller {
			return false
		}
		for _, n := range d.localBindings {
			if n.name == "frame_probe_same" && n.value == "22" {
				return true
			}
		}
		return false
	})
	wait("the original prompt after selecting a frame", func() bool {
		return h.driver.Snapshot().Focused == v.fieldID && v.prompt.Text() == "frame_probe_in"
	})
	if a.consoleArkService(p) != nil {
		t.Fatal("the inner frame's language server was offered in the caller")
	}
	show()
	const code = "frame_probe_"
	v.prompt.SetText(code)
	v.focusConsole = true
	a.invalidator.Invalidate()
	wait("focus at the caller's draft", func() bool { return h.driver.Snapshot().Focused == v.fieldID && v.prompt.Text() == code })
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	wait("the caller's completion list", func() bool {
		return m.open && m.ark == nil && m.current(v.editor) && h.showsControl("frame_probe_outer")
	})
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": strconv.Itoa(caller + 1)})
	if len(m.edits.Items) != 2 {
		t.Fatalf("other scopes leaked into the caller: %+v", m.edits.Items)
	}
	for _, item := range m.edits.Items {
		if item.Source != label || item.Label != "frame_probe_outer" && item.Label != "frame_probe_same" {
			t.Fatalf("wrong completion: %+v", item)
		}
	}
	item := m.edits.Items[m.selectedSuggestion()]
	value := map[string]string{"frame_probe_outer": "59", "frame_probe_same": "22"}[item.Label]
	wait("the selected caller's scalar preview", func() bool { return h.shows(item.Label + " = " + value) })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-caller.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.sendClick(center(h.popupHit("frame_probe_same")))
	wait("the local binding in the draft", func() bool { return !m.open && v.prompt.Text() == "frame_probe_same" })
	target, ok := a.consoleDraftTarget(p)
	if !ok || target.frame != caller {
		t.Fatal("completion lost the selected frame")
	}
	v.prompt.Select(target.editor.RuneCount(), 0)
	a.invalidator.Invalidate()
	wait("the selection in the focused console", func() bool {
		return h.driver.Snapshot().Focused == v.fieldID && target.editor.Selection().End == target.editor.RuneCount()
	})
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary); err != nil {
		t.Fatal(err)
	}
	wait("the selected binding's value", func() bool {
		entry := d.watch.evaluated
		if entry != nil && entry.failure != "" {
			t.Fatal(entry.failure)
		}
		return entry != nil && entry.value == "22" && !d.busyRLocals()
	})
	wait("a frame result in the console", func() bool {
		return h.shows("frame_probe_same = 22") && h.driver.Snapshot().Focused == v.fieldID
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-console-frame-result.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.selectDebugFrame(p, 0)
	if a.consoleFrameResult(p) != nil {
		t.Fatal("outer frame result leaked into the inner frame")
	}
	wait("a return to the inner frame", func() bool { return d.vars.frame == 0 && d.hasLocalFrame() })
	show()
	assertScienceArkAnswer(t, h, "frame_probe_in", "frame_probe_inner")
	a.continueDebug(p)
	wait("the original R prompt", func() bool { return d.activeSession() == nil && s.debugging == nil && !s.busy && !m.open })
	show()
	assertScienceArkAnswer(t, h, "frame_probe_gl", "frame_probe_global")
	if s.client != client || a.consoleArkService(p) != server {
		t.Fatal("the debugger replaced the console or language service")
	}
}
