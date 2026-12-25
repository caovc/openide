//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

// Ark reports no evaluateName for these locals. A symbol can look like a
// call, start with two dots, or shadow a global in just one of the frames.
func TestVisualScienceDebugRLocalWatchMenu(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "locals.R", `assign("..1", 910)
only_here <- 910
touched <- FALSE
dispatch <- function() { touched <<- TRUE; -1 }
inner <- function() {
  assign("..1", 20)
  assign("dispatch()", 12)
  only_here <- 42
  browser()
  invisible(NULL)
}
outer <- function() {
  assign("..1", 30)
  assign("dispatch()", 13)
  inner()
}
outer()
stopifnot(!touched)
cat("no call was made")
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
	wait("the R document", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("the local symbols", func() bool {
		_, ok := h.findPageHit("dispatch() = 12")
		return ok && d.state == "paused" && len(d.frames) > 1 && strings.Contains(d.frames[1].Name, "outer")
	})
	d.watch.input = "unfinished +"
	chooseDebugVariableMenu(t, h, "dispatch() = 12", "native.copyExpression")
	wait("the quoted R symbol", func() bool { return h.driver.Clipboard() == "`dispatch()`" })
	if len(d.watch.entries) != 0 || d.watch.evaluated != nil {
		t.Fatal("copying a symbol evaluated it")
	}
	chooseDebugVariableMenu(t, h, "dispatch() = 12", "native.addToWatches")
	wait("the symbol's value", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "12" })
	chooseDebugVariableMenu(t, h, "..1 = 20", "native.addToWatches")
	wait("the second value", func() bool { return len(d.watch.entries) == 2 && d.watch.entries[1].value == "20" })
	chooseDebugVariableMenu(t, h, "only_here = 42", "native.addToWatches")
	values := func(first, second, third string) bool {
		return len(d.watch.entries) == 3 && d.watch.entries[0].value == first &&
			d.watch.entries[1].value == second && d.watch.entries[2].value == third
	}
	wait("the inner bindings", func() bool { return values("12", "20", "42") })
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	// In the narrow variables pane, the long R lookup used to push the
	// value and remove button past the right edge of the row.
	snap := h.driver.Snapshot()
	for _, entry := range d.watch.entries {
		row := h.pageHit(entry.expression).Bounds
		var name, value, remove bool
		for _, label := range snap.Labels {
			pt := center(label.Bounds)
			if pointInRect(row, pt.X, pt.Y) {
				name = name || label.Value == entry.label
				value = value || label.Value == entry.value
			}
		}
		for _, hit := range snap.Hits {
			pt := center(hit.Bounds)
			if pointInRect(row, pt.X, pt.Y) && hit.Label == a.text.Debug.RemoveWatch && hit.Bounds.Right() <= row.Right() {
				remove = true
			}
		}
		if !name || !value || !remove {
			t.Fatalf("watch %q in %+v: visible name %v, value %v, remove %v", entry.label, row, name, value, remove)
		}
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-local-watches.png")); err != nil {
			t.Fatal(err)
		}
	}
	if d.watch.input != "unfinished +" {
		t.Fatal("adding a variable replaced the draft in the evaluation field")
	}
	a.selectDebugFrame(p, 1)
	wait("the outer frame without only_here", func() bool {
		return values("13", "30", "") && d.watch.entries[2].failure != ""
	})
	a.selectDebugFrame(p, 0)
	wait("the original bindings", func() bool { return values("12", "20", "42") && d.watch.entries[2].failure == "" })
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "no call was made") || !values("", "", "") {
		t.Fatal("the menu ran a function or kept stale values")
	}
}

func openDebugVariableMenu(t *testing.T, h *harness, row string) {
	t.Helper()
	at := center(h.pageHit(row).Bounds)
	if err := h.driver.ClickButton(at.X, at.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
}

func chooseDebugVariableMenu(t *testing.T, h *harness, row, key string) {
	t.Helper()
	openDebugVariableMenu(t, h, row)
	choice := center(h.popupHit(h.shared(key)))
	if err := h.driver.Click(choice.X, choice.Y); err != nil {
		t.Fatal(err)
	}
}

func TestVisualScienceDebugRLongLocalNames(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	prefix := "业务报表" + strings.Repeat("月度来源", 16)
	first, second := prefix+"甲", prefix+"乙"
	doc := openAgentContextFile(t, h, "long-labels.R", "score <- function() {\n"+
		"  assign('"+first+"', 11)\n  assign('"+second+"', 12)\n"+
		"  report <- setNames(list(41, 42, 43), c('"+first+"', '"+second+"', '月度\\n净额'))\n"+
		"  browser()\n  invisible(NULL)\n}\nscore()\n")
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
	wait("the R document", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the long local names", func() bool {
		return visible("report = <list>") && visible(first+" = 11") && visible(second+" = 12")
	})
	clickPausedDebugControl(t, h, "report = <list>")
	h.key(gfx.KeyRight)
	wait("the original field names", func() bool {
		return visible(first+" = 41") && visible(second+" = 42") && visible("月度\n净额 = 43")
	})
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-long-locals.png")); err != nil {
			t.Fatal(err)
		}
	}
	for _, sample := range []struct{ name, tail, value string }{
		{first, "甲", "11"}, {second, "乙", "12"}, {first, "甲", "41"}, {second, "乙", "42"}, {"月度\n净额", "月度\\n净额", "43"},
	} {
		row := h.pageHit(sample.name + " = " + sample.value)
		nameVisible, valueVisible := false, false
		for _, label := range h.driver.Snapshot().Labels {
			at := center(label.Bounds)
			if at.Y < row.Bounds.Y || at.Y >= row.Bounds.Bottom() || at.X < row.Bounds.X || at.X >= row.Bounds.Right() {
				continue
			}
			nameVisible = nameVisible || strings.HasSuffix(label.Value, sample.tail)
			valueVisible = valueVisible || label.Value == sample.value
		}
		if !nameVisible || !valueVisible {
			t.Fatalf("could not distinguish field %q with value %q", sample.tail, sample.value)
		}
	}
	chooseDebugVariableMenu(t, h, second+" = 42", "native.copyName")
	wait("the entire field name on the clipboard", func() bool { return h.driver.Clipboard() == second })
	chooseDebugVariableMenu(t, h, first+" = 41", "native.copyValue")
	wait("the other field's value on the clipboard", func() bool { return h.driver.Clipboard() == "41" })
	// Ark supplies no evaluateName for this field. Its escaped display
	// label must never become a synthesized watch or replace the real key.
	openDebugVariableMenu(t, h, "月度\n净额 = 43")
	if h.hasPopupItem(h.shared("native.addToWatches")) {
		t.Fatal("a field with a line break offered a generated watch")
	}
	copyName := center(h.popupHit(h.shared("native.copyName")))
	if err := h.driver.Click(copyName.X, copyName.Y); err != nil {
		t.Fatal(err)
	}
	wait("the unescaped name on the clipboard", func() bool { return h.driver.Clipboard() == "月度\n净额" })
	if d.watch.evaluated != nil || len(d.watch.entries) != 0 {
		t.Fatal("copying a long field ran code in the paused frame")
	}
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
}

func TestVisualScienceDebugRFieldWatchMenu(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "field-watch.R", `called <- FALSE
assign("[[.watched", function(...) { called <<- TRUE; 999 })
table <- list("net price" = 99)
inner <- function() {
  table <- data.frame("net price" = 34, sales = 12, check.names = FALSE)
  browser()
  invisible(NULL)
}
outer <- function() {
  table <- structure(list("net price within" = 809), class = "watched")
  inner()
}
run <- function() {
  outer()
}
run()
stopifnot(!called)
cat("methods untouched")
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
	wait("the R document", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened
	})
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("the local table", func() bool {
		_, ok := h.findPageHit("table = <data.frame>")
		return ok && len(d.frames) > 2 && strings.Contains(d.frames[1].Name, "outer")
	})
	at := center(h.pageHit("table = <data.frame>").Bounds)
	if err := h.driver.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	h.key(gfx.KeyRight)
	const row, expression = "net price = 34", `table[["net price"]]`
	wait("the data frame column", func() bool {
		_, ok := h.findPageHit(row)
		return ok
	})
	d.watch.input = "unfinished +"
	chooseDebugVariableMenu(t, h, row, "native.copyExpression")
	wait("the quoted column name", func() bool { return h.driver.Clipboard() == expression })
	if len(d.watch.entries) != 0 || d.watch.evaluated != nil {
		t.Fatal("copying the field evaluated it")
	}
	chooseDebugVariableMenu(t, h, row, "native.addToWatches")
	wait("the field watch", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "34" })
	entry := d.watch.entries[0]
	if entry.label != expression || d.watch.input != "unfinished +" {
		t.Fatal("the watch used a generated lookup as the label or replaced the draft")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-field-watch.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.selectDebugFrame(p, 1)
	wait("no partial match or method call", func() bool { return entry.value == "NULL" && entry.failure == "" })
	a.selectDebugFrame(p, 2)
	wait("no global fallback", func() bool { return entry.value == "" && entry.failure != "" })
	a.selectDebugFrame(p, 0)
	wait("the original column", func() bool { return entry.value == "34" && entry.failure == "" })
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "methods untouched") || entry.value != "" || p.science.live != nil {
		t.Fatal("the watch ran an R method, kept a stale value or started an interactive console")
	}
}

