package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// The reference is built solely from the visible snapshot. In particular,
// copying a promise or an active binding must not ask R for its current value.
func (a *App) useScienceObjectReference(p *project, row scienceObjectRow, insert bool, surface actionSurface) {
	if p == nil || p != a.project || p.science.active() != &integrations.R || p.science.panels.objects.environment != row.environment {
		return
	}
	code := row.reference()
	if code == "" {
		return
	}
	if !insert {
		a.performed("science.objects.copyExpression", surface)
		a.copyMenuText(code)
		return
	}
	v := &p.science.panels
	if v.prompt.GetEditor() == nil {
		v.prompt.SetText("")
	}
	editor := v.prompt.GetEditor()
	if p.remote != nil || p.standalone || editor.CompositionActive() {
		return
	}
	// History navigation temporarily replaces the draft. Restore its caret
	// before inserting, and leave any selected text intact as well.
	if v.depth != 0 {
		v.recall(0)
	}
	pos := editor.Caret()
	editor.ReplaceRange(text.Range{Start: pos, End: pos}, code)
	v.depth, v.draft = 0, ""
	v.suggestions.close()
	v.search.open = false
	a.performed("science.objects.insertExpression", surface)
	a.selectScienceTool(p, itemScience)
}

// Tree actions run after the frame that scheduled them. A new session or
// snapshot may already occupy the same position, even in the same project.
func (a *App) afterScienceObject(p *project, row scienceObjectRow, action func()) func() {
	s := &p.science
	client, generation := s.client, s.rGeneration
	return func() {
		if a.project != p || a.closingProject || s.client != client || s.rGeneration != generation {
			return
		}
		v := &s.panels.objects
		items := v.items(s)
		if len(items) == 0 || len(v.snapshot) != len(items) || &v.snapshot[0] != &items[0] || !v.currentRow(row) {
			return
		}
		action()
	}
}

func (a *App) scienceObjectMenu(c ui.C, p *project, name ui.Box, row scienceObjectRow) {
	ui.ContextMenu(c, name, func(menu *ui.MenuItems) {
		p.science.panels.objects.selected = row.key
		lang := a.language()
		menu.WidthRange(180, 290)
		invalid := row.reference() == ""
		if menu.Item(i18n.Shared(lang, "desktop.science.objects.copyExpression")).Icon(icons.Copy).Disabled(invalid).Clicked() {
			c.After(a.afterScienceObject(p, row, func() { a.useScienceObjectReference(p, row, false, surfaceContextMenu) }))
		}
		editor := p.science.panels.prompt.GetEditor()
		if menu.Item(i18n.Shared(lang, "desktop.science.objects.insertExpression")).Icon(icons.TextCursorInput).
			Disabled(invalid || editor != nil && editor.CompositionActive()).Clicked() {
			c.After(a.afterScienceObject(p, row, func() { a.useScienceObjectReference(p, row, true, surfaceContextMenu) }))
		}
		if row.removableRoot() {
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.objects.removeOne")).Icon(icons.Trash2).Disabled(!a.canClearScienceObjects(p)).Clicked() {
				c.After(a.afterScienceObject(p, row, func() {
					a.performed("science.objects.remove", surfaceContextMenu)
					a.confirmScienceObjectRemoval(p, []string{row.root}, false)
				}))
			}
		}
	})
}

func (a *App) scienceObjectReferenceBar(c ui.C, p *project, row scienceObjectRow) {
	lang := a.language()
	ui.Divider(c)
	ui.Row(c.Part("expression")).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(8).Items(ui.Center).Gap(4).Children(func() {
		code := row.reference()
		ui.Text(c, code).Mono().Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		copyLabel := i18n.Shared(lang, "desktop.science.objects.copyExpression")
		if _, clicked := a.toolIconButton(c.Part("copy-expression"), copyLabel, icons.Copy, false, code == ""); clicked {
			c.After(a.afterScienceObject(p, row, func() { a.useScienceObjectReference(p, row, false, surfaceButton) }))
		}
		editor := p.science.panels.prompt.GetEditor()
		disabled := code == "" || editor != nil && editor.CompositionActive()
		insertLabel := i18n.Shared(lang, "desktop.science.objects.insertExpression")
		if _, clicked := a.toolIconButton(c.Part("insert-expression"), insertLabel, icons.TextCursorInput, false, disabled); clicked {
			c.After(a.afterScienceObject(p, row, func() { a.useScienceObjectReference(p, row, true, surfaceButton) }))
		}
	})
}
