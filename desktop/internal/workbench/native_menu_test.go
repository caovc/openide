package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

func TestNativeMenuRoutesToCurrentTabAndGuardsInactiveWindows(t *testing.T) {
	first, second := &App{}, &App{}
	s := &windowSessions{active: first}
	var paints, installed, built, called int
	var owner *App
	var menus []app.Menu
	config := app.Config{
		Paint: func(*gfx.Canvas, gfx.Size) { paints++ },
		OnFocusLost: func() gfx.EventResult {
			s.active.windowInactive = true
			return gfx.EventResult{Repaint: true}
		},
		OnActivate: func() { s.active.windowInactive = false },
		OnClosed:   func() {},
	}
	m := s.bindNativeMenu(&config, func(items []app.Menu) error {
		installed++
		menus = items
		return nil
	})
	enabled, title := true, "Build"
	m.catalog = func(a *App) []desktopMenu {
		built++
		return []desktopMenu{{title: "Tools", items: []command{
			{id: "editorAction.0", title: title, enabled: enabled, runFrom: func(surface actionSurface) {
				if surface != surfaceMenu {
					t.Fatalf("incorrect invocation surface %v", surface)
				}
				called++
				owner = a
			}},
			{},
			{id: "unavailable", title: "Unavailable", enabled: true},
		}}}
	}
	paint := func() { config.Paint(nil, gfx.Size{}) }
	paint() // OpenWindow may paint before installing the standard system menu.
	if installed != 0 || built != 0 {
		t.Fatal("installed before the first window opened")
	}
	m.start()
	for range 20 {
		paint()
	}
	if paints != 21 || installed != 1 || built != 1 || len(menus) != 1 || len(menus[0].Items) != 3 {
		t.Fatalf("paints=%d, installs=%d, catalog requests=%d", paints, installed, built)
	}
	rows := menus[0].Items
	if rows[0].OnSelect == nil || !rows[1].Separator || rows[1].OnSelect != nil || !rows[2].Disabled || rows[2].OnSelect != nil {
		t.Fatal("only enabled commands may have a native callback")
	}
	invoke := rows[0].OnSelect
	s.active = second
	paint()
	if built != 2 || installed != 1 {
		t.Fatal("identical project menus must reuse the installed menu")
	}
	if result := invoke(); !result.Handled || !result.Repaint || owner != second || called != 1 {
		t.Fatal("menu did not load the newly active project's command")
	}
	enabled = false
	if invoke().Handled {
		t.Fatal("selection reused a stale enabled command")
	}
	enabled, title = true, "Different action"
	if invoke().Handled {
		t.Fatal("indexed action used a replacement at the same position")
	}
	title = "Build"
	second.overlay.trappedFocus = true
	paint()
	if invoke().Handled || !menus[0].Items[0].Disabled {
		t.Fatal("menu bypassed modal focus")
	}
	second.overlay.trappedFocus = false
	if !config.OnFocusLost().Repaint || !second.windowInactive || len(menus) != 0 || invoke().Handled {
		t.Fatal("an auxiliary window retained the project menu")
	}
	config.OnActivate()
	if second.windowInactive || len(menus) != 1 || !invoke().Handled || called != 2 {
		t.Fatal("activation failed to restore the project menu")
	}
	config.OnClosed()
	if len(menus) != 0 || invoke().Handled || called != 2 {
		t.Fatal("closed workbench still receives menu actions")
	}
}

