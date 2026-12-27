package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (entry scienceRSection) label(lang i18n.Language) string {
	return i18n.SharedFormat(lang, "desktop.science.rSections.entry", map[string]string{
		"line": strconv.Itoa(entry.line + 1), "title": entry.title,
	})
}

// Insertion, navigation and folding stay available without an interpreter.
// All execution actions go through the usual project trust prompt.
func (a *App) scienceRSectionMenu(c ui.C, p *project, d *document, canRun bool, debug scienceScriptDebug) {
	revision, path := d.view.Revision(), d.path
	generation, client := p.science.rGeneration, p.science.client
	index := d.folds.sections
	if d.folds.revision != revision {
		index = nil
	}
	lang := a.language()
	snapshot := d.view.TextSnapshot()
	start, caret := d.view.SelectionOffsets()
	title, icon := i18n.Shared(lang, "desktop.science.rScript.actions"), icons.Ellipsis
	current := -1
	if index != nil {
		title, icon = i18n.Shared(lang, "desktop.science.rSections.open"), icons.ListTree
		current = index.at(snapshot.LineOf(caret))
	}
	hint := title
	if current >= 0 {
		hint = index.items[current].label(lang)
	}
	disabled := d.view.IsComposing() || a.closingProject
	choose := func(id string, surface actionSurface, apply func()) {
		if !d.hit.IsZero() {
			c.Canvas().RequestFocusOnce(d.hit)
		}
		c.After(func() {
			if a.project != p || a.closingProject || p.science.rGeneration != generation || p.science.client != client || p.selectedDocument(d.group) != d || !scienceRScriptDocument(p, d) ||
				d.path != path || d.view.Revision() != revision || !snapshot.Same(d.view.TextSnapshot()) || d.view.IsComposing() {
				return
			}
			if left, right := d.view.SelectionOffsets(); left != start || right != caret {
				return
			}
			p.docs.group = d.group
			a.focusDocument(d.id)
			a.performed(id, surface)
			apply()
		})
	}
	insertCell := i18n.Shared(lang, "desktop.science.rScript.insertCell")
	compact := !c.AtLeast(ui.Width(210))
	if !compact {
		add := ui.Button(c.Part("insert-cell"), insertCell).Small().Ghost().Icon(icons.Plus).IconOnly().Size(24, 24).
			Shrink(0).Disabled(disabled).Tooltip(a.scienceRScriptHint("science.insertCell", insertCell))
		if add.Clicked() {
			choose("science.insertCell", surfaceButton, func() { a.insertScienceRSeparator(p, d, false) })
		}
	}
	anchor := ui.Button(c.Part("sections"), title).Ghost().Small().Icon(icon).Disabled(disabled).Tooltip(hint)
	if c.AtLeast(ui.Width(795)) {
		anchor = anchor.Shrink(1).MinWidth(36)
	} else {
		anchor = anchor.IconOnly().Size(24, 24).Shrink(0)
	}
	// Close a popup when a new selection, interpreter or provider update
	// changes the source an action would target.
	type source struct {
		document, revision, start, caret int
		generation                       uint64
		path                             string
		session                          scienceSessionTarget
		index                            *scienceRSections
		file                             scienceBuildFile
		compact, cells                   bool
	}
	type menuState struct {
		target source
		open   bool
	}
	file := a.scienceBuildFileFor(p, d)
	hasCells := d.rRun != nil && d.rRun.targets.Cells
	target := source{document: d.id, revision: revision, start: start, caret: caret, generation: generation, path: path,
		index: index, file: file, compact: compact, cells: hasCells, session: scienceSessionTarget{client, debug.key}}
	state := ui.State[menuState](c, "script-actions")
	if disabled || state.target != target {
		*state = menuState{target: target}
	} else if anchor.Clicked() {
		state.open = !state.open
	}
	if !state.open {
		return
	}
	ui.Menu(c.Part("section-list"), anchor, &state.open, func(menu *ui.MenuItems) {
		menu.WidthRange(210, 390)
		keys := func(item ui.MenuItem, id string) ui.MenuItem {
			if key := a.scienceRScriptKey(id); key.Valid() {
				return item.Keys(key.Modifiers, key.Name())
			}
			return item
		}
		if compact && keys(menu.Item(insertCell).Icon(icons.Plus), "science.insertCell").Clicked() {
			choose("science.insertCell", surfaceMenu, func() { a.insertScienceRSeparator(p, d, false) })
		}
		if keys(menu.Item(i18n.Shared(lang, "desktop.science.rScript.insertSection")).Icon(icons.ListTree), "science.insertSection").Clicked() {
			choose("science.insertSection", surfaceMenu, func() { a.insertScienceRSeparator(p, d, true) })
		}
		if keys(menu.Item(i18n.Shared(lang, "desktop.science.runFile")).Icon(icons.FileCode).Disabled(!canRun), "science.runFile").Clicked() {
			choose("science.runFile", surfaceMenu, func() { a.runSciencePart(p, d, scienceRunFile) })
		}
		if debug.key != "" {
			item := menu.Item(debug.title).Icon(icons.Bug).Description(debug.hint).Disabled(!debug.enabled)
			if item.Clicked() && debug.enabled {
				c.After(func() { debug.run(surfaceMenu) })
			}
		}
		if v := d.rRun; hasCells {
			ready := !p.science.busy && !p.trust.asking && !p.science.sasFlowView.locked()
			menu.Sub(i18n.Shared(lang, "desktop.science.rScriptNavigation.more"), func(items *ui.MenuItems) {
				for _, action := range v.cellActions(lang) {
					if action.id == "science.runPreviousCell" {
						items.Separator()
					}
					if keys(items.Item(action.title).Disabled(!action.enabled(v, ready)), action.id).Clicked() {
						choose(action.id, surfaceMenu, func() { action.apply(a, p, d) })
					}
				}
			}).Icon(icons.Braces)
		}
		if file.current != "" {
			menu.Separator()
			test, peer := file.actions(lang)
			if menu.Item(test.title).Icon(test.icon).Disabled(a.scienceBuildBusy(p)).Clicked() {
				choose("science.build.testFile", surfaceMenu, func() { a.useScienceBuildFile(p, d, file, true) })
			}
			if menu.Item(peer.title).Icon(peer.icon).Disabled(p.trust.asking).Clicked() {
				choose("science.build.peer", surfaceMenu, func() { a.useScienceBuildFile(p, d, file, false) })
			}
		}
		if index == nil {
			return
		}
		menu.Separator()
		if current >= 0 && index.items[current].fold {
			line := index.items[current].line
			label, icon := i18n.Shared(lang, "desktop.science.rSections.collapse"), icons.FoldVertical
			if d.view.Folded(line) {
				label, icon = i18n.Shared(lang, "desktop.science.rSections.expand"), icons.UnfoldVertical
			}
			if menu.Item(label).Icon(icon).Clicked() {
				choose("science.sections.toggle", surfaceMenu, func() {
					if d.folds.sections == index {
						d.view.ToggleFold(line)
					}
				})
			}
			menu.Separator()
		}
		for i, entry := range index.items {
			item := menu.Item(entry.label(lang)).Chosen(i == current)
			if d.view.Folded(entry.line) {
				item = item.Icon(icons.ChevronRight)
			}
			if item.Clicked() {
				choose("science.sections.jump", surfaceMenu, func() {
					action := scienceRCellAction{move: true, at: snapshot.LineStart(entry.line)}
					action.apply(a, p, d)
				})
			}
		}
		if index.omittedAt > 0 {
			menu.Item(i18n.SharedFormat(lang, "desktop.science.rSections.more", map[string]string{
				"count": strconv.Itoa(len(index.items)),
			})).Disabled(true)
		}
	})
}
