package workbench

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Editor, project and debugger toolbars can all have a More button.
func debugRMoreMenuPoint(t *testing.T, h *harness) gfx.Point {
	t.Helper()
	more := h.shared("native.moreActions")
	bar := h.pageHit(h.shared("native.viewBreakpoints")).Bounds
	var target gfx.Point
	for _, hit := range h.driver.Snapshot().Hits {
		at := center(hit.Bounds)
		if hit.Label == more && !hit.IsLabel && at.X > bar.Right() && at.Y >= bar.Y && at.Y < bar.Bottom() && (target.X == 0 || at.X < target.X) {
			target = at
		}
	}
	if target.X == 0 {
		t.Fatal("missing debugger toolbar menu")
	}
	return target
}

func TestDebugRStackFoldingMenuRequiresR(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	h.app.invalidator.Invalidate()
	h.settle()
	h.click(debugRMoreMenuPoint(t, h))
	if !p.panels.debugMoreOpen {
		t.Fatal("the debugger menu did not open")
	}
	if _, shown := h.findPageHit(h.shared("desktop.science.debug.foldNonProject")); shown {
		t.Fatal("another adapter showed the R view preference")
	}
	h.key(gfx.KeyEscape)
}

func TestDebugRStackFoldingUsesOnlyCachedProjectLocations(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	virtual := int64(9)
	d.frames = []core.DebugStackFrame{
		{ID: 1, Name: "warning()", IsFiltered: true},
		{ID: 2, Name: "library()", SourcePath: filepath.Join(p.root+"-other", "lib.R"), Line: 8},
		{ID: 3, Name: "generated()", SourcePath: filepath.Join(p.root, "virtual.R"), Line: 1, SourceReference: &virtual},
		{ID: 4, Name: "caller()", SourcePath: filepath.Join(p.root, "src", "demo.R"), Line: 2, Column: 6},
		{ID: 5, Name: "base::eval()"},
	}
	d.hideFiltered = true
	d.vars.frame = 3
	selection := d.vars.selection
	original := slices.Clone(d.frames)
	a.invalidator.Invalidate()
	h.settle()
	if d.foldRExternal || len(d.frameRows) != 5 {
		t.Fatal("the new session hid R calls by default")
	}
	toggle := func() {
		t.Helper()
		h.click(debugRMoreMenuPoint(t, h))
		h.click(center(h.popupHit(h.shared("desktop.science.debug.foldNonProject"))))
	}
	toggle()
	want := []debugFrameRow{{frame: 0}, {frame: 1, hidden: 2}, {frame: 3}, {frame: 4, hidden: 1}}
	if !slices.Equal(d.frameRows, want) || p.panels.frames.Selected() != 2 || !h.pageHit("caller()").Selected {
		t.Fatalf("wrong folded stack or cursor: %+v, %d", d.frameRows, p.panels.frames.Selected())
	}
	unavailable := h.shared("desktop.science.debug.noProjectSource")
	stack := "#1  warning()  (" + unavailable + ")\n#4  caller()  (src/demo.R:2:6)"
	if got := a.debugRStackText(p); got != stack {
		t.Fatalf("clipboard did not follow the visible frame numbers: %q", got)
	}
	folded := i18n.SharedFormat(a.language(), "desktop.debug.filteredFrames", map[string]string{"count": "2"})
	h.clickNamed(folded)
	if !d.framesExpanded || len(d.frameRows) != 5 || !strings.Contains(a.debugRStackText(p), "#2  library()") {
		t.Fatal("the hidden calls were not restored")
	}
	toggle()
	if d.foldRExternal || d.frameExternal != nil || len(d.frameRows) != 5 || !slices.Equal(d.frames, original) ||
		d.vars.selection != selection || d.vars.frame != 3 || len(k.inspections) != 0 {
		t.Fatal("folding changed the inspection, original stack or frame selection")
	}
}

func TestDebugRStackFoldingStaysWithItsSession(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.vars.frame = 1
	d.frames = append(d.frames, core.DebugStackFrame{ID: 3, Name: "library()"})
	stale := a.toggleDebugRFrameFolding(p)
	other := &debugSession{id: "second", adapterID: integrations.R.DebugAdapterID, ctx: p.ctx, generation: d.generation}
	d.addSession(other)
	defer d.removeSession(other)
	stale()
	if d.foldRExternal {
		t.Fatal("another session inherited the old menu action")
	}
	d.selectSession(0)
	stale()
	if d.foldRExternal {
		t.Fatal("a menu click survived a session round trip")
	}
	a.toggleDebugRFrameFolding(p)()
	if d.foldedFrame(0) || d.foldedFrame(1) || !d.foldedFrame(2) {
		t.Fatal("the current external frame was hidden, or an unselected one was left visible")
	}
	d.clearStop()
	if d.frameExternal != nil || !d.foldRExternal || len(k.inspections) != 0 {
		t.Fatal("resuming kept frame locations, changed the session preference or issued a request")
	}
}
