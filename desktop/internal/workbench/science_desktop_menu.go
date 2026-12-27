package workbench

import (
	"runtime"
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/sciencework"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// Keep the existing script and tool IDs in Find Action, the keymap and the
// desktop menu. The menu groups these commands by ID after the catalog sorts.
func (a *App) scienceMenuCommands() []command {
	lang, p := a.language(), a.project
	group := i18n.Shared(lang, "desktop.science.title")
	providers := integrations.Providers()
	sasSettings := i18n.Shared(lang, "desktop.science.menu.settingsSAS")
	if !slices.Contains(providers, &integrations.SAS) {
		sasSettings = i18n.Shared(lang, "desktop.science.menu.settingsSASWindows")
	}
	list := []command{
		{id: "science.settingsR", group: group, title: i18n.Shared(lang, "desktop.science.menu.settingsR"), enabled: true, runFrom: a.openRSettings},
		{id: "science.settingsSAS", group: group, title: sasSettings, enabled: true, runFrom: a.openSASSettings},
	}
	if !scienceProfileVisible(p) {
		return list
	}
	// Choosing a panel layout is local UI state. It requires neither a
	// running interpreter nor a runtime supported by this operating system.
	for _, option := range scienceProfileChoices {
		title, _ := scienceProfileChoiceText(lang, option.provider)
		list = append(list, command{id: option.id, group: group, title: title,
			enabled: a.canSwitchScienceProfile(p), runFrom: func(actionSurface) { a.applyScienceProfileChoice(p, option.provider) }})
	}
	if p.scienceProfile() == &integrations.R {
		a.appendScienceWorkCommand(&list, p, group, sciencework.Script)
		a.appendScienceWorkCommand(&list, p, group, sciencework.Notebook)
	}
	profileNow := p.scienceProfile()
	for _, tool := range []string{sciencework.FocusSource, sciencework.FocusConsole, sciencework.FocusVariables, sciencework.FocusPlots} {
		a.appendScienceFocusCommand(&list, p, group, profileNow, tool)
	}
	s := &p.science
	provider, client, generation := s.active(), s.client, s.rGeneration
	if !slices.Contains(providers, provider) {
		return list
	}
	// A native menu can stay open across a project or interpreter change.
	// Never apply its confirmation or selected text to a replacement.
	current := func() bool {
		return a.project == p && !p.standalone && p.remote == nil && s.active() == provider && s.client == client && s.rGeneration == generation
	}
	ready := func() bool {
		return !s.busy && !s.sasFlowView.locked() && !p.trust.asking
	}
	d := a.selectedEditorDocument()
	script := scienceRScriptDocument(p, d)
	add := func(id, title string, enabled bool, run func()) {
		shortcut := a.settings.Keymap.Label(a.text, id)
		if script && shortcut == "" {
			if key := a.scienceRScriptKey(id); key.Valid() {
				shortcut = shortcuts.Keycaps(key)
			}
		}
		if id == "science.run" && s.debugging != nil {
			shortcut = ""
		} else if id == "science.run" && shortcut == "" {
			// scienceKey handles this chord directly in the source editor.
			shortcut = shortcuts.Keycaps(keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyEnter})
		}
		if id == "science.runCellAndAdvance" {
			shortcut = shortcuts.Keycaps(keymap.Chord{Modifiers: gfx.ModifierShift, Key: gfx.KeyEnter})
		}
		list = append(list, command{id: id, title: title, group: group, enabled: enabled, run: run, shortcut: shortcut})
	}

	if source := scienceSource(p, d); source != nil {
		start, end := d.view.SelectionOffsets()
		revision, snapshot, path := d.view.Revision(), d.view.TextSnapshot(), d.path
		title := i18n.SharedFormat(lang, "desktop.science.menu.runLine", map[string]string{"name": source.Name})
		if start != end {
			title = i18n.SharedFormat(lang, "desktop.science.menu.runSelection", map[string]string{"name": source.Name})
		} else if source == &integrations.R {
			title = i18n.Shared(lang, "desktop.science.rExecution.runExpression")
		}
		run := func(mode scienceRunMode) {
			if !current() || !ready() || a.selectedEditorDocument() != d || scienceSource(p, d) != source ||
				d.path != path || d.view.Revision() != revision || !snapshot.Same(d.view.TextSnapshot()) || d.view.IsComposing() {
				return
			}
			if from, to := d.view.SelectionOffsets(); mode != scienceRunFile && (from != start || to != end) {
				return
			}
			a.runSciencePart(p, d, mode)
		}
		canRun := ready() && !d.large && !d.view.IsComposing()
		var preview *scienceRPreview
		if source == &integrations.R && !d.large {
			preview = a.scienceRPreview(p, d, false)
		}
		addRun := func(id, title string, mode scienceRunMode) {
			enabled := canRun
			if preview != nil {
				enabled = enabled && preview.available(mode)
			} else {
				enabled = enabled && scienceMenuHasCode(d, mode == scienceRunFile)
			}
			add(id, title, enabled, func() { run(mode) })
		}
		if shown, ok := a.debugMenuSelection(p); ok {
			cmd := command{id: debugSelectionCommandID, title: shown.label(lang), group: group, enabled: !p.debug.busyRLocals(),
				run: func() {
					if shown.inCurrentRSession(p) {
						a.evaluateScienceSelection(p, shown, false)
					}
				}}
			if key := a.debugSelectionKey(); cmd.enabled && key.Valid() {
				cmd.shortcut = shortcuts.Keycaps(key)
			}
			list = append(list, cmd)
		} else {
			addRun("science.run", title, scienceRunExpression)
		}
		addRun("science.runFile", i18n.SharedFormat(lang, "desktop.science.menu.runFile", map[string]string{"name": source.Name}), scienceRunFile)
		if cmd := a.debugConsoleCommand(p, d); cmd.id != "" {
			list = append(list, cmd)
		}
		// Edits and navigation require the captured selection but do not
		// depend on the interpreter's lifetime or the trust prompt.
		addLocal := func(id, title string, enabled bool, apply func()) {
			add(id, title, enabled && !d.view.IsComposing() && !a.closingProject, func() {
				if a.project != p || a.closingProject || a.selectedEditorDocument() != d || !scienceRScriptDocument(p, d) ||
					d.path != path || d.view.IsComposing() || d.view.Revision() != revision || !snapshot.Same(d.view.TextSnapshot()) {
					return
				}
				if from, to := d.view.SelectionOffsets(); from == start && to == end {
					apply()
				}
			})
		}
		if preview != nil && preview.targets.Cells {
			addRun("science.runCell", i18n.Shared(lang, "desktop.science.rExecution.runCell"), scienceRunCell)
			addRun("science.runCellsAbove", i18n.Shared(lang, "desktop.science.rExecution.runAbove"), scienceRunAbove)
			addRun("science.runCellAndAdvance", i18n.Shared(lang, "desktop.science.rExecution.runNext"), scienceRunNext)
			if script {
				for _, action := range preview.cellActions(lang) {
					if !action.move {
						addRun(action.id, action.title, action.mode)
						continue
					}
					addLocal(action.id, action.title, action.enabled(preview, canRun), func() { action.apply(a, p, d) })
				}
			}
		}
		if script {
			addLocal("science.insertCell", i18n.Shared(lang, "desktop.science.rScript.insertCell"), true, func() { a.insertScienceRSeparator(p, d, false) })
			addLocal("science.insertSection", i18n.Shared(lang, "desktop.science.rScript.insertSection"), true, func() { a.insertScienceRSeparator(p, d, true) })
		}
	}
	if provider == &integrations.R && (runtime.GOOS == "darwin" || runtime.GOOS == "linux") {
		handle := s.interrupt
		list = append(list, command{id: "science.interrupt", group: group, title: i18n.Shared(lang, "desktop.science.interrupt"),
			enabled: client != nil && s.busy && handle != nil && !s.interrupting,
			runFrom: func(surface actionSurface) {
				if current() {
					a.interruptScience(p, handle, surface)
				}
			}})
	}

	// Ask for trust before changing providers. changeScience retains the
	// normal confirmation for replacing a session with in-memory objects.
	profile := p.scienceProfile()
	start := func(target *integrations.Provider) {
		valid := func() bool {
			return current() && ready() && p.scienceProfile() == profile
		}
		if !valid() {
			return
		}
		a.requireProjectTrust(p, func() {
			if !valid() || !p.trust.allowed() {
				return
			}
			open := func() {
				if p.scienceProfile() != target || s.active() != target {
					return
				}
				a.selectScienceTool(p, itemScience)
				a.sendScience(p, datasession.Request{Op: "start"})
			}
			if client == nil && provider == target {
				// No interpreter change is needed, but the menu may have
				// been opened while previewing the other layout.
				a.showScienceSessionProfile(p, target)
				open()
			} else {
				a.changeScienceIf(p, target, valid, open)
			}
		})
	}
	add("science.start", i18n.SharedFormat(lang, "desktop.science.menu.start", map[string]string{"name": provider.Name}),
		client == nil && ready(), func() { start(provider) })
	add("science.restart", i18n.SharedFormat(lang, "desktop.science.menu.restart", map[string]string{"name": provider.Name}),
		client != nil && ready(), func() { start(provider) })
	// An unresponsive computation must still be stoppable.
	add("science.stop", i18n.SharedFormat(lang, "desktop.science.menu.stop", map[string]string{"name": provider.Name}),
		client != nil && s.sasFlowView.editor == nil && s.sasFlowView.pending == "", func() {
			if current() && client != nil {
				a.changeScience(p, provider, nil)
			}
		})
	for _, target := range providers {
		if target != provider {
			title := i18n.SharedFormat(lang, "desktop.science.switch", map[string]string{"name": target.Name})
			add("science.switch"+target.Name, title, ready(), func() { start(target) })
		}
	}

	// The visible panes follow the chosen layout, even when another
	// interpreter is still active in the console.
	for _, id := range scienceTools {
		if !scienceProfileSupports(profile, id) {
			continue
		}
		index := catalogIndex[id]
		title := a.text.Commands.ShowTool(a.toolTitle(catalog[index]))
		add(toolCommandPrefix+id, title, !a.chrome.isOpen(index), func() {
			if current() && p.scienceProfile() == profile {
				a.selectScienceTool(p, id)
			}
		})
	}
	if tab := s.tables.recent; tab != nil && profile == provider {
		add("science.table", i18n.Shared(lang, "desktop.science.reopenTable"), true, func() {
			if current() && p.scienceProfile() == provider && s.tables.recent == tab {
				a.openScienceTable(p)
			}
		})
	}
	add("science.restore", i18n.Shared(lang, "desktop.science.restoreLayout"), a.canSwitchScienceProfile(p), func() {
		if current() && p.scienceProfile() == profile {
			a.restoreScienceLayout(p)
		}
	})
	return list
}

