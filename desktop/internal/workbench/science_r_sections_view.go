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

// This menu only moves the source caret or toggles an editor fold. It
// works without an R session, including in an untrusted project.
func (a *App) scienceRSectionMenu(c ui.C, p *project, d *document) {
	index := d.folds.sections
	if index == nil || d.folds.revision != d.view.Revision() {
		return
	}
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.rSections.open")
	snapshot := d.view.TextSnapshot()
	_, caret := d.view.SelectionOffsets()
	current := index.at(snapshot.LineOf(caret))
	hint := title
	if current >= 0 {
		hint = index.items[current].label(lang)
	}
	disabled := d.view.IsComposing() || a.closingProject
	anchor := ui.Button(c.Part("sections"), title).Ghost().Small().Icon(icons.ListTree).Disabled(disabled).Tooltip(hint)
	if c.AtLeast(ui.Width(795)) {
		anchor = anchor.Shrink(1).MinWidth(36)
	} else {
		anchor = anchor.IconOnly().Size(24, 24).Shrink(0)
	}
	if disabled {
		index.open = false
	} else if anchor.Clicked() {
		index.open = !index.open
	}
	if !index.open {
		return
	}
	choose := func(action string, apply func()) {
		if !d.hit.IsZero() {
			c.Canvas().RequestFocusOnce(d.hit)
		}
		c.After(func() {
			if a.project != p || a.closingProject || p.selectedDocument(d.group) != d || !scienceRSectionDocument(p, d) ||
				d.folds.sections != index || d.folds.revision != d.view.Revision() ||
				d.view.IsComposing() || !snapshot.Same(d.view.TextSnapshot()) {
				return
			}
			p.docs.group = d.group
			a.focusDocument(d.id)
			a.performed("science.sections."+action, surfaceMenu)
			apply()
		})
	}
	ui.Menu(c.Part("section-list"), anchor, &index.open, func(menu *ui.MenuItems) {
		menu.WidthRange(210, 390)
		if current >= 0 && index.items[current].fold {
			line := index.items[current].line
			label, icon := i18n.Shared(lang, "desktop.science.rSections.collapse"), icons.FoldVertical
			if d.view.Folded(line) {
				label, icon = i18n.Shared(lang, "desktop.science.rSections.expand"), icons.UnfoldVertical
			}
			if menu.Item(label).Icon(icon).Clicked() {
				choose("toggle", func() { d.view.ToggleFold(line) })
			}
			menu.Separator()
		}
		for i, entry := range index.items {
			item := menu.Item(entry.label(lang)).Chosen(i == current)
			if d.view.Folded(entry.line) {
				item = item.Icon(icons.ChevronRight)
			}
			if item.Clicked() {
				choose("jump", func() {
					at := snapshot.LineStart(entry.line)
					d.view.SetSelection(at, at)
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
