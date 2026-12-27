package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugRBreakpointOverlap(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	doc := openAgentContextFile(t, h, "score.R", "score <- function(x) {\n\n  sum(\n    x,\n    1\n  )\n}\n")
	debugLocalFixture(d)
	s := d.activeSession()
	s.captureDebugScripts(p)
	points := []debugBreakpoint{{line: 2, condition: "FALSE"}, {line: 3}, {line: 4, logMessage: "x={x}"}, {line: 5, disabled: true}, {line: 6, hitCondition: "3"}}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: points}
	report := func(requested, actual int64, verified bool) {
		b := &core.DebugBreakpoint{SourcePath: doc.path, RequestedLine: &requested, Verified: verified}
		if actual > 0 {
			b.Line = &actual
		}
		a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "breakpoint", Breakpoint: b}}})
	}
	warning := a.rBreakpointOverlap(3)
	check := func(i int, lines string) {
		t.Helper()
		label, color := a.breakpointStatus(p, doc.path, points[i])
		if lines == "" {
			if strings.Contains(label, warning) {
				t.Fatalf("spurious overlap: %q", label)
			}
			return
		}
		if color != a.colors.Warning || !strings.Contains(label, warning) || !strings.Contains(label, lines) {
			t.Fatalf("missing overlap for %d: %q", points[i].line, label)
		}
	}
	report(4, 3, true)
	report(4, 3, true)
	report(5, 3, true)  // disabled
	report(3, 0, false) // pending
	check(2, "")
	report(3, 0, true) // the requested line
	report(6, 3, true)
	report(2, 3, true)
	report(2, 3, true)
	for _, i := range []int{0, 1, 2, 4} {
		check(i, "2 / 3 / 4 / 6")
	}
	if text := strings.Join(d.output, "\n"); strings.Count(text, warning) != 1 || strings.Contains(text, "FALSE") || strings.Contains(text, "x={x}") {
		t.Fatalf("unexpected console notice: %s", text)
	}
	if hover := a.debugBreakpointHover(p, doc, 3); !strings.Contains(hover, "x={x}") || !strings.Contains(hover, warning) {
		t.Fatalf("lost the configured log and notice: %q", hover)
	}
	report(4, 4, true)
	report(2, 3, false)
	check(1, "3 / 6")
	report(6, 7, true)
	check(1, "")
	report(6, 3, true)
	d.muted = true
	check(1, "")
	d.muted = false
	s.bindings.scripts[doc.path] = debugScriptVersion{edited: true}
	check(1, "")
}

func TestDebugROrdinaryBreakpointsNeedNoGroups(t *testing.T) {
	points := []debugBreakpoint{{line: 2}, {line: 3}, {line: 4, disabled: true, condition: "FALSE"}}
	var b debugBreakpointStatus
	line := int64(3)
	for _, point := range points[:2] {
		b.groupRPoint("score.R", points, point, core.DebugBreakpoint{}, core.DebugBreakpoint{Verified: true, Line: &line})
	}
	if b.rGroups["score.R"] != nil {
		t.Fatal("ordinary stops should keep their verified locations only")
	}
}
