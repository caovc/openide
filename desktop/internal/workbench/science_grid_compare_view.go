package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceGridCompare(c ui.C, g *scienceGrid) {
	d, lang := &g.compare, a.language()
	if !d.open {
		return
	}
	if g.stale || g.page == nil || len(d.cells) < 2 {
		*d = gridCompare{}
		return
	}
	title := i18n.Shared(lang, "desktop.science.grid.compare.title")
	status := i18n.Shared(lang, "desktop.science.grid.compare.same")
	if d.nested {
		status = i18n.Shared(lang, "desktop.science.grid.compare.nested")
	} else if d.different {
		status = i18n.Shared(lang, "desktop.science.grid.compare.different")
	}
	n := len(d.cells)
	stacked := c.Bounds().Width < 76+float32(n)*210
	compact := stacked && c.Bounds().Width >= 420
	headerHeight := float32(48)
	if compact {
		headerHeight = 28
	}
	columns := func(k ui.C) ui.Box {
		if stacked {
			return ui.Column(k).FillWidth()
		}
		return ui.Row(k).FillWidth()
	}
	width := float32(740)
	if n == 3 {
		width = 940
	}
	height := float32(26)
	if stacked {
		height *= float32(n)
	}
	spec := ui.ModalSpec{Width: width, Height: min(540, 236+max(3, float32(len(d.lines)))*height)}
	ui.Modal(c, &d.open, title, spec, func() {
		ui.Column(c.Part("content")).Fill().Gap(6).Clip().Children(func() {
			head := columns(c.Part("headers")).Shrink(0).Background(a.colors.Hover)
			head.Children(func() {
				for i, cell := range d.cells {
					k := c.Key("header-" + strconv.Itoa(i))
					box := ui.Row(k).MinWidth(0).PadX(6).Gap(6).Height(headerHeight).Items(ui.Center).Clip()
					if stacked {
						box = box.FillWidth().Shrink(0)
					} else {
						box = box.Grow(1).Basis(0)
					}
					box.Children(func() {
						if stacked {
							ui.Text(k, string(rune('A'+i))).Mono().Bold().Width(16).Color(a.colors.Accent)
						}
						if compact {
							ui.Text(k, cell.title).Bold().WidthPercent(30).Ellipsis().EllipsisTooltip(true)
							ui.Text(k, cell.position).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MinWidth(0).Grow(1).Ellipsis().EllipsisTooltip(true)
						} else {
							ui.Column(k).MinWidth(0).Grow(1).Clip().Children(func() {
								ui.Text(k, cell.title).Bold().FillWidth().Ellipsis().EllipsisTooltip(true)
								ui.Text(k, cell.position).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).FillWidth().Ellipsis().EllipsisTooltip(true)
							})
						}
						if cell.raw != nil && !cell.nested {
							if _, clicked := a.toolIconButton(k.Part("copy"), i18n.Shared(lang, "desktop.scienceGrid.copyCell"), icons.Copy, false, false); clicked {
								a.copyMenuText(*cell.raw)
							}
						}
					})
				}
			})
			d.list.Label = func(i int) string {
				return i18n.SharedFormat(lang, "desktop.science.grid.compare.line", map[string]string{"line": strconv.Itoa(i + 1)})
			}
			ui.List(c.Part("lines"), &d.list, len(d.lines), func(row ui.ListRow) {
				line := d.lines[row.Index]
				box := row.Element.Height(height).FillWidth().Clip()
				if row.Index == d.list.Selected() {
					box = box.Background(a.colors.Selection)
				} else if line.changed {
					box = box.Background(a.colors.Accent.WithAlpha(0.08))
				}
				box.Children(func() {
					columns(row.C).Children(func() {
						for i, part := range line.parts[:n] {
							k := row.C.Key(strconv.Itoa(i))
							value := ui.Row(k).MinWidth(0).Height(26).PadX(6).Clip().Items(ui.Center)
							if stacked {
								value = value.FillWidth().Shrink(0)
							} else {
								value = value.Grow(1).Basis(0)
							}
							value.Children(func() {
								if stacked {
									ui.Text(k, string(rune('A'+i))).Mono().Bold().Width(16).Color(a.colors.Accent)
								}
								ui.Text(k, strconv.Itoa(row.Index+1)).Mono().Width(32).Shrink(0).Color(a.colors.Subtle)
								if part.before != "" {
									ui.Text(k, part.before).Mono().Shrink(0)
								}
								if line.changed {
									mark := part.mark
									if mark == "" {
										mark = "∅"
									}
									ui.Text(k, mark).Mono().Bold().Color(a.colors.Accent).Background(a.colors.Accent.WithAlpha(0.16)).
										MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
								}
								if part.after != "" {
									text := ui.Text(k, part.after).Mono().MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
									if part.placeholder {
										text.Color(a.colors.Subtle)
									}
								}
							})
						}
					})
				})
			}).Scrollbars().Label(title).FillWidth().Grow(1).MinHeight(0)
			ui.Divider(c)
			note := ui.Paragraph(c, status, 2).FillWidth().Shrink(0)
			if d.nested {
				note.Color(a.colors.Warning)
			}
			if d.bounded && !d.nested {
				ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.compare.bounded"), 2).FillWidth().Shrink(0).Color(a.colors.Subtle)
			}
		})
	}, func() {
		if len(d.changes) > 0 {
			prev, next := d.neighbor(false), d.neighbor(true)
			jump := func(row int) {
				d.list.Select(row)
				d.list.ScrollTo(row, ui.ListCenter)
			}
			if _, clicked := a.toolIconButton(c.Part("prev"), i18n.Shared(lang, "desktop.science.grid.compare.previous"), icons.ChevronUp, false, prev < 0); clicked {
				jump(prev)
			}
			if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.grid.compare.next"), icons.ChevronDown, false, next < 0); clicked {
				jump(next)
			}
		}
		ui.Spacer(c)
		if ui.Button(c.Part("close"), i18n.Shared(lang, "desktop.science.grid.compare.close")).Outline().Clicked() {
			d.open = false
		}
	})
	if !d.open {
		*d = gridCompare{}
	}
}
