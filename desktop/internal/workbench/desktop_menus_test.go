package workbench

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

func desktopMenuCommand(t *testing.T, a *App, id string) command {
	t.Helper()
	for _, menu := range a.desktopMenus() {
		for _, cmd := range menu.items {
			if cmd.id == id {
				return cmd
			}
		}
	}
	t.Fatalf("missing menu command %s", id)
	return command{}
}

func TestDesktopMenusCatalog(t *testing.T) {
	for _, language := range []string{"en-US", "zh-Hans"} {
		t.Run(language, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{language})
			a := h.app
			check := func() {
				t.Helper()
				seen := make(map[string]string)
				for _, m := range a.desktopMenus() {
					if m.title == "" || len(m.items) == 0 || m.items[len(m.items)-1].id == "" {
						t.Fatalf("empty menu or trailing separator in %q", m.title)
					}
					for i, cmd := range m.items {
						if cmd.id == "" {
							if i == 0 || m.items[i-1].id == "" {
								t.Fatalf("misplaced separator in %q", m.title)
							}
							continue
						}
						if seen[cmd.id] != "" || cmd.title == "" || cmd.enabled && !cmd.runnable() {
							t.Fatalf("duplicate, untitled or inert action %q in %q", cmd.id, m.title)
						}
						seen[cmd.id] = m.title
					}
				}
				for _, cmd := range a.commands() {
					if seen[cmd.id] == "" {
						t.Fatalf("missing catalog entry %q", cmd.id)
					}
				}
				if seen["settings.open"] != h.shared("desktop.menu.file") || seen["science.settingsR"] != h.shared("desktop.science.title") || seen["about.open"] != h.shared("desktop.menu.help") {
					t.Fatalf("unexpected menu groups %v", seen)
				}
			}
			check()
			h.open(t.TempDir())
			openSyncDocumentText(t, h, a.project.root, "script.R", "mean(1:3)\n")
			chord := keymap.Chord{Key: gfx.KeyF8, Modifiers: gfx.ModifierAlt}
			a.settings.Keymap = a.settings.Keymap.With("settings.open", []keymap.Chord{chord})
			check()
			if desktopMenuCommand(t, a, "settings.open").shortcut != shortcuts.Keycaps(chord) {
				t.Fatal("settings ignored the remapped shortcut")
			}
			file := a.desktopMenus()[0]
			quit := slices.IndexFunc(file.items, func(c command) bool { return c.id == "app.quit" })
			if runtime.GOOS == "darwin" && quit != -1 || runtime.GOOS != "darwin" && quit != len(file.items)-1 {
				t.Fatalf("unexpected quit placement %d", quit)
			}
		})
	}
}

func TestDesktopMenusEditor(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	cmd := func(id string) command { return desktopMenuCommand(t, a, id) }
	if cmd("editor.save").runnable() || cmd("editor.paste").runnable() {
		t.Fatal("editing without a document")
	}
	p, d := openSyncDocumentText(t, h, a.project.root, "menu.txt", "hello")
	a.focusDocument(d.id)
	h.settleChain()
	a.runCommand(cmd("editor.selectAll"), surfaceMenu)
	if d.view.SelectedText() != "hello" || !cmd("editor.cut").runnable() {
		t.Fatal("Select All did not target the active editor")
	}
	var copied string
	before := menuCopyText
	t.Cleanup(func() { menuCopyText = before })
	menuCopyText = func(text string) error { copied = text; return nil }
	a.runCommand(cmd("editor.cut"), surfaceMenu)
	if copied != "hello" || d.view.TextSnapshot().Len() != 0 || !cmd("editor.undo").runnable() {
		t.Fatal("Cut did not copy and edit the document")
	}
	a.runCommand(cmd("editor.undo"), surfaceMenu)
	if d.view.TextSnapshot().Len() != 5 || !cmd("editor.redo").runnable() {
		t.Fatal("Undo did not restore the document")
	}
	a.runCommand(cmd("editor.redo"), surfaceMenu)
	if d.view.TextSnapshot().Len() != 0 {
		t.Fatal("Redo did not restore the edit")
	}
	d.view.SetReadOnly(true)
	for _, id := range []string{"editor.undo", "editor.cut", "editor.paste", "editor.save"} {
		if cmd(id).runnable() {
			t.Fatalf("read-only document permits %s", id)
		}
	}
	a.runCommand(cmd("document.new"), surfaceMenu)
	if !p.tree.prompt.open || p.tree.prompt.kind != treePromptNewFile || p.tree.prompt.node == nil {
		t.Fatal("New File did not open the project creation dialog")
	}
}

func TestDesktopMenusCompact(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS uses the native menu")
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	_, d := openSyncDocumentText(t, h, h.app.project.root, "menu.txt", "hello")
	if err := h.driver.Resize(640, 520); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	h.clickNamed(h.shared("desktop.menu.open"))
	h.popupClick(h.shared("desktop.menu.edit"))
	h.popupClick(h.shared("menu.selectAll"))
	if h.app.title.menuOpen || d.view.SelectedText() != "hello" {
		t.Fatal("compact menu did not execute Select All and close")
	}
}

func TestDesktopMenusStandalone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "standalone.txt")
	if err := os.WriteFile(path, []byte("document"), 0600); err != nil {
		t.Fatal(err)
	}
	prefs := store.At(t.TempDir())
	if err := prefs.Save(settingsFile, map[string]string{"theme": "dark"}); err != nil {
		t.Fatal(err)
	}
	options := DesktopOptions(core.NewClient(), prefs, "test")
	options.OpenFile = path
	h := newHarnessWithOptions(t, options)
	a := h.app
	a.openStandaloneFile(path)
	h.await("standalone file", func() bool { return a.selectedEditorDocument() != nil })
	h.settleChain()
	for _, c := range a.commands() {
		if !a.documentCommands[c.id] {
			t.Fatalf("Find Action escaped the standalone policy with %q", c.id)
		}
	}
	local := []string{"help.docs", "help.issues", "about.open", "updates.check", "app.quit",
		"editor.save", "editor.copy", "editor.cut", "editor.paste", "editor.selectAll", "editor.undo", "editor.redo"}
	for _, m := range a.desktopMenus() {
		for _, c := range m.items {
			if c.id != "" && !a.documentCommands[c.id] && !slices.Contains(local, c.id) {
				t.Fatalf("unexpected standalone menu command %q", c.id)
			}
		}
	}
	for _, id := range local {
		if id != "app.quit" || runtime.GOOS != "darwin" {
			desktopMenuCommand(t, a, id)
		}
	}
	a.runCommand(desktopMenuCommand(t, a, "editor.selectAll"), surfaceMenu)
	if a.selectedEditorDocument().view.SelectedText() != "document" || a.plugins != nil || a.project.search.watch != nil {
		t.Fatal("standalone selection failed or entered project services")
	}
}
