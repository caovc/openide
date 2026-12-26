//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestVisualScienceDebugRInlineBlockRejection(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "inline.R", `study <- function() {
  temp <- function(x) { x+1 }
  result <- temp(41)
  browser()
  cat("answer=",result,"\n",sep="")
}
study()
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	a.toggleBreakpointAt(p, doc.path, 3)
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the explicit stop after the rejected breakpoint", func() bool {
		return d.hasLocalFrame() && debugExecutionLine(d, doc.path) == 3 && d.vars.source == nil
	})
	hint := h.shared("desktop.science.debug.inlineBrace")
	status := debugArkClosingBrace + "\n" + hint
	if got := a.debugBreakpointHover(p, doc, 2); got != status {
		t.Fatalf("missing original refusal or recovery advice: %q", got)
	}
	var editor gfx.Rect
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.ID == doc.hit {
			editor = hit.Bounds
		}
	}
	if editor.Width == 0 {
		t.Fatal("missing script editor")
	}
	if err := h.driver.Move(editor.X+16, doc.view.LineTop(2)+doc.view.LineHeight()/2); err != nil {
		t.Fatal(err)
	}
	wait("the complete breakpoint diagnosis", func() bool { return visibleDebugBreakpointStatus(h, status) })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-inline-breakpoint.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the script to finish", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, "\n"); !strings.Contains(out, "answer=42") || !strings.Contains(out, debugArkClosingBrace) || strings.Count(out, hint) != 1 {
		t.Fatalf("wrong result or missing refusal after exit: %s", out)
	}
}

