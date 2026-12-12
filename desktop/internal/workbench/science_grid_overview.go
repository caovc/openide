package workbench

import (
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type gridOverview struct {
	open    bool
	profile *gridProfileView
	refocus bool
	fields  ui.ListState
	search  ui.Field
	query   string
	matches []int // local column indices on the accepted page
}

// The matches remain in schema order even with duplicate labels. Header
// preferences never hide the column's other name from search.
func (o *gridOverview) filter(g *scienceGrid, opening bool) int {
	query := strings.TrimSpace(o.search.Text())
	if !opening && o.query == query && o.matches != nil {
		return -1
	}
	o.query, o.matches = query, o.matches[:0]
	query = strings.ToLower(query)
	selected := 0
	for index, col := range g.page.Columns {
		if query != "" && !strings.Contains(strings.ToLower(col.Name), query) &&
			!strings.Contains(strings.ToLower(col.Label), query) {
			continue
		}
		if index+1 == g.active {
			selected = len(o.matches)
		}
		o.matches = append(o.matches, index)
	}
	return selected
}

func (o *gridOverview) navigate(event gfx.KeyEvent) gfx.EventResult {
	if event.Release || event.Modifiers != 0 || len(o.matches) == 0 || o.search.GetEditor().CompositionActive() {
		return gfx.EventResult{}
	}
	index := o.fields.Selected()
	switch event.Key {
	case gfx.KeyDown:
		index = min(index+1, len(o.matches)-1)
	case gfx.KeyUp:
		index = max(index-1, 0)
	default:
		return gfx.EventResult{}
	}
	o.fields.Select(index)
	o.fields.ScrollIntoView(index)
	return gfx.EventResult{Handled: true, Repaint: true}
}

// Looking through the schema never scans cells. Only opening the selected
// column's statistics reads that column of the current page.
func (a *App) scienceGridOverview(c ui.C, g *scienceGrid) {
	o, lang := &g.overview, g.language
	title := i18n.Shared(lang, "desktop.science.grid.overview")
	trigger, clicked := a.toolIconButton(c, title, icons.Columns2, o.open, len(g.page.Columns) == 0)
	if clicked {
		o.open = !o.open
		if o.open {
			o.profile, o.refocus = nil, false
			o.search.SetText("")
		}
	}
	if !o.open {
		return
	}
	bounds := c.Bounds()
	searchID := ui.ID(c.Part("search"))
	spec := ui.PopoverSpec{Width: min(364, max(1, bounds.Width-16)), Align: ui.End, Padding: 6, InitialFocusID: searchID}
	if o.profile != nil {
		spec.InitialFocusID = gfx.ID{}
	}
	ui.Popover(c, trigger, &o.open, spec, func() {
		if o.profile != nil {
			a.scienceGridProfile(c, g, bounds.Height)
			return
		}
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			search := i18n.Shared(lang, "desktop.science.grid.searchColumns")
			field := ui.TextField(c, &o.search, search, search, ui.WithID(searchID)).FillWidth().Icon(icons.Search).OnKey(o.navigate)
			if o.refocus {
				c.Canvas().RequestFocusOnce(searchID)
				o.refocus = false
			}
			if o.search.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
				o.search.SetText("")
				c.Canvas().RequestFocusOnce(searchID)
			}
			initial := o.filter(g, clicked)
			if len(o.matches) == 0 {
				ui.Text(c, i18n.Shared(lang, "native.noMatches")).Color(a.colors.Subtle).Pad(8)
				return
			}
			if initial >= 0 {
				o.fields.ScrollIntoView(initial)
			}
			o.fields.Label = func(i int) string { return g.titles[o.matches[i]+1] }
			visible := min(len(o.matches), 8, max(1, int((bounds.Height-228)/28)))
			ui.List(c.Part("columns"), &o.fields, len(o.matches), func(row ui.ListRow) {
				index := o.matches[row.Index]
				col := g.page.Columns[index]
				box := row.Element.FillWidth().Height(28).Items(ui.Center).PadX(6).Gap(7).
					Radius(a.theme.Metrics.RadiusItem()).Tooltip(a.scienceColumnTooltip(col))
				if row.Index == initial || initial < 0 && row.Index == o.fields.Selected() {
					box = box.Background(a.theme.Selection)
				} else {
					box = box.Hover(ui.Look{}.Background(a.colors.Hover))
				}
				box.Children(func() {
					icon, color := a.scienceColumnIcon(col)
					ui.Icon(row.C, icon).Size(16, 16).Shrink(0).Color(color)
					name := ui.Text(row.C, g.titles[index+1]).MinWidth(0).Shrink(1).Ellipsis()
					if col.Label != "" && col.Label != col.Name {
						name.MaxWidthPercent(48)
						ui.Text(row.C, gridText(col.Label)).Color(a.colors.Subtle).Grow(1).Shrink(1).MinWidth(0).Ellipsis()
					} else {
						name.Grow(1)
					}
					ui.Text(row.C, strconv.Itoa(g.page.ColumnOffset+index+1)).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
				})
			}).Label(title).FillWidth().Height(float32(28 * visible)).Scrollbars()
			// Select clamps to the row count established by the first List call.
			if initial >= 0 {
				o.fields.Select(initial)
			}
			selected := o.fields.Selected()
			if selected < 0 || selected >= len(o.matches) {
				return
			}
			index := o.matches[selected]
			ui.Divider(c)
			a.scienceColumnDetails(c, g, index)
			profile := i18n.Shared(lang, "desktop.science.grid.profile.open")
			if a.gridOverviewAction(c.Part("statistics"), profile, icons.ChartColumn, icons.ChevronRight, false) {
				o.showProfile(g, index)
			}
			pick := i18n.Shared(lang, "desktop.science.grid.selectColumn")
			chosen := a.gridOverviewAction(c.Part("select-column"), pick, icons.Columns2, icons.CornerDownRight, g.Len() == 0)
			_, submitted := o.fields.Submitted()
			if g.Len() > 0 && (chosen || submitted || field.Submitted()) {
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

func (a *App) gridOverviewAction(c ui.C, label string, icon, trailing gfx.Icon, disabled bool) bool {
	button := ui.ButtonBase(c, label).Height(28).FillWidth().PadX(6).Items(ui.Center).Gap(7).
		Radius(a.theme.Metrics.RadiusItem()).Disabled(disabled).
		Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active))
	button.Children(func() {
		ink := a.colors.Text
		if disabled {
			ink = a.colors.Subtle
		}
		ui.Icon(c, icon).Size(16, 16).Color(ink)
		ui.Text(c, label).Color(ink).Grow(1).Shrink(1).MinWidth(0).Ellipsis()
		ui.Icon(c, trailing).Size(14, 14).Color(a.colors.Subtle)
	})
	return button.Clicked()
}

func (a *App) scienceColumnDetails(c ui.C, g *scienceGrid, index int) {
	col, lang := g.page.Columns[index], g.language
	ordinal := i18n.SharedFormat(lang, "desktop.science.grid.ordinal", map[string]string{"index": strconv.Itoa(g.page.ColumnOffset + index + 1)})
	ui.Row(c).FillWidth().PadX(6).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, ordinal).Color(a.colors.Subtle).Shrink(0)
		ui.Text(c, g.titles[index+1]).Bold().Grow(1).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if col.Type != "" {
			ui.Text(c, gridText(col.Type)).MaxWidthPercent(36).Shrink(1).Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
		}
	})
	if col.Label != "" && col.Label != col.Name {
		ui.Text(c, gridText(col.Label)).PadX(6).FillWidth().Ellipsis().EllipsisTooltip(true)
	}
	if col.Format != "" || col.Length > 0 {
		ui.Row(c).FillWidth().PadX(6).Gap(8).Items(ui.Center).Children(func() {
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
}
