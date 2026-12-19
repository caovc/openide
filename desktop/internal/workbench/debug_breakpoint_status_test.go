package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestDebugBreakpointStatusUsesCoreBinding(t *testing.T) {
	h, p := pausedDebugSession(t)
	defer releaseLaunchedDebug(h, p)
	a, d := h.app, &p.debug
	source := d.frames[0].SourcePath
	requested, bound := int64(2), int64(3)
	d.breakpoints = map[string][]debugBreakpoint{source: {{line: requested}}}
	h.clickNamed(h.shared("native.viewBreakpoints"))
	report := func(b core.DebugBreakpoint) {
		t.Helper()
		a.post(func(a *App) {
			a.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
				Type: "breakpoint", Breakpoint: &b,
			}}})
		})
		h.settle()
	}
	b := core.DebugBreakpoint{ID: 1, SourcePath: source, RequestedLine: &requested, Line: &requested, Message: "fixture non-executable"}
	report(b)
	if !h.shows(b.Message) {
		t.Fatal("the breakpoints dialog omitted the adapter's reason")
	}
	b.Verified, b.Message, b.Line = true, "", &bound
	report(b)
	location := i18n.SharedFormat(a.language(), "desktop.debug.breakpoint.moved", map[string]string{"line": "3"})
	if h.shows("fixture non-executable") || !h.shows(location) {
		t.Fatal("the updated runtime position did not replace the old reason")
	}
	if points := d.breakpoints[source]; len(points) != 1 || points[0].line != requested {
		t.Fatalf("runtime position overwrote the requested breakpoint: %+v", points)
	}
	// A function breakpoint and an obsolete line report must not attach to
	// the current source request just because the resolved lines coincide.
	b.Verified, b.Message, b.RequestedLine = false, "unrelated", nil
	report(b)
	b.RequestedLine = &bound
	report(b)
	if h.shows(b.Message) || !h.shows(location) {
		t.Fatal("an unrelated report replaced the active binding")
	}
	a.setBreakpointEnabled(p, source, requested, false)
	b.RequestedLine = &requested
	report(b)
	if h.shows(location) || h.shows(b.Message) {
		t.Fatal("a disabled breakpoint retained a runtime binding")
	}
}

func TestDebugBreakpointStatusBelongsToReportingSession(t *testing.T) {
	p := &project{}
	a := &App{project: p}
	const source = "score.R"
	requested, bound := int64(2), int64(3)
	d := &p.debug
	d.breakpoints = map[string][]debugBreakpoint{source: {{line: requested}}}
	parent := &debugSession{id: "parent"}
	child := &debugSession{id: "child", parent: parent}
	d.addSession(parent)
	d.addSession(child)
	report := func(s *debugSession, verified bool, reason string) {
		a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{
			Type: "breakpoint", Breakpoint: &core.DebugBreakpoint{
				SourcePath: source, RequestedLine: &requested, Line: &bound, Verified: verified, Message: reason,
			},
		}}})
	}
	report(child, true, "")
	report(parent, false, "unreachable")
	report(parent, false, "unreachable")
	if d.activeSession() != child || !child.bindings.reports[source][requested].Verified || len(d.output) != 0 {
		t.Fatal("the parent's refusal leaked into the child")
	}
	d.selectSession(0)
	if got := parent.bindings.reports[source][requested].Message; got != "unreachable" {
		t.Fatalf("parent lost its own status: %q", got)
	}
	if len(d.output) != 1 || !strings.Contains(d.output[0], "score.R:2") || !strings.Contains(d.output[0], "unreachable") {
		t.Fatalf("a script that exits immediately should leave one refusal: %v", d.output)
	}
	d.muted = true
	report(parent, true, "")
	if parent.bindings.reports[source][requested].Verified {
		t.Fatal("a report received while muted changed the active binding")
	}
}
