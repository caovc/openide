package workbench

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRExceptionFiltersPreserveCustomLabels(t *testing.T) {
	ark := &debugSession{adapterID: integrations.R.DebugAdapterID}
	for _, tc := range []struct {
		filter             core.DebugExceptionFilter
		label, description string
	}{
		{core.DebugExceptionFilter{Filter: "error", Label: "Errors", Description: "Break on uncaught R errors"}, "desktop.problems.severity.error", "desktop.science.debug.errorHint"},
		{core.DebugExceptionFilter{Filter: "warning", Label: "Warnings", Description: "Break on R warnings"}, "desktop.problems.severity.warning", "desktop.science.debug.warningHint"},
		{core.DebugExceptionFilter{Filter: "interrupt", Label: "Interrupts", Description: "Break when execution is interrupted"}, "desktop.science.debug.interrupts", "desktop.science.debug.interruptHint"},
	} {
		for _, lang := range []i18n.Language{i18n.Chinese, i18n.English} {
			label, description := debugExceptionText(lang, ark, tc.filter)
			if label != i18n.Shared(lang, tc.label) || description != i18n.Shared(lang, tc.description) ||
				lang == i18n.English && (label != tc.filter.Label || description != tc.filter.Description) {
				t.Fatalf("wrong translation of %s: %q, %q", tc.filter.Filter, label, description)
			}
		}
		unchanged := func(s *debugSession, f core.DebugExceptionFilter) {
			t.Helper()
			label, description := debugExceptionText(i18n.Chinese, s, f)
			if label != f.Label || description != f.Description {
				t.Fatalf("custom filter changed: %+v", f)
			}
		}
		unchanged(nil, tc.filter)
		unchanged(&debugSession{adapterID: "other"}, tc.filter)
		id, label, hint := tc.filter, tc.filter, tc.filter
		id.Filter, label.Label, hint.Description = "other", "Custom filter", "Only in this package"
		unchanged(ark, id)
		unchanged(ark, label)
		unchanged(ark, hint)
	}
}

func TestDebugRExceptionFiltersRejectDelayedChanges(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	owner := debugExceptionOwner{adapter: "same"}
	filter := core.DebugExceptionFilter{Filter: "warning", Label: "Warnings", Description: "Break on R warnings"}
	capabilities := &core.DebugCapabilities{ExceptionBreakpointFilters: []core.DebugExceptionFilter{filter}}
	initialize := func() {
		d.activeSession().adapterID = integrations.R.DebugAdapterID
		d.state, d.selectedThread, d.capabilities = "paused", 7, capabilities
		d.exceptions = debugExceptions{owner: owner, enabled: map[string]bool{"warning": false}}
	}
	initialize()
	late := a.changeDebugExceptionFilter(p, filter, true)
	other := &debugSession{id: "other", ctx: p.ctx, generation: d.generation}
	d.addSession(other)
	defer d.removeSession(other)
	initialize()
	late()
	h.settle()
	if len(k.filters) != 0 || d.exceptions.exceptionEnabled(filter) {
		t.Fatal("a different session received the old warning preference")
	}
	a.changeDebugExceptionFilter(p, filter, true)()
	h.settle()
	if len(k.filters) != 1 || len(k.filters[0]) != 1 || k.filters[0][0].Filter != "warning" || !k.filters[0][0].Enabled {
		t.Fatalf("missing the deliberate change: %+v", k.filters)
	}
	d.selectSession(0)
	late()
	renegotiated := a.changeDebugExceptionFilter(p, filter, true)
	d.capabilities = &core.DebugCapabilities{ExceptionBreakpointFilters: []core.DebugExceptionFilter{filter}}
	renegotiated()
	removed := a.changeDebugExceptionFilter(p, filter, true)
	d.capabilities.ExceptionBreakpointFilters = nil
	removed()
	h.settle()
	if d.exceptions.exceptionEnabled(filter) || len(k.filters) != 1 {
		t.Fatal("an expired checkbox still changed the earlier session")
	}
	d.selectSession(1)
	if !d.exceptions.exceptionEnabled(filter) {
		t.Fatal("the live session lost its warning preference")
	}
}

