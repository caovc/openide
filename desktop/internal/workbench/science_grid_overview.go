package workbench

import (
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

type gridOverview struct {
	open   bool
	fields ui.ListState
}

// The overview is available on empty results as well. Read only the schema
// returned with this page, including optional metadata from the provider.
func (a *App) scienceGridOverview(c ui.C, g *scienceGrid) {
	o, lang := &g.overview, g.language
	title := i18n.Shared(lang, "desktop.science.grid.overview")
	trigger, clicked := a.toolIconButton(c, title, icons.Columns2, o.open, len(g.page.Columns) == 0)
	if clicked {
		o.open = !o.open
	}
	ui.Popover(c, trigger, &o.open, ui.PopoverSpec{Width: 300, Align: ui.End}, func() {
		ui.Column(c).FillWidth().Gap(6).Pad(8).Children(func() {
			ui.Text(c, title).Bold().PadX(4)
			initial := -1
			if clicked || o.fields.Selected() < 0 {
				initial = max(0, g.active-1)
				o.fields.ScrollIntoView(initial)
			}
			o.fields.Label = func(index int) string { return g.titles[index+1] }
			ui.List(c.Part("columns"), &o.fields, len(g.page.Columns), func(row ui.ListRow) {
				col := g.page.Columns[row.Index]
				box := row.Element.FillWidth().Height(24).Items(ui.Center).PadX(6).Gap(8)
				if row.Index == initial || initial < 0 && row.Index == o.fields.Selected() {
					box = box.Background(a.theme.Selection)
				} else {
					box = box.Hover(ui.Look{}.Background(a.colors.Hover))
				}
				box.Children(func() {
					ui.Text(row.C, strconv.Itoa(g.page.ColumnOffset+row.Index+1)).Width(36).Color(a.colors.Subtle)
					name := col.Name
					if name == "" {
						name = i18n.SharedFormat(lang, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(g.page.ColumnOffset + row.Index + 1)})
					}
					ui.Text(row.C, gridText(name)).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
					ui.Text(row.C, gridText(col.Type)).MaxWidthPercent(40).Shrink(1).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
				})
			}).Label(title).FillWidth().Height(float32(24 * min(7, len(g.page.Columns)))).Scrollbars()
			// Select clamps to the row count established by the first List call.
			if initial >= 0 {
				o.fields.Select(initial)
			}
			index := o.fields.Selected()
			if index < 0 || index >= len(g.page.Columns) {
				return
			}
			ui.Divider(c)
			col := g.page.Columns[index]
			ordinal := i18n.SharedFormat(lang, "desktop.science.grid.ordinal", map[string]string{"index": strconv.Itoa(g.page.ColumnOffset + index + 1)})
			ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(c, ordinal).Color(a.colors.Subtle)
				ui.Text(c, g.titles[index+1]).Bold().Grow(1).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			})
			if col.Label != "" {
				ui.Text(c, gridText(col.Label)).FillWidth().Ellipsis().EllipsisTooltip(true)
			}
			if col.Format != "" || col.Length > 0 {
				ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
					if col.Format != "" {
						ui.Text(c, i18n.Shared(lang, "desktop.science.grid.format")).Color(a.colors.Subtle)
						ui.Text(c, gridText(col.Format)).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
					}
					if col.Length > 0 {
						ui.Text(c, i18n.Shared(lang, "desktop.science.grid.length")).Color(a.colors.Subtle)
						ui.Text(c, strconv.Itoa(col.Length))
					}
				})
			}
			if ui.Button(c.Part("select-column"), i18n.Shared(lang, "desktop.science.grid.selectColumn")).FillWidth().Outline().Disabled(g.Len() == 0).Clicked() {
				o.open = false
				if g.viewport < 580 {
					g.inspecting = false
				}
				g.startCells(g.Len()-1, index+1, true)
				g.extendCells(0, index+1)
				g.state.Scroll.ScrollTo(0)
				c.Canvas().RequestFocusOnce(g.state.Rows().At(0))
			}
		})
	})
}
