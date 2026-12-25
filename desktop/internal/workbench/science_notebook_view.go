package workbench

import (
	"errors"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/rnotebook"
	"github.com/caovc/openide/desktop/internal/shortcuts"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// Keep a single native input and a virtual outline. An unopened cell
// neither shapes its full text nor creates an editor or bitmap.
func (a *App) notebookBody(c ui.C, group string, d *document) {
	p, lang := a.project, a.language()
	if d.rNotebook == nil {
		d.rNotebook = &scienceNotebook{revision: -1, focus: true}
	}
	v := d.rNotebook
	c = c.Key("notebook-" + strconv.Itoa(d.id))
	// Keep the native field mounted until its composition or after-paint
	// transaction finishes. Switching to JSON sooner discards that edit.
	if (d.find.open || d.conflicted) && !v.source && !d.pendingNotebookInput(p) {
		v.openSource()
	}
	a.readNotebook(p, d, v)
	if v.source || v.err != nil {
		message := i18n.Shared(lang, "desktop.science.notebook.name")
		switch {
		case errors.Is(v.err, rnotebook.ErrKernel):
			message = i18n.Shared(lang, "desktop.science.notebook.kernel")
		case errors.Is(v.err, rnotebook.ErrLimit):
			message = i18n.Shared(lang, "desktop.science.notebook.limit")
		case v.err != nil:
			message = i18n.Shared(lang, "desktop.science.notebook.invalid")
		}
		ui.Row(c.Part("raw")).FillWidth().Height(30).Shrink(0).PadX(8).Gap(5).Items(ui.Center).Children(func() {
			ui.Text(c, message).Color(a.colors.Subtle).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
			if v.source && ui.Button(c.Part("open"), i18n.Shared(lang, "desktop.science.notebook.open")).Small().Ghost().Icon(icons.BookOpen).Disabled(d.view.IsComposing() || d.conflicted || d.find.open).Clicked() {
				c.After(func() { v.source = false; v.focus = true; v.revision = -1 })
			}
		})
		a.documentView(c, group, d)
		return
	}
	if v.cancel != nil {
		a.panelMessage(c, i18n.Shared(lang, "desktop.science.notebook.working"), a.colors.Subtle)
		return
	}
	if v.empty {
		ui.Column(c.Part("create")).Fill().Center().Gap(8).Children(func() {
			if ui.Button(c, i18n.Shared(lang, "desktop.science.notebook.create")).Icon(icons.Plus).Clicked() {
				c.After(func() { a.editNotebook(p, d, v, notebookCreate) })
			}
			if ui.Button(c, i18n.Shared(lang, "desktop.science.notebook.source")).Ghost().Icon(icons.Braces).Clicked() {
				c.After(v.openSource)
			}
		})
		return
	}
	if v.book == nil {
		return
	}
	ui.Container(c).Fill().MinWidth(0).MinHeight(0).Clip().Children(func() {
		a.notebookToolbar(c, p, d, v)
		ui.Row(c).FillWidth().Height(1).Shrink(0).Background(a.colors.Line)
		ui.Row(c.Part("body")).FillWidth().Grow(1).MinHeight(0).Clip().Children(func() {
			if !v.selected() {
				a.panelMessage(c, i18n.Shared(lang, "desktop.science.notebook.empty"), a.colors.Subtle)
				return
			}
			if c.AtLeast(ui.Width(500)) {
				a.notebookOutline(c, p, d, v)
				ui.Column(c).Width(1).FillHeight().Shrink(0).Background(a.colors.Line)
			}
			ui.Column(c.Part("cell")).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() { a.notebookCell(c, p, d, v) })
		})
	})
}

func (v *scienceNotebook) openSource() {
	v.close()
	v.menu, v.remove, v.source = false, false, true
	if v.book != nil {
		v.previous = v.book
	}
	v.book = nil
	v.fieldID = gfx.ID{}
}

func notebookKind(lang i18n.Language, kind string) (string, gfx.Icon) {
	switch kind {
	case "code":
		return i18n.Shared(lang, "desktop.science.notebook.code"), icons.FileCode
	case "markdown":
		return i18n.Shared(lang, "desktop.science.notebook.markdown"), icons.FileText
	default:
		return i18n.Shared(lang, "desktop.science.notebook.raw"), icons.Braces
	}
}

func (a *App) notebookPick(p *project, d *document, v *scienceNotebook, index int) {
	if a.project != p || !a.flushNotebook(p, d, v) || index < 0 || index >= len(v.book.Cells) {
		return
	}
	p.docs.group = d.group
	a.focusDocument(d.id)
	if v.index == index {
		v.focus = true
		return
	}
	v.showCell(a.language(), index, true)
}