func TestDebugRStackCopyUsesOnlyCachedProjectLocations(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.vars.scopes[0].container.nodes[0].value = "private value"
	d.frames[0].SourcePath = filepath.Join(p.root, "models", "score.R")
	d.frames[0].Line, d.frames[0].Column = 7, 3
	d.frames[1].SourcePath = filepath.Join(p.root, "tests", "score.R")
	d.frames[1].Line = 8
	virtual := int64(123)
	d.frames = append(d.frames,
		core.DebugStackFrame{ID: 41, Name: "source('/outside/user.R')", SourcePath: filepath.Join(t.TempDir(), "secret.R"), Line: 7},
		core.DebugStackFrame{ID: 42, Name: "base::eval()", SourcePath: filepath.Join(p.root, "virtual.R"), SourceReference: &virtual, Line: 2},
		core.DebugStackFrame{ID: 43, Name: "hidden()", IsFiltered: true},
		core.DebugStackFrame{ID: 44, Name: "not\na label()"},
	)
	d.hideFiltered = true
	s := d.activeSession()
	s.bindings.scripts = map[string]debugScriptVersion{d.frames[1].SourcePath: {edited: true}}
	const message = "first\n  拟合失败\t"
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: message}
	a.invalidator.Invalidate()
	h.settle()
	h.rightClickNamed("inner()")
	h.click(center(h.popupHit(h.shared("desktop.science.debug.copyStack"))))
	unavailable := h.shared("desktop.science.debug.noProjectSource")
	stack := strings.Join([]string{
		"#1  inner()  (models/score.R:7:3)",
		"#2  outer()  (tests/score.R · " + h.shared("desktop.debug.breakpoint.changed") + ")",
		"#3  source(…)  (" + unavailable + ")",
		"#4  base::eval()  (" + unavailable + ")",
		"#6  …  (" + unavailable + ")",
	}, "\n")
	if h.driver.Clipboard() != stack || len(k.inspections) != 0 {
		t.Fatalf("unexpected frame clipboard %q", h.driver.Clipboard())
	}
	h.clickShared("desktop.science.debug.condition")
	h.clickShared("desktop.science.debug.copyWithStack")
	if h.driver.Clipboard() != message+"\n\n"+stack || len(k.inspections) != 0 {
		t.Fatal("copying the condition and stack changed the message or queried Ark")
	}
	h.driver.SetClipboard("keep")
	stale := a.copyDebugRStack(p, d.conditionDialog)
	h.key(gfx.KeyEscape)
	stale()
	for _, change := range []string{"thread", "selection", "resume", "stack", "trust", "stop"} {
		copyStack := a.copyDebugRStack(p, nil)
		switch change {
		case "thread":
			d.selectedThread++
		case "selection":
			d.vars.selection++
		case "resume":
			d.resumeID = "continue"
		case "stack":
			d.frames = append([]core.DebugStackFrame(nil), d.frames...)
		case "trust":
			p.trust.revision++
		case "stop":
			d.clearStop()
		}
		copyStack()
		d.resumeID = ""
		if h.driver.Clipboard() != "keep" || len(k.inspections) != 0 {
			t.Fatalf("the stale stack action survived a change of %s", change)
		}
	}
}