// Ark can stop in code sourced from a project file or from a temporary
// file. Follow the user's caller in the latter case and keep the actual
// throwing frame available for inspection.
func TestVisualScienceDebugRConditionFrames(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	inside := filepath.Join(p.root, "inside.R")
	if err := os.WriteFile(inside, []byte(`project_step <- function() {
  marker <- 13
  warning("inside warning\n拟合失败\n  x 不是有限值")
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	doc := openAgentContextFile(t, h, "caller.R", `caller <- function() {
  marker <- 7
  source("inside.R", local = TRUE, keep.source = TRUE)
  project_step()
  ext <- tempfile(fileext = ".R")
  writeLines(c("external_step <- function() {", "  marker <- 77", "  stop('outside error\\n缺少列\\t净额')", "}"), ext)
  source(ext, local = TRUE, keep.source = TRUE)
  external_step()
}
caller()
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R editor", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	a.toggleBreakpointAt(p, doc.path, 2)
	// Use the editor menu's Current File action, with the language
	// server still attached to the visible R document.
	at := center(h.topHit(doc.hit))
	if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	label := i18n.SharedFormat(a.language(), "desktop.contextMenu.debugFile", map[string]string{"name": doc.name})
	choice := center(h.popupHit(label))
	if err := h.driver.Click(choice.X, choice.Y); err != nil {
		t.Fatal(err)
	}
	stopped := func() bool { return d.state == "paused" && debugExecutionLine(d, doc.path) == 1 }
	wait("the initial R breakpoint", stopped)
	first := d.activeSession()
	a.setDebugException(p, "warning", true)
	a.setDebugException(p, "error", true)
	a.rerunDebug(p)
	wait("the configured session", func() bool { return d.activeSession() != first && stopped() })
	a.continueDebug(p)
	const warning = "inside warning\n拟合失败\n  x 不是有限值"
	const problem = "outside error\n缺少列\t净额"
	wait("the warning in the project helper", func() bool {
		return d.showingException() && d.exceptionStop.Description == warning && debugExecutionLine(d, inside) == 2
	})
	d.watch.input = "marker"
	a.addDebugWatch(p)
	watched := func(value string) bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == value }
	hasMarker := func(value string) bool {
		for _, node := range d.vars.flatten() {
			if node.name == "marker" && node.value == value {
				return watched(value)
			}
		}
		return false
	}
	wait("the helper's marker", func() bool { return hasMarker("13") })
	// The selected frame should reveal the helper without a click even
	// though the file had no tab or breakpoint when the session began.
	wait("the helper's execution line", func() bool {
		helper := p.docs.byPath(inside)
		if helper == nil || a.selectedEditorDocument() != helper || helper.debugGutter.execution != 2 {
			return false
		}
		line, _ := helper.view.Caret()
		return line == 2
	})
	helper := p.docs.byPath(inside)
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
	capture("openide-r-helper-source.png")
	checkCondition := func(message, screenshot string) {
		t.Helper()
		target, location, line := helper, "inside.R:3", 2
		if message == problem {
			target, location, line = doc, "caller.R:8", 7
		}
		target.view.GoToNavigation(0, 0, false)
		index, selection := d.vars.frame, d.vars.selection
		class := ""
		if d.activeSession().adapter.supportsArkConditionInfo() {
			class = "simpleWarning"
			if message == problem {
				class = "simpleError"
			}
			if !d.negotiatedArkConditionInfo() {
				t.Fatal("the R adapter did not negotiate exceptionInfo")
			}
		}
		source := i18n.SharedFormat(a.language(), "desktop.science.debug.conditionSource", map[string]string{
			"number": strconv.Itoa(index + 1), "location": location,
		})
		clickPausedDebugControl(t, h, h.shared("desktop.science.debug.condition"))
		wait("the full R condition", func() bool {
			_, ok := h.findPageHit(h.shared("desktop.science.debug.copyMessage"))
			link, found := h.findPageHit(source)
			return ok && found && !link.Disabled && d.conditionDialog != nil && d.conditionDialog.message.Text() == message && d.conditionDialog.class == class
		})
		capture(screenshot)
		clickPausedDebugControl(t, h, h.shared("desktop.science.debug.copyMessage"))
		wait("the unmodified R message", func() bool { return h.driver.Clipboard() == message })
		clickPausedDebugControl(t, h, h.shared("desktop.science.debug.copyWithStack"))
		wait("the message with the current R stack", func() bool {
			return strings.HasPrefix(h.driver.Clipboard(), message+"\n\n#1  ")
		})
		stack := h.driver.Clipboard()
		if !strings.Contains(stack, "caller.R:") || strings.Contains(stack, p.root) || strings.Contains(stack, "marker =") ||
			message == warning && !strings.Contains(stack, "inside.R:3:") ||
			message == problem && !strings.Contains(stack, "external_step") {
			t.Fatalf("wrong source or frame for the condition: %q", stack)
		}
		clickPausedDebugControl(t, h, source)
		wait("the selected frame's project location", func() bool {
			row, _ := target.view.Caret()
			return d.conditionDialog == nil && d.vars.source == nil && row == line && a.selectedEditorDocument() == target
		})
		if d.vars.frame != index || d.vars.selection != selection || h.driver.Clipboard() != stack || !d.showingRCondition() {
			t.Fatal("returning from a condition changed its frame, message or copied stack")
		}
	}
	checkCondition(warning, "openide-r-condition-warning.png")
	clickFrame := func(path string, line int, marker string) {
		t.Helper()
		for i, frame := range d.frames {
			if frame.SourcePath != path || frame.Line != int64(line) {
				continue
			}
			at := center(h.pageHit(frame.Name).Bounds)
			if err := h.driver.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			wait("the clicked frame's source, locals and watch", func() bool {
				target := p.docs.byPath(path)
				if target == nil {
					return false
				}
				row, col := target.view.Caret()
				return d.vars.frame == i && a.selectedEditorDocument() == target && target.debugGutter.execution == row &&
					row == line-1 && col == int(max(1, frame.Column)-1) && hasMarker(marker)
			})
			return
		}
		t.Fatalf("missing frame for %s:%d", filepath.Base(path), line)
	}
	clickFrame(doc.path, 4, "7")
	a.closeDocument(p, helper.id)
	wait("the unmodified helper to close", func() bool { return p.docs.byPath(inside) == nil })
	clickFrame(inside, 3, "13")
	if p.docs.byPath(inside) == helper {
		t.Fatal("the unchanged helper did not reopen")
	}
	helper = p.docs.byPath(inside)
	a.post(func(a *App) {
		if !helper.view.ApplyEdit(editorview.Edit{Text: "# shifted\n"}, true) {
			t.Error("helper edit refused")
		}
	})
	wait("the obsolete helper location to disappear", func() bool {
		return helper.dirty() && helper.debugGutter.execution < 0 && h.showsFitted(h.shared("desktop.debug.breakpoint.changed"))
	})
	if !watched("13") || d.activeSession().sourceEdited(doc) {
		t.Fatal("editing a helper changed the running frame or invalidated its caller")
	}
	capture("openide-r-helper-edited.png")
	clickPausedDebugControl(t, h, h.shared("debugger.console"))
	wait("the warning in the console tab", func() bool {
		_, ok := h.findPageHit(h.shared("desktop.science.debug.condition"))
		return d.section == debugSectionConsole && ok && h.shows("inside warning")
	})
	a.continueDebug(p)
	wait("the project caller of the external error", func() bool {
		return d.section == debugSectionConsole && d.showingException() && d.exceptionStop.Description == problem &&
			a.selectedEditorDocument() == doc && doc.debugGutter.execution == 7 && watched("7")
	})
	capture("openide-r-condition-console.png")
	checkCondition(problem, "openide-r-condition-error.png")
	clickPausedDebugControl(t, h, h.shared("debugger.threadsAndVariables"))
	wait("the caller's actual variables again", func() bool {
		_, ok := h.findPageHit("marker = 7")
		return d.section == debugSectionThreads && ok && hasMarker("7")
	})
	external := -1
	for i, f := range d.frames {
		if strings.Contains(f.Name, "external_step") {
			external = i
			break
		}
	}
	if external < 0 {
		t.Fatal("lost the frame that raised the error")
	}
	a.selectDebugFrame(p, external)
	wait("the external frame's own marker", func() bool { return watched("77") })
	a.continueDebug(p)
	wait("the failed script to exit", func() bool { return d.activeSession() == nil })
	if d.exceptionStop != nil || d.conditionDialog != nil || !watched("") {
		t.Fatal("the finished session retained a condition or a value")
	}
}

// Both calls stop at score.R:3:3. Verify that the displayed row, clipboard,
// source and inspected marker all follow the chosen script.
func TestVisualScienceDebugRSameNamedFrames(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	for folder, text := range map[string]string{
		"analysis": "score <- function() {\n  marker <- 2\n  warning('validation')\n}\n",
		"tests":    "validate <- function() {\n  marker <- 91\n  score()\n}\n",
	} {
		dir := filepath.Join(p.root, folder)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "score.R"), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	main := openAgentContextFile(t, h, "run.R", `source("analysis/score.R", keep.source = TRUE)
source("tests/score.R", keep.source = TRUE)
validate()
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R editor", func() bool {
		server, ok := a.semanticServer(main)
		return ok && server.isReady() && main.sync.opened
	})
	a.toggleBreakpointAt(p, main.path, 3)
	if !a.debugScienceFile(p, main) {
		t.Fatal("expected the R debugger")
	}
	wait("the caller before validation", func() bool {
		return d.capabilities != nil && debugExecutionLine(d, main.path) == 2 && !d.vars.loading
	})
	a.setDebugException(p, "warning", true)
	a.continueDebug(p)
	check := func(name, path, marker string, click bool) {
		t.Helper()
		label := name + " (" + path + ")"
		full := filepath.Join(p.root, filepath.FromSlash(path))
		if click {
			clickPausedDebugControl(t, h, label)
		}
		wait("the active script and locals for "+label, func() bool {
			doc := p.docs.byPath(full)
			if doc == nil || a.selectedEditorDocument() != doc || doc.debugGutter.execution != 2 {
				return false
			}
			line, col := doc.view.Caret()
			frame, visible := h.findPageHit(label)
			_, local := h.findPageHit("marker = " + marker)
			return line == 2 && col == 2 && visible && frame.Selected && local &&
				d.showingException() && d.exceptionStop.Description == "validation"
		})
		row := h.pageHit(label)
		if !strings.HasPrefix(row.Hint, full+":3:3\n") {
			t.Fatalf("missing the full source location of %s: %q", label, row.Hint)
		}
		at := center(row.Bounds)
		if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		clickPausedDebugControl(t, h, h.shared("native.copyRelativeLocation"))
		wait("the relative location of "+label, func() bool { return h.driver.Clipboard() == path+":3:3" })
	}
	check("score()", "analysis/score.R", "2", false)
	check("validate()", "tests/score.R", "91", true)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-stack-same-files.png")); err != nil {
			t.Fatal(err)
		}
	}
	check("score()", "analysis/score.R", "2", true)
	a.continueDebug(p)
	wait("both modules to finish", func() bool { return d.activeSession() == nil })
}

// The first warning is in an external script, with the first project
// frame far below the viewport. The second is directly in the caller.
func TestVisualScienceDebugRDeepCondition(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	d := &p.debug
	doc := openAgentContextFile(t, h, "caller.R", `caller <- function() {
  marker <- 7
  ext <- tempfile(fileext = ".R")
  writeLines(c("dive <- function(n) {", "  marker <- n", "  if(n > 0) dive(n-1) else warning('deep condition')", "}"), ext)
  source(ext, local = TRUE, keep.source = TRUE)
  dive(24)
  warning("short condition")
}
caller()
`)
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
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
	wait("the R editor", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	a.toggleBreakpointAt(p, doc.path, 2)
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected an R debugger")
	}
	wait("the initial breakpoint", func() bool {
		return d.capabilities != nil && debugExecutionLine(d, doc.path) == 1 && !d.vars.loading
	})
	a.setDebugException(p, "warning", true)
	reveal := func(message string, line int) gfx.Hit {
		t.Helper()
		a.continueDebug(p)
		wait(message, func() bool {
			frame, visible := h.findPageHit("caller()")
			_, local := h.findPageHit("marker = 7")
			return d.showingException() && d.exceptionStop.Description == message && visible && frame.Selected &&
				doc.debugGutter.execution == line-1 && local && p.panels.frames.Selected() == d.vars.frame
		})
		return h.pageHit("caller()")
	}
	frame := reveal("deep condition", 6)
	if d.vars.frame < 24 {
		t.Fatalf("expected a deep recursion; got caller at %d", d.vars.frame)
	}
	capture("openide-r-deep-frame.png")
	at := center(frame.Bounds)
	if err := h.driver.Scroll(gfx.ScrollEvent{X: at.X, Y: at.Y, DeltaY: -40000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	wait("the top of the stack without changing the inspection", func() bool {
		_, warning := h.findPageHit("warning()")
		_, caller := h.findPageHit("caller()")
		_, local := h.findPageHit("marker = 7")
		return warning && !caller && local && doc.debugGutter.execution == 5
	})
	capture("openide-r-deep-frame-browsed.png")

	// Fold the recursive calls without moving to a different frame or
	// asking the debugger to refresh its locals.
	index, selection := d.vars.frame, d.vars.selection
	at = debugRMoreMenuPoint(t, h)
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("the debugger menu", func() bool { return p.panels.debugMoreOpen })
	clickPausedDebugControl(t, h, h.shared("desktop.science.debug.foldNonProject"))
	wait("the folded external calls with the original caller", func() bool {
		_, warning := h.findPageHit("warning()")
		caller, visible := h.findPageHit("caller()")
		_, local := h.findPageHit("marker = 7")
		return warning && visible && caller.Selected && local && d.vars.frame == index && d.vars.selection == selection &&
			len(d.frameRows) > 2 && d.frameRows[1].hidden >= 24 && d.frameRows[2].frame == index && p.panels.frames.Selected() == 2
	})
	capture("openide-r-deep-frame-folded.png")
	folded := i18n.SharedFormat(a.language(), "desktop.debug.filteredFrames", map[string]string{
		"count": strconv.Itoa(d.frameRows[1].hidden),
	})
	clickPausedDebugControl(t, h, folded)
	wait("the original R stack", func() bool {
		caller, visible := h.findPageHit("caller()")
		return visible && caller.Selected && d.framesExpanded && len(d.frameRows) == len(d.frames) && d.vars.selection == selection && p.panels.frames.Selected() == index
	})
	reveal("short condition", 7)
	if !d.foldRExternal || d.framesExpanded || len(d.frameExternal) != len(d.frames) {
		t.Fatal("the new stop reused the previous stack or lost its folding preference")
	}
	capture("openide-r-shallow-frame.png")
	a.continueDebug(p)
	wait("the script to finish", func() bool { return d.activeSession() == nil })
}

// Pause in a sourced function, edit its file and continue in the already
// loaded copy. Only a rerun of the caller should execute the new helper.
func TestVisualScienceDebugRSourcedBreakpointRerun(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	a.settings.DisableAutoSave = true
	contextDoc := openAgentContextFile(t, h, "context.R", "seed <- 1\n")
	helper := openAgentContextFile(t, h, "helper.R", `calc <- function(x) {
  v <- x + 1
  v * 3
}
`)
	caller := openAgentContextFile(t, h, "caller.R", `source("context.R", keep.source = TRUE)
source("helper.R")
cat("first=", calc(5), "\n", sep = "")
cat("second=", calc(8), "\n", sep = "")
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	a.openToolWindow(itemDebug)
	wait("the caller and the R adapter", func() bool {
		server, ok := a.semanticServer(caller)
		return d.loaded && ok && server.isReady() && caller.sync.opened
	})
	edit := func(row int, value string) {
		t.Helper()
		const column = len("  v <- x + ")
		if !helper.view.ApplyEdit(editorview.Edit{StartLine: row, EndLine: row, StartColumn: column, EndColumn: column + 1, Text: value}, true) || !helper.dirty() {
			t.Fatal("expected an unsaved change in the helper")
		}
	}
	a.toggleBreakpointAt(p, contextDoc.path, 1)
	a.toggleBreakpointAt(p, helper.path, 3)
	edit(1, "2")
	if !a.debugScienceFile(p, caller) {
		t.Fatal("could not start R debugging")
	}
	stopped := func(line int64, value string) {
		t.Helper()
		wait("a verified breakpoint in the helper with v = "+value, func() bool {
			s := d.activeSession()
			_, local := h.findPageHit("v = " + value)
			return s != nil && local && d.state == "paused" && a.selectedEditorDocument() == helper &&
				helper.debugGutter.execution == int(line-1) && s.bindings.reports[helper.path][line].Verified
		})
		raw, err := os.ReadFile(helper.path)
		if err != nil || helper.dirty() || string(raw) != documentText(helper) || d.activeSession().sourceEdited(helper) {
			t.Fatalf("the saved helper does not match the current run: %v", err)
		}
		// Ark 0.1.252 does not verify the other point under explicit
		// keep.source. Leave that call and its status under Ark's control.
		point := d.breakpoints[contextDoc.path][0]
		if label, _ := a.breakpointStatus(p, contextDoc.path, point); label != h.shared("desktop.debug.breakpoint.pending") {
			t.Fatalf("an unconfirmed source breakpoint changed state: %s", label)
		}
	}
	finish := func(first, second string) {
		t.Helper()
		a.continueDebug(p)
		wait("both calls to finish without another stop", func() bool { return d.activeSession() == nil })
		output := strings.Join(d.output, "")
		if !strings.Contains(output, "first="+first) || !strings.Contains(output, "second="+second) {
			t.Fatalf("unexpected results from the two calls: %q", output)
		}
	}
	stopped(3, "7")
	if !helper.view.ApplyEdit(editorview.Edit{Text: "# shifted\n"}, true) {
		t.Fatal("could not insert a line")
	}
	edit(2, "4")
	if points := d.breakpoints[helper.path]; len(points) != 1 || points[0].line != 4 || !d.activeSession().sourceEdited(helper) ||
		d.activeSession().sourceEdited(caller) || len(d.activeSession().bindings.reports[helper.path]) != 0 {
		t.Fatal("the edit did not isolate the helper's relocated breakpoint")
	}
	finish("21", "30")
	a.rerunDebug(p)
	stopped(4, "9")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-sourced-breakpoint.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.toggleBreakpointAt(p, helper.path, 4)
	finish("27", "36")
}

func TestVisualScienceDebugRConflictingSourcePaths(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	// Ark 0.1.252 would instrument fit() with the inactive file's
	// breakpoint, then report its stack path as "src name.R".
	plain := openAgentContextFile(t, h, "src name.R", "other <- function(x) {\n  v <- x - 1\n  v * 8\n}\n")
	const other = "src%20name.R"
	if err := os.WriteFile(filepath.Join(p.root, other), []byte("fit <- function(x) {\n  v <- x + 1\n  v * 3\n}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	caller := openAgentContextFile(t, h, "run.R", "source(\"src%20name.R\")\nanswer <- fit(7)\ncat(\"actual=\", answer, \"\\n\", sep = \"\")\n")
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	a.openToolWindow(itemDebug)
	wait("the R adapter and caller", func() bool {
		server, ok := a.semanticServer(caller)
		return d.loaded && ok && server.isReady() && caller.sync.opened
	})
	a.toggleBreakpointAt(p, plain.path, 3)
	a.toggleBreakpointAt(p, caller.path, 3)
	if !a.debugScienceFile(p, caller) {
		t.Fatal("could not start R debugging")
	}
	wait("only the caller's real breakpoint", func() bool {
		s := d.activeSession()
		if s == nil || d.state != "paused" || len(d.frames) == 0 {
			return false
		}
		if d.frames[0].SourcePath == plain.path {
			t.Fatal("the unsourced sibling was reported as executing")
		}
		return caller.debugGutter.execution == 2 && s.bindings.reports[caller.path][3].Verified
	})
	message := a.ambiguousSourceMessage(other)
	if status, _ := a.breakpointStatus(p, plain.path, d.breakpoints[plain.path][0]); status != message ||
		!strings.Contains(strings.Join(d.output, "\n"), message) || plain.debugGutter.executionSet && plain.debugGutter.execution >= 0 {
		t.Fatalf("missing collision diagnostic for the unsourced sibling: %q", status)
	}
	clickPausedDebugControl(t, h, h.shared("native.viewBreakpoints"))
	wait("the conflicting file in the breakpoint list", func() bool { return h.showsWrapped(message) || h.showsFitted(message) })
	row := h.pageHit("src name.R:3")
	var fullName bool
	for _, label := range h.driver.Snapshot().Labels {
		at := center(label.Bounds)
		if label.Value == "src name.R" && pointInRect(row.Bounds, at.X, at.Y) {
			fullName = true
		}
	}
	if !fullName || !strings.HasPrefix(row.Hint, "src name.R:3\n") || !strings.Contains(row.Hint, message) {
		t.Fatalf("the conflict warning obscured the affected script: %q", row.Hint)
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-source-conflict.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyEscape)
	a.continueDebug(p)
	wait("the original source to finish", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, ""), "actual=24") || len(d.breakpoints[plain.path]) != 1 {
		t.Fatal("the guard changed the script or dropped the requested breakpoint")
	}
}

// Ark resolves source() relative to the physical project, whereas the
// editor deliberately keeps the workspace path the user chose.
func TestVisualScienceDebugRLinkedProject(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	physical, alias := t.TempDir(), filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(physical, alias); err != nil {
		t.Skipf("directory links unavailable: %v", err)
	}
	a := h.app
	a.openProjectHere(alias)
	h.settleUntil("the linked project", func() bool { return a.project != nil && a.project.root == alias })
	p := a.project
	a.ensureScienceLayout(p)
	helper := openAgentContextFile(t, h, "helper.R", "score <- function(x) {\n  marker <- x + 1\n  marker * 3\n}\n")
	caller := openAgentContextFile(t, h, "caller.R", "source('helper.R')\ncat('result=', score(6), '\\n', sep='')\n")
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	a.openToolWindow(itemDebug)
	wait("the R adapter and caller", func() bool {
		server, ok := a.semanticServer(caller)
		return d.loaded && ok && server.isReady() && caller.sync.opened
	})
	a.toggleBreakpointAt(p, helper.path, 3)
	if !a.debugScienceFile(p, caller) {
		t.Fatal("cannot debug the linked project")
	}
	wait("the original helper tab and verified source breakpoint", func() bool {
		s := d.activeSession()
		_, local := h.findPageHit("marker = 7")
		return s != nil && s.scienceRoot != nil && d.state == "paused" && local &&
			a.selectedEditorDocument() == helper && helper.debugGutter.execution == 2 &&
			s.bindings.reports[helper.path][3].Verified
	})
	if len(p.docs.list) != 2 || p.docs.byPath(filepath.Join(d.activeSession().scienceRoot.resolved, "helper.R")) != nil {
		t.Fatal("the same file was opened a second time")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-linked-project.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the end of the linked script", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, ""), "result=21") {
		t.Fatal("the original helper did not finish")
	}
}
