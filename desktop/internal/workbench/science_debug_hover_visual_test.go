//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func visibleDebugBreakpointStatus(h *harness, text string) bool {
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Container && hit.Role == gfx.RoleStatus && hit.Label == text {
			return h.showsWrapped(text)
		}
	}
	return false
}

func TestVisualScienceDebugRBreakpointHover(t *testing.T) {
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "en-US", 1}, {"dark", "zh-Hans", 2}} {
		t.Run(tc.theme, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			a, p := h.app, h.app.project
			other := openAgentContextFile(t, h, "other.R", "print(1)\n")
			doc := openAgentContextFile(t, h, "score.R", "score <- function(x) {\n\n  round(x)\n}\nscore(2.5)\n")
			h.settleChain()
			requested, bound := int64(2), int64(3)
			d := &p.debug
			a.post(func(a *App) {
				a.clearEditorActions(doc)
				d.breakpoints = map[string][]debugBreakpoint{doc.path: {{line: requested}}}
			})
			h.settle()
			var editor gfx.Rect
			for _, hit := range h.driver.Snapshot().Hits {
				if hit.ID == doc.hit {
					editor = hit.Bounds
				}
			}
			if editor.Width == 0 {
				t.Fatal("no editor hit")
			}
			move := func(line int) {
				t.Helper()
				if err := h.driver.Move(editor.X+16, doc.view.LineTop(line)+doc.view.LineHeight()/2); err != nil {
					t.Fatal(err)
				}
				h.settle()
			}
			check := func(text string) {
				t.Helper()
				h.settle()
				if !visibleDebugBreakpointStatus(h, text) {
					t.Fatalf("missing breakpoint status %q, panel %+v, marks %+v", text, doc.actionPanel, doc.debugGutter.shown)
				}
			}
			move(1)
			check(h.shared("desktop.debug.breakpoint.pending"))
			s := &debugSession{id: "manual", ctx: p.ctx, generation: d.generation, adapterID: integrations.R.DebugAdapterID}
			a.post(func(a *App) {
				d.addSession(s)
				s.captureDebugScripts(p)
			})
			h.settle()
			t.Cleanup(func() { d.removeSession(s) })
			report := func(verified bool, message string) {
				a.post(func(a *App) {
					a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{
						Type: "breakpoint", Breakpoint: &core.DebugBreakpoint{
							SourcePath: doc.path, RequestedLine: &requested, Line: &bound, Verified: verified, Message: message,
						},
					}}})
				})
			}
			// Update the mark without moving the pointer. The tooltip
			// follows the binding instead of retaining the initial state.
			const reason = "No executable expression on this line"
			report(false, reason)
			check(reason)
			report(true, "")
			moved := i18n.SharedFormat(a.language(), "desktop.debug.breakpoint.moved", map[string]string{"line": "3"})
			check(moved)
			if h.shows(reason) {
				t.Fatal("the old refusal survived a verified report")
			}
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-hover-"+tc.theme+".png")); err != nil {
					t.Fatal(err)
				}
			}
			a.post(func(a *App) {
				// An unrelated plugin collection can finish, including
				// an empty result, during the same hover.
				a.clearEditorActions(doc)
				s.bindings.scripts[doc.path] = debugScriptVersion{document: doc.id, revision: doc.view.Revision() - 1}
			})
			check(h.shared("desktop.debug.breakpoint.changed"))
			a.post(func(a *App) {
				a.presentEditorActions(p, editorActionSnapshot{
					documentID: doc.id, version: doc.view.Revision(), collection: doc.actionCollection,
				}, nil, nil, nil)
				d.muted = true
			})
			check(h.shared("desktop.debug.breakpoint.muted"))
			a.post(func(*App) { d.breakpoints[doc.path][0].disabled = true })
			check(h.shared("native.disabled.variant2"))
			move(2)
			if doc.actionPanel.hoverOpen {
				t.Fatal("the next line retained the breakpoint tooltip")
			}
			move(1)
			check(h.shared("native.disabled.variant2"))
			a.post(func(a *App) { a.selectDocument(p, other.id) })
			h.settle()
			if doc.actionPanel.hoverOpen {
				t.Fatal("the old document retained a breakpoint tooltip")
			}
		})
	}
}
