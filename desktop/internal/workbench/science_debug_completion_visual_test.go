//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// The debugger starts its own Ark. Neither opening the list nor accepting a
// name may force a promise, call an active binding or consult an R console.
func TestVisualScienceDebugRLocalCompletion(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "names.R", `touched <- FALSE
local_global <- 99
inner <- function(local_argument) {
  local_value <- 42
  delayedAssign("local_later", { touched <<- TRUE; 7 })
  makeActiveBinding("local_active", function() { touched <<- TRUE; 8 }, environment())
  browser()
  invisible(NULL)
}
outer <- function() {
  local_outer <- 9
  inner({ touched <<- TRUE; 6 })
}
outer()
stopifnot(!touched)
cat("bindings untouched")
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
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start the R debugger")
	}
	wait("the inner frame", func() bool {
		_, shown := h.findPageHit("local_value = 42")
		return shown && len(d.frames) > 1 && strings.Contains(d.frames[1].Name, "outer")
	})
	click := func(name string) {
		t.Helper()
		point := center(h.popupHit(name))
		if err := h.driver.Click(point.X, point.Y); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	open := func() {
		t.Helper()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name string) {
		t.Helper()
		if names := debugCompletionLabels(d.watch.completion); !slices.Equal(names, []string{name}) {
			var loaded []string
			for local := range d.localNames {
				loaded = append(loaded, local)
			}
			if editor := a.debugLocalEditor(d.watch.fieldID); editor != nil {
				t.Logf("editor %q at %d, selection %+v", editor.String(), editor.Caret(), editor.Selection())
			}
			t.Fatalf("expected only %s, got %q for %q (open %v, focused %v, frame %d, locals %q)", name, names, d.watch.input,
				d.watch.completion != nil, h.driver.Snapshot().Focused == d.watch.fieldID, d.vars.frame, loaded)
		}
		h.popupHit(name)
	}
	click(debugEvaluateLabel(a))
	h.typeText("1 + loc")
	open()
	expect("local_value")
	h.typeText("al_")
	expect("local_value")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-local-completion.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyEscape)
	if d.watch.completion != nil || d.watch.input != "1 + local_" {
		t.Fatal("Escape changed the expression")
	}
	open()
	expect("local_value")
	// Change frames with the list still open. The draft survives, the
	// previous frame's candidates do not.
	a.selectDebugFrame(p, 1)
	wait("the outer frame", func() bool {
		_, shown := h.findPageHit("local_outer = 9")
		return d.vars.frame == 1 && shown
	})
	if d.watch.completion != nil || d.watch.input != "1 + local_" {
		t.Fatal("the old frame's popup or draft was retained incorrectly")
	}
	click(h.shared("desktop.science.debug.completeLocal"))
	expect("local_outer")
	click("local_outer")
	if d.watch.input != "1 + local_outer" || d.watch.completion != nil || d.watch.evaluated != nil || len(d.watch.history) > 0 || len(d.watch.entries) > 0 {
		t.Fatalf("completion changed more than the draft: %q", d.watch.input)
	}
	h.key(gfx.KeyEnter)
	wait("one explicit evaluation in the selected frame", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.value == "10"
	})
	a.continueDebug(p)
	wait("the debug session to end", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "bindings untouched") || p.science.live != nil {
		t.Fatal("completion forced an R binding or started a console")
	}
}

func TestVisualScienceDebugRFieldCompletion(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "fields.R", `table <- list(net_global = 99)
inner <- function() {
  table <- data.frame(sales = 12, "net price" = 34, check.names = FALSE)
  browser()
  invisible(NULL)
}
outer <- function() {
  table <- list(net_total = 41)
  inner()
}
outer()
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
	click := func(label string) {
		t.Helper()
		at := center(h.popupHit(label))
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	visible := func(label string) bool {
		_, ok := h.findPageHit(label)
		return ok
	}
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start the R debugger")
	}
	wait("the inner data frame", func() bool { return visible("table = <data.frame>") && len(d.frames) > 1 })
	click(debugEvaluateLabel(a))
	h.typeText("table$ne")
	check := func(want ...string) {
		t.Helper()
		click(h.shared("desktop.science.debug.completeLocal"))
		if got := debugCompletionLabels(d.watch.completion); !slices.Equal(got, want) {
			t.Fatalf("frame %d, draft %q, fields %q, want %q", d.vars.frame, d.watch.input, got, want)
		}
		if len(want) == 0 {
			h.key(gfx.KeyEscape)
		} else {
			h.popupHit(want[0])
		}
	}
	expand := func(label, child string) {
		t.Helper()
		click(label)
		h.key(gfx.KeyRight)
		wait("the expanded variable "+child, func() bool { return visible(child) })
	}
	check() // No implicit lookup of table or its global namesake.
	expand("table = <data.frame>", "net price = 34")
	check("net price")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-local-fields.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.selectDebugFrame(p, 1)
	wait("the outer list", func() bool { return d.vars.frame == 1 && visible("table = <list>") })
	if d.watch.completion != nil || d.watch.input != "table$ne" {
		t.Fatal("a frame switch left stale fields or lost the draft")
	}
	check()
	expand("table = <list>", "net_total = 41")
	check("net_total")
	click("net_total")
	if d.watch.input != "table$net_total" || d.watch.evaluated != nil || len(d.watch.entries) != 0 || len(d.watch.history) != 0 {
		t.Fatal("accepting a field evaluated it or changed the wrong draft")
	}
	h.key(gfx.KeyEnter)
	wait("the selected list member", func() bool { return d.watch.evaluated != nil && d.watch.evaluated.value == "41" })
	a.continueDebug(p)
	wait("the script to finish", func() bool { return d.activeSession() == nil })
	if p.science.live != nil {
		t.Fatal("field completion started an interactive console")
	}
}

