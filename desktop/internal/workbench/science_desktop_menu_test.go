package workbench

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/integrations"
)

func scienceDesktopActions(t *testing.T, a *App) map[string]command {
	t.Helper()
	out := make(map[string]command)
	for _, action := range a.scienceMenuCommands() {
		if action.id == "" || action.title == "" || action.group == "" || strings.Contains(action.title, "{name}") {
			t.Fatalf("invalid science command %q: %q", action.id, action.title)
		}
		if _, duplicate := out[action.id]; duplicate {
			t.Fatalf("duplicate science command %s", action.id)
		}
		out[action.id] = action
	}
	return out
}

func TestScienceDesktopMenuCatalog(t *testing.T) {
	for _, lang := range []string{"en-US", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{lang})
			a := h.app
			settingsOnly := func() {
				t.Helper()
				list := scienceDesktopActions(t, a)
				if len(list) != 2 || !list["science.settingsR"].runnable() || !list["science.settingsSAS"].runnable() {
					t.Fatalf("expected only global interpreter preferences, got %d commands", len(list))
				}
				if label := list["science.settingsSAS"].title; strings.Contains(label, "Windows") != (runtime.GOOS != "windows") {
					t.Fatalf("SAS platform label %q", label)
				}
			}
			settingsOnly()
			h.open(t.TempDir())
			p, d := openSyncDocumentText(t, h, a.project.root, "analysis.R", "print(42)\n  \n")
			d.view.SetSelection(0, 0)
			list := scienceDesktopActions(t, a)
			counts := make(map[string]int)
			for _, c := range a.commands() {
				counts[c.id]++
			}
			for id := range list {
				if counts[id] != 1 {
					t.Fatalf("command catalog contains %d entries for %s", counts[id], id)
				}
			}
			if cmd := list[debugConsoleCommandID]; cmd.title != h.shared("desktop.science.debug.session.launch") ||
				cmd.runnable() || !a.nativeMenuItem(cmd).disabled {
				t.Fatal("current-session debugging needs an active Ark console")
			}
			if !list["science.run"].runnable() || !list["science.runFile"].runnable() ||
				list["science.run"].shortcut == "" || !list["science.start"].runnable() ||
				list["science.restart"].runnable() || list["science.stop"].runnable() {
				t.Fatal("wrong execution or startup actions before starting R")
			}
			if list["science.switchSAS"].runnable() != (runtime.GOOS == "windows") {
				t.Fatal("SAS switching did not follow the host platform")
			}
			for _, id := range scienceTools {
				tool, ok := list[toolCommandPrefix+id]
				if id == itemScienceLog {
					if ok || counts[toolCommandPrefix+id] != 0 {
						t.Fatal("R exposed a separate log command")
					}
					continue
				}
				if !ok || tool.runnable() == a.chrome.isOpen(catalogIndex[id]) {
					t.Fatalf("wrong open state for %s", id)
				}
			}
			a.runCommand(list[toolCommandPrefix+itemScienceHistory], surfaceMenu)
			if !a.chrome.isOpen(catalogIndex[itemScienceHistory]) || p.science.client != nil {
				t.Fatal("history must open without executing code")
			}
			p.science.provider = &integrations.SAS
			if runtime.GOOS == "windows" {
				a.switchScienceProfile(p, &integrations.SAS)
				sas := scienceDesktopActions(t, a)
				if !sas["science.switchR"].runnable() || sas[toolCommandPrefix+itemScienceHistory].id != "" ||
					sas[toolCommandPrefix+itemScienceLog].id == "" ||
					sas[toolCommandPrefix+itemScienceVariables].title != a.text.Commands.ShowTool(h.shared("desktop.sasResults.libraries")) {
					t.Fatal("SAS must use the library, task, result and flow panes")
				}
			} else {
				available := scienceDesktopActions(t, a)
				if !available["science.settingsR"].runnable() || !available["science.settingsSAS"].runnable() ||
					!available["science.layoutR"].runnable() || !available["science.layoutSAS"].runnable() {
					t.Fatal("an unavailable interpreter must leave the two settings and both layouts accessible")
				}
				// Switching workspaces and focusing a local pane work without
				// a supported interpreter. Execution actions must stay hidden.
				for id := range available {
					switch id {
					case "science.settingsR", "science.settingsSAS", "science.layoutR", "science.layoutSAS",
						sciencework.CommandScript, sciencework.CommandNotebook,
						sciencework.CommandFocusSource, sciencework.CommandFocusConsole, sciencework.CommandFocusVariables, sciencework.CommandFocusPlots:
					default:
						t.Fatalf("an unavailable interpreter exposed %q", id)
					}
				}
			}
		})
	}
}

func TestScienceDesktopMenuLocalProjectOnly(t *testing.T) {
	for _, p := range []*project{{standalone: true}, {remote: &remoteProject{}}} {
		a := &App{project: p}
		list := scienceDesktopActions(t, a)
		if len(list) != 2 || !list["science.settingsR"].runnable() || !list["science.settingsSAS"].runnable() {
			t.Fatal("standalone and remote documents must not start local sessions")
		}
	}
}