func (a *App) notebookOutline(c ui.C, p *project, d *document, v *scienceNotebook) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.science.notebook.cells")
	width := float32(144)
	if c.AtLeast(ui.Width(840)) {
		width = 191
	}
	ui.Column(c.Part("outline")).Width(width).Shrink(0).FillHeight().Clip().Children(func() {
		ui.Row(c).FillWidth().PadX(9).Height(27).Items(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			ui.Spacer(c)
			ui.Text(c, strconv.Itoa(len(v.book.Cells))).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		})
		ui.List(c.Part("cells"), &v.list, len(v.book.Cells), func(row ui.ListRow) {
			cell := v.book.Cells[row.Index]
			kind, icon := notebookKind(lang, cell.Kind)
			line, _, _ := strings.Cut(strings.TrimSpace(cell.Source), "\n")
			if line == "" {
				line = kind
			}
			name := strconv.Itoa(row.Index+1) + " · " + kind
			box := a.scienceListRow(row)
			box.HitWith(box.N().ID, name, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
			box.Children(func() {
				color := a.colors.Subtle
				if row.Index == v.index {
					color = a.colors.Accent
				}
				if v.stale[row.Index] {
					color = a.colors.Warning
				}
				ui.Icon(row.C, icon).Color(color).Size(14, 14).Shrink(0)
				ui.Text(row.C, line).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true).FontSize(a.theme.Metrics.FontSizeS)
				if cell.Executed {
					ui.Text(row.C, "["+strconv.Itoa(cell.Count)+"]").Mono().Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
				}
			})
			if box.Clicked() {
				row.C.After(func() { a.notebookPick(p, d, v, row.Index) })
			}
		}).Scrollbars().Label(label).FillWidth().Grow(1).MinHeight(0)
	})
}

func (a *App) notebookCell(c ui.C, p *project, d *document, v *scienceNotebook) {
	lang := a.language()
	cell := v.book.Cells[v.index]
	kind, icon := notebookKind(lang, cell.Kind)
	ui.Row(c.Part("caption")).FillWidth().Height(27).PadX(10).Gap(6).Items(ui.Center).Shrink(0).Clip().Children(func() {
		ui.Icon(c, icon).Size(14, 14).Color(a.colors.Accent)
		ui.Text(c, kind).Color(a.colors.Text).FontSize(a.theme.Metrics.FontSizeS).Ellipsis().MinWidth(0)
		if cell.Kind == "markdown" {
			a.notebookMarkdownButton(c, p, d, v)
		}
		ui.Spacer(c)
		count := i18n.SharedFormat(lang, "desktop.science.notebook.cell", map[string]string{"current": strconv.Itoa(v.index + 1), "total": strconv.Itoa(len(v.book.Cells))})
		color := a.colors.Subtle
		if v.run != nil {
			count = i18n.SharedFormat(lang, "desktop.science.notebook.busy", map[string]string{"index": strconv.Itoa(v.run.index + 1)})
			color = a.colors.Accent
		}
		ui.Text(c, count).FontSize(a.theme.Metrics.FontSizeS).Color(color).Ellipsis().MinWidth(0)
	})
	v.fieldID = ui.ID(c.Part("source"))
	d.hit = v.fieldID
	field := ui.TextArea(c, &v.editor, kind, "", ui.WithID(v.fieldID)).FillWidth().Grow(1).Basis(0).MinHeight(0).MinWidth(0).
		PadSides(5, 10, 8, 10).Border(0, gfx.Color{}).Background(gfx.Color{}).Shadow(gfx.ShadowNone)
	ui.FocusBind(field, &a.focus, focusTarget{doc: d.id})
	if v.focus {
		v.focus = false
		if a.selectedEditorDocument() == d {
			c.Canvas().RequestFocusOnce(v.fieldID)
		}
	}
	if cell.Kind == "code" {
		a.highlightScienceField(p, field, "r", &v.editor, &v.colors)
		a.notebookLanguageView(c, p, d, v, field)
	}
	if !v.flushPosted && v.editor.Text() != cell.Source && !d.editorComposing() {
		// A keyboard edit can arrive without a pointer event. Queue one
		// window transaction even on a plain paint, and only update the
		// cell and JSON revision that owned this field.
		index, book, revision := v.index, v.book, v.revision
		v.flushPosted = true
		a.post(func(a *App) {
			v.flushPosted = false
			if a.project != p || v.index != index || v.book != book || v.revision != revision ||
				!a.flushNotebook(p, d, v) {
				return
			}
			if d.conflicted || d.find.open {
				// A composition may have kept the cell mounted when the
				// conflict or find request arrived. Its text is now in JSON.
				v.openSource()
			}
		})
	}
	if cell.Kind == "markdown" && v.markdown.enabled {
		a.drawNotebookMarkdown(c, p, d, v)
	}
	if widget, ok := v.widgets[v.index]; ok {
		a.notebookWidgetBar(c, p, d, v, widget)
	}
	if v.output.hasOutput() {
		ui.Row(c).FillWidth().Height(1).Shrink(0).Background(a.colors.Line)
		title := i18n.SharedFormat(lang, "desktop.science.notebook.output", map[string]string{"count": strconv.Itoa(cell.Count)})
		a.drawScienceCellOutput(c, p, &v.output, title, v.stale[v.index], nil, a.notebookButtons(c, p, d, v))
	}
}

