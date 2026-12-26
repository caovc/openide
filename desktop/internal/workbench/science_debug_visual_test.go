//go:build vivahead && lithevisual

package workbench

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/pluginstate"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

// Use an isolated plugin root. The preview test exercises the seed in the
// packaged binary. Ordinary development tests copy an enabled installation.
func scienceArkHarness(t *testing.T, bundled bool) (*harness, *headless.Session) {
	t.Helper()
	prefs, root := store.At(t.TempDir()), t.TempDir()
	// A build may keep TMPDIR under an ignored folder in a checkout.
	// The test workspace must not inherit that repository's exclusions:
	// Core deliberately omits ignored scripts from language-server sync.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	initial := settings{Theme: themeChoice("dark"), Language: "zh-Hans"}
	// The DAP-only fixture has no installed console approval. Opening the
	// project can reload preferences, so persist its opt-out from the start.
	initial.Science.DisableRAutoStart = !bundled
	if err := prefs.Save(settingsFile, initial); err != nil {
		t.Fatal(err)
	}
	pluginRoot := t.TempDir()
	if !bundled {
		plugin := os.Getenv("OPENIDE_TEST_R_PLUGIN")
		if plugin == "" {
			t.Skip("set OPENIDE_TEST_R_PLUGIN to the unpacked R plugin directory")
		}
		raw, err := os.ReadFile(filepath.Join(plugin, "plugin.json"))
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct{ ID, Version string }
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatal(err)
		}
		if manifest.ID == "" || manifest.Version == "" {
			t.Fatal("incomplete plugin metadata")
		}
		if err := os.CopyFS(filepath.Join(pluginRoot, manifest.ID, manifest.Version), os.DirFS(plugin)); err != nil {
			t.Fatal(err)
		}
		if err := pluginstate.New(prefs).SetEnabled(manifest.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	previous := buildprocess.StopGrace()
	t.Cleanup(func() { buildprocess.SetStopGrace(previous) })
	options := Options{
		Kernel:       &testKernel{Client: core.NewClient()},
		PluginKernel: &testKernel{Client: core.NewClient()},
		PluginRoot:   pluginRoot, Store: prefs, Languages: []string{"zh-Hans"},
	}
	var window *headless.Session
	h := newHarnessWithDriver(t, options, func(config app.Config) (*app.Driver, func(), error) {
		config.Width, config.Height = 1440, 900
		var err error
		window, err = headless.Open(config, nil, headless.Options{})
		if err != nil {
			return nil, nil, err
		}
		return window.Driver(), window.Close, nil
	})
	// App.Run normally loads Core's stop grace. Allow both the installed
	// and the bundled adapter to reap Ark on exit, rerun or trust revocation.
	h.app.refreshStopGrace()
	awaitStateWithin(t, h, 20*time.Second, "Core's process exit grace", func() bool {
		return h.app.stopTime.Load() != nil && buildprocess.StopGrace() > 0
	})
	if bundled {
		// The harness constructs a driver without calling App.Run.
		h.app.startPluginInventory()
		h.settleChain()
	}
	h.open(root)
	return h, window
}

func TestVisualScienceDebugRStartCommand(t *testing.T) {
	h, _ := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	doc := openAgentContextFile(t, h, "command.R", "probe <- function() {\n  x <- 41\n  x + 1\n}\nprobe()\n")
	a.chooseTitleConfiguration(p, "")
	a.settings.Keymap = shortcuts.Overrides{"debug.start": {"f5"}}
	a.toggleBreakpointAt(p, doc.path, 3)
	a.focusDocument(doc.id)
	a.invalidator.Invalidate()
	awaitStateWithin(t, h, 30*time.Second, "the focused R script", func() bool {
		server, ok := a.semanticServer(doc)
		return ok && server.isReady() && doc.sync.opened && a.focusedDocument(h.driver.Snapshot().Focused) == doc.view
	})
	d := &p.debug
	for _, action := range []string{"F5", "Run menu"} {
		if action == "F5" {
			h.key(gfx.KeyF5)
		} else {
			a.runCommand(desktopMenuCommand(t, a, "debug.start"), surfaceMenu)
		}
		if !d.loading && !a.chrome.isOpen(catalogIndex[itemDebug]) {
			t.Fatalf("%s did not open Debug (loaded=%t, loading=%t, failure=%q)", action, d.loaded, d.loading, d.failure)
		}
		awaitStateWithin(t, h, 30*time.Second, action+" stopped in command.R", func() bool {
			if d.failure != "" {
				t.Fatal(d.failure)
			}
			return d.hasLocalFrame() && d.frames[d.vars.frame].SourcePath == doc.path && d.frames[d.vars.frame].Line == 3
		})
		if !a.chrome.isOpen(catalogIndex[itemDebug]) {
			t.Fatal("the command left the paused frame hidden")
		}
		a.continueDebug(p)
		awaitStateWithin(t, h, 30*time.Second, action+" normal exit", func() bool { return d.activeSession() == nil })
	}
}

// Exercise the same packaged plugin and native Debug surface as the desktop.
func TestVisualScienceDebugR(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	d := openAgentContextFile(t, h, "分析 ' budget.R", `add <- function(x, y) {
  result <- x + y
  result
}

calculate <- function(x) {
  y <- 2
  z <- add(y, x)
  print(z * 2)
  warning("budget threshold")
}
calculate(3)
cat("complete!\n")
`)
	// The packaged language server must start in parallel. A working DAP
	// connection must not hide a failed LSP launch in the same plugin.
	awaitStateWithin(t, h, 30*time.Second, "Ark to synchronize the R document", func() bool {
		server, ok := a.semanticServer(d)
		return ok && server.isReady() && d.sync.opened
	})
	const breakpoint = 7 // first statement inside calculate
	a.toggleBreakpointAt(p, d.path, breakpoint)
	// The live LSP connection keeps one tracked task until project close.
	// Pump real window events and wait only for each DAP transition.
	pump := func() {
		t.Helper()
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		pump()
		at := center(h.pageHit(label).Bounds)
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
	}
	// Console actions can move into the overflow menu in narrow panes.
	// Current File in the title bar always routes an R file to Ark.
	a.chooseTitleConfiguration(p, "")
	pump()
	debug := center(h.button(itemTitleDebug))
	if err := h.driver.Click(debug.X, debug.Y); err != nil {
		t.Fatal(err)
	}
	state := &p.debug
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("state %s, failure %s, console %q, stack %+v", state.state, state.failure, state.output, state.frames)
		}
	})
	wait := func(what string, predicate func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, what, func() bool {
			if state.failure != "" {
				t.Fatalf("%s: %s", what, state.failure)
			}
			return predicate()
		})
	}
	stopped := func(line int64, local string, value string) bool {
		if state.state != "paused" || len(state.frames) == 0 || state.frames[0].SourcePath != d.path || state.frames[0].Line != line {
			return false
		}
		for _, node := range state.vars.flatten() {
			if node.name == local && strings.Contains(node.value, value) {
				return true
			}
		}
		return false
	}
	wait("R breakpoint with local x", func() bool { return stopped(breakpoint, "x", "3") })
	click(a.text.Debug.StepOver)
	wait("R step over", func() bool { return stopped(breakpoint+1, "y", "2") })
	state.watch.input = "x + y"
	a.addDebugWatch(p)
	wait("R watch value", func() bool {
		return len(state.watch.entries) == 1 && state.watch.entries[0].value == "5"
	})
	capture := func(name string) {
		t.Helper()
		dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
		if dir == "" {
			return
		}
		pump()
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	capture("openide-r-debug.png")
	click(a.text.Debug.StepInto)
	wait("R step into add", func() bool {
		return state.state == "paused" && len(state.frames) > 1 && strings.Contains(state.frames[0].Name, "add") && state.frames[0].SourcePath == d.path
	})
	state.watch.input = "x"
	a.addDebugWatch(p)
	state.watch.input = "x"
	a.evaluateDebugInput(p)
	wait("inner R watch and evaluation", func() bool {
		return state.watch.evaluated != nil && state.watch.evaluated.value == "2" && state.watch.entries[1].value == "2"
	})
	if !strings.Contains(state.frames[1].Name, "calculate") {
		t.Fatalf("unexpected caller: %+v", state.frames[1])
	}
	click(state.frames[1].Name)
	wait("R caller variables", func() bool {
		if state.vars.frame != 1 {
			return false
		}
		for _, node := range state.vars.flatten() {
			if node.name == "x" && node.value == "3" {
				return true
			}
		}
		return false
	})
	if state.watch.evaluated != nil || state.watch.input != "x" {
		t.Fatal("switching to the R caller must clear the inner result and retain the field")
	}
	a.evaluateDebugInput(p)
	wait("R caller evaluation and watch", func() bool {
		return state.watch.evaluated != nil && state.watch.evaluated.value == "3" && state.watch.entries[1].value == "3" &&
			debugExecutionLine(state, d.path) == breakpoint
	})
	capture("openide-r-debug-caller.png")
	click(state.frames[0].Name)
	wait("inner watch after returning to add", func() bool {
		return state.vars.frame == 0 && state.watch.entries[1].value == "2" && state.watch.evaluated == nil
	})
	click(a.text.Debug.StepOut)
	wait("R step out to calculate", func() bool { return stopped(breakpoint+2, "z", "5") })
	click(a.text.Debug.Continue)
	wait("R program exit and output", func() bool {
		return state.activeSession() == nil && strings.Contains(strings.Join(state.output, ""), "complete!")
	})
	a.setDebugException(p, "warning", true)
	a.rerunDebug(p)
	wait("R breakpoint after rerun", func() bool { return stopped(breakpoint, "x", "3") })
	click(a.text.Debug.Continue)
	wait("R warning in calculate", func() bool {
		if state.state != "paused" || debugExecutionLine(state, d.path) != 9 || !h.shows("budget threshold") {
			return false
		}
		for _, node := range state.vars.flatten() {
			if node.name == "z" && node.value == "5" {
				return true
			}
		}
		return false
	})
	capture("openide-r-debug-warning.png")
	// Check before revoking trust, which can reset the startup state.
	if !a.settings.Science.DisableRAutoStart || p.science.client != nil || p.scienceLayout.rStartAttempted {
		t.Fatal("independent debug sessions must respect the console startup opt-out")
	}
	a.applyProjectTrust(p, false)
	if state.activeSession() != nil || len(state.breakpoints[d.path]) != 1 {
		t.Fatal("revoking trust must end the debugger without discarding breakpoints")
	}
}

