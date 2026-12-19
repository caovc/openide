package workbench

import (
	"path/filepath"
	"testing"

	"github.com/caovc/openide/integrations"
)

func TestDebugHitCountUsesArkSyntaxForR(t *testing.T) {
	p := new(project)
	edit := debugBreakpointEdit{path: "score.Rscript"}
	for _, raw := range []string{"", " ", "0", "003", "+3", " 3 ", "4294967296", "18446744073709551615"} {
		edit.hitCondition = raw
		if !edit.validHitCount(p) {
			t.Errorf("rejected supported hit count %q", raw)
		}
	}
	for _, raw := range []string{"-1", "==3", ">= 5", "2.5", "1e3", "x > 1", "+", "18446744073709551616"} {
		edit.hitCondition = raw
		if edit.validHitCount(p) {
			t.Errorf("accepted unsupported hit count %q", raw)
		}
	}
	edit.path, edit.hitCondition = "score.go", ">= 5"
	if !edit.validHitCount(p) {
		t.Fatal("R syntax applied to a different source language")
	}
	edit.path = "score.R"
	s := &debugSession{adapterID: "other"}
	p.debug.addSession(s)
	if !edit.validHitCount(p) {
		t.Fatal("R syntax applied to a different active adapter")
	}
	s.adapterID = integrations.R.DebugAdapterID
	if edit.validHitCount(p) {
		t.Fatal("Ark accepted the generic comparison example")
	}
	edit.path = "score.go"
	if !edit.validHitCount(p) {
		t.Fatal("an R session changed the hit count rules of another language")
	}
}

func TestDebugHitCountEditorPreservesInvalidRInput(t *testing.T) {
	h := debugHarness(t)
	p := openDebugPanel(t, h, t.TempDir())
	a := h.app
	path := filepath.Join(p.root, "score.R")
	a.toggleBreakpointAt(p, path, 4)
	a.openBreakpointEdit(p, path, 4)
	edit := &p.debug.breakpointEdit
	edit.condition, edit.hitCondition, edit.logMessage = "i %% 2 == 0", ">= 3", "even {i}"
	h.redraw()
	save := a.text.Debug.Breakpoint.Save
	if !h.pageHit(save).Disabled || !h.showsWrapped(h.shared("desktop.science.debug.hitCountInvalid")) {
		t.Fatal("the editor did not explain the invalid R hit count")
	}
	a.saveBreakpointEdit(p)
	if !edit.open || edit.hitCondition != ">= 3" || p.debug.breakpoints[path][0].condition != "" {
		t.Fatal("saving an invalid count closed the editor or changed the active breakpoint")
	}
	edit.hitCondition = " 3 "
	h.redraw()
	if h.pageHit(save).Disabled || !h.showsWrapped(h.shared("desktop.science.debug.hitCountHint")) {
		t.Fatal("the corrected count did not restore Save and the R matching rule")
	}
	h.click(center(h.pageHit(save).Bounds))
	points := sourceBreakpoints(p.debug.breakpoints[path])
	if edit.open || len(points) != 1 || points[0].HitCondition != "3" || points[0].Condition != "i %% 2 == 0" || points[0].LogMessage != "even {i}" {
		t.Fatalf("incorrect saved breakpoint: %+v", points)
	}
}
