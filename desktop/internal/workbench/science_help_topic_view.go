package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceHelpTopic(c ui.C, p *project, doc *datasession.HelpDocument) {
	if doc == nil {
		return
	}
	docs := &p.science.panels.docs
	if docs.scienceHelpPage == nil {
		docs.scienceHelpPage = &scienceHelpPage{}
	}
	v := &docs.topicState
	v.prepare(doc)
	// The next topic can arrive between pointer down and pointer up.
	// Invalidate the whole subtree, including the package link and sections.
	shown := ui.State[struct {
		document *datasession.HelpDocument
		revision int
	}](c, "topic-revision")
	restore := shown.document != doc
	if restore {
		shown.document = doc
		shown.revision++
	}
	ui.Container(c.KeyInt(shown.revision)).FillWidth().Grow(1).Basis(0).MinWidth(0).MinHeight(0).Children(func() {
		a.scienceHelpTopicNavigation(c.Part("navigation"), p, v)
		if v.find.visible {
			a.scienceHelpTopicFindBar(c, v)
		}
		ui.Divider(c)
		wide := c.AtLeast(ui.Width(355))
		lang := a.language()
		// The row is the clickable text. Its name is the words the reader sees,
		// so a title and an example can be focused without becoming actions.
		v.list.Name = func(i int) string { return scienceHelpTopicRowName(v, i, lang) }
		needle := v.find.query
		// Native highlighting checks each drawn glyph against the needle.
		// Long pasted passages still get the matching row and its count.
		if v.find.total == 0 || len(needle) > 512 {
			needle = ""
		}
		body := ui.List(c.Part("body"), &v.list, len(v.rows), func(row ui.ListRow) {
			k, r := row.C, v.rows[row.Index]
			text := v.rowText(row.Index, lang)
			mark := scienceTopicHighlight{query: needle, tint: a.colors.Warning.WithAlpha(0.24)}
			if v.find.total > 0 && v.find.active == row.Index {
				row.Element.Background(a.colors.Accent.WithAlpha(0.08))
				mark.tint = a.colors.Warning.WithAlpha(0.46)
			}
			top, bottom := float32(7), float32(4)
			if r.kind == helpTopicItem || r.kind == helpTopicLink {
				top = 2
			}
			more := row.Index+1 < len(v.rows) && v.rows[row.Index+1].kind == helpTopicContinuation
			if more {
				bottom = 0
			}
			if r.kind == helpTopicContinuation {
				top = 0
			}
			if row.Index == len(v.rows)-1 {
				bottom = 14
			}
			row.Element.Column().FillWidth().MinWidth(0).PadSides(top, 14, bottom, 10).Gap(4).Children(func() {
				switch r.kind {
				case helpTopicHeading:
					if text[0] != "" {
						mark.wrap(k, text[0]).Mono().Bold().Color(a.colors.Accent).FillWidth()
					}
					if text[1] != "" {
						mark.wrap(k, text[1]).Bold().FontSize(a.theme.Metrics.FontSizeM + 2).FillWidth()
					}
					if text[2] != "" {
						mark.wrap(k, text[2]).FillWidth()
					}
				case helpTopicSection, helpTopicContinuation:
					a.scienceHelpTopicSection(k, p, r.index, text[0], doc.Sections[r.index], text[1], more, mark)
				case helpTopicItem:
					a.scienceHelpTopicArgument(k, doc.Sections[r.index].Items[r.item], wide, mark)
				case helpTopicRelated:
					ui.Text(k, text[0]).Highlight(mark.query, mark.tint).Bold().FillWidth().Ellipsis().EllipsisTooltip(true)
				case helpTopicLink:
					link := doc.Links[r.index]
					ref := text[0]
					if a.scienceHelpTopicLink(k, icons.BookOpen, ref, ref, p.science.busy, mark) {
						k.After(func() { a.scienceHelpTopicNavigate(p, v, doc, link.Package, link.Topic) })
					}
					if text[1] != "" {
						mark.wrap(k, text[1]).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth()
					}
				}
			})
		}).Label(i18n.Shared(lang, "desktop.science.help")).Scrollbars().FillWidth().Grow(1).MinHeight(0)
		// Visible() includes overscan and variable-height rows. Recover the
		// exact offset too, or each history visit can drift by another row.
		scroll := body.ScrollState()
		if restore && v.readOffset > 0 {
			scroll.ScrollTo(v.readOffset)
		}
		v.readOffset = scroll.Offset
	})
}

func scienceHelpTopicRowName(v *scienceHelpTopicState, index int, lang i18n.Language) string {
	if v == nil || index < 0 || index >= len(v.rows) {
		return ""
	}
	text := v.rowText(index, lang)
	switch v.rows[index].kind {
	case helpTopicHeading:
		if text[1] != "" {
			return text[1]
		}
		return text[0]
	case helpTopicSection, helpTopicContinuation:
		if text[1] != "" {
			return text[1]
		}
		return text[0]
	default:
		if text[0] != "" {
			return text[0]
		}
		return text[1]
	}
}

