package workbench

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

func focusRScript(t *testing.T, h *harness, d *document, at int) {
	t.Helper()
	d.view.SetSelection(at, at)
	h.app.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
}

func TestScienceRScriptSectionInsertionBoundaries(t *testing.T) {
	const setup = "x <- 1\r\n# Data ----\r\n"
	for _, statement := range []string{"", "data <- r\"(\r\n# sample\r\n", "f <- function(x) {\r\n  x\r\n", "y <-\r\n# deferred\r\n", "if (ok)\r\n"} {
		if at := scienceRSectionOffset(setup + statement); at != len(setup) {
			t.Fatalf("heading would split %q at offset %d", statement, at)
		}
	}
}

func TestScienceRScriptUnclosed(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	for _, example := range []struct{ name, code string }{
		{"raw.R", "x <- r\"(abc"},
		{"string.R", "# %% Setup\nx <- 'unterminated\n"},
		{"function.R", "f <- function(x) {\n  x + 1\n"},
		{"assignment.R", "x <-\n"},
	} {
		p, d := openSyncDocumentText(t, h, h.app.project.root, example.name, example.code)
		focusRScript(t, h, d, len(example.code))
		scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'i')
		if documentText(d) != example.code || d.dirty() || p.science.client != nil {
			t.Fatalf("inserted a hidden delimiter inside %s", example.name)
		}
	}
}

func TestScienceRScriptInsert(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-Hans"})
	h.open(t.TempDir())
	a := h.app
	a.settings.DisableAutoSave = true
	a.applyProjectTrust(a.project, false)
	const first = "# %% Data\r\n数据 <- r\"(\r\n# %% literal\r\n)\"\r\n"
	const last = "# + Results\r\nprint(数据)"
	const src = first + last
	p, d := openSyncDocumentText(t, h, a.project.root, "source.Rscript", src)
	at := strings.Index(first, "数据")
	focusRScript(t, h, d, at)
	d.view.SetSelection(at+len("数据"), at)
	old := desktopMenuCommand(t, a, "science.insertSection")
	scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'i')
	got := documentText(d)
	if got != first+"# %%\r\n\r\n"+last {
		t.Fatalf("inserted inside a raw string or replaced code: %q", got)
	}
	if from, to := d.view.Selection(); from != to || from != len(first+"# %%\r\n") {
		t.Fatalf("new empty cell caret at %d..%d", from, to)
	}
	a.runCommand(old, surfaceMenu)
	if documentText(d) != got || !d.view.Undo() || documentText(d) != src {
		t.Fatal("a stale menu command edited the new revision or insertion required multiple undos")
	}
	focusRScript(t, h, d, strings.Index(src, "literal"))
	scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'r')
	name := h.shared("desktop.science.rScript.name")
	if got := documentText(d); got != first[:at]+"# "+name+" ----\r\n"+first[at:]+last {
		t.Fatalf("inserted section damaged the original line: %q", got)
	}
	if from, to := d.view.Selection(); from != at+2 || to != from+len(name) {
		t.Fatal("the localized section title was not selected")
	}
	h.typeText("测量")
	if !strings.Contains(documentText(d), "# 测量 ----\r\n数据") {
		t.Fatal("typing a section label affected the marker or source")
	}
	focusRScript(t, h, d, len(documentText(d)))
	h.clickLabeled(h.shared("desktop.science.rScript.insertCell"))
	h.settleChain()
	if !strings.HasSuffix(documentText(d), last+"\r\n# %%\r\n") || !d.view.Owns(h.driver.Snapshot().Focused) {
		t.Fatalf("button did not insert at EOF and return editor focus: %q", documentText(d))
	}
	if p.trust.asking || p.science.client != nil {
		t.Fatal("editing a script prompted for trust or started R")
	}
}

func refreshRScriptFolds(h *harness) {
	now := h.app.now
	clock := now()
	h.app.now = func() time.Time { return clock }
	defer func() { h.app.now = now }()
	h.redraw()
	clock = clock.Add(foldDelay)
	h.redraw()
}