func TestNativeMenuUsesEffectiveCharacterKeysAndCurrentLanguage(t *testing.T) {
	a := &App{}
	a.settings.Language = "en"
	a.settings.Keymap = shortcuts.Overrides{shortcuts.CloseTab: {"meta+w"}}
	s := &windowSessions{active: a}
	var menu app.Menu
	m := s.bindNativeMenu(&app.Config{}, func(menus []app.Menu) error {
		menu = menus[0]
		return nil
	})
	m.catalog = func(a *App) []desktopMenu {
		title := "Close"
		if a.settings.Language == "zh-Hans" {
			title = "关闭"
		}
		return []desktopMenu{{title: "Fi\x00le", items: []command{
			{id: shortcuts.CloseTab, title: title, enabled: true, run: func() {}},
			{id: "window.fullscreen", title: "Fullscreen", enabled: true, run: func() {}},
		}}}
	}
	m.start()
	want, _ := keymap.Parse(gfx.ModifierMeta, "w")
	if menu.Title != "Fi\uFFFDle" || menu.Items[0].Shortcut != want {
		t.Fatal("menu ignored the binding or forwarded a NUL in a native title")
	}
	a.settings.Keymap[shortcuts.CloseTab][0] = "ctrl+shift+k"
	m.refresh()
	want, _ = keymap.Parse(gfx.ModifierControl|gfx.ModifierShift, "k")
	if menu.Items[0].Shortcut != want {
		t.Fatal("changed binding did not replace the original menu key")
	}
	a.settings.Keymap[shortcuts.CloseTab] = []string{"f6"}
	a.settings.Language, a.fullscreen = "zh-Hans", true
	m.refresh()
	if menu.Items[0].Title != "关闭" || menu.Items[0].Shortcut != (keymap.Chord{}) || !menu.Items[1].Checked {
		t.Fatal("language, named key or fullscreen state was stale")
	}
}

func TestNativeMenuRCellFocusAndNeighbors(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	const src = "# %%\nx <- 1\n# +\nprint(x)"
	_, d := openSyncDocumentText(t, h, a.project.root, "neighbors.R", src)
	a.editorFocus = d.id
	d.view.SetSelection(0, 0)
	var code nativeMenuCode
	first := a.nativeMenuState(&code)
	item := func() nativeMenuItem { return a.nativeMenuItem(desktopMenuCommand(t, a, "science.runFollowingCell")) }
	if first.prevCell || !first.nextCell || first.runPrevCell || !first.runNextCell || !first.runBelow || item().shortcut.Char != 'n' {
		t.Fatal("native menu failed to distinguish the first cell")
	}
	a.editorFocus = 0
	if item().shortcut.Valid() {
		t.Fatal("a native script accelerator escaped the editor")
	}
	a.editorFocus = d.id
	d.view.SetSelection(len(src), len(src))
	last := a.nativeMenuState(&code)
	if !last.prevCell || last.nextCell || !last.runPrevCell || last.runNextCell || last.runBelow || !item().disabled {
		t.Fatal("moving to the last cell did not invalidate native actions")
	}
}

func TestNativeMenuTracksEditorFocusAndScienceAvailability(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "analysis.R", "print(42)\n  \n")
	a.editorFocus = d.id
	d.view.SetSelection(0, 5)
	m := a.sessions.bindNativeMenu(&app.Config{}, func([]app.Menu) error { return nil })
	m.start()
	item := func(id string) nativeMenuItem {
		t.Helper()
		for _, entry := range m.items {
			if entry.id == id {
				return entry
			}
		}
		t.Fatalf("missing %s", id)
		return nativeMenuItem{}
	}
	copy := item("editor.copy")
	want, _ := keymap.Parse(primaryModifier(), "c")
	if copy.disabled || copy.shortcut != want || item("editor.cut").disabled || item("science.run").disabled {
		t.Fatal("selected editor text did not enable native actions")
	}
	a.editorFocus = 0
	if m.selectItem(copy).Handled {
		t.Fatal("a previous editor selection stole a copy from another input")
	}
	m.refresh()
	if !item("editor.copy").disabled || item("editor.copy").shortcut != (keymap.Chord{}) {
		t.Fatal("editor clipboard shortcut was left on an unfocused document")
	}
	a.editorFocus = d.id
	d.view.SetReadOnly(true)
	m.refresh()
	if item("editor.copy").disabled || !item("editor.cut").disabled || !item("editor.paste").disabled {
		t.Fatal("read-only document exposed mutating commands")
	}
	d.view.SetReadOnly(false)
	d.view.SetSelection(11, 11)
	m.refresh()
	if !item("science.run").disabled || item("science.runFile").disabled {
		t.Fatal("a blank line should disable only the current-line command")
	}
	d.view.SetSelection(2, 2)
	m.refresh()
	if item("science.run").disabled {
		t.Fatal("moving to code must restore current-line execution")
	}
	p.science.busy = true
	m.refresh()
	p.science.busy = false
	if !item("science.run").disabled || !item("science.runFile").disabled {
		t.Fatal("a busy session still offered script execution")
	}
}