func TestDebugRStackCopyRejectsAReplacedStopUnderTheMenu(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	a.invalidator.Invalidate()
	h.settle()
	h.driver.SetClipboard("keep")
	h.rightClickNamed("inner()")
	at := center(h.popupHit(h.shared("desktop.science.debug.copyStack")))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.frames = append([]core.DebugStackFrame(nil), d.frames...)
	d.frames[0].Name = "replacement()"
	a.invalidator.Invalidate()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if h.driver.Clipboard() != "keep" || len(k.inspections) != 0 {
		t.Fatal("the old frame menu copied a new stop")
	}
	h.key(gfx.KeyEscape)
	h.rightClickNamed("replacement()")
	h.click(center(h.popupHit(h.shared("desktop.science.debug.copyStack"))))
	if !strings.Contains(h.driver.Clipboard(), "replacement()") || len(k.inspections) != 0 {
		t.Fatal("a freshly opened frame menu kept the old stack")
	}
}

func TestDebugRConditionSourceLinksOnlyToTheDisplayedProjectFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	doc := openAgentContextFile(t, h, "models/score.R", "score <- function() {\n  helper()\n}\n")
	note := openAgentContextFile(t, h, "notes.R", "other()\n")
	h.settleChain()
	debugLocalFixture(d)
	d.section = debugSectionConsole
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: "outside failure"}
	d.activeSession().captureDebugScripts(p)
	d.frames[0].SourcePath, d.frames[0].Line = filepath.Join(t.TempDir(), "external.R"), 5
	d.frames[1].SourcePath, d.frames[1].Line, d.frames[1].Column = doc.path, 2, 3
	open := func() {
		t.Helper()
		a.invalidator.Invalidate()
		h.settle()
		h.clickShared("desktop.science.debug.condition")
		if d.conditionDialog == nil || !d.conditionDialog.open {
			t.Fatal("the condition did not open")
		}
	}
	open()
	if d.conditionDialog.source != nil || d.conditionDialog.location != "" {
		t.Fatal("the dialog offered an external frame")
	}
	h.key(gfx.KeyEscape)
	d.vars.frame = 1
	d.vars.source = &scienceDebugSource{cancel: func() {}}
	open()
	if d.conditionDialog.source != nil {
		t.Fatal("the link captured the editor before the source read settled")
	}
	d.vars.cancelSource()
	a.invalidator.Invalidate()
	h.settle()
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.conditionSource", map[string]string{
		"number": "2", "location": "models/score.R:2",
	})
	at := center(h.pageHit(label).Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.vars.selection++
	a.invalidator.Invalidate()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if d.conditionDialog == nil || !h.pageHit(label).Disabled || a.selectedEditorDocument() != note || len(k.inspections) != 0 {
		t.Fatal("the old condition link navigated after the frame changed")
	}
	h.key(gfx.KeyEscape)
	open()
	h.clickNamed(label)
	h.settleChain()
	if line, col := doc.view.Caret(); d.conditionDialog != nil || line != 1 || col != 2 || a.selectedEditorDocument() != doc ||
		d.vars.frame != 1 || len(k.inspections) != 0 || d.section != debugSectionConsole || !d.showingRCondition() {
		t.Fatal("the condition link failed to return to the selected caller")
	}
}

func TestDebugRConditionInConsoleKeepsTheOutput(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	d.section = debugSectionConsole
	const message = "result missing\n未读取金额"
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: message}
	paint := func() { a.invalidator.Invalidate(); h.settle() }
	paint()
	if !h.shows("result missing") || !h.showsWrapped(h.shared("desktop.debug.consoleEmpty")) {
		t.Fatal("R paused before its first output without showing the condition")
	}
	d.addOutput("earlier result")
	paint()
	h.clickShared("desktop.science.debug.condition")
	if !h.pageHit(h.shared("desktop.science.debug.copyWithStack")).Disabled {
		t.Fatal("offered to copy a missing stack")
	}
	h.clickShared("desktop.science.debug.copyMessage")
	if h.driver.Clipboard() != message || len(k.inspections) != 0 {
		t.Fatal("copy did not use the condition from the stop")
	}
	h.key(gfx.KeyEscape)
	h.showDebugSection(h.shared("debugger.threadsAndVariables"))
	h.showDebugSection(h.shared("debugger.console"))
	if !h.shows("earlier result") || !h.shows("result missing") {
		t.Fatal("the current message obscured the console output")
	}
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{Type: "continued"}}})
	paint()
	if h.shows("result missing") || !h.shows("earlier result") || d.outputCount != 1 || len(d.output) != 1 || d.output[0] != "earlier result" {
		t.Fatal("the temporary condition changed the output history or survived continue")
	}
}