func TestScienceRScriptMenu(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	a.settings.DisableAutoSave = true
	a.applyProjectTrust(a.project, false)
	const src = "x <- 42\nprint(x)\n"
	p, d := openSyncDocumentText(t, h, a.project.root, "plain.R", src)
	focusRScript(t, h, d, 0)
	if a.scienceKey(gfx.KeyEvent{Target: h.driver.Snapshot().Focused, Key: gfx.KeyEnter, Modifiers: ui.Primary | ui.Shift}).Handled || p.trust.asking {
		t.Fatal("the cell shortcut ran an unmarked script")
	}
	h.clickLabeled(h.shared("desktop.science.rScript.actions"))
	h.popupClick(h.shared("desktop.science.rScript.insertSection"))
	h.settleChain()
	if !strings.HasPrefix(documentText(d), "# "+h.shared("desktop.science.rScript.name")+" ----\n"+src) || p.trust.asking {
		t.Fatal("the script menu cannot insert the first heading")
	}
	refreshRScriptFolds(h)
	h.await("new section", func() bool { return d.folds.sections != nil })
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.rSections.open"))
	h.popupClick(h.shared("desktop.science.runFile"))
	h.settleChain()
	if !p.trust.asking || p.science.client != nil {
		t.Fatal("running a script from the menu did not require trust")
	}
	a.answerPrompt(nil)
}

func TestScienceRScriptReadOnlyRefresh(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "locked.R", "# Setup ----\nx <- 1\n")
	h.await("first heading", func() bool { return d.folds.sections != nil })
	h.app.insertForTest(d, "# Check ----\nprint(x)\n")
	h.app.toggleReadOnly(d)
	refreshRScriptFolds(h)
	h.await("refresh while locked", func() bool { return d.folds.sections != nil && len(d.folds.sections.items) == 2 })
	if _, ok := h.findPageHit(h.shared("desktop.science.rSections.open")); ok || scienceRScriptDocument(p, d) {
		t.Fatal("the script toolbar offered editing while locked")
	}
	h.app.toggleReadOnly(d)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.rSections.open"))
	h.popupHit(d.folds.sections.items[1].label(h.app.language()))
}

func TestScienceRScriptShortcutConflicts(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	a.applyProjectTrust(a.project, false)
	const src = "# %%\nx <- 1\n# %%\nprint(x)\n# +\ny <- x+1\n"
	p, d := openSyncDocumentText(t, h, a.project.root, "keys.R", src)
	focusRScript(t, h, d, strings.Index(src, "print"))
	target := h.driver.Snapshot().Focused
	before := a.settings.Keymap
	for _, action := range scienceRScriptDefaults {
		key := action.key
		event := gfx.KeyEvent{Target: target, Key: key.Key, Modifiers: key.Modifiers}
		if key.Char != 0 {
			event.Text = strings.ToUpper(string(key.Char))
		}
		cmd := desktopMenuCommand(t, a, action.id)
		if cmd.shortcut != shortcuts.Keycaps(key) || !cmd.runnable() {
			t.Fatalf("%s missing shortcut or disabled: %+v", action.id, cmd)
		}
		a.settings.Keymap = before.With("editor.find", []keymap.Chord{key})
		if a.scienceKey(event).Handled || desktopMenuCommand(t, a, action.id).shortcut != "" || a.scienceRScriptHint(action.id, "title") != "title" {
			t.Fatalf("%s shadowed or advertised a user-defined binding", action.id)
		}
		a.settings.Keymap = before
	}
	insert := gfx.KeyEvent{Target: target, Modifiers: ui.Primary | ui.Shift, Text: "i"}
	d.view.SetReadOnly(true)
	if a.scienceKey(insert).Handled {
		t.Fatal("the command claimed an uneditable script")
	}
	d.view.SetReadOnly(false)
	if err := h.driver.Compose("字"); err != nil {
		t.Fatal(err)
	}
	if a.scienceKey(insert).Handled || p.trust.asking || p.science.client != nil || documentText(d) != src {
		t.Fatal("a script command replaced a composition, edited text or ran code")
	}
	h.key(gfx.KeyEscape)
	_, ordinary := openSyncDocumentText(t, h, p.root, "plain.txt", src)
	focusRScript(t, h, ordinary, 0)
	insert.Target = h.driver.Snapshot().Focused
	if a.scienceKey(insert).Handled || documentText(ordinary) != src {
		t.Fatal("the script shortcut intercepted a different language")
	}
}

