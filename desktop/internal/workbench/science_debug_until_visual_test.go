//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRUntil(t *testing.T) {
	h, window, wait := scienceDebugConsoleHarness(t)
	a, p := h.app, h.app.project
	s, d := &p.science, &p.debug
	client, server := s.client, a.lspStatusServer()
	doc := openAgentContextFile(t, h, "score.R", "score <- function(x) {\n  a <- 1\n  b <- 2\n  z <- x+a+b\n  print(z)\n}\nscore(8)\nscore(20)\n# notes\n")
	wait("the shared Ark editor", func() bool { return doc.sync.opened && a.canDebugCurrentRSession(p, doc) })
	a.toggleBreakpointAt(p, doc.path, 5)
	points := slices.Clone(d.breakpoints[doc.path])
	candidate := func(line int64) *debugRUntil { return a.debugRUntilAt(p, doc, debugRGutterAt(p, doc, line)) }
	if candidate(5) != nil || candidate(6) != nil || candidate(9) != nil || candidate(10) != nil {
		t.Fatal("an occupied line, closing brace, comment or blank allowed a one-shot target")
	}
	target := candidate(2)
	if target == nil || !target.current(a, p, doc) {
		t.Fatal("missing one-shot command on executable code")
	}
	for _, change := range []func(*debugRUntil){
		func(u *debugRUntil) { u.point.revision++ }, func(u *debugRUntil) { u.point.generation++ },
		func(u *debugRUntil) { u.point.document++ }, func(u *debugRUntil) { u.console.generation++ },
		func(u *debugRUntil) { u.console.trust++ },
	} {
		old := *target
		change(&old)
		a.debugCurrentRSessionAt(p, doc, &old)
		if old.current(a, p, doc) || d.preparing || d.activeSession() != nil {
			t.Fatal("a different script or session inherited a one-shot target")
		}
	}
	d.muted = true
	if target.current(a, p, doc) {
		t.Fatal("muted target was actionable")
	}
	d.muted = false
	const draft = "unsent <- 1"
	s.panels.prompt.SetText(draft)
	// The right click targets the clicked gutter row, not the caret.
	title := i18n.SharedFormat(a.language(), "desktop.science.debug.session.until", map[string]string{"line": "2"})
	editor := h.topHit(doc.hit)
	if err := h.driver.ClickButton(editor.X+16, doc.view.LineTop(1)+doc.view.LineHeight()/2, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	wait("the temporary breakpoint menu", func() bool { return h.hasPopupItem(title) })
	if !h.shows(title) || !h.shows(h.shared("desktop.science.debug.session.untilHint")) {
		t.Error("clipped temporary breakpoint action or caution")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-until.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.sendClick(center(h.popupHit(title)))
	paused := func() bool { return d.currentRFrame() && !d.busyRLocals() && d.activeSession().breakpointWrites == 0 }
	check := func(line int) {
		t.Helper()
		if !paused() || int(debugExecutionLine(d, doc.path)) != line-1 || d.activeSession().until != nil || !slices.Equal(points, d.breakpoints[doc.path]) {
			t.Fatalf("expected a single stop on line %d with the original project points", line)
		}
	}
	wait("the temporary stop", paused)
	check(2)
	if candidate(3) != nil {
		t.Fatal("offered a second launch while paused")
	}
	// Twice through the function, then rerun with only the stored point.
	advance := func() {
		t.Helper()
		selection := d.vars.selection
		a.continueDebug(p)
		wait("the next user breakpoint", func() bool { return d.activeSession() == nil || d.vars.selection != selection && paused() })
		check(5)
	}
	finish := func() {
		t.Helper()
		selection := d.vars.selection
		a.continueDebug(p)
		wait("the same R console after the last user breakpoint", func() bool {
			return d.activeSession() == nil && !s.busy && s.debugging == nil || d.vars.selection != selection && paused()
		})
		if d.activeSession() != nil || s.client != client || a.lspStatusServer() != server || s.panels.prompt.Text() != draft || !slices.Equal(points, d.breakpoints[doc.path]) {
			t.Fatal("the script retained a temporary point or changed the console or user points")
		}
	}
	advance()
	advance()
	finish()
	a.rerunDebug(p)
	wait("rerun with the original points", paused)
	check(5)
	advance()
	finish()
}