func TestDebugRConditionDialogFollowsTheStop(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.section = debugSectionThreads
	s := d.activeSession()
	thread := d.selectedThread
	const end = "尾行甲乙"
	message := "\n" + strings.Repeat("  item A\n", 600) + end
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", ThreadID: &thread, Description: message}
	title, copyLabel := h.shared("desktop.science.debug.condition"), h.shared("desktop.science.debug.copyMessage")
	paint := func() {
		a.invalidator.Invalidate()
		h.settle()
	}
	paint()
	if _, ok := h.findPageHit(title); ok {
		t.Fatal("a different debugger offered an R condition")
	}
	s.adapterID = integrations.R.DebugAdapterID
	open := func() *debugRConditionDialog {
		t.Helper()
		paint()
		h.clickNamed(title)
		if d.conditionDialog == nil || !d.conditionDialog.open || d.conditionDialog.stop != d.exceptionStop {
			t.Fatal("the condition dialog did not follow the active stop")
		}
		return d.conditionDialog
	}
	dialog := open()
	var field gfx.Hit
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Label == title && hit.Role == gfx.RoleTextField {
			field = hit
		}
	}
	if !field.ReadOnly || !field.Multiline || !field.Focusable || field.Value != message ||
		h.driver.Snapshot().Focused != field.ID || h.shows(end) {
		t.Fatal("the dialog did not focus a read-only message at its first line")
	}
	at := center(field.Bounds)
	if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: 40000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	paint()
	if !h.shows(end) {
		t.Fatal("the final line of the condition cannot be reached")
	}
	h.clickNamed(copyLabel)
	if got := h.driver.Clipboard(); got != message || len(k.inspections) != 0 {
		t.Fatalf("copy returned %d bytes and triggered %d inspections", len(got), len(k.inspections))
	}
	h.key(gfx.KeyEscape)
	if d.conditionDialog != nil {
		t.Fatal("Escape retained the dialog")
	}
	h.driver.SetClipboard("keep")
	stale := func(old *debugRConditionDialog) {
		t.Helper()
		paint()
		a.copyDebugRCondition(p, old)
		if _, ok := h.findPageHit(copyLabel); ok || d.conditionDialog != nil || h.driver.Clipboard() != "keep" {
			t.Fatal("a stale condition survived or changed the clipboard")
		}
	}
	stale(dialog)
	dialog = open()
	other := &debugSession{id: "other", generation: d.generation, ctx: p.ctx}
	d.addSession(other)
	d.selectSession(0)
	d.removeSession(other)
	stale(dialog)
	dialog = open()
	a.selectDebugThread(p, 8)
	k.request(t, h, "stackTrace")
	stale(dialog)
	a.selectDebugThread(p, thread)
	k.request(t, h, "stackTrace")
	dialog = open()
	a.debugThreadResumed(p, thread)
	stale(dialog)
	d.clearStop()
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: "new message"}
	dialog = open()
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "stopped", Reason: "exception", Description: "another stop"}}})
	k.request(t, h, "threads")
	stale(dialog)
	dialog = open()
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{Type: "continued"}}})
	stale(dialog)
	// A stop without a thread or stack can get a running state
	// notification instead of a separate continued event.
	d.state = "paused"
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: "no thread"}
	dialog = open()
	a.applyDebugUpdate(p, s, core.DebugUpdate{State: "running", Events: []core.DebugEvent{{Type: "stateChanged", State: "running"}}})
	stale(dialog)
	if d.exceptionStop != nil {
		t.Fatal("running retained a condition without a stack")
	}
}