// The initial title action and the Debug window's rerun must both save
// the script. Rerun still targets the first file with another tab active.
func TestVisualScienceDebugRSavesAndRerunsOriginalScript(t *testing.T) {
	h, window := scienceArkHarness(t, false)
	a, p := h.app, h.app.project
	a.ensureScienceLayout(p)
	a.settings.DisableAutoSave = true
	other := openAgentContextFile(t, h, "other.R", "stop('wrong target')\n")
	doc := openAgentContextFile(t, h, "模型 文件/预算 ' 提取.Rscript", `score <- function() {
  n <- 1
  round(n / 2)
}
cat("score=", score(), "\n", sep = "")
`)
	d := &p.debug
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("state %s, preparing %v, failure %s, out %q, stack %+v", d.state, d.preparing, d.failure, d.output, d.frames)
		}
	})
	wait := func(what string, ready func() bool) {
		t.Helper()
		awaitStateWithin(t, h, 45*time.Second, what, func() bool {
			if d.failure != "" {
				t.Fatalf("%s: %s", what, d.failure)
			}
			return ready()
		})
	}
	wait("the R language server", func() bool {
		server, ok := a.semanticServer(other)
		return ok && server.isReady() && other.sync.opened
	})
	a.chooseTitleConfiguration(p, "")
	a.toggleBreakpointAt(p, doc.path, 3)
	for pass, value := range []string{"8", "6"} {
		before := d.activeSession()
		if !doc.view.ApplyEdit(editorview.Edit{StartLine: 1, StartColumn: 7, EndLine: 1, EndColumn: 8, Text: value}, true) {
			t.Fatal("edit refused")
		}
		if pass > 0 {
			if before == nil || !before.sourceEdited(doc) {
				t.Fatal("the first session kept its stale source")
			}
			a.selectDocument(p, other.id)
		}
		if err := h.driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if !doc.dirty() || pass > 0 && a.selectedEditorDocument() != other {
			t.Fatal("expected the unsaved original script")
		}
		at := center(h.button(itemTitleDebug))
		if pass > 0 {
			at = center(h.pageHit(h.shared("native.rerun")).Bounds)
		}
		if err := h.driver.Click(at.X, at.Y); err != nil {
			t.Fatal(err)
		}
		wait("the new session to stop with n = "+value, func() bool {
			_, shown := h.findPageHit("n = " + value)
			return shown && d.activeSession() != before && a.selectedEditorDocument() == doc && debugExecutionLine(d, doc.path) == 2
		})
		raw, err := os.ReadFile(doc.path)
		if err != nil || string(raw) != documentText(doc) || doc.dirty() || d.preparing || d.activeSession().sourceEdited(doc) {
			t.Fatalf("the debugger did not use the saved revision: %q, %v", raw, err)
		}
	}
	if dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "openide-r-script-rerun.png")); err != nil {
			t.Fatal(err)
		}
	}
	a.continueDebug(p)
	wait("the original script to finish", func() bool { return d.activeSession() == nil })
	if !strings.Contains(strings.Join(d.output, ""), "score=3") || p.science.live != nil {
		t.Fatal("rerun used a different file, the old version or an interactive session")
	}
}