// A paused debug session keeps a background task alive. Pump the click
// instead of waiting for every background task to settle.
func clickPausedDebugControl(t *testing.T, h *harness, label string) {
	t.Helper()
	at := center(h.popupHit(label))
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
}

func TestVisualScienceDebugRNestedFieldCompletion(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "nested.R", `inspect <- function() {
  model <- list("拟合 甲" = list(result = data.frame("净 额" = 34, cost = 12, check.names = FALSE)))
  result <- list("净额 local" = 99)
  browser()
  invisible(NULL)
}
inspect()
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
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	for _, parent := range []string{"model = <list>", "拟合 甲 = <list>", "result = <data.frame>"} {
		wait(parent, func() bool { return visible(parent) })
		clickPausedDebugControl(t, h, parent)
		h.key(gfx.KeyRight)
	}
	wait("the data frame column", func() bool { return visible("净 额 = 34") })
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText("model$`拟合 甲`$result$净")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if got := debugCompletionLabels(d.watch.completion); !slices.Equal(got, []string{"净 额"}) {
		t.Fatalf("unexpected candidates in %q: %q", d.watch.input, got)
	}
	h.popupHit("净 额")
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-nested-fields.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyTab)
	if d.watch.input != "model$`拟合 甲`$result$`净 额`" || d.watch.evaluated != nil || len(d.watch.history) != 0 {
		t.Fatalf("Tab did more than complete the field: %q", d.watch.input)
	}
	h.key(gfx.KeyEnter)
	wait("the explicitly evaluated column", func() bool { return d.watch.evaluated != nil && d.watch.evaluated.value == "34" })
	a.continueDebug(p)
	wait("the script to end", func() bool { return d.activeSession() == nil })
	if p.science.live != nil {
		t.Fatal("completion started another R session")
	}
}

func TestVisualScienceDebugRPausedBlocks(t *testing.T) {
	h, _ := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	const block = "{ count <- count + 1; count * 3 }"
	const selected = "{ count <- count + 1\n    count * 3 }"
	const script = "example <- function() {\n  " + selected + "\n}\n" +
		"inspect <- function() {\n  count <- 0\n  browser()\n  cat(\"count=\",count,\"\\n\",sep=\"\")\n}\ninspect()\n"
	doc := openAgentContextFile(t, h, "blocks.R", script)
	d := &p.debug
	w := &d.watch
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the paused counter", func() bool { return visible("count = 0") && d.vars.source == nil })
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText(block)
	h.key(gfx.KeyEnter)
	wait("the last value of the block entered in the field", func() bool {
		return w.evaluated != nil && w.evaluated.value == "3" && visible("count = 1")
	})
	clickPausedDebugControl(t, h, i18n.SharedFormat(a.language(), "desktop.science.debug.evaluateAndPrint", map[string]string{"number": "1"}))
	wait("the block's printed value", func() bool {
		e := w.evaluated
		return e != nil && e.printed != nil && e.printed.open && e.printed.content.Text() == "[1] 6" && d.canRefreshScienceLocals()
	})
	clickPausedDebugControl(t, h, h.shared("ui.done"))
	wait("one change from printing", func() bool { return visible("count = 2") })
	from := strings.Index(script, selected)
	at := center(openDebugRSelectionMenu(t, h, doc, from, from+len(selected), 1).evaluate)
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("the multiline block's value and its one side effect", func() bool {
		return w.evaluated != nil && w.evaluated.value == "9" && visible("count = 3")
	})
	if w.input != block || !slices.Equal(w.history, []string{block}) || w.evaluated.expression != selected || doc.view.SelectedText() != selected {
		t.Fatal("the submitted body replaced the original selection, draft or history")
	}
	a.addDebugWatch(p)
	wait("the block's watch value", func() bool {
		return len(w.entries) == 1 && w.entries[0].value == "12" && w.entries[0].expression == block
	})
	for _, code := range []string{
		"if (TRUE) { count <- 100 }", "browser()", "base::browser()",
		"debugonce(example); example()", "debug(example); example()",
		"(function() { browser(); count })()",
	} {
		w.input = code
		a.evaluateDebugInput(p)
		if w.evaluated.request != "" || w.evaluated.failure != h.shared("desktop.science.debug.frameControl") || w.entries[0].earlier {
			t.Fatalf("a rejected statement entered the paused frame: %s", code)
		}
	}
	a.continueDebug(p)
	wait("normal script completion", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); !strings.Contains(out, "count=4") {
		t.Fatalf("expected one side effect per action: %s", out)
	}
}

func TestVisualScienceDebugRPrintedOutput(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "output.R", `print.bad <- function(x, ...) stop("no output!")
inspect <- function() {
  calls <- 0
  x <- c(1,2,3)
  y <- c(4,6,9)
  model <- lm(y~x)
  tab <- data.frame("净 额"=c(100,230), cc=c("a","b"), check.names=FALSE)
  obj <- structure(1, class="bad")
  browser()
  cat("calls=",calls,"\n",sep="")
}
inspect()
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
	click := func(label string) { t.Helper(); clickPausedDebugControl(t, h, label) }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the initial frame", func() bool { _, ok := h.findPageHit("calls = 0"); return ok })
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.evaluateAndPrint", map[string]string{"number": "1"})
	done, copyValue := h.shared("ui.done"), h.shared("native.copyValue")
	show := func(expression string) *debugWatchEntry {
		t.Helper()
		click(debugEvaluateLabel(a))
		editor := a.debugLocalEditor(d.watch.fieldID)
		if editor == nil {
			t.Fatal("missing the R evaluation field")
		}
		editor.MoveTo(0, false)
		editor.MoveTo(len([]rune(editor.String())), true)
		h.typeText(expression)
		wait("the print action for "+expression, func() bool {
			hit, ok := h.findPageHit(label)
			return ok && !hit.Disabled && d.watch.input == expression
		})
		click(label)
		wait("formatted R output for "+expression, func() bool {
			e := d.watch.evaluated
			return e != nil && e.expression == expression && e.printed != nil && e.printed.open && !d.pendingRExpression(e) && d.canRefreshScienceLocals()
		})
		e := d.watch.evaluated
		if e.printed.content.Text() != e.printedText() || d.watch.input != expression || !e.printed.content.ReadOnly {
			t.Fatal("the output view lost text or changed the draft")
		}
		return e
	}
	table := show("calls <- calls + 1; tab")
	if !strings.Contains(table.value, "净 额") || !strings.Contains(table.value, "230") {
		t.Fatalf("missing data-frame cells: %q (%s)", table.value, table.failure)
	}
	click(copyValue)
	wait("the exact R table on the clipboard", func() bool { return h.driver.Clipboard() == table.value })
	click(done)
	click(h.shared("desktop.science.debug.printedOutput"))
	wait("the stored output", func() bool { return table.printed.open })
	click(done)
	if failure := show("obj").failure; !strings.Contains(failure, "no output!") {
		t.Fatalf("print method failure: %q", failure)
	}
	click(done)
	model := show("summary(model)")
	if !strings.Contains(model.value, "Coefficients:") || !strings.Contains(model.value, "Estimate") {
		t.Fatalf("model summary was not printed: %q (%s)", model.value, model.failure)
	}
	click(copyValue)
	wait("the full model on the clipboard", func() bool { return h.driver.Clipboard() == model.value })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-print.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(done)
	a.continueDebug(p)
	wait("the script to finish", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); !strings.Contains(out, "calls=1") || d.watch.evaluated != nil {
		t.Fatalf("a print or copy action replayed the expression or survived the stop: %q", out)
	}
}