func TestDebugRFrameLocationsKeepProjectDirectories(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.section = debugSectionThreads
	first := filepath.Join(p.root, "分析 甲", "score.R")
	second := filepath.Join(p.root, "tests", "score.R")
	other := filepath.Join(p.root+"-other", "score.R")
	single := filepath.Join(p.root, "scripts", "run.R")
	ref := int64(2)
	stack := []core.DebugStackFrame{
		{ID: 1, Name: "score()", SourcePath: first, Line: 3, Column: 9},
		{ID: 2, Name: "score()", SourcePath: second, Line: 3, Column: 9},
		{ID: 3, Name: "external()", SourcePath: other, Line: 3, Column: 9},
		{ID: 4, Name: "run()", SourcePath: single, Line: 1, Column: 1},
		{ID: 5, Name: "nested()", SourcePath: single, Line: 9, Column: 1},
		{ID: 6, Name: "generated()", SourcePath: filepath.Join(p.root, "build", "run.R"), SourceReference: &ref, Line: 1},
	}
	h.app.inspectDebugStack(p, d.selectedThread)
	request := k.request(t, h, "stackTrace")
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "stackTrace", StackFrames: stack})
	request = k.request(t, h, "scopes")
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "scopes"})
	h.settle()
	if len(d.frameFiles) != 3 || d.frameFiles[first] != "分析 甲/score.R" || d.frameFiles[second] != "tests/score.R" || d.frameFiles[other] != other {
		t.Fatalf("wrong source labels for recursion, generated files or sibling roots: %q", d.frameFiles)
	}
	for label, want := range map[string]string{
		"score() (分析 甲/score.R)": "分析 甲/score.R:3:9", "score() (tests/score.R)": "tests/score.R:3:9",
		"run()": "scripts/run.R:1:1",
	} {
		h.rightClickNamed(label)
		h.click(center(h.popupHit(h.shared("native.copyRelativeLocation"))))
		if got := h.driver.Clipboard(); got != want {
			t.Fatalf("copied %q for %s, want %q", got, label, want)
		}
	}
	h.rightClickNamed("external() (" + other + ")")
	if !h.pageHit(h.shared("native.copyRelativeLocation")).Disabled {
		t.Fatal("offered a project-relative location for a script outside the project")
	}
	h.click(center(h.popupHit(h.shared("native.copySourceLocation"))))
	if got := h.driver.Clipboard(); got != other+":3:9" || d.vars.frame != 0 || len(k.inspections) != 0 {
		t.Fatalf("copying the external location changed the inspection or returned %q", got)
	}
	d.clearStop()
	if d.frameFiles != nil || d.frameView.frame != nil {
		t.Fatal("resuming retained locations from the previous call stack")
	}
}

