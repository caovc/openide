package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
)

func TestDebugRUntilReports(t *testing.T) {
	h := debugHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	const path = "score.R"
	before, requested, actual := int64(1), int64(2), int64(3)
	s := &debugSession{until: &debugRUntil{point: debugRGutterPoint{path: path, line: requested}}}
	report := core.DebugBreakpoint{SourcePath: path, RequestedLine: &before}
	if s.reportDebugRUntil(a, p, &report) || s.reportDebugRUntil(a, p, nil) {
		t.Fatal("filtered a regular point")
	}
	report.RequestedLine = &requested
	if !s.reportDebugRUntil(a, p, &report) || len(p.debug.output) != 0 {
		t.Fatal("expected a quiet pending report")
	}
	report.Verified, report.Line = true, &actual
	if !s.reportDebugRUntil(a, p, &report) || len(p.debug.output) != 1 || !strings.Contains(p.debug.output[0], "score.R:2") || !strings.Contains(p.debug.output[0], "3") {
		t.Fatal("missing temporary point relocation")
	}
	report.Verified, report.Message = false, "not executable"
	if !s.reportDebugRUntil(a, p, &report) || len(p.debug.output) != 2 || !strings.Contains(p.debug.output[1], report.Message) || len(p.debug.breakpoints) != 0 {
		t.Fatal("lost a refusal or created a stored point")
	}
}
