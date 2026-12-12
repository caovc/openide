package workbench

import (
	"runtime"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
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
	if p == nil || p.standalone || p.remote != nil {
		return list
	}
	s := &p.science
	provider, client := s.active(), s.client
	if !slices.Contains(providers, provider) {
		return list
	}
	// A native menu can stay open across a project or interpreter change.
	// Never apply its confirmation or selected text to a replacement.
	current := func() bool {
		return a.project == p && !p.standalone && p.remote == nil && s.active() == provider && s.client == client
	}
	ready := func() bool {
		return !s.busy && !s.sasFlowView.locked() && !p.trust.asking
	}
	add := func(id, title string, enabled bool, run func()) {
		shortcut := a.settings.Keymap.Label(a.text, id)
		if id == "science.run" && shortcut == "" {
			// scienceKey handles this chord directly in the source editor.
			shortcut = shortcuts.Keycaps(keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyEnter})
		}
		list = append(list, command{id: id, title: title, group: group, enabled: enabled, run: run, shortcut: shortcut})
	}

	d := a.selectedEditorDocument()
	if source := scienceSource(p, d); source != nil {
		start, end := d.view.Selection()
		revision := d.view.Revision()
		title := i18n.SharedFormat(lang, "desktop.science.menu.runLine", map[string]string{"name": source.Name})
		if start != end {
			title = i18n.SharedFormat(lang, "desktop.science.menu.runSelection", map[string]string{"name": source.Name})
		}
		run := func(whole bool) {
			if !current() || !ready() || a.selectedEditorDocument() != d || scienceSource(p, d) != source ||
				d.view.Revision() != revision || d.view.IsComposing() {
				return
			}
			if from, to := d.view.Selection(); !whole && (from != start || to != end) {
				return
			}
			a.runScience(p, d, whole)
		}
		canRun := ready() && !d.large && !d.view.IsComposing()
		add("science.run", title, canRun && scienceMenuHasCode(d, false), func() { run(false) })
		add("science.runFile", i18n.SharedFormat(lang, "desktop.science.menu.runFile", map[string]string{"name": source.Name}),
			canRun && scienceMenuHasCode(d, true), func() { run(true) })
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
	start := func(target *integrations.Provider) {
		if !current() || !ready() {
			return
		}
		a.requireProjectTrust(p, func() {
			if !current() || !ready() || !p.trust.allowed() {
				return
			}
			open := func() {
				a.selectScienceTool(p, itemScience)
				a.sendScience(p, datasession.Request{Op: "start"})
			}
			if client == nil && provider == target {
				open()
			} else {
				a.changeScience(p, target, open)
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

	// SAS uses the same slots for Libraries, Tasks, Results and Flow.
	for _, id := range scienceTools {
		if id == itemScienceHistory && provider != &integrations.R {
			continue
		}
		index := catalogIndex[id]
		title := a.text.Commands.ShowTool(a.toolTitle(catalog[index]))
		add(toolCommandPrefix+id, title, !a.chrome.isOpen(index), func() {
			if current() {
				a.selectScienceTool(p, id)
			}
		})
	}
	if tab := s.tables.recent; tab != nil {
		add("science.table", i18n.Shared(lang, "desktop.science.reopenTable"), true, func() {
			if current() && s.tables.recent == tab {
				a.openScienceTable(p)
			}
		})
	}
	add("science.restore", i18n.Shared(lang, "desktop.science.restoreLayout"), true, func() { a.restoreScienceLayout(p) })
	return list
}

// Inspect the same range as runScience without copying a multi-megabyte
// selection into the command list. A blank script must not switch sessions.
func scienceMenuHasCode(d *document, whole bool) bool {
	text := d.view.TextSnapshot()
	start, end := d.view.Selection()
	if whole {
		start, end = 0, text.Len()
	} else if start == end {
		start, end = text.LineSpan(text.LineOf(start))
	}
	if end-start > scienceCodeLimit {
		return false
	}
	found := false
	text.Chunks(start, end, func(chunk string) bool {
		found = strings.TrimSpace(chunk) != ""
		return !found
	})
	return found
}