func (a *App) scienceHelpTopicNavigation(c ui.C, p *project, v *scienceHelpTopicState) {
	doc, lang := v.document, a.language()
	ui.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).Gap(5).PadX(6).Children(func() {
		if doc.Package != "" {
			label := i18n.SharedFormat(lang, "desktop.science.helpTopic.package", map[string]string{"package": doc.Package})
			if a.scienceHelpTopicLink(c.Part("package"), icons.Package, doc.Package, label, p.science.busy, scienceTopicHighlight{}) {
				c.After(func() { a.scienceHelpTopicNavigate(p, v, doc, doc.Package, "") })
			}
			if doc.Version != "" && c.AtLeast(ui.Width(372)) {
				ui.Text(c, doc.Version).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MaxWidth(96).Ellipsis().EllipsisTooltip(true)
			}
		}
		ui.Spacer(c)
		if _, clicked := a.toolIconButton(c.Part("find"), i18n.Shared(lang, "desktop.science.helpTopic.find"), icons.Search, v.find.visible, false); clicked {
			if v.find.visible {
				v.scienceHelpEditorDismissFind()
			} else {
				v.scienceHelpEditorOpenFind()
			}
		}
		label := i18n.Shared(lang, "desktop.science.helpTopic.sections")
		anchor := ui.Button(c.Part("sections"), label).Icon(icons.ListTree).Ghost().Small().Shrink(0).Tooltip(label)
		if !c.AtLeast(ui.Width(294)) {
			anchor = anchor.IconOnly().Size(shellHideSize, shellHideSize)
		}
		if anchor.Clicked() {
			v.menu = !v.menu
		}
		ui.Menu(c.Part("section-menu"), anchor, &v.menu, func(menu *ui.MenuItems) {
			maxWidth := min(float32(304), max(128, c.Bounds().Width-12))
			menu.WidthRange(min(178, maxWidth), maxWidth)
			if menu.Item(i18n.Shared(lang, "desktop.science.helpTopic.top")).Icon(icons.ArrowUp).Clicked() {
				v.list.ScrollTo(0, ui.ListStart)
			}
			if len(v.sections) > 0 {
				menu.Separator()
			}
			for _, i := range v.sections {
				if menu.Item(v.heading(lang, i)).Clicked() {
					v.list.ScrollTo(i, ui.ListStart)
				}
			}
		})
	})
}

func (a *App) scienceHelpTopicSection(c ui.C, p *project, index int, title string, section datasession.HelpSection, body string, more bool, mark scienceTopicHighlight) {
	code := section.Kind == "usage" || section.Kind == "examples"
	if title != "" {
		ui.Row(c.Part("heading")).FillWidth().Items(ui.Center).Gap(5).Children(func() {
			mark.wrap(c, title).Bold().Grow(1).Basis(0).MinWidth(0)
			if !code || strings.TrimSpace(section.Text) == "" {
				return
			}
			label := i18n.Shared(a.language(), "desktop.science.helpTopic.copyUsage")
			if section.Kind == "examples" {
				label = i18n.Shared(a.language(), "desktop.science.helpTopic.copyExamples")
				a.helpExampleButton(c.Part("append-example"), p, index)
			}
			if _, clicked := a.toolIconButton(c.Part("copy"), label, icons.Copy, false, false); clicked {
				c.After(func() { a.copyMenuText(section.Text) })
			}
		})
	}
	if body == "" {
		return
	}
	if !code {
		mark.wrap(c, body).FillWidth().MinWidth(0)
		return
	}
	top, bottom := float32(8), float32(8)
	if title == "" {
		top = 0
	}
	if more {
		bottom = 0
	}
	box := ui.Column(c.Part("code")).FillWidth().MinWidth(0).PadSides(top, 8, bottom, 8).Background(a.colors.TabIdle)
	if title != "" && !more {
		box.Radius(a.theme.Metrics.RadiusItem())
	}
	box.Children(func() {
		mark.wrap(c, body).Mono().FillWidth().MinWidth(0).LineHeight(a.theme.Metrics.FontSizeM + 5)
	})
}

func (a *App) scienceHelpTopicArgument(c ui.C, item datasession.HelpItem, wide bool, mark scienceTopicHighlight) {
	horizontal := wide && item.Name != "" && item.Text != ""
	body := ui.Column(c).FillWidth().MinWidth(0).Gap(2)
	if horizontal {
		body = body.Row().Items(ui.Start).Gap(10)
	}
	body.Children(func() {
		if item.Name != "" {
			name := mark.wrap(c, item.Name).Mono().Color(a.colors.Accent)
			if horizontal {
				name.Width(102).Shrink(0)
			} else {
				name.FillWidth()
			}
		}
		if item.Text != "" {
			text := mark.wrap(c, item.Text).MinWidth(0)
			if horizontal {
				text.Grow(1).Basis(0)
			} else {
				text.FillWidth()
			}
		}
	})
}

func (a *App) scienceHelpTopicLink(c ui.C, icon gfx.Icon, title, label string, disabled bool, mark scienceTopicHighlight) bool {
	link := ui.Row(c).Height(shellHideSize).Shrink(1).MinWidth(0).Gap(5).PadX(4).Items(ui.Center).
		HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
		Radius(a.theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active)).
		Tooltip(label).Disabled(disabled)
	link.Children(func() {
		ui.Icon(c, icon).Size(14, 14).Shrink(0).Color(a.colors.Subtle)
		ui.Text(c, title).Highlight(mark.query, mark.tint).Color(a.colors.Accent).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
	})
	return link.Clicked() && !disabled
}
