//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/pluginservice"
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

// A long expression and a multiline last result should not hide either
// the value at the tail of the watch list or the locals below it.
func TestVisualScienceDebugRScrollableWatches(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "en-US"}, {"dark", "zh-Hans"}} {
		t.Run(tc.language, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.language, 1)
			a, p := h.app, h.app.project
			d := &p.debug
			s := &debugSession{id: "long-watches", ctx: p.ctx, generation: d.generation, adapterID: integrations.R.DebugAdapterID}
			long := "sum(\n  " + strings.Repeat("净额 + ", 60) + "tax)"
			a.post(func(a *App) {
				// The layout fixture has no installed adapters. Register the
				// same one as the synthetic stop before opening the panel.
				d.loaded = true
				d.adapters = []debugAdapter{{Declaration: pluginservice.DebugAdapterDeclaration{
					AdapterID: integrations.R.DebugAdapterID, DisplayName: "R (Posit Ark)", Requests: []string{"launch"},
				}}}
				a.openToolWindow(itemDebug)
				d.addSession(s)
				// Add while running, then supply the first stop's results.
				d.state = "running"
				for _, name := range []string{"tax", "price", "cost", "净额", "discount", "result", long} {
					a.addDebugWatchExpression(p, name, "")
				}
				debugLocalFixture(d)
				d.section = debugSectionThreads
				d.vars.scopes[0].expanded = true
				d.vars.scopes[0].container.nodes[0].value = "85"
				w := &d.watch
				w.evaluated = &debugWatchEntry{expression: "summary(cost)", value: strings.Repeat("summary output\n", 15)}
				for _, e := range w.entries {
					e.value, e.typeName = "12", "<double>"
				}
				e := w.entries[len(w.entries)-1]
				e.request, e.earlier, e.value = "older", true, "93"
			})
			t.Cleanup(func() { d.removeSession(s) })
			h.settleChain()
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-watch-list-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			row := h.pageHit(long)
			local := h.pageHit("localA = 85")
			if local.Bounds.Y < row.Bounds.Bottom() || !h.shows("93") || !h.shows(h.shared("desktop.science.debug.earlierWatch")) {
				t.Fatalf("watch, value, and locals must fit together: row=%v local=%v", row.Bounds, local.Bounds)
			}
			remove := false
			for _, hit := range h.driver.Snapshot().Hits {
				if hit.Label == a.text.Debug.RemoveWatch && center(hit.Bounds).Y >= row.Bounds.Y &&
					center(hit.Bounds).Y < row.Bounds.Bottom() && hit.Bounds.Right() <= row.Bounds.Right() {
					remove = true
				}
			}
			if !remove {
				t.Fatal("the long watch pushed its remove action out of the row")
			}
			at := center(row.Bounds)
			if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: -4000, Precise: true}); err != nil {
				t.Fatal(err)
			}
			h.settle()
			h.pageHit("tax")
			// A new result must not bring the last row back into view.
			d.watch.entries[0].value = "18"
			a.invalidator.Invalidate()
			h.settle()
			h.pageHit("tax")
			got := h.pageHit("localA = 85")
			if got.Bounds.Y != local.Bounds.Y || !h.shows("18") {
				t.Fatal("scrolling watches moved the locals or hid the updated result")
			}
			p.panels.debugSplit.Ratio = .999
			a.invalidator.Invalidate()
			h.settleChain()
			at = center(h.pageHit("tax").Bounds)
			if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 4000, Precise: true}); err != nil {
				t.Fatal(err)
			}
			h.settleChain()
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := window.Screenshot(filepath.Join(dir, "openide-r-watch-list-narrow-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			row = h.pageHit(long)
			name := false
			for _, label := range h.driver.Snapshot().Labels {
				at := center(label.Bounds)
				if at.Y >= row.Bounds.Y && at.Y < row.Bounds.Bottom() && strings.HasPrefix(label.Value, "sum(") {
					name = true
				}
			}
			if row.Bounds.Width > debugVariablesMinWidth+1 || row.Bounds.Height <= debugRowHeight || !name ||
				!h.shows("93") || !h.shows(h.shared("desktop.science.debug.earlierWatch")) ||
				h.pageHit("localA = 85").Bounds.Y < row.Bounds.Bottom() {
				t.Fatalf("minimum-width watches lost their expression, warning, value or locals: %v", row.Bounds)
			}
		})
	}
}

