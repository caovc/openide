package workbench

import (
	"context"
	"errors"
	"runtime"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// File operations use the same project tree, standalone handoff and save
// paths as their existing controls. A remote tree never opens a local picker.
func (a *App) desktopFileCommands() []command {
	p, lang, group := a.project, a.language(), a.text.Commands.GroupProject
	var list []command
	if p == nil || p.remote == nil {
		choose := a.chooseDesktopFile
		if a.documentOnly {
			choose = a.chooseStandaloneFile
		}
		list = append(list, command{id: "document.open", title: i18n.Shared(lang, "desktop.singleFile.openFile"), group: group, enabled: true, run: choose})
	}
	if p != nil && !p.standalone {
		list = append(list, command{id: "document.new", title: i18n.Shared(lang, "desktop.files.newFile"), group: group, enabled: !p.tree.prompt.busy, run: func() {
			if a.project != p || p.tree.prompt.busy {
				return
			}
			folder := p.tree.root
			if folder == nil {
				// The explorer loads lazily. Its unlisted root has an empty path.
				folder = &treeNode{name: p.name, dir: true}
			}
			if n := p.tree.selected; n != nil {
				if parent := p.tree.find(treeFolderOf(n)); parent != nil {
					folder = parent
				}
			}
			a.openTreePrompt(p, treePromptNewFile, folder)
		}})
	}
	return list
}

// desktopLocalCommands only operates on the selected document or the app
// itself. In particular none of these entries starts project services.
func (a *App) desktopLocalCommands() []command {
	list := a.desktopHelpCommands()
	if a.project != nil {
		list = append(list, a.desktopEditorCommands()...)
	}
	if runtime.GOOS != "darwin" {
		canQuit := func() bool {
			return a.application != nil && a.sessions != nil && a.sessions.active == a && !a.sessions.closing
		}
		list = append(list, command{id: "app.quit", group: a.text.Commands.GroupApp, title: i18n.Shared(a.language(), "menu.quit"), enabled: canQuit(), run: func() {
			if canQuit() {
				a.sessions.closeAll(a.application.Quit)
			}
		}})
	}
	return list
}

func (a *App) chooseDesktopFile() {
	p := a.project
	options := app.OpenFileOptions{Title: i18n.Shared(a.language(), "desktop.singleFile.openFile")}
	a.background(p, 0, func(context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		return func(a *App) {
			// log-exempt: 用户取消文件选择时不改变编辑器。
			if a.project != p || errors.Is(err, app.ErrCanceled) {
				return
			}
			if err != nil {
				a.operationFailed("desktop_file_dialog", err)
				a.notifyError(a.text.Errors.OpenFailed(err.Error()))
				return
			}
			for _, path := range paths {
				if p != nil {
					if _, inside := projectRelative(p.root, path); inside {
						a.openFile(p, path)
						continue
					}
				}
				// A loose file outside the project belongs in an isolated file tab.
				a.openSystemDocument(path)
			}
		}
	})
}

func (a *App) desktopUpdateAvailable() bool {
	u := a.updates
	if u == nil {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.open != nil && !u.status.Checking && !u.status.Downloading && !u.status.Installing
}

func (a *App) desktopHelpCommands() []command {
	lang := a.language()
	group := i18n.Shared(lang, "desktop.menu.help")
	const repo = "https://github.com/caovc/openide"
	// The preview guide lives on the workbench branch. Pin the published
	// revision so links keep working when the feature branch is retired.
	const guide = repo + "/blob/3d43006480f72b3d4e89e576da5e2267fffaffcd/"
	readme := "README.md"
	if lang == i18n.Chinese {
		readme = "README.zh-CN.md"
	}
	return []command{
		{id: "help.docs", group: group, title: i18n.Shared(lang, "desktop.menu.docs"), enabled: true, run: func() {
			a.openSettingsLink(guide + readme)
		}},
		{id: "help.issues", group: group, title: i18n.Shared(lang, "desktop.menu.issues"), enabled: true, run: func() {
			a.openSettingsLink(repo + "/issues/new/choose")
		}},
		{id: "updates.check", group: group, title: i18n.Shared(lang, "desktop.settings.updates.row"), enabled: a.desktopUpdateAvailable(), runFrom: func(surface actionSurface) {
			a.openSettingsPage(surface, settingsAbout)
			a.checkForUpdates(true)
		}},
		{id: "about.open", group: group, title: i18n.Shared(lang, "desktop.menu.about"), enabled: true, runFrom: func(surface actionSurface) {
			a.openSettingsPage(surface, settingsAbout)
		}},
	}
}

// desktopEditorChord describes keys owned by editorview.Shortcut, outside
// shortcuts.Catalog. Both menus and Find Action use the same platform labels.
func desktopEditorChord(id string) (gfx.Modifiers, string) {
	switch id {
	case "editor.save":
		return primaryModifier(), "s"
	case "editor.undo":
		return primaryModifier(), "z"
	case "editor.redo":
		return primaryModifier() | gfx.ModifierShift, "z"
	case "editor.cut":
		return primaryModifier(), "x"
	case "editor.copy":
		return primaryModifier(), "c"
	case "editor.paste":
		return primaryModifier(), "v"
	case "editor.selectAll":
		return primaryModifier(), "a"
	}
	return 0, ""
}

func (a *App) desktopEditorCommands() []command {
	d, lang := a.selectedEditorDocument(), a.language()
	ready := d != nil && d.view != nil && !d.view.IsComposing() && !d.caretView().IsComposing()
	writable := ready && !d.virtual && !d.view.ReadOnly()
	selected := false
	if ready {
		lo, hi := d.view.Selection()
		selected = lo != hi || d.view.HasExtraCarets()
	}
	var list []command
	add := func(id, title string, enabled bool) {
		mods, key := desktopEditorChord(id)
		chord, _ := keymap.Parse(mods, key)
		list = append(list, command{id: id, title: title, group: a.text.Commands.GroupEditor,
			shortcut: shortcuts.Keycaps(chord), enabled: enabled, run: func() {
				if d == nil || a.selectedEditorDocument() != d || d.view.IsComposing() || d.caretView().IsComposing() {
					return
				}
				if id != "editor.copy" && id != "editor.selectAll" && (d.virtual || d.view.ReadOnly()) {
					return
				}
				a.focusDocument(d.id)
				if id == "editor.redo" {
					a.onShortcut(gfx.KeyEvent{Target: d.hit, Modifiers: mods, Text: key})
					a.invalidator.Invalidate()
					return
				}
				a.editorChord(d, key)
			}})
	}
	add("editor.save", i18n.Shared(lang, "ui.save"), writable && !d.saving)
	add("editor.undo", i18n.Shared(lang, "desktop.menu.undo"), writable && d.view.CanUndo())
	add("editor.redo", i18n.Shared(lang, "desktop.menu.redo"), writable && d.view.CanRedo())
	add("editor.cut", i18n.Shared(lang, "desktop.files.cut"), writable && selected)
	add("editor.copy", i18n.Shared(lang, "desktop.files.copy"), selected)
	add("editor.paste", i18n.Shared(lang, "desktop.files.paste"), writable)
	add("editor.selectAll", i18n.Shared(lang, "menu.selectAll"), ready)
	return list
}