func (a *App) notebookButtons(c ui.C, p *project, d *document, v *scienceNotebook) scienceCellButton {
	return func(part, label, hint string, icon gfx.Icon, showText, enabled bool, action func()) {
		b := ui.Button(c.Part(part), label).Small().Ghost().Icon(icon).Shrink(0).Disabled(!enabled).Tooltip(hint)
		if !showText {
			b = b.IconOnly().Size(24, 24)
		}
		if (part == "run" || part == "all") && enabled {
			b = b.Color(a.colors.Success)
		}
		if enabled && b.Clicked() {
			c.After(func() {
				if a.project != p || !v.current(p, d) || p.selectedDocument(d.group) != d {
					return
				}
				p.docs.group = d.group
				a.focusDocument(d.id)
				v.focus = true
				a.performed("science.notebook."+part, surfaceButton)
				action()
			})
		}
	}
}

func (a *App) notebookToolbar(c ui.C, p *project, d *document, v *scienceNotebook) {
	lang := a.language()
	button := a.notebookButtons(c, p, d, v)
	ready := v.run == nil && !d.rSessionClosing && !d.conflicted && !v.editor.GetEditor().CompositionActive()
	run := ready && v.selected() && v.book.Cells[v.index].Kind == "code" && !a.scienceRDocumentBusy(p, d)
	ui.Row(c.Part("toolbar")).Height(32).Items(ui.Center).PadX(6).Gap(3).FillWidth().Shrink(0).Clip().Children(func() {
		current := i18n.Shared(lang, "desktop.science.notebook.run")
		withKeys := func(action string, keys keymap.Chord) string {
			if !keys.Valid() {
				return action
			}
			return i18n.SharedFormat(lang, "desktop.science.rExecution.actionKeys", map[string]string{"action": action, "keys": shortcuts.Keycaps(keys)})
		}
		keys := keymap.Chord{Modifiers: keymap.Primary, Key: gfx.KeyEnter}
		if v.run != nil && v.run.client == p.science.client && v.run.interrupt == p.science.interrupt && p.science.busy && p.science.interrupt != nil {
			interrupt := p.science.interrupt
			if a.runToolButton(c.Part("stop"), i18n.Shared(lang, "desktop.science.interrupt"), icons.Square, a.theme.Danger, p.science.interrupting) {
				c.After(func() { a.interruptScience(p, interrupt, surfaceButton) })
			}
		} else {
			button("run", current, withKeys(current, keys), icons.Play, c.AtLeast(ui.Width(404)), run, func() { a.runNotebook(p, d, v, false, false) })
		}
		if c.AtLeast(ui.Width(340)) {
			all := i18n.Shared(lang, "desktop.science.notebook.all")
			button("all", all, withKeys(all, a.scienceNotebookRunAllKey()), icons.ListVideo, c.AtLeast(ui.Width(855)), ready && v.selected() && !a.scienceRDocumentBusy(p, d), func() { a.runNotebook(p, d, v, false, true) })
		}
		ui.Row(c).Size(1, 14).Background(a.colors.Line).Shrink(0)
		add := i18n.Shared(lang, "desktop.science.notebook.addCode")
		button("code", add, add, icons.Plus, false, ready, func() { a.editNotebook(p, d, v, notebookCode) })
		if c.AtLeast(ui.Width(365)) {
			md := i18n.Shared(lang, "desktop.science.notebook.addText")
			button("markdown", md, md, icons.FileText, false, ready, func() { a.editNotebook(p, d, v, notebookMarkdown) })
		}
		if c.AtLeast(ui.Width(216)) {
			prev := i18n.Shared(lang, "desktop.science.notebook.prev")
			next := i18n.Shared(lang, "desktop.science.notebook.next")
			button("prev", prev, withKeys(prev, keymap.Chord{Modifiers: gfx.ModifierAlt, Key: gfx.KeyUp}), icons.ChevronUp, false, v.index > 0, func() { a.notebookPick(p, d, v, v.index-1) })
			button("next", next, withKeys(next, keymap.Chord{Modifiers: gfx.ModifierAlt, Key: gfx.KeyDown}), icons.ChevronDown, false, v.index+1 < len(v.book.Cells), func() { a.notebookPick(p, d, v, v.index+1) })
		}
		ui.Spacer(c)
		a.scienceRDocumentSessionPicker(c.Key("session"), p, d)
		a.notebookMenu(c, p, d, v, ready)
	})
}