func (a *App) appendScienceWorkCommand(list *[]command, p *project, group, work string) {
	title, _ := scienceWorkText(a.language(), work)
	id := sciencework.CommandScript
	if work == sciencework.Notebook {
		id = sciencework.CommandNotebook
	}
	*list = append(*list, command{
		id: id, group: group, title: title, enabled: a.canSwitchScienceProfile(p),
		runFrom: func(actionSurface) { a.switchScienceWork(p, work) },
	})
}

func (a *App) appendScienceFocusCommand(list *[]command, p *project, group string, profile *integrations.Provider, tool string) {
	if !scienceFocusCommandAvailable(profile, tool) {
		return
	}
	id := sciencework.CommandFocusSource
	switch tool {
	case sciencework.FocusConsole:
		id = sciencework.CommandFocusConsole
	case sciencework.FocusVariables:
		id = sciencework.CommandFocusVariables
	case sciencework.FocusPlots:
		id = sciencework.CommandFocusPlots
	}
	enabled := true
	if tool == sciencework.FocusSource {
		d := a.selectedEditorDocument()
		enabled = d != nil && d.view != nil
	}
	*list = append(*list, command{
		id: id, group: group, title: scienceFocusTitle(a.language(), tool), enabled: enabled,
		runFrom: func(surface actionSurface) {
			if a.project != p {
				return
			}
			if tool != sciencework.FocusSource && p.scienceProfile() != profile {
				return
			}
			a.scienceFocusTarget(p, tool, surface)
		},
	})
}

func scienceFocusCommandAvailable(profile *integrations.Provider, tool string) bool {
	switch tool {
	case sciencework.FocusConsole:
		return scienceProfileSupports(profile, itemScience)
	case sciencework.FocusVariables:
		return scienceProfileSupports(profile, itemScienceVariables)
	case sciencework.FocusPlots:
		return scienceProfileSupports(profile, itemSciencePlots)
	default:
		return tool == sciencework.FocusSource
	}
}

func scienceMenuHasCode(d *document, whole bool) bool {
	text := d.view.TextSnapshot()
	start, end := d.view.Selection()
	from, to, _ := scienceRunRange(text, start, end, whole)
	return to-from <= scienceCodeLimit && scienceHasCode(text, from, to)
}