func TestVisualScienceDebugRNestedFieldWatchMenu(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "nested-watch.R", `called <- FALSE
assign("[[.special", function(...) { called <<- TRUE; 999 })
model <- list("拟合 甲" = list(result = list("净 额" = 99)))
inner <- function() {
  model <- list("拟合 甲" = list(result = data.frame("净 额" = 34, cost = 12, check.names = FALSE)))
  browser()
  invisible(NULL)
}
outer <- function() {
  model <- list("拟合 甲" = structure(list(result = list("净 额 external" = 809)), class = "special"))
  inner()
}
touch <- function(...) { called <<- TRUE; list("净 额" = 999) }
duplicate <- function() {
  model <- list("拟合 甲" = list(result = list("净 额" = 809, "净 额" = 908)))
  outer()
}
binding <- function() {
  env <- new.env()
  makeActiveBinding("result", touch, env)
  model <- list("拟合 甲" = env)
  duplicate()
}
active <- function() {
  makeActiveBinding("model", touch, environment())
  binding()
}
lazy <- function() {
  delayedAssign("model", touch())
  active()
}
run <- function() { lazy() }
run()
stopifnot(!called)
cat("nested methods untouched")
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 40*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	for _, parent := range []string{"model = <list>", "拟合 甲 = <list>", "result = <data.frame>"} {
		wait(parent, func() bool { return visible(parent) })
		at := center(h.pageHit(parent).Bounds)
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		h.key(gfx.KeyRight)
	}
	const row, expression = "净 额 = 34", `model[["拟合 甲"]][["result"]][["净 额"]]`
	wait("the nested column", func() bool { return visible(row) && len(d.frames) > 2 && strings.Contains(d.frames[1].Name, "outer") })
	d.watch.input = "unfinished +"
	chooseDebugVariableMenu(t, h, row, "native.copyExpression")
	wait("the nested expression", func() bool { return h.driver.Clipboard() == expression })
	if len(d.watch.entries) != 0 || len(d.watch.history) != 0 || d.watch.evaluated != nil {
		t.Fatal("copying the nested path submitted an evaluation")
	}
	chooseDebugVariableMenu(t, h, row, "native.addToWatches")
	wait("the frame's nested column", func() bool { return len(d.watch.entries) == 1 && d.watch.entries[0].value == "34" })
	entry := d.watch.entries[0]
	if entry.label != expression || d.watch.input != "unfinished +" {
		t.Fatal("watch lost the path or changed the draft")
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-nested-watch.png")); err != nil {
			t.Fatal(err)
		}
	}
	clickPausedDebugControl(t, h, a.text.Debug.Watches)
	h.popupHit(expression + " · " + a.text.Debug.Watches)
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := window.Screenshot(filepath.Join(dir, "openide-r-watch-history.png")); err != nil {
			t.Fatal(err)
		}
	}
	h.key(gfx.KeyEscape)
	if d.watch.input != "unfinished +" || d.watch.evaluated != nil {
		t.Fatal("closing the generated history list modified the draft")
	}
	for i, name := range []string{"outer", "duplicate", "binding", "active", "lazy"} {
		frame := i + 1
		if len(d.frames) <= frame || !strings.Contains(d.frames[frame].Name, name) {
			t.Fatalf("missing %s frame in %+v", name, d.frames)
		}
		a.selectDebugFrame(p, frame)
		wait("no dispatch or ambiguous lookup in "+name, func() bool {
			if name == "lazy" {
				return entry.pending == "" && entry.value == "" && strings.Contains(entry.failure, h.shared("desktop.science.debug.argumentUnverified"))
			}
			return entry.pending == "" && entry.value == "NULL" && entry.failure == ""
		})
	}
	a.selectDebugFrame(p, 6)
	wait("no global fallback", func() bool { return entry.value == "" && entry.failure != "" })
	a.selectDebugFrame(p, 7)
	wait("the explicitly selected global frame", func() bool { return entry.value == "99" && entry.failure == "" })
	a.selectDebugFrame(p, 0)
	wait("the original frame", func() bool { return entry.value == "34" && entry.failure == "" })
	a.continueDebug(p)
	wait("the browser to exit", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, "\n"), "nested methods untouched") || entry.value != "" || p.science.live != nil {
		t.Fatal("the nested watch dispatched a method, kept stale data or started a console")
	}
}

func TestVisualScienceDebugRWatchEvaluatedArguments(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "arguments.R", `calls <- 0L
touch <- function(...) { calls <<- calls + 1L; invisible(NULL) }
options(error = touch)
inspect <- function(model) {
  force(model)
  available <- isNamespaceLoaded("rlang") && "env_binding_are_lazy" %in% getNamespaceExports("rlang")
  browser()
  invisible(NULL)
}
symbolFrame <- function() {
  model <- list(fit = list(result = as.name("<promise>")))
  inspect(list(fit = list(result = 34)))
}
nullFrame <- function() {
  model <- list(fit = list(result = NULL))
  symbolFrame()
}
lazyFrame <- function(model) { nullFrame() }
loaded <- isNamespaceLoaded("rlang")
withCallingHandlers(lazyFrame(touch()), error = touch)
stopifnot(calls == 0L, loaded == isNamespaceLoaded("rlang"))
if (requireNamespace("rlang", quietly = TRUE) && "env_binding_are_lazy" %in% getNamespaceExports("rlang")) {
  withCallingHandlers(lazyFrame(touch()), error = touch)
} else cat("predicate unavailable")
stopifnot(calls == 0L)
cat("arguments untouched")
`)
	d := &p.debug
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" || d.showingException() {
				t.Fatalf("%s: %s, unexpected stop %+v", what, d.failure, d.exceptionStop)
			}
			return ready()
		})
	}
	visible := func(label string) bool { _, ok := h.findPageHit(label); return ok }
	wait("the R document", func() bool { server, ok := a.semanticServer(doc); return ok && server.isReady() && doc.sync.opened })
	if !a.debugScienceFile(p, doc) {
		t.Fatal("expected the R debugger")
	}
	wait("the function argument", func() bool { return visible("model = <list>") && len(d.frames) >= 4 })
	loaded := visible("available = TRUE")
	a.setDebugException(p, "error", true)
	a.setDebugException(p, "warning", true)
	for _, parent := range []string{"model = <list>", "fit = <list>"} {
		wait(parent, func() bool { return visible(parent) })
		clickPausedDebugControl(t, h, parent)
		h.key(gfx.KeyRight)
	}
	wait("the forced argument", func() bool { return visible("result = 34") })
	chooseDebugVariableMenu(t, h, "result = 34", "native.addToWatches")
	wait("the generated watch", func() bool { return len(d.watch.entries) == 1 })
	entry := d.watch.entries[0]
	unverified := func() bool {
		return entry.pending == "" && entry.value == "" && strings.Contains(entry.failure, h.shared("desktop.science.debug.argumentUnverified"))
	}
	value := func(want string) bool { return entry.pending == "" && entry.failure == "" && entry.value == want }
	if loaded {
		wait("the verified argument", func() bool { return value("34") })
	} else {
		wait("the unavailable argument", unverified)
	}
	checkOtherFrames := func() {
		t.Helper()
		a.selectDebugFrame(p, 1)
		wait("the exact user symbol", func() bool { return value("<promise>") && entry.typeName == "<symbol>" })
		a.selectDebugFrame(p, 2)
		wait("a real NULL", func() bool { return value("NULL") })
		a.selectDebugFrame(p, 3)
		wait("the unforced argument", unverified)
	}
	checkOtherFrames()
	selection := d.vars.selection
	a.continueDebug(p)
	// The script, never the generated watch, optionally loads rlang.
	wait("the next call or the end of the script", func() bool {
		return d.activeSession() == nil || d.vars.selection != selection && visible("available = TRUE") && value("34")
	})
	if d.activeSession() != nil {
		if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := window.Screenshot(filepath.Join(dir, "openide-r-watch-arguments.png")); err != nil {
				t.Fatal(err)
			}
		}
		checkOtherFrames()
		a.continueDebug(p)
		wait("the script to end", func() bool { return d.activeSession() == nil })
	} else if !strings.Contains(strings.Join(d.output, "\n"), "predicate unavailable") {
		t.Fatal("the second call was skipped despite a usable predicate")
	}
	if !strings.Contains(strings.Join(d.output, "\n"), "arguments untouched") || p.science.live != nil {
		t.Fatal("the watch forced an argument, called an error handler or started an interactive console")
	}
}
