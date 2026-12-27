package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/desktop/internal/shortcuts"
)

// desktopMenu is shared by native menus and the compact title-bar menu.
// A command with no ID separates two non-empty sections.
type desktopMenu struct {
	title string
	items []command
}

// desktopMenus takes one snapshot of Find Action, including the current
// session policy and plugin contributions. Order common commands by ID so a
// language change never moves an action to a different section.
func (a *App) desktopMenus() []desktopMenu {
	catalog := a.commands()
	if a.documentOnly {
		// Keep Find Action on its Core allowlist. These are editor keyboard
		// operations, help and quit, with no workspace or plugin dependencies.
		catalog = append(catalog, a.desktopLocalCommands()...)
	}
	byID := make(map[string]command, len(catalog))
	var editorActions []string
	for _, cmd := range catalog {
		byID[cmd.id] = cmd
		if strings.HasPrefix(cmd.id, "editorAction.") {
			editorActions = append(editorActions, cmd.id)
		}
	}
	var menus []desktopMenu
	add := func(title string, sections ...[]string) {
		var items []command
		for _, ids := range sections {
			separator := len(items) != 0
			for _, id := range ids {
				cmd, ok := byID[id]
				if !ok {
					continue
				}
				if separator {
					items = append(items, command{})
					separator = false
				}
				items = append(items, cmd)
				delete(byID, id)
			}
		}
		if len(items) != 0 {
			menus = append(menus, desktopMenu{title: title, items: items})
		}
	}
	// Keep dynamic entries in catalog order. An ID already placed in another
	// section is skipped, including the science tool windows.
	group := func(name string) []string {
		var ids []string
		for _, cmd := range catalog {
			if cmd.group == name {
				ids = append(ids, cmd.id)
			}
		}
		return ids
	}
	t, lang := a.text.Commands, a.language()
	science := i18n.Shared(lang, "desktop.science.title")
	help := i18n.Shared(lang, "desktop.menu.help")
	add(i18n.Shared(lang, "desktop.menu.file"),
		[]string{"document.new", "editor.newScratch", "project.new"},
		[]string{"document.open", "project.open", "project.descriptor", "project.clone"},
		[]string{"editor.recentFiles", "editor.recentEdits", "editor.scratchFiles"},
		[]string{"editor.save", "editor.saveAs", "documents.saveAll", "editor.discardScratch", "localHistory.show"},
		[]string{"tab.close", "project.close"},
		[]string{"settings.open", "plugins.open", "agents.manage", "legacy.import"},
		group(t.GroupProject), []string{"app.quit"})
	add(i18n.Shared(lang, "desktop.menu.edit"),
		[]string{"editor.undo", "editor.redo"},
		[]string{"editor.cut", "editor.copy", "editor.paste", "editor.selectAll"},
		[]string{"editor.addNextOccurrence", "editor.unselectOccurrence", "editor.selectAllOccurrences", "editor.cloneCaretAbove", "editor.cloneCaretBelow"},
		[]string{shortcuts.Rename, shortcuts.QuickDocumentation, "editor.vimMode"}, editorActions)
	add(i18n.Shared(lang, "menu.find"),
		[]string{"editor.find", "editor.replace"},
		[]string{"search.files", "search.replace", "search.everywhere", shortcuts.FindAction},
		[]string{shortcuts.GoToLine, shortcuts.NavigateBack, shortcuts.NavigateForward, shortcuts.Declaration, shortcuts.Implementation, shortcuts.SuperDeclaration, shortcuts.References},
		group(t.GroupSearch))
	add(t.GroupView,
		[]string{"window.fullscreen", "editor.openInBrowser"},
		[]string{"theme.system", "theme.light", "theme.dark", "language.en", "language.zh"},
		[]string{"editor.fold", "editor.unfold", "editor.foldAll", "editor.unfoldAll"},
		[]string{"editor.toggleRenderedDocComment", "editor.renderAllDocComments", "editor.editAllDocComments"},
		group(t.GroupView))
	add(t.GroupRun,
		[]string{"run.selected", "debug.start", "debug.toggleBreakpoint"},
		[]string{shortcuts.Continue, shortcuts.Pause, shortcuts.Stop, shortcuts.StepOver, shortcuts.StepInto, shortcuts.StepOut},
		group(t.GroupRun))
	add(science,
		[]string{"science.layoutR", "science.layoutSAS"},
		[]string{sciencework.CommandScript, sciencework.CommandNotebook},
		[]string{sciencework.CommandFocusSource, sciencework.CommandFocusConsole, sciencework.CommandFocusVariables, sciencework.CommandFocusPlots},
		[]string{"science.run", debugSelectionCommandID, "science.runFile", debugConsoleCommandID, "science.interrupt"},
		[]string{"science.runCell", "science.runCellsAbove", "science.runCellAndAdvance"},
		[]string{"science.previousCell", "science.nextCell", "science.runPreviousCell", "science.runFollowingCell", "science.runCellsBelow"},
		[]string{"science.insertCell", "science.insertSection"},
		[]string{"science.start", "science.restart", "science.stop", "science.switchR", "science.switchSAS"},
		[]string{toolCommandPrefix + itemScience, toolCommandPrefix + itemScienceLog, toolCommandPrefix + itemScienceHistory,
			toolCommandPrefix + itemScienceVariables, toolCommandPrefix + itemSciencePackages, toolCommandPrefix + itemSciencePlots,
			toolCommandPrefix + itemScienceViewer, toolCommandPrefix + itemScienceHelp, "science.table"},
		[]string{"science.restore"},
		[]string{"science.settingsR", "science.settingsSAS"},
		group(science))
	add(t.GroupGit,
		[]string{"git.commit", "git.commitPush"},
		[]string{"git.pull", "git.push", "git.fetch", "git.updateBranch", "git.branches"},
		[]string{"git.gutter.next", "git.gutter.previous", "git.lineHistory"},
		[]string{"git.patchExportWorkingTree", "git.patchExportStaged", "git.patchApply"},
		[]string{"git.console"}, group(t.GroupGit))
	add(t.GroupTerminal, []string{"terminal.new", "terminal.runSelection", toolCommandPrefix + itemTerminal}, group(t.GroupTerminal))
	add(t.GroupToolWindows, group(t.GroupToolWindows), group(a.text.Tools.Agents))
	add(help, []string{"help.docs", "help.issues", "logs.open"}, []string{"updates.check", "about.open"}, group(help), group(t.GroupApp))
	return menus
}
