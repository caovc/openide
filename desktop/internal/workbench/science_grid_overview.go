package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type gridOverview struct {
	open       bool
	profile    *gridProfileView
	quality    *gridQuality
	refocus    bool
	fields     ui.ListState
	search     ui.Field
	query      string
	matches    []int // zero-based indices within overviewColumns
	duplicates map[string]int
}

func (g *scienceGrid) overviewColumns() ([]datasession.Column, int) {
	if g.catalog.columns != nil {
		return g.catalog.columns, 0
	}
	return g.page.Columns, g.page.ColumnOffset
}

func (g *scienceGrid) overviewTitle(col datasession.Column, absolute int) string {
	if col.Name == "" {
		return i18n.SharedFormat(g.language, "desktop.scienceGrid.unnamed", map[string]string{"index": strconv.Itoa(absolute)})
	}
	return gridText(col.Name)
}

// The matches remain in schema order even with duplicate labels. Header
// preferences never hide the column's other name from search.
func (o *gridOverview) filter(g *scienceGrid, opening bool) int {
	query := strings.TrimSpace(o.search.Text())
	if !opening && o.query == query && o.matches != nil {
		return -1
	}
	columns, offset := g.overviewColumns()
	if o.duplicates == nil || o.matches == nil {
		o.matches = make([]int, 0, len(columns))
		o.duplicates = make(map[string]int, len(columns))
		for _, col := range columns {
			o.duplicates[col.Name]++
		}
	}
	o.query, o.matches = query, o.matches[:0]
	query = strings.ToLower(query)
	selected := 0
	if len(query) > 1 && query[0] == '#' && strings.Trim(query[1:], "0123456789") == "" {
		if number, err := strconv.Atoi(query[1:]); err == nil && number > offset && number <= offset+len(columns) {
			o.matches = append(o.matches, number-offset-1)
		}
		return selected
	}
	for index, col := range columns {
		if query != "" && !strings.Contains(strings.ToLower(col.Name), query) &&
			!strings.Contains(strings.ToLower(col.Label), query) {
			continue
		}
		if index+1+offset == g.active+g.page.ColumnOffset && g.active != 0 {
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

// Looking through the schema never scans cells. Loaded statistics use the
// accepted window. All matches and the source table read that one column
// only when the window does not already contain every row of that scope.
// Opening page statistics keeps that page. When a session is already
// connected and the page is not the whole source table, one silent read
// fills a second summary. The two scopes stay labeled apart. A source
// table that does not fit in one read is not estimated from the page.
func (a *App) scienceGridOverview(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	o, lang := &g.overview, g.language
	title := i18n.Shared(lang, "desktop.science.grid.overview")
	trigger, clicked := a.toolIconButton(c, title, icons.ListOrdered, o.open, len(g.page.Columns) == 0)
	if clicked {
		o.open = !o.open
		if o.open {
			o.profile, o.quality, o.refocus = nil, nil, false
			o.search.SetText("")
		}
	}
	if !o.open {
		return
	}
	bounds := c.Bounds()
	searchID := ui.ID(c.Part("search"))
	if o.quality != nil && !o.quality.current(g) {
		o.quality = nil
	}
	spec := ui.PopoverSpec{Width: min(364, max(1, bounds.Width-16)), Align: ui.End, Padding: 6, InitialFocusID: searchID}
	if o.profile != nil || o.quality != nil {
		spec.InitialFocusID = gfx.ID{}
	}
	ui.Popover(c, trigger, &o.open, spec, func() {
		if o.profile != nil {
			a.scienceGridProfile(c, g, bounds.Height, busy, send)
			return
		}
		if o.quality != nil {
			a.scienceGridQuality(c, g, bounds.Height)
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
			// Loaded rows only. A wider catalog has no cells here, so it is not rated.
			rates := i18n.Shared(lang, "desktop.science.grid.quality.open")
			if a.gridOverviewAction(c.Part("quality"), rates, icons.CircleAlert, icons.ChevronRight, len(g.page.Columns) == 0 || g.stale || g.page.Stale) {
				o.showQuality(g)
			}
			reserved := float32(261)
			if g.page.TotalColumns > len(g.page.Columns) {
				a.gridCatalogScope(c.Part("scope"), g, busy, send)
				reserved += 35
			}
			if g.catalog.failed {
				ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.catalog.failed"), 2).FillWidth().Color(a.colors.Warning)
				reserved += 44
			}
			columns, offset := g.overviewColumns()
			initial := o.filter(g, clicked)
			if len(o.matches) == 0 {
				ui.Text(c, i18n.Shared(lang, "native.noMatches")).Color(a.colors.Subtle).Pad(8)
				return
			}
			if initial >= 0 {
				o.fields.ScrollIntoView(initial)
			}
			o.fields.Label = func(i int) string {
				index := o.matches[i]
				return strconv.Itoa(offset+index+1) + "  " + g.overviewTitle(columns[index], offset+index+1)
			}
			visible := min(len(o.matches), 8, max(1, int((bounds.Height-reserved)/28)))
			ui.List(c.Part("columns"), &o.fields, len(o.matches), func(row ui.ListRow) {
				index := o.matches[row.Index]
				col := columns[index]
				absolute := offset + index + 1
				box := row.Element.FillWidth().Height(28).Items(ui.Center).PadX(6).Gap(7).
					Radius(a.theme.Metrics.RadiusItem()).Tooltip(a.scienceColumnTooltip(col))
				detail := a.colors.Subtle
				if row.Index == initial || initial < 0 && row.Index == o.fields.Selected() {
					box = box.Background(a.theme.Selection)
					detail = a.colors.Text
				} else {
					box = box.Hover(ui.Look{}.Background(a.colors.Hover))
				}
				box.Children(func() {
					icon, color := a.scienceColumnIcon(col)
					ui.Icon(row.C, icon).Size(16, 16).Shrink(0).Color(color)
					name := ui.Text(row.C, g.overviewTitle(col, absolute)).MinWidth(0).Shrink(1).Ellipsis()
					if col.Label != "" && col.Label != col.Name {
						name.MaxWidthPercent(48)
						ui.Text(row.C, gridText(col.Label)).Color(detail).Grow(1).Shrink(1).MinWidth(0).Ellipsis()
					} else {
						name.Grow(1)
					}
					if o.duplicates[col.Name] > 1 {
						ui.Text(row.C, i18n.Shared(lang, "desktop.science.grid.catalog.duplicate")).FontSize(a.theme.Metrics.FontSizeS).Color(detail).Shrink(0)
					}
					ui.Text(row.C, "#"+strconv.Itoa(absolute)).Color(detail).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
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
			absolute := offset + index + 1
			a.scienceColumnDetails(c, g, columns[index], absolute)
			_, submitted := o.fields.Submitted()
			if _, local := queryPageColumn(g.page, absolute); !local {
				jump := i18n.SharedFormat(lang, "desktop.science.grid.catalog.jump", map[string]string{"column": strconv.Itoa(absolute)})
				disabled := busy || g.catalog.token != 0
				chosen := a.gridOverviewAction(c.Part("locate"), jump, icons.Columns2, icons.ArrowRight, disabled)
				if !disabled && (chosen || submitted || field.Submitted()) {
					if request, ok := g.catalogJump(absolute - 1); ok {
						send(request)
					} else {
						g.catalog.failed = true
					}
				}
				return
			}
			index = absolute - g.page.ColumnOffset - 1
			profile := g.profileLabel()
			if a.gridOverviewAction(c.Part("statistics"), profile, icons.ChartColumn, icons.ChevronRight, false) {
				o.showProfile(g, index)
				if req, remote := g.prepareWholeProfile(a.gridUsingSAS()); remote && !busy && a.gridProfileCanRead() {
					g.armWholeProfile(req)
					send(req)
				}
			}
			pick := g.selectColumnLabel()
			chosen := a.gridOverviewAction(c.Part("select-column"), pick, icons.Columns2, icons.CornerDownRight, g.Len() == 0)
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

func (a *App) gridCatalogScope(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	lang := g.language
	total := strconv.Itoa(g.page.TotalColumns)
	switch {
	case g.catalog.token != 0:
		ui.Row(c).FillWidth().Height(26).Items(ui.Center).PadX(6).Gap(6).Children(func() {
			ui.Spinner(c).Size(14, 14)
			ui.Text(c, i18n.Shared(lang, "native.loading")).Color(a.colors.Subtle)
		})
	case g.catalog.columns != nil:
		ui.Row(c).FillWidth().Height(24).Items(ui.Center).PadX(6).Children(func() {
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.grid.catalog.all", map[string]string{"total": total})).MinWidth(0).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		})
	case g.page.TotalColumns > gridCatalogLimit:
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.catalog.limit")).FillWidth().PadX(6).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
	default:
		text := i18n.SharedFormat(lang, "desktop.science.grid.catalog.load", map[string]string{"total": total})
		if a.gridOverviewAction(c, text, icons.ListTree, icons.ChevronRight, busy) && !busy {
			send(g.catalogRequest())
		}
	}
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

func (a *App) scienceColumnDetails(c ui.C, g *scienceGrid, col datasession.Column, absolute int) {
	lang := g.language
	ordinal := i18n.SharedFormat(lang, "desktop.science.grid.ordinal", map[string]string{"index": strconv.Itoa(absolute)})
	ui.Row(c).FillWidth().PadX(6).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, ordinal).Color(a.colors.Subtle).Shrink(0)
		ui.Text(c, g.overviewTitle(col, absolute)).Bold().Grow(1).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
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
