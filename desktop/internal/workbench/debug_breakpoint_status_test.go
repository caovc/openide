package workbench

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestDebugRInlineBlockNeedsRealBraces(t *testing.T) {
	for _, tc := range []struct {
		above, target string
		want          bool
	}{
		{"f <- function() { 1 }", "answer <- f()", true},
		{"if(TRUE) { 净额 <- 42 } # tax", "  print(净额)", true},
		{"f <- function() { if(TRUE) {x} }", "print(1)", true},
		{"if(TRUE) {\n  x <- 1\n}", "print(x)", false},
		{"if(TRUE) { x <- 1 }\n", "print(x)", false},
		{"if(TRUE) { x <- 1 }", "  }", false},
		{"if(TRUE) { x <- 1 }", "  # comment", false},
		{"x <- 1 # { comment }", "print(x)", false},
		{"x <- \"{ text }\"", "print(x)", false},
		{"x <- 'open\n{ text }'", "print(x)", false},
		{"x <- r\"---(\n{ text })---\"", "print(x)", false},
		{"x <- `{foo}`", "print(x)", false},
		{"x <- a %{}% b", "print(x)", false},
		{strings.Repeat("x", 4097) + "{}", "print(x)", false},
		{strings.Repeat("#", 128<<10) + "\nf <- function(x) {x}", "f(1)", false},
	} {
		text := rope.FromString(tc.above + "\n" + tc.target)
		if got := debugInlineBlockBefore(text, int64(text.LineCount())); got != tc.want {
			t.Errorf("after %.42q on %q: %t, want %t", tc.above, tc.target, got, tc.want)
		}
	}
}

func TestDebugRInlineBlockExplainsOnlyAnActualRejection(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	doc := openAgentContextFile(t, h, "inline.R", "f <- function(x) { x + 1 }\nanswer <- f(41)\n")
	debugLocalFixture(d)
	session := d.activeSession()
	session.captureDebugScripts(p)
	requested, bound := int64(2), int64(1)
	point := debugBreakpoint{line: requested}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: {point}}
	report := func(verified bool, message string, line *int64) {
		t.Helper()
		a.applyDebugUpdate(p, session, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{
			Type: "breakpoint", Breakpoint: &core.DebugBreakpoint{SourcePath: doc.path, RequestedLine: &requested, Line: line, Verified: verified, Message: message},
		}}})
	}
	check := func(want string) {
		t.Helper()
		if got, _ := a.breakpointStatus(p, doc.path, point); got != want {
			t.Fatalf("status %q, want %q", got, want)
		}
	}
	hint := h.shared("desktop.science.debug.inlineBrace")
	report(false, "not executable", &requested)
	check("not executable")
	report(false, debugArkClosingBrace, &bound)
	check(debugArkClosingBrace)
	report(false, debugArkClosingBrace, &requested)
	report(false, debugArkClosingBrace, &requested)
	check(debugArkClosingBrace + "\n" + hint)
	report(false, debugArkClosingBrace, &bound)
	check(debugArkClosingBrace)
	report(false, debugArkClosingBrace, nil)
	check(debugArkClosingBrace + "\n" + hint)
	console := strings.Join(d.output, "\n")
	if strings.Count(console, hint) != 1 || strings.Count(console, debugArkClosingBrace) != 1 ||
		session.bindings.reports[doc.path][requested].Message != debugArkClosingBrace {
		t.Fatal("lost Ark's reason or repeated its guidance")
	}
	report(true, "", &requested)
	check(h.shared("desktop.debug.breakpoint.verified"))
	report(false, "not executable", &requested)
	check("not executable")
}

func TestDebugBreakpointStatusKeepsShortestDistinctSuffix(t *testing.T) {
	base := t.TempDir()
	p := &project{root: filepath.Join(base, "study")}
	p.debug.breakpoints = make(map[string][]debugBreakpoint)
	long := "scripts/common/model/long/directory/"
	want := map[string]string{
		long + "甲/model/score.R": "…/甲/model/score.R",
		long + "乙/model/score.R": "…/乙/model/score.R",
		long + "tests/score.R":   "…/tests/score.R",
		"model/score.R":          "model/score.R",
		"score.R":                "",
		"scripts/unique.R":       "",
	}
	for name := range want {
		path := filepath.Join(p.root, filepath.FromSlash(name))
		p.debug.breakpoints[path] = []debugBreakpoint{{line: 2}, {line: 7}}
	}
	external := filepath.Join(base, "private", "score.R")
	p.debug.breakpoints[external] = []debugBreakpoint{{line: 4}}
	for _, row := range debugBreakpointList(p) {
		if row.path == external {
			if row.file != external || !strings.HasSuffix(row.short, "/…/private/score.R") {
				t.Fatalf("lost the external path: %+v", row)
			}
			continue
		}
		relative, _ := projectRelative(p.root, row.path)
		if row.short != want[relative] {
			t.Fatalf("%q: short label %q, want %q", relative, row.short, want[relative])
		}
	}
}