func TestDebugRStackKeepsManualBrowsingPerSession(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d, list := &p.debug, &p.panels.frames
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.section = debugSectionThreads
	const caller = 45
	stack := func() []core.DebugStackFrame {
		frames := make([]core.DebugStackFrame, caller+4)
		for i := range frames {
			frames[i] = core.DebugStackFrame{ID: int64(i), Name: "library", IsFiltered: true}
		}
		frames[0].Name = "warning()"
		frames[caller] = core.DebugStackFrame{ID: 90, Name: "caller()"}
		return frames
	}
	paint := func() {
		t.Helper()
		h.app.invalidator.Invalidate()
		h.settle()
		// The first declaration measures the pane. Drive the following
		// list scroll and selection paints on the virtual frame clock.
		if err := h.driver.Advance(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	check := func(label string, row int) {
		t.Helper()
		paint()
		hit, ok := h.findPageHit(label)
		if !ok || !hit.Selected || list.Selected() != row {
			first, last := list.Visible()
			t.Fatalf("missing selected %s at %d: visible %d-%d, cursor %d", label, row, first, last, list.Selected())
		}
	}
	d.frames, d.vars.frame = stack(), caller
	check("caller()", caller)
	h.clickNamed("caller()")
	h.key(gfx.KeyUp)
	if list.Selected() != caller-1 || d.vars.frame != caller || len(k.inspections) != 0 {
		t.Fatal("browsing with an arrow changed the inspected frame or evaluated a call")
	}
	// Scroll to what the unpositioned list used to show at a deep
	// condition. Repainting and refreshing locals must leave it there.
	at := center(h.pageHit("caller()").Bounds)
	if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: -40000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	paint()
	d.vars.selection++
	browsing := func() {
		t.Helper()
		paint()
		_, top := h.findPageHit("warning()")
		_, inspected := h.findPageHit("caller()")
		if !top || inspected || list.Selected() != caller-1 || d.vars.frame != caller || len(k.inspections) != 0 {
			t.Fatal("the browsed position, keyboard cursor or inspected frame changed")
		}
	}
	browsing()
	other := &debugSession{id: "second", adapterID: integrations.R.DebugAdapterID, ctx: p.ctx, generation: d.generation}
	d.addSession(other)
	defer d.removeSession(other)
	d.state, d.frames, d.vars.frame = "paused", stack(), caller
	check("caller()", caller)
	d.selectSession(0)
	browsing()
	d.selectSession(1)
	check("caller()", caller)
	h.showDebugSection(h.shared("debugger.console"))
	h.showDebugSection(h.shared("debugger.threadsAndVariables"))
	check("caller()", caller)
	d.hideFiltered = true
	check("caller()", 2)
	d.framesExpanded = true
	check("caller()", caller)
	d.selectSession(0)
	browsing()
	// A new stop may reuse both the frame ID and its row number.
	d.frames = stack()
	check("caller()", caller)
	d.frames, d.vars.frame = d.frames[:1], 0
	check("warning()", 0)
}

func TestDebugExceptionSelectsProjectRFrame(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	thread := d.selectedThread
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", ThreadID: &thread, Description: "bad score"}
	ref := int64(3)
	frames := []core.DebugStackFrame{
		{ID: 1, Name: "stop()"},
		{ID: 2, Name: "helper()", SourcePath: p.root + "-other/library.R", Line: 7},
		{ID: 3, Name: "generated()", SourcePath: filepath.Join(p.root, "gen.R"), SourceReference: &ref, Line: 1},
		{ID: 4, Name: "score()", SourcePath: filepath.Join(p.root, "models", "fit.R"), Line: 12},
		{ID: 5, Name: "caller()", SourcePath: filepath.Join(p.root, "main.R"), Line: 3},
	}
	inspect := func(frames []core.DebugStackFrame, want int) {
		t.Helper()
		h.app.inspectDebugStack(p, thread)
		stack := k.request(t, h, "stackTrace")
		deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
		scopes := k.request(t, h, "scopes")
		if d.vars.frame != want || len(d.frames) != len(frames) || scopes.FrameID == nil || *scopes.FrameID != frames[want].ID {
			t.Fatalf("selected frame %d, requested %+v, want frame %d", d.vars.frame, scopes, want)
		}
	}
	inspect(frames, 3)
	h.app.selectDebugFrame(p, 1)
	if req := k.request(t, h, "scopes"); req.FrameID == nil || *req.FrameID != 2 {
		t.Fatal("the external helper was not available for manual inspection")
	}
	inspect(frames[:3], 1)
	inspect(frames[:1], 0)
	d.activeSession().adapterID = "other"
	inspect(frames, 1)
	d.activeSession().adapterID = integrations.R.DebugAdapterID
	d.exceptionStop = nil
	inspect(frames, 0)
}

func TestDebugPauseSelectsRScriptOnlyOnStoppedThread(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	d := &p.debug
	thread := d.selectedThread
	s := d.activeSession()
	s.adapterID = integrations.R.DebugAdapterID
	d.pauseStop = &core.DebugEvent{Type: "stopped", Reason: "pause", ThreadID: &thread}
	frames := []core.DebugStackFrame{
		{ID: 1, Name: "proc.time()"},
		{ID: 2, Name: "library()", SourcePath: filepath.Join(t.TempDir(), "external.R"), Line: 2},
		{ID: 3, Name: "internal()", SourcePath: filepath.Join(p.root, "internal.R"), Line: 3, IsFiltered: true},
		{ID: 4, Name: "wrapper()", SourcePath: filepath.Join(p.root, "library", "DESCRIPTION"), Line: 3},
		{ID: 5, Name: "bounded()", SourcePath: filepath.Join(p.root, "run.R"), Line: 7},
	}
	inspect := func(frames []core.DebugStackFrame, want int) {
		t.Helper()
		h.app.inspectDebugStack(p, d.selectedThread)
		stack := k.request(t, h, "stackTrace")
		deliverInspection(h, p, stack, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
		scopes := k.request(t, h, "scopes")
		if d.vars.frame != want || scopes.FrameID == nil || *scopes.FrameID != frames[want].ID || d.showingException() {
			t.Fatalf("selected frame %d, scopes %+v, want frame %d", d.vars.frame, scopes, want)
		}
	}
	inspect(frames, 4)
	inspect(frames[:4], 0)
	s.adapterID = "other"
	inspect(frames, 0)
	s.adapterID = integrations.R.DebugAdapterID
	d.selectedThread = 8
	inspect(frames, 0)
	h.app.debugThreadResumed(p, 8)
	d.selectedThread = thread
	inspect(frames, 4)
	h.app.debugThreadResumed(p, thread)
	if d.pauseStop != nil {
		t.Fatal("resuming a paused thread left its preferred frame active")
	}
}

func TestDebugPauseRecognizesRequestedRStepOnly(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	s := p.debug.activeSession()
	for _, tc := range []struct {
		adapter, reason string
		requested, want bool
	}{
		{integrations.R.DebugAdapterID, "step", true, true},
		{integrations.R.DebugAdapterID, "step", false, false},
		{integrations.R.DebugAdapterID, "breakpoint", true, false},
		{"other", "step", true, false},
		{integrations.R.DebugAdapterID, "pause", false, true},
	} {
		s.adapterID = tc.adapter
		if tc.requested {
			s.beginPause()
			s.pause.sent = true
		}
		h.app.applyDebugUpdate(p, s, core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "stopped", Reason: tc.reason}}})
		k.request(t, h, "threads")
		if stop := p.debug.pauseStop; (stop != nil) != tc.want || stop != nil && stop.Reason != tc.reason || s.pause.id != "" {
			t.Fatalf("wrong pause for %+v: %+v", tc, stop)
		}
	}
}