// A 160px split can keep the execution controls in place by moving
// insertion into the same menu as section navigation.
func narrowRScriptMenu(t *testing.T, h *harness) (*project, *document) {
	t.Helper()
	root := h.app.project.root
	openSyncDocumentText(t, h, root, "notes.txt", "Review the report\n")
	p, d := openSyncDocumentText(t, h, root, "overview.R", scienceRSectionReport)
	h.await("R section titles", func() bool { return d.folds.sections != nil })
	h.rightClickAt(h.tabHit(d.name))
	h.clickNamed(h.shared("desktop.contextMenu.split"))
	h.clickNamed(h.shared("desktop.contextMenu.splitMoveRight"))
	h.settleChain()
	layout := p.terms.layout
	if layout == nil || !layout.row || layout.second == nil || !layout.second.contains(d.group) {
		t.Fatal("script was not moved to a separate editor")
	}
	layout.state.Ratio = 0.999
	at := strings.Index(scienceRSectionReport, "score <-")
	d.view.SetSelection(at, at)
	h.redraw()
	h.settleChain()
	var bounds gfx.Rect
	for _, group := range h.app.term.groups {
		if group.id == d.group {
			bounds = group.body
		}
	}
	if bounds.Width < editorGroupMinWidth-1 || bounds.Width > editorGroupMinWidth+1 {
		t.Fatalf("unexpected split width: %v", bounds)
	}
	left := bounds.X
	for _, label := range []string{
		h.shared("desktop.science.rExecution.runExpression"), h.shared("desktop.science.rExecution.runCell"),
		h.shared("desktop.science.rExecution.runAbove"), h.shared("desktop.science.rExecution.runNext"),
		h.shared("desktop.science.rSections.open"),
	} {
		r := h.pageHit(label).Bounds
		if r.X < left || r.Right() > bounds.Right()+1 || r.Width < 22 {
			t.Fatalf("control %q overlaps another action or exceeds the editor: %v within %v", label, r, bounds)
		}
		left = r.Right()
	}
	h.clickLabeled(h.shared("desktop.science.rSections.open"))
	h.popupHit(h.shared("desktop.science.rScript.insertCell"))
	h.popupHit(h.shared("desktop.science.rScript.insertSection"))
	h.popupHit(h.shared("desktop.science.runFile"))
	h.popupHit(h.shared("desktop.science.rSections.collapse"))
	return p, d
}

func TestScienceRScriptCompactActions(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS uses native menus")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := openSyncDocumentText(t, h, h.app.project.root, "guide.R", scienceRSectionReport)
	if err := h.driver.Resize(640, 520); err != nil {
		t.Fatal(err)
	}
	focusRScript(t, h, d, 0)
	h.clickNamed(h.shared("desktop.menu.open"))
	h.popupClick(h.shared("desktop.science.title"))
	for _, id := range []string{"science.settingsR", "science.settingsSAS"} {
		if bounds := h.popupHit(desktopMenuCommand(t, h.app, id).title); bounds.Y < 0 || bounds.Bottom() > 520 {
			t.Fatalf("the script commands displaced %s offscreen", id)
		}
	}
	h.popupClick(h.shared("desktop.science.rScript.actions"))
	h.popupHit(h.shared("desktop.science.rExecution.runCell"))
	debug := h.popupHit(h.shared("desktop.science.debug.session.launch"))
	if debug.X < 0 || debug.Right() > 640 || debug.Y < 0 || debug.Bottom() > 520 || debug.Height <= 0 {
		t.Fatalf("the shared R debugger is outside the compact script menu: %+v", debug)
	}
	h.popupClick(h.shared("desktop.science.rScript.insertSection"))
	h.settleChain()
	if h.app.title.menuOpen || !strings.HasPrefix(documentText(d), "# "+h.shared("desktop.science.rScript.name")+" ----\n"+scienceRSectionReport) || p.science.client != nil {
		t.Fatal("inserting a section from the nested compact menu failed")
	}
}

func TestScienceRScriptNarrowEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.settings.DisableAutoSave = true
	p, d := narrowRScriptMenu(t, h)
	h.popupClick(h.shared("desktop.science.rScript.insertCell"))
	h.settleChain()
	if !strings.Contains(documentText(d), "# %%\n\n# Model ####") || !d.view.Owns(h.driver.Snapshot().Focused) || p.science.client != nil {
		t.Fatalf("inserting after the active section changed the wrong cell: %q", documentText(d))
	}
}

func TestScienceRScriptMenuHeight(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS uses native menus")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, d := openSyncDocumentText(t, h, h.app.project.root, "height.R", scienceRSectionReport)
	for _, height := range []int{768, 1200} {
		if err := h.driver.Resize(1024, height); err != nil {
			t.Fatal(err)
		}
		focusRScript(t, h, d, 0)
		h.clickNamed(h.shared("desktop.menu.open"))
		h.popupClick(h.shared("desktop.science.title"))
		settings := h.popupHit(desktopMenuCommand(t, h.app, "science.settingsSAS").title)
		if settings.Y < 0 || settings.Bottom() > float32(height) {
			t.Fatalf("settings outside a %dpx window: %v", height, settings)
		}
		if height == 768 {
			h.popupClick(h.shared("desktop.science.rScript.actions"))
		}
		h.popupClick(h.shared("desktop.science.rScriptNavigation.next"))
		h.settleChain()
		if _, caret := d.view.SelectionOffsets(); caret != strings.Index(scienceRSectionReport, "## Model") ||
			h.app.title.menuOpen || p.science.client != nil || !d.view.Owns(h.driver.Snapshot().Focused) {
			t.Fatalf("script navigation in %dpx window: caret=%d want=%d menu=%t client=%t focus=%v editor=%v",
				height, caret, strings.Index(scienceRSectionReport, "## Model"), h.app.title.menuOpen,
				p.science.client != nil, h.driver.Snapshot().Focused, d.hit)
		}
	}
}

func TestScienceRScriptAdjacentNavigation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.applyProjectTrust(h.app.project, false)
	const src = "initial <- 1\n# %% First\nx <- initial\n# + Empty\n# Empty on purpose\n# %% Last\nprint(x)\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "nav.R", src)
	focusRScript(t, h, d, strings.Index(src, "x <-"))
	check := func(prefix string) {
		t.Helper()
		if from, to := d.view.Selection(); from != to || from != strings.Index(src, prefix) || !d.view.Owns(h.driver.Snapshot().Focused) {
			t.Fatalf("wanted focused caret on %q at %d, got %d..%d", prefix, strings.Index(src, prefix), from, to)
		}
		if p.trust.asking || p.science.client != nil || d.dirty() {
			t.Fatal("navigation ran code or changed the document")
		}
	}
	move := func(key gfx.Key, want string) {
		t.Helper()
		if err := h.driver.Key(key, ui.Primary); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		check(want)
	}
	stale := desktopMenuCommand(t, h.app, "science.previousCell")
	if desktopMenuCommand(t, h.app, "science.runFollowingCell").runnable() || !desktopMenuCommand(t, h.app, "science.runCellsBelow").runnable() {
		t.Fatal("a single empty neighbor was confused with the following range")
	}
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt, 'n')
	check("x <-")
	move(gfx.KeyPageDown, "# + Empty")
	h.app.runCommand(stale, surfaceMenu)
	check("# + Empty")
	move(gfx.KeyPageDown, "# %% Last")
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt, 'p')
	check("# %% Last")
	if desktopMenuCommand(t, h.app, "science.nextCell").runnable() || desktopMenuCommand(t, h.app, "science.runCellsBelow").runnable() {
		t.Fatal("commands targeting a missing cell remained enabled")
	}
	h.clickLabeled(h.shared("desktop.science.rScript.actions"))
	h.popupClick(h.shared("desktop.science.rScriptNavigation.more"))
	h.popupClick(h.shared("desktop.science.rScriptNavigation.previous"))
	h.settleChain()
	check("# + Empty")
	move(gfx.KeyPageUp, "# %% First")
	move(gfx.KeyPageUp, "initial")
	if desktopMenuCommand(t, h.app, "science.previousCell").runnable() {
		t.Fatal("there is no cell before the preamble")
	}
}