func (a *App) notebookMenu(c ui.C, p *project, d *document, v *scienceNotebook, ready bool) {
	lang := a.language()
	anchor := ui.Button(c.Part("more"), i18n.Shared(lang, "desktop.science.notebook.actions")).Ghost().Small().Icon(icons.Ellipsis).IconOnly().Size(24, 24).Shrink(0)
	if anchor.Clicked() {
		v.menu = !v.menu
	}
	remove := i18n.Shared(lang, "desktop.science.notebook.delete")
	if v.menu {
		ui.Menu(c.Part("actions"), anchor, &v.menu, func(menu *ui.MenuItems) {
			selected := ready && v.selected()
			if menu.Item(i18n.Shared(lang, "desktop.science.notebook.advance")).Icon(icons.ArrowRight).Keys(ui.Shift, "enter").Disabled(!selected).Clicked() {
				c.After(func() { p.docs.group = d.group; a.runNotebook(p, d, v, true, false) })
			}
			if !c.AtLeast(ui.Width(340)) {
				all := menu.Item(i18n.Shared(lang, "desktop.science.notebook.all")).Icon(icons.ListVideo).Disabled(!selected)
				if key := a.scienceNotebookRunAllKey(); key.Valid() {
					all = all.Keys(key.Modifiers, key.Name())
				}
				if all.Clicked() {
					c.After(func() { p.docs.group = d.group; a.runNotebook(p, d, v, false, true) })
				}
			}
			if !c.AtLeast(ui.Width(365)) && menu.Item(i18n.Shared(lang, "desktop.science.notebook.addText")).Icon(icons.FileText).Disabled(!ready).Clicked() {
				c.After(func() { a.editNotebook(p, d, v, notebookMarkdown) })
			}
			if !c.AtLeast(ui.Width(216)) {
				if menu.Item(i18n.Shared(lang, "desktop.science.notebook.prev")).Icon(icons.ChevronUp).Keys(gfx.ModifierAlt, "up").Disabled(v.index <= 0).Clicked() {
					c.After(func() { a.notebookPick(p, d, v, v.index-1) })
				}
				if menu.Item(i18n.Shared(lang, "desktop.science.notebook.next")).Icon(icons.ChevronDown).Keys(gfx.ModifierAlt, "down").Disabled(v.index+1 >= len(v.book.Cells)).Clicked() {
					c.After(func() { a.notebookPick(p, d, v, v.index+1) })
				}
			}
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.notebook.up")).Icon(icons.ArrowUp).Disabled(!selected || v.index == 0).Clicked() {
				c.After(func() { a.editNotebook(p, d, v, notebookUp) })
			}
			if menu.Item(i18n.Shared(lang, "desktop.science.notebook.down")).Icon(icons.ArrowDown).Disabled(!selected || v.index+1 >= len(v.book.Cells)).Clicked() {
				c.After(func() { a.editNotebook(p, d, v, notebookDown) })
			}
			if menu.Item(i18n.Shared(lang, "desktop.science.notebook.clear")).Icon(icons.Eraser).Disabled(!selected || !v.output.hasOutput() && !v.book.Cells[v.index].Executed).Clicked() {
				c.After(func() { a.editNotebook(p, d, v, notebookClear) })
			}
			if menu.Item(remove).Icon(icons.Trash2).Disabled(!selected).Clicked() {
				v.remove = true
			}
			menu.Separator()
			if menu.Item(i18n.Shared(lang, "desktop.science.notebook.source")).Icon(icons.Braces).Disabled(!ready).Clicked() {
				c.After(func() {
					if !v.selected() || a.flushNotebook(p, d, v) {
						v.openSource()
					}
				})
			}
		})
	}
	if v.remove {
		ui.Modal(c.Part("confirm"), &v.remove, remove, ui.ModalSpec{Width: 420, Description: i18n.Shared(lang, "desktop.science.notebook.remove")}, func() {}, func() {
			if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
				v.remove = false
			}
			if ui.Button(c.Part("delete"), remove).Destructive().Clicked() {
				v.remove = false
				c.After(func() { a.editNotebook(p, d, v, notebookRemove) })
			}
		})
	}
}