func TestDebugPauseIndexPairRequiresSameUserLocation(t *testing.T) {
	p := &project{root: t.TempDir()}
	file := filepath.Join(p.root, "measure.R")
	top := core.DebugStackFrame{ID: 3, Name: "clock()[2]", SourcePath: file, Line: 5, Column: 3}
	caller := core.DebugStackFrame{ID: 4, Name: "score()", SourcePath: file, Line: 5, Column: 3}
	for _, tc := range []struct {
		first, second string
		want          bool
	}{
		{"clock()[2]", "score()", true},
		{"base::clock()[2L]", "`score [Q]`()", true},
		{"测量()[3]", "(function() {", true},
		{"visit()", "visit()", false},
		{"`clock()[2]`()", "score()", false},
		{"`[`()", "score()", false},
		{"1L[1L]", "score()", false},
		{"clock()[2]", "clock()[2]", false},
		{"clock()[2]", "<global>", false},
	} {
		f, c := top, caller
		f.Name, c.Name = tc.first, tc.second
		if rPauseIndexPair(p, f, c) != tc.want {
			t.Fatalf("wrong frame pair %+v", tc)
		}
	}
	for _, mutate := range []func(*core.DebugStackFrame){
		func(f *core.DebugStackFrame) { f.IsFiltered = true },
		func(f *core.DebugStackFrame) { f.SourceReference = &f.ID },
		func(f *core.DebugStackFrame) { f.SourcePath = filepath.Join(p.root, "other.R") },
		func(f *core.DebugStackFrame) { f.Line++ },
		func(f *core.DebugStackFrame) { f.Column++ },
	} {
		c := caller
		mutate(&c)
		if rPauseIndexPair(p, top, c) {
			t.Fatalf("unrelated caller selected: %+v", c)
		}
	}
}