func TestScienceDesktopMenuSelectionAndTrust(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "analysis.R", "print(42)\n  \n")
	a.applyProjectTrust(p, false)
	d.view.SetSelection(0, 0)
	line := scienceDesktopActions(t, a)["science.run"]
	d.view.SetSelection(9, 0)
	selection := scienceDesktopActions(t, a)["science.run"]
	if !selection.runnable() || selection.title == line.title {
		t.Fatal("reversed selection must replace the current-line command")
	}
	a.runCommand(line, surfaceMenu)
	if len(a.prompts.queue) != 0 {
		t.Fatal("a stale line action picked up a newer selection")
	}
	for _, action := range []command{selection, scienceDesktopActions(t, a)["science.start"]} {
		a.runCommand(action, surfaceMenu)
		if !p.trust.asking || len(a.prompts.queue) != 1 || p.science.client != nil || p.science.busy {
			t.Fatal("execution must wait for project trust")
		}
		a.answerPrompt(nil)
		if p.trust.allowed() || p.science.client != nil || len(p.science.panels.history) != 0 {
			t.Fatal("cancelling trust started the interpreter or submitted code")
		}
	}
	d.view.SetSelection(10, 10)
	list := scienceDesktopActions(t, a)
	if list["science.run"].runnable() || !list["science.runFile"].runnable() {
		t.Fatal("a blank line must not run or disable a valid script")
	}
	a.runScience(p, d, false)
	if p.trust.asking || len(a.prompts.queue) != 0 {
		t.Fatal("a blank line requested project trust")
	}
	d.large = true
	if scienceDesktopActions(t, a)["science.runFile"].runnable() {
		t.Fatal("large file offered execution")
	}
	d.large = false
	openSyncDocument(t, h, p.root, "ordinary.txt")
	a.runCommand(list["science.runFile"], surfaceMenu)
	if len(a.prompts.queue) != 0 || scienceDesktopActions(t, a)["science.run"].runnable() {
		t.Fatal("a different editor tab retained the previous script target")
	}
}

func TestScienceRunSwitchIgnoresWhitespace(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "empty.R", " \t\n\u3000")
	// Simulate the other provider without starting COM or a new R process.
	client := datasession.New(p.ctx, &integrations.SAS, p.root)
	t.Cleanup(client.Close)
	p.science.provider, p.science.client = &integrations.SAS, client
	for _, tc := range []struct {
		start, end, wantStart, wantEnd int
		file                           bool
	}{{0, 0, 3, 3, false}, {0, 2, 0, 2, false}, {3, 3, 3, 3, true}} {
		d.view.SetSelection(tc.start, tc.end)
		if scienceMenuHasCode(d, tc.file) {
			t.Fatal("menu offered to run whitespace")
		}
		a.runScience(p, d, tc.file)
		if len(a.prompts.queue) != 0 || p.science.client != client || p.science.active() != &integrations.SAS || p.science.busy {
			t.Fatal("whitespace execution tried to replace the live session")
		}
		if start, end := d.view.Selection(); start != tc.wantStart || end != tc.wantEnd {
			t.Fatalf("selection after blank input: %d..%d", start, end)
		}
	}
}

func TestScienceDesktopMenuBusySession(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	client := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(client.Close)
	s.client = client
	idle := scienceDesktopActions(t, a)
	if !idle["science.restart"].runnable() || idle["science.start"].runnable() {
		t.Fatal("idle R session should allow restart only")
	}
	s.busy = true
	s.interrupt = client.PrepareInterrupt(&datasession.Request{Op: "execute"})
	busy := scienceDesktopActions(t, a)
	if busy["science.restart"].runnable() || busy["science.switchSAS"].runnable() ||
		!busy["science.stop"].runnable() || busy["science.interrupt"].runnable() != (s.interrupt != nil) {
		t.Fatal("busy session offered the wrong recovery actions")
	}
	a.runCommand(idle["science.restart"], surfaceMenu)
	if len(a.prompts.queue) != 0 {
		t.Fatal("late restart opened a destructive prompt while busy")
	}
	if s.interrupt != nil {
		a.runCommand(busy["science.interrupt"], surfaceMenu)
		if !s.interrupting || scienceDesktopActions(t, a)["science.interrupt"].runnable() {
			t.Fatal("duplicate interrupt offered for the same calculation")
		}
	}
	a.runCommand(busy["science.stop"], surfaceMenu)
	if len(a.prompts.queue) != 1 || a.prompts.queue[0].text != h.shared("desktop.science.confirmStop") {
		t.Fatal("stop bypassed the memory-loss warning")
	}
	a.answerPrompt(nil)
	if s.client != client {
		t.Fatal("cancelling stop lost the original session")
	}
}

func TestScienceDesktopMenuRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises script execution through the desktop commands")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	const script = "x <- 21\nprint(2*x)"
	p, d := openSyncDocumentText(t, h, a.project.root, "analysis.R", script)
	t.Cleanup(func() { a.closeScience(p) })
	s := &p.science
	run := func(id string) {
		t.Helper()
		cmd := scienceDesktopActions(t, a)[id]
		if !cmd.runnable() {
			t.Fatalf("%s is unavailable", id)
		}
		a.runCommand(cmd, surfaceMenu)
		h.await(id, func() bool { return !s.busy })
	}
	// A previously used R console stays attached to its language even on
	// Windows, where a blank console can adopt the SAS preset's runtime.
	s.console = "> 1 + 1\n[1] 2\n"
	run("science.layoutSAS")
	if p.scienceProfile() != &integrations.SAS || s.active() != &integrations.R || s.client != nil {
		t.Fatal("previewing the SAS layout changed the R console")
	}
	run("science.start")
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R || s.client == nil ||
		!a.chrome.isOpen(catalogIndex[itemScience]) {
		t.Fatal("Start R from the SAS preview did not reveal the active R console")
	}
	d.view.SetSelection(0, len("x <- 21"))
	run("science.run")
	d.view.SetSelection(len(script), len(script))
	run("science.run")
	run("science.runFile")
	if h := s.panels.history; len(h) != 3 || h[0] != "x <- 21" || h[1] != "print(2*x)" || h[2] != script ||
		strings.Count(s.console, "[1] 42") != 2 {
		t.Fatalf("incorrect run target: history %q, output %q", h, s.console)
	}
}
