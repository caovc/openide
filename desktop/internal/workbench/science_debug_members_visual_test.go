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

func TestVisualScienceDebugRCallerMembers(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	v, m := &s.panels, &s.panels.suggestions
	a.sendScience(p, datasession.Request{Op: "execute", Code: "sales <- data.frame(global=99)"})
	wait("the global namesake", func() bool { return !s.busy })
	doc := openAgentContextFile(t, h, "scope.R",
		"inner <- function() {\n  sales <- list(top=11)\n  browser()\n  invisible(NULL)\n}\n"+
			"outer <- function() {\n  sales <- data.frame(region='East', revenue=42)\n  orders <- list(quantity=4, value=99)\n  inner()\n}\nouter()\n")
	wait("the shared script", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.debugCurrentRSession(p, doc)
	wait("the inner stop", func() bool { return d.currentRFrame() && !d.busyRLocals() && len(d.frames) > 1 && d.vars.frame == 0 })
	caller := -1
	for i, frame := range d.frames {
		if strings.Contains(frame.Name, "outer(") {
			caller = i
			break
		}
	}
	if caller <= 0 {
		t.Fatal("missing caller")
	}
	a.selectDebugFrame(p, caller)
	wait("the caller's local objects", func() bool {
		return d.hasLocalFrame() && d.vars.frame == caller && d.debugHoverBinding("sales") != nil && d.debugHoverBinding("orders") != nil
	})
	a.selectScienceTool(p, itemScience)
	for _, pair := range []struct{ prefix, first, second string }{{"sales$", "region", "revenue"}, {"orders$", "quantity", "value"}} {
		code := pair.prefix
		object := d.debugHoverBinding(strings.TrimSuffix(code, "$"))
		if object.expanded || object.container != nil {
			t.Fatal("expected a collapsed, uninspected local variable")
		}
		v.prompt.SetText(code)
		v.focusConsole = true
		a.invalidator.Invalidate()
		wait("the console prompt in the caller", func() bool { return h.driver.Snapshot().Focused == v.fieldID && v.prompt.Text() == code })
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		wait("the caller's local fields on the first manual completion", func() bool { return m.current(v.editor) && h.showsControl(pair.first) && h.showsControl(pair.second) })
		if len(m.edits.Items) != 2 || m.ark != nil || m.members != nil || d.vars.frame != caller || object.expanded || object.container != nil {
			t.Fatal("manual member completion changed the selected tree, merged scopes or invoked Ark LSP")
		}
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" && pair.first == "region" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "openide-r-caller-fields.png")); err != nil {
				t.Fatal(err)
			}
		}
		h.sendClick(center(h.popupHit(pair.second)))
		wait("an exact member insertion", func() bool { return !m.open && v.prompt.Text() == code+pair.second })
	}
	a.continueDebug(p)
	wait("debugger release", func() bool { return d.activeSession() == nil && !s.busy && s.debugging == nil })
	if v.prompt.Text() != "orders$value" || d.vars.memberNames != nil {
		t.Fatal("resume lost the draft or retained a caller's member list")
	}
}