func TestDebugPauseIndexPairChecksLocalsBeforeChoosing(t *testing.T) {
	for _, scenario := range []string{"caller", "own locals", "both empty", "expensive", "timed out", "thread changed"} {
		t.Run(scenario, func(t *testing.T) {
			h, p, k := deferredDebugInspections(t)
			a, d := h.app, &p.debug
			s := d.activeSession()
			s.adapterID = integrations.R.DebugAdapterID
			thread := d.selectedThread
			d.pauseStop = &core.DebugEvent{Type: "stopped", Reason: "step", ThreadID: &thread}
			path := filepath.Join(p.root, "計算.R")
			frames := []core.DebugStackFrame{
				{ID: 1, Name: "clock()[2]", SourcePath: path, Line: 5, Column: 3},
				{ID: 2, Name: "`score [Q]`()", SourcePath: path, Line: 5, Column: 3},
			}
			stack := func() {
				req := k.request(t, h, "stackTrace")
				deliverInspection(h, p, req, core.DebugOperationResult{Kind: "stackTrace", StackFrames: frames})
			}
			scope := func(index int) core.DebugInspectRequest {
				req := k.request(t, h, "scopes")
				if req.FrameID == nil || *req.FrameID != frames[index].ID {
					t.Fatalf("wrong scope for frame %d: %+v", index, req)
				}
				return req
			}
			locals := func(req core.DebugInspectRequest, ref int64, present bool) {
				deliverInspection(h, p, req, core.DebugOperationResult{Kind: "scopes", Scopes: []core.DebugScope{{PresentationHint: "locals", VariablesReference: ref, Expensive: scenario == "expensive"}}})
				if scenario == "expensive" {
					return
				}
				values := k.request(t, h, "variables")
				if values.VariablesReference == nil || *values.VariablesReference != ref || values.Count == nil || *values.Count != 1 {
					t.Fatalf("wanted one local, got %+v", values)
				}
				result := core.DebugOperationResult{Kind: "variables"}
				if present {
					result.Variables = []core.DebugVariable{{Name: "marker", Value: "7"}}
				}
				deliverInspection(h, p, values, result)
			}
			a.inspectDebugStack(p, thread)
			stack()
			first := scope(0)
			want := 0
			switch scenario {
			case "timed out":
				expireDebugInspection(t, h, p, first)
				deliverInspection(h, p, first, core.DebugOperationResult{Kind: "scopes"})
			case "thread changed":
				a.selectDebugThread(p, 8)
				deliverInspection(h, p, first, core.DebugOperationResult{Kind: "scopes"})
				stack()
			case "own locals", "expensive":
				locals(first, 11, true)
			default:
				locals(first, 11, false)
				locals(scope(1), 12, scenario == "caller")
				if scenario == "caller" {
					want = 1
				}
			}
			active := scope(want)
			if len(d.frames) != 2 || d.vars.frame != want || d.vars.failure != "" {
				t.Fatalf("wrong final selection: %d %s", d.vars.frame, d.vars.failure)
			}
			if scenario == "caller" {
				a.activateDebugFrame(p, s, d.vars.selection, 0)
				deliverInspection(h, p, active, core.DebugOperationResult{Kind: "scopes"})
				scope(0)
				if d.vars.frame != 0 {
					t.Fatal("explicit choice did not keep the indexed frame selected")
				}
			}
		})
	}
}