func TestDebugBreakpointStatusQualifiesOnlyCollidingRScripts(t *testing.T) {
	base := t.TempDir()
	p := &project{root: filepath.Join(base, "report")}
	inside := filepath.Join(p.root, "models", "run.R")
	outside := filepath.Join(base, "report-other", "models", "run.R")
	top := filepath.Join(p.root, "run.R")
	other := filepath.Join(p.root, "nested", "helper.R")
	goA := filepath.Join(p.root, "src", "main.go")
	goB := filepath.Join(p.root, "cmd", "main.go")
	p.debug.breakpoints = map[string][]debugBreakpoint{
		inside:  {{line: 2}, {line: 9}},
		top:     {{line: 2}},
		outside: {{line: 2}},
		other:   {{line: 2}},
		goA:     {{line: 4}},
		goB:     {{line: 6}},
		filepath.Join(p.root, "unused", "helper.R"): nil,
	}
	want := map[string]string{
		inside: "models/run.R", top: "run.R", outside: outside,
		other: "helper.R", goA: "main.go", goB: "main.go",
	}
	rows := debugBreakpointList(p)
	if len(rows) != 7 {
		t.Fatalf("wrong row count: %d", len(rows))
	}
	for i, row := range rows {
		if row.file != want[row.path] || p.debugBreakpointFile(row.path, nil) != row.file {
			t.Fatalf("inconsistent display path: %+v", row)
		}
		if i > 0 && (rows[i-1].path > row.path || rows[i-1].path == row.path && rows[i-1].breakpoint.line >= row.breakpoint.line) {
			t.Fatalf("qualifying paths reordered the stored locations: %+v", rows)
		}
	}
	s := &debugSession{}
	line := int64(2)
	for i, path := range []string{inside, outside, top} {
		s.reportBreakpoint(p, &core.DebugBreakpoint{SourcePath: path, RequestedLine: &line, Message: "unreachable"})
		if len(p.debug.output) != i+1 || !strings.Contains(p.debug.output[i], want[path]+":2  unreachable") {
			t.Fatalf("ambiguous refusal: %q", p.debug.output)
		}
	}
	delete(p.debug.breakpoints, top)
	delete(p.debug.breakpoints, outside)
	if got := p.debugBreakpointFile(inside, nil); got != "run.R" {
		t.Fatalf("two lines of the same script require no directory: %q", got)
	}
}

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

func TestDebugRBreakpointAddedAfterLoad(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	s := d.activeSession()
	doc := openDebugRLocalScript(t, h, "score.R", "x <- 1\ny <- x+1\nprint(y)\n")
	s.captureDebugScripts(p)
	point := debugBreakpoint{line: 3}
	d.breakpoints = map[string][]debugBreakpoint{doc.path: {point}}
	check := func(want string) {
		t.Helper()
		if got, _ := a.breakpointStatus(p, doc.path, point); got != want {
			t.Fatalf("pending breakpoint: %q, expected %q", got, want)
		}
	}
	report := core.DebugBreakpoint{SourcePath: doc.path, RequestedLine: &point.line, Line: &point.line}
	s.reportBreakpoint(p, &report)
	pending := h.shared("desktop.debug.breakpoint.pending")
	check(pending)
	s.replacingRBreakpoints(d, doc.path)
	check(pending)
	d.frames[1].SourcePath = doc.path
	s.replacingRBreakpoints(d, doc.path)
	late := h.shared("desktop.science.debug.breakpointAfterLoad")
	check(late)
	if text := a.debugBreakpointHover(p, doc, 2); text != late {
		t.Fatalf("missing gutter guidance: %q", text)
	}
	report.Message = "cannot bind"
	s.reportBreakpoint(p, &report)
	check(report.Message)
	report.Message, report.Verified = "", true
	s.reportBreakpoint(p, &report)
	check(h.shared("desktop.debug.breakpoint.verified"))
	// While the file is no longer the selected frame, a prior verification
	// still establishes that Ark already loaded this source.
	d.frames = nil
	delete(s.bindings.replacedR, doc.path)
	s.replacingRBreakpoints(d, doc.path)
	report.Verified = false
	s.reportBreakpoint(p, &report)
	check(late)
	d.muted = true
	check("")
	d.muted = false
	s.adapterID = "other"
	check(pending)
	debugLocalFixture(d)
	delete(d.breakpoints, doc.path)
	s.replacingRBreakpoints(d, doc.path)
	if s.bindings.replacedR[doc.path] {
		t.Fatal("retained a path after its last breakpoint was removed")
	}
}