func TestVisualScienceDebugRSameNamedBreakpoints(t *testing.T) {
	h, window := scienceHarnessAtScale(t, "dark", "zh-Hans", 1)
	a, p := h.app, h.app.project
	first := openAgentContextFile(t, h, "analysis/score.R", "x <- 1\nprint(x)\n")
	second := openAgentContextFile(t, h, "tests/score.R", "x <- 2\nprint(x)\n")
	long := "scripts/" + strings.Repeat("项目分析/", 11) + "score.R"
	longPath := filepath.Join(p.root, filepath.FromSlash(long))
	h.settleChain()
	a.post(func(a *App) {
		a.toggleBreakpointAt(p, first.path, 2)
		a.toggleBreakpointAt(p, second.path, 2)
		a.toggleBreakpointAt(p, longPath, 2)
		a.openToolWindow(itemDebug)
		p.panels.breakpointsOpen = true
	})
	h.settleChain()
	for _, label := range []string{"analysis/score.R:2", "tests/score.R:2", long + ":2"} {
		row := h.pageHit(label)
		if !strings.HasPrefix(row.Hint, label+"\n") || !strings.Contains(row.Hint, h.shared("git.jumpToSource")) {
			t.Fatalf("incomplete row hint: %q", row.Hint)
		}
	}
	d := &p.debug
	h.rightClickNamed("tests/score.R:2")
	h.click(center(h.popupHit(h.shared("debugger.disableBreakpoint"))))
	if d.breakpoints[first.path][0].disabled || !d.breakpoints[second.path][0].disabled || d.breakpoints[longPath][0].disabled {
		t.Fatal("disabled the wrong script at line 2")
	}
	capture := func(name string) {
		t.Helper()
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	capture("openide-r-breakpoint-same-files.png")
	h.rightClickNamed("tests/score.R:2")
	h.click(center(h.popupHit(a.text.Debug.Breakpoint.Edit)))
	if !d.breakpointEdit.open || d.breakpointEdit.path != second.path || d.breakpointEdit.line != 2 {
		t.Fatal("edited the wrong R breakpoint")
	}
	capture("openide-r-breakpoint-same-edit.png")
	h.clickNamed(a.text.Debug.Breakpoint.Cancel)
	h.clickNamed("analysis/score.R:2")
	h.settleChain()
	if line, _ := first.view.Caret(); p.panels.breakpointsOpen || line != 1 || a.selectedEditorDocument() != first || len(d.breakpoints) != 3 {
		t.Fatal("click should navigate to the requested script without removing any point")
	}
	h.clickNamed(h.shared("native.viewBreakpoints"))
	remove := h.shared("debugger.removeBreakpoint") + " · "
	h.clickNamed(remove + "tests/score.R:2")
	h.clickNamed(remove + long + ":2")
	if len(d.breakpoints) != 1 || len(d.breakpoints[first.path]) != 1 || h.pageHit("score.R:2").Disabled {
		t.Fatal("deleting the other locations changed the remaining breakpoint")
	}
}

func TestVisualScienceDebugRCompactBreakpointPaths(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "en-US"}, {"dark", "zh-Hans"}} {
		t.Run(tc.language, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.language, 1)
			if err := h.driver.Resize(740, 800); err != nil {
				t.Fatal(err)
			}
			a, p := h.app, h.app.project
			root := "scripts/" + strings.Repeat("项目分析/", 12)
			names := []string{"analysis/model/score.R", "tests/model/score.R"}
			a.post(func(a *App) {
				for _, name := range names {
					a.toggleBreakpointAt(p, filepath.Join(p.root, filepath.FromSlash(root+name)), 321)
				}
				a.openToolWindow(itemDebug)
				p.panels.breakpointsOpen = true
			})
			h.settleChain()
			for _, name := range names {
				label := root + name + ":321"
				row := h.pageHit(label)
				if !strings.HasPrefix(row.Hint, label+"\n") || !strings.Contains(row.Hint, h.shared("git.jumpToSource")) {
					t.Fatalf("incomplete navigation tooltip: %q", row.Hint)
				}
				remove := h.pageHit(h.shared("debugger.removeBreakpoint") + " · " + label)
				if remove.Bounds.Width < 19 || remove.Bounds.Right() > row.Bounds.Right()+1 || remove.Bounds.X < row.Bounds.Right()-42 ||
					remove.Bounds.Y < row.Bounds.Y-1 || remove.Bounds.Bottom() > row.Bounds.Bottom()+1 {
					t.Fatalf("removal outside the row: %v in %v", remove.Bounds, row.Bounds)
				}
				shown := make(map[string]bool)
				for _, text := range h.driver.Snapshot().Labels {
					// Viva moves the origin of end-aligned text, leaving
					// the layout width intact. Its centre can lie outside
					// the row even when the entire word is visible.
					x, y := text.Bounds.X, center(text.Bounds).Y
					if y >= row.Bounds.Y && y < row.Bounds.Bottom() && x >= row.Bounds.X && x < row.Bounds.Right() {
						shown[text.Value] = true
					}
				}
				for _, text := range []string{"…/" + name, ":321", h.shared("desktop.debug.breakpoint.pending")} {
					if !shown[text] {
						t.Fatalf("missing %q in the compact row: %v", text, shown)
					}
				}
			}
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-compact-breakpoints-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestVisualScienceDebugRBreakpointHover(t *testing.T) {
	for _, tc := range []struct {
		theme, lang string
		scale       float64
	}{{"light", "en-US", 1}, {"dark", "zh-Hans", 2}, {"light", "zh-Hans", 2}, {"dark", "en-US", 1}} {
		t.Run(tc.theme+"/"+tc.lang, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.lang, tc.scale)
			a, p := h.app, h.app.project
			other := openAgentContextFile(t, h, "other.R", "print(1)\n")
			doc := openAgentContextFile(t, h, "score.R", "score <- function(x) {\n\n  round(x)\n}\nscore(2.5)\n"+strings.Repeat("# detail\n", 70))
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
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-hover-"+tc.theme+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			const condition = "x > 0 &&\n  is.finite(x)"
			log := "step {x}\t净 额\x1b " + strings.Repeat("火箭 🚀 sample ", 50)
			preview := debugExpressionPreview(log)
			if !utf8.ValidString(preview) || !strings.HasSuffix(preview, "…") || !strings.HasPrefix(preview, `step {x}\t净 额\x1b `) ||
				utf8.RuneCountInString(preview) > 73 || strings.ContainsAny(preview, "\t\n\x1b") {
				t.Fatalf("invalid or unbounded preview: %q", preview)
			}
			options := debugBreakpoint{line: requested, condition: condition, hitCondition: "3", logMessage: log}
			a.post(func(*App) { d.breakpoints[doc.path][0] = options })
			labels := a.text.Debug.Breakpoint
			detail := "\n" + labels.Condition + ` · x > 0 &&\n  is.finite(x)` +
				"\n" + labels.HitCondition + " ≥ 3\n" + labels.LogMessage + " · " + preview
			logMoved := i18n.SharedFormat(a.language(), "desktop.science.debug.logMoved", map[string]string{"line": "3"})
			check(logMoved + detail)
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-options-"+tc.theme+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			report(false, reason)
			check(reason + detail)
			if d.breakpoints[doc.path][0] != options {
				t.Fatal("rendering the preview changed the options sent to Ark")
			}
			a.post(func(a *App) {
				// An unrelated plugin collection can finish, including
				// an empty result, during the same hover.
				a.clearEditorActions(doc)
				s.bindings.scripts[doc.path] = debugScriptVersion{document: doc.id, revision: doc.view.Revision() - 1}
			})
			check(h.shared("desktop.debug.breakpoint.changed") + detail)
			a.post(func(a *App) {
				a.presentEditorActions(p, editorActionSnapshot{
					documentID: doc.id, version: doc.view.Revision(), collection: doc.actionCollection,
				}, nil, nil, nil)
				d.muted = true
			})
			check(h.shared("desktop.debug.breakpoint.muted") + detail)
			a.post(func(*App) { d.breakpoints[doc.path][0].disabled = true })
			check(h.shared("native.disabled.variant2") + detail)
			move(2)
			if doc.actionPanel.hoverOpen {
				t.Fatal("the next line retained the breakpoint tooltip")
			}
			move(1)
			check(h.shared("native.disabled.variant2") + detail)
			// A long log template at the last visible row grows upward,
			// preserving the final line and the edge of the editor.
			last := int((editor.Bottom()-doc.view.LineTop(0))/doc.view.LineHeight()) - 1
			lower := options
			lower.line, lower.disabled = int64(last+1), true
			a.post(func(*App) { d.breakpoints[doc.path] = append(d.breakpoints[doc.path], lower) })
			h.settle()
			move(last)
			disabled := h.shared("native.disabled.variant2") + detail
			check(disabled)
			for _, hit := range h.driver.Snapshot().Hits {
				if hit.Role == gfx.RoleStatus && hit.Label == disabled &&
					(hit.Bounds.Y < 0 || hit.Bounds.Bottom() > doc.view.LineTop(last)+doc.view.LineHeight()+2) {
					t.Fatalf("lower breakpoint preview escaped the editor: %+v, line %v", hit.Bounds, doc.view.LineTop(last))
				}
			}
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-bottom-"+tc.theme+"-"+tc.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			a.post(func(a *App) { a.selectDocument(p, other.id) })
			h.settle()
			if doc.actionPanel.hoverOpen {
				t.Fatal("the old document retained a breakpoint tooltip")
			}
			a.post(func(a *App) {
				a.openToolWindow(itemDebug)
				p.panels.breakpointsOpen = true
			})
			h.settle()
			row := h.pageHit("score.R:2")
			if !strings.Contains(row.Hint, detail) || !strings.Contains(row.Hint, h.shared("git.jumpToSource")) {
				t.Fatalf("breakpoint keyboard description lost its settings or action: %q", row.Hint)
			}
		})
	}
}

func TestVisualScienceDebugRBoundBreakpoint(t *testing.T) {
	for _, tc := range []struct{ theme, language string }{{"light", "en-US"}, {"dark", "zh-Hans"}} {
		t.Run(tc.language, func(t *testing.T) {
			h, window := scienceHarnessAtScale(t, tc.theme, tc.language, 1)
			p := h.app.project
			d := &p.debug
			s := &debugSession{id: "bound-line", ctx: p.ctx, generation: d.generation, adapterID: integrations.R.DebugAdapterID}
			d.addSession(s)
			d.state = "running"
			t.Cleanup(func() { d.removeSession(s) })
			row, doc, label := movedRBreakpointFixture(t, h, p)
			h.rightClickNamed("score.R:2")
			if !h.showsFitted(label) {
				t.Fatal("the bound line action must fit the menu")
			}
			if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := window.Screenshot(filepath.Join(dir, "openide-r-breakpoint-bound-"+tc.language+".png")); err != nil {
					t.Fatal(err)
				}
			}
			h.popupClick(label)
			if line, _ := doc.view.Caret(); line != 2 || !row.current(p) {
				t.Fatal("incorrect bound line")
			}
		})
	}
}