func TestScienceRScriptAdjacentMenuExpires(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	const src = "# %%\nx <- 1\n# %%\nprint(x)\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "expired.R", src)
	focusRScript(t, h, d, 0)
	more := h.shared("desktop.science.rScriptNavigation.more")
	for _, change := range []func(){
		func() { d.view.SetSelection(len(src), len(src)) },
		func() { p.science.rGeneration++ },
	} {
		h.clickLabeled(h.shared("desktop.science.rScript.actions"))
		h.popupHit(more)
		change()
		h.redraw()
		h.settleChain()
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.Label == more {
				t.Fatal("a stale menu offered commands targeting another cell or interpreter")
			}
		}
	}
}

func TestScienceRScriptAdjacentSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs adjacent R cells")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	const setup = "x <- 6"
	const calc = "y <- x+1"
	const below = calc + "\n# + Report\nprint(y*6)"
	const src = "# %% Setup\n" + setup + "\n# %% Current\nstop('skipped')\n# %% Compute\n" + below + "\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "adjacent.R", src)
	t.Cleanup(func() { h.app.closeScience(p) })
	at := strings.Index(src, "stop(")
	focusRScript(t, h, d, at)
	run := func(key rune, mods gfx.Modifiers, code string) {
		t.Helper()
		scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt|mods, key)
		if history := p.science.panels.history; len(history) == 0 || history[len(history)-1] != code {
			t.Fatalf("expected %q, history %q, console %q", code, history, p.science.console)
		}
		if from, to := d.view.Selection(); from != at || to != at || d.dirty() {
			t.Fatal("an adjacent execution moved or modified the current source")
		}
	}
	run('p', 0, setup)
	run('n', 0, calc)
	run('n', ui.Shift, below)
	if !strings.Contains(p.science.console, "[1] 42") || strings.Contains(p.science.console, "skipped") {
		t.Fatalf("adjacent commands ran the wrong cells: %s", p.science.console)
	}
}

func TestScienceRScriptShortcutSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an R script with the editor shortcuts")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	const first = "a <- 6"
	const second = "print(a * 7)"
	const src = "# %% Setup\n" + first + "\n# + Results\n" + second + "\n"
	p, d := openSyncDocumentText(t, h, h.app.project.root, "keys.R", src)
	t.Cleanup(func() { h.app.closeScience(p) })
	s := &p.science
	at := strings.Index(src, second)
	focusRScript(t, h, d, at)
	scienceConsoleChord(t, h, ui.Primary|ui.Shift|gfx.ModifierAlt, 'p')
	check := func(code string) {
		t.Helper()
		if h := s.panels.history; s.busy || len(h) == 0 || h[len(h)-1] != code {
			t.Fatalf("want %q, history %q, console %q", code, h, s.console)
		}
		if pos, _ := d.view.Selection(); pos != at || documentText(d) != src {
			t.Fatal("a run-only shortcut advanced the cursor or changed code")
		}
	}
	check(first)
	if err := h.driver.Key(gfx.KeyEnter, ui.Primary|ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	check(second)
	if !strings.Contains(s.console, "[1] 42") {
		t.Fatal("running the current cell omitted the previous setup")
	}
	scienceConsoleChord(t, h, ui.Primary|gfx.ModifierAlt, 'r')
	check(src)
}