func TestVisualScienceDebugREvaluationTree(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "result.R", `inside <- function() {
  calls <- 0
  browser()
  cat("calls=", calls, "\n", sep="")
}
inside()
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
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the initial counter", func() bool { return visible("calls = 0") })
	const expression = `calls <- calls + 1; list("拟 合" = data.frame("净 额" = 85, check.names=FALSE), x=1, x=1, other = 42)`
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText(expression)
	h.key(gfx.KeyEnter)
	label := h.shared("desktop.science.debug.evaluationResult")
	wait("the one-off result and refreshed counter", func() bool { return visible(label) && visible("calls = 1") })
	if d.vars.evaluation == nil || d.vars.evaluation.container != nil {
		t.Fatal("read result fields without a request")
	}
	expand := func(from, child string) {
		t.Helper()
		clickPausedDebugControl(t, h, from)
		h.key(gfx.KeyRight)
		wait("the returned field "+child, func() bool { return visible(child) })
	}
	expand(label, "拟 合 = <data.frame>")
	children := d.vars.evaluation.container.nodes
	if len(children) != 4 || children[1].name != "x" || children[2].name != "x" ||
		children[1].value != "1" || children[2].value != "1" || children[3].name != "other" {
		t.Fatalf("Ark list slots were lost or reordered: %v", children)
	}
	expand("拟 合 = <data.frame>", "净 额 = 85")
	for name := range d.localNames {
		if name == "拟 合" || name == "净 额" || name == "other" {
			t.Fatalf("result field %q leaked into R completions", name)
		}
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-evaluation-tree.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.refreshScienceDebugLocals(p, false)
	wait("a manual refresh without evaluating again", func() bool {
		return visible("calls = 1") && visible(label) && !visible("净 额 = 85")
	})
	expand(label, "拟 合 = <data.frame>")
	expand("拟 合 = <data.frame>", "净 额 = 85")
	a.continueDebug(p)
	wait("the script to exit", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); d.vars.evaluation != nil || !strings.Contains(out, "calls=1") {
		t.Fatalf("result was replayed or outlived its frame: %s", out)
	}
}

func TestVisualScienceDebugREvaluateSelection(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	const selected = "marker <- marker + 1\n  marker * 2"
	const script = "inside <- function() {\n  marker <- 3\n  browser()\n  cat(\"inside=\", marker, \"\\n\", sep=\"\")\n}\n" +
		"outside <- function() {\n  marker <- 15\n  inside()\n  cat(\"outside=\", marker, \"\\n\", sep=\"\")\n}\n" +
		"example <- function() {\n  " + selected + "\n}\noutside()\n"
	doc := openAgentContextFile(t, h, "selection.R", script)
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
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the inner variable", func() bool { return visible("marker = 3") })
	if len(d.frames) < 2 || !strings.Contains(d.frames[1].Name, "outside") {
		t.Fatalf("missing outer call: %+v", d.frames)
	}
	a.selectDebugFrame(p, 1)
	wait("the caller's variable", func() bool { return visible("marker = 15") && d.vars.source == nil })
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText("unsent")
	from := strings.Index(script, selected)
	doc.view.SetSelection(from, from+len("marker"))
	a.invalidator.Invalidate()
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.evaluateSelection", map[string]string{"number": "2"})
	wait("the frame-specific editor selection action", func() bool { return visible(label) })
	first := h.pageHit(label)
	point := center(first.Bounds)
	if err := h.driver.Press(point.X, point.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	doc.view.SetSelection(from, from+len(selected))
	a.invalidator.Invalidate()
	wait("the updated selection action", func() bool {
		next, ok := h.findPageHit(label)
		return ok && next.ID != first.ID
	})
	if err := h.driver.Release(point.X, point.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if d.watch.evaluated != nil {
		t.Fatal("the earlier press evaluated a changed selection")
	}
	clickPausedDebugControl(t, h, label)
	wait("exactly one evaluation in the caller", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.value == "32" && visible("marker = 16")
	})
	if d.watch.input != "unsent" || doc.view.SelectedText() != selected || d.watch.evaluated.expression != selected || p.science.client != nil {
		t.Fatal("the separate R evaluation changed the editor, draft or console")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-selection.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("unchanged inner and updated outer values", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); !strings.Contains(out, "inside=3") || !strings.Contains(out, "outside=16") {
		t.Fatalf("wrong target: %s", out)
	}
}

func TestVisualScienceDebugREvaluateSelectionMenu(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	const selected = "marker <- marker + 1\n  marker * 2"
	const printed = "{ marker <- marker + 1\n  data.frame(marker, twice = marker * 2) }"
	const unsafe = "\"if\"(TRUE, marker, 0)"
	const script = "example <- function() {\n  " + selected + "\n  " + printed + "\n  " + unsafe + "\n}\n" +
		"inspect <- function() {\n  marker <- 6\n  browser()\n  cat(\"marker=\",marker,\"\\n\",sep=\"\")\n}\ninspect()\n"
	doc := openAgentContextFile(t, h, "selected.R", script)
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
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the paused variable", func() bool {
		_, ok := h.findPageHit("marker = 6")
		return ok && d.vars.source == nil
	})
	clickPausedDebugControl(t, h, debugEvaluateLabel(a))
	h.typeText("unsent")
	from := strings.Index(script, selected)
	at := center(openDebugRSelectionMenu(t, h, doc, from, from+len(selected), 1).evaluate)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-selection-menu.png")); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("the new value in Variables", func() bool {
		_, ok := h.findPageHit("marker = 7")
		return ok && d.watch.evaluated != nil && d.watch.evaluated.value == "14"
	})
	if d.section != debugSectionThreads || d.watch.input != "unsent" || len(d.watch.history) != 0 ||
		doc.view.SelectedText() != selected || d.watch.evaluated.expression != selected || p.science.client != nil {
		t.Fatal("editor evaluation changed the draft, selection, history or R console")
	}
	printSelection := func(source string) {
		t.Helper()
		from := strings.Index(script, source)
		line := strings.Count(script[:from], "\n")
		at := center(openDebugRSelectionMenu(t, h, doc, from, from+len(source), line).print)
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		wait("the selected expression's printed output", func() bool {
			e := d.watch.evaluated
			return e != nil && e.expression == source && e.printed != nil && e.printed.open && !d.pendingRExpression(e) && d.canRefreshScienceLocals()
		})
		if !d.watch.evaluated.printed.content.ReadOnly || d.watch.input != "unsent" || len(d.watch.history) != 0 ||
			doc.view.SelectedText() != source || p.science.client != nil {
			t.Fatal("printing changed the editor, evaluation field or separate R console")
		}
	}
	printSelection(printed)
	table := d.watch.evaluated.printed.content.Text()
	if !slices.Equal(strings.Fields(table), []string{"marker", "twice", "1", "8", "16"}) {
		t.Fatalf("missing or repeated side effect in the printed table: %q", table)
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-debug-selection-print.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, h.shared("native.copyValue"))
	wait("the original table on the clipboard", func() bool { return h.driver.Clipboard() == table })
	clickPausedDebugControl(t, h, h.shared("ui.done"))
	wait("the refreshed frame", func() bool { _, ok := h.findPageHit("marker = 8"); return ok })
	printSelection(unsafe)
	if e := d.watch.evaluated; e.request != "" || e.printed.content.Text() != h.shared("desktop.science.debug.frameControl") {
		t.Fatal("a quoted control call escaped local validation")
	}
	clickPausedDebugControl(t, h, h.shared("ui.done"))
	a.continueDebug(p)
	wait("the final R value", func() bool { return d.activeSession() == nil })
	if out := strings.Join(d.output, ""); !strings.Contains(out, "marker=8") {
		t.Fatalf("selection ran more than once: %s", out)
	}
}

func TestVisualScienceDebugRRefreshLocals(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "refresh.R", `calls <- 0L
readOnce <- function() { calls <<- calls + 1L; calls }
score <- function() {
  marker <- 7
  budget <- list(original = 12)
  browser()
  cat("marker=", marker, ", fields=", paste(names(budget), collapse=","), ", calls=", calls, sep="")
}
score()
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
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	click := func(label string) { t.Helper(); clickPausedDebugControl(t, h, label) }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("could not start R debugging")
	}
	wait("the original variables", func() bool { return visible("marker = 7") && visible("budget = <list>") })
	click("budget = <list>")
	h.key(gfx.KeyRight)
	wait("the original list", func() bool { return visible("original = 12") })
	a.addDebugWatchExpression(p, "readOnce()", "")
	wait("the first watch result", func() bool { return d.watch.entries[0].value == "1L" })
	a.addDebugWatchExpression(p, "marker", "")
	wait("the original marker watch", func() bool { return d.watch.entries[1].value == "7" })
	input := func(value string) {
		t.Helper()
		click(debugEvaluateLabel(a))
		if editor := a.debugLocalEditor(d.watch.fieldID); editor != nil {
			editor.MoveTo(0, false)
			editor.MoveTo(len([]rune(editor.String())), true)
		} else {
			t.Fatal("missing debug expression field")
		}
		h.typeText(value)
		if d.watch.input != value {
			t.Fatalf("typed %q, got %q", value, d.watch.input)
		}
	}
	const change = "marker <- marker + 34"
	input(change)
	func() {
		// Hold the request at the adapter boundary, so even a fast local
		// assignment has a deterministic paint before the reply.
		session := d.activeSession()
		session.operationMu.Lock()
		defer session.operationMu.Unlock()
		h.key(gfx.KeyEnter)
		if !h.shows(h.shared("desktop.science.debug.evaluating")) || d.watch.input != change {
			t.Fatal("the submitted expression did not show its pending state")
		}
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "openide-r-evaluating.png")); err != nil {
				t.Fatal(err)
			}
		}
	}()
	wait("the reassigned marker", func() bool {
		return d.watch.evaluated != nil && d.watch.evaluated.value == "41" && visible("marker = 41") &&
			!h.shows(h.shared("desktop.science.debug.evaluating"))
	})
	chooseDebugVariableMenu(t, h, change, "native.copyValue")
	wait("copying the result without a second assignment", func() bool { return h.driver.Clipboard() == "41" })
	chooseDebugVariableMenu(t, h, change, "native.copyExpression")
	wait("the original assignment on the clipboard", func() bool { return h.driver.Clipboard() == change })
	refresh := i18n.SharedFormat(a.language(), "desktop.science.debug.refreshWatch", map[string]string{"expression": "marker"})
	wait("previous results labelled separately from current locals", func() bool {
		button, ok := h.findPageHit(refresh)
		return ok && !button.Disabled && h.shows(h.shared("desktop.science.debug.earlierWatch")) &&
			d.watch.entries[0].earlier && d.watch.entries[1].earlier && d.watch.entries[1].value == "7"
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-earlier-watch.png")); err != nil {
			t.Fatal(err)
		}
	}
	click(refresh)
	wait("only the requested watch to run again", func() bool {
		return !visible(refresh) && d.watch.entries[1].value == "41" && d.watch.entries[0].value == "1L" &&
			d.watch.entries[0].earlier && d.watch.input == change
	})
	// A current result has no earlier-result button. Its menu must still
	// let the user re-read just this value, leaving readOnce() untouched.
	previous := d.watch.entries[1].request
	openDebugVariableMenu(t, h, "marker")
	if !h.hasPopupItem(h.shared("native.refreshWatches")) {
		t.Fatal("the single-watch command replaced the refresh-all command")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-watch-actions.png")); err != nil {
			t.Fatal(err)
		}
	}
	at := center(h.popupHit(refresh))
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	wait("a second read of the same watch", func() bool {
		return d.watch.entries[1].request != previous && d.watch.entries[1].value == "41" &&
			d.watch.entries[0].earlier && d.watch.entries[0].value == "1L" && d.watch.input == change
	})
	input("pending + 9")
	h.key(gfx.KeyUp)
	if d.watch.input != change {
		t.Fatalf("expected to recall the last assignment, got %q", d.watch.input)
	}
	h.key(gfx.KeyDown)
	if d.watch.input != "pending + 9" || d.localInputPending() {
		t.Fatal("recall dropped the pending draft or submitted another expression")
	}
	selection := d.vars.selection
	input("budget <- list(total = 18)")
	h.key(gfx.KeyEnter)
	wait("the reassigned list", func() bool {
		return d.vars.selection != selection && visible("budget = <list>") && d.canRefreshScienceLocals()
	})
	click("budget = <list>")
	h.key(gfx.KeyRight)
	wait("the new member", func() bool { return visible("total = 18") })
	input("budget$to")
	click(h.shared("desktop.science.debug.completeLocal"))
	if got := debugCompletionLabels(d.watch.completion); !slices.Equal(got, []string{"total"}) || visible("original = 12") {
		t.Fatalf("unexpected members after reassignment: %q", got)
	}
	h.key(gfx.KeyEscape)
	result := d.watch.evaluated
	selection = d.vars.selection
	click(h.shared("desktop.science.debug.refreshLocals"))
	wait("manual refresh", func() bool {
		return d.vars.selection != selection && visible("marker = 41") && visible("budget = <list>") && d.canRefreshScienceLocals()
	})
	if result == nil || result != d.watch.evaluated || d.watch.entries[0].value != "1L" || d.watch.input != "budget$to" || len(d.watch.history) != 4 {
		t.Fatal("the refresh changed the watch, draft or evaluation history")
	}
	click("budget = <list>")
	h.key(gfx.KeyRight)
	wait("the refreshed list", func() bool { return visible("total = 18") })
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-refreshed-locals.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "marker=41, fields=total, calls=1") || p.science.live != nil {
		t.Fatal("the refresh replayed a watch or started an interactive console")
	}
}