func TestScienceRunAllShortcutRepeat(t *testing.T) {
	for _, ext := range []string{"R", "qmd", "Rmd", "ipynb"} {
		t.Run(ext, func(t *testing.T) {
			h := newHarness(t, &testKernel{Client: core.NewClient()})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			a.applyProjectTrust(p, false)
			var target gfx.ID
			if ext == "ipynb" {
				_, v := openNotebookForCompletion(t, h)
				target = v.fieldID
			} else {
				code := "value <- 71\n"
				if ext != "R" {
					code = scienceRAllReport
				}
				_, d := openSyncDocumentText(t, h, p.root, "run."+ext, code)
				focusRScript(t, h, d, 0)
				target = h.driver.Snapshot().Focused
			}
			event := gfx.KeyEvent{Target: target, Text: "r", Modifiers: scienceRunAllChord.Modifiers, Repeat: true}
			a.settings.Keymap = shortcuts.Overrides{"editor.find": {shortcuts.Encode(scienceRunAllChord)}}
			if a.scienceKey(event).Handled {
				t.Fatal("a user-defined shortcut was claimed by Run All")
			}
			a.settings.Keymap = nil
			// macOS normally keeps this chord for Continue while debugging.
			if owner, bound := a.settings.Keymap.Owner(scienceRunAllChord, ""); bound && owner.ID == shortcuts.Continue {
				p.debug.preparing = true
				if a.scienceKey(event).Handled {
					t.Fatal("Run All intercepted Continue")
				}
				p.debug.preparing = false
			}
			if !a.scienceKey(event).Handled || p.trust.asking || p.science.client != nil {
				t.Fatal("a held key reached Run All after ownership changed")
			}
			event.Repeat = false
			if !a.scienceKey(event).Handled || !p.trust.asking || p.science.client != nil {
				t.Fatal("a fresh Run All did not reach the project trust check")
			}
		})
	}
}

func TestScienceRunAllShortcutOwners(t *testing.T) {
	p := &project{}
	a := &App{project: p}
	check := func(want bool) {
		t.Helper()
		for i, key := range []keymap.Chord{a.scienceRScriptKey("science.runFile"), a.scienceRChunkKey("all"), a.scienceNotebookRunAllKey()} {
			if key.Valid() != want || want && key != scienceRunAllChord {
				t.Fatalf("Run All action %d key=%v, want enabled=%v, overrides=%v", i, key, want, a.settings.Keymap)
			}
		}
	}
	// Exercise the platform's actual defaults, not a hard-coded assumption
	// that every desktop uses F9 to resume the debugger.
	owner, bound := a.settings.Keymap.Owner(scienceRunAllChord, "")
	if bound && owner.ID != shortcuts.Continue {
		t.Fatalf("unexpected platform owner %s", owner.ID)
	}
	check(true)
	p.debug.preparing = true
	check(!bound)
	p.debug.preparing = false
	p.debug.sessions = []*debugSession{{}}
	check(!bound)
	p.debug.reset()
	check(true)
	for _, id := range []string{shortcuts.Continue, "editor.find"} {
		a.settings.Keymap = shortcuts.Overrides{id: {shortcuts.Encode(scienceRunAllChord)}}
		check(false)
	}
	a.settings.Keymap = shortcuts.Overrides{"science.runFile": {}, "science.notebook.all": {}, "science.chunk.all": {}}
	check(false)
}
