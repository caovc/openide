package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type gridOverviewOrder uint8

const (
	gridOverviewSchema gridOverviewOrder = iota
	gridOverviewName
	gridOverviewType
	gridOverviewMissing
)

type gridOverview struct {
	open          bool
	sas           bool
	profile       *gridProfileView
	book          *gridValueBook
	quality       *gridQuality
	rates         *gridOverviewRates
	duplicateOpen bool
	duplicateScan *gridDuplicateScan
	refocus       bool
	keep          bool
	order         gridOverviewOrder
	keepColumn    int
	fields        ui.ListState
	search        ui.Field
	query         string
	ordinal       int   // one-based exact # query, even outside the local window
	matches       []int // schema order, zero-based indices within overviewColumns
	shown         []int // display permutation of matches; nil keeps schema order
	duplicates    map[string]int
	index         *gridOverviewIndex
}

// Built only on the first text search or sort. Rows never enter this index.
// One permutation and its membership mask serve every edit in that order.
type gridOverviewIndex struct {
	keys    []gridOverviewKey
	order   gridOverviewOrder
	sorted  []int
	matched []bool
}

type gridOverviewKey struct {
	name, label, kind string
}

const gridOverviewTextLimit = 2 << 20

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
// preferences never hide the column's other name from search. Name and type
// ordering permutes only the list; column numbers, filters and sorts stay.
func (o *gridOverview) filter(g *scienceGrid, opening bool) int {
	if o.order == gridOverviewMissing && !o.rates.current(g) {
		// Reading another block can change the rates while the search stays put.
		o.updateRates(g)
		opening = true
	}
	query := o.query
	if !o.search.GetEditor().CompositionActive() {
		query = strings.TrimSpace(o.search.Text())
	}
	if !opening && o.query == query && o.matches != nil {
		return -1
	}
	columns, offset := g.overviewColumns()
	if o.duplicates == nil || o.matches == nil {
		o.index, o.shown = nil, nil
		o.matches = make([]int, 0, len(columns))
		o.duplicates = make(map[string]int, len(columns))
		for _, col := range columns {
			o.duplicates[col.Name]++
		}
	}
	o.query, o.matches, o.shown = query, o.matches[:0], o.shown[:0]
	o.ordinal = 0
	query = strings.ToLower(query)
	if len(query) > 1 && query[0] == '#' && strings.Trim(query[1:], "0123456789") == "" {
		if number, err := strconv.Atoi(query[1:]); err == nil {
			o.ordinal = number
			if number > offset && number <= offset+len(columns) {
				o.matches = append(o.matches, number-offset-1)
			}
		}
		return 0
	}
	picked, active := -1, 0
	if g.active > 0 && g.active <= gridFieldCount(g.page) {
		active = gridFieldNumber(g.page, g.active)
	}
	var keys []gridOverviewKey
	if query != "" {
		keys = o.lowercase(columns)
	}
	for index := range columns {
		if query != "" && !strings.Contains(keys[index].name, query) &&
			!strings.Contains(keys[index].label, query) {
			continue
		}
		if index+1+offset == active {
			picked = index
		}
		o.matches = append(o.matches, index)
	}
	o.arrange(columns, keys)
	if picked < 0 {
		return 0
	}
	if at := slices.Index(o.display(), picked); at >= 0 {
		return at
	}
	return 0
}

func (o *gridOverview) display() []int {
	if len(o.shown) != len(o.matches) || len(o.shown) == 0 {
		return o.matches
	}
	return o.shown
}

// Case conversion can dominate a 4096-column sort if repeated inside
// the comparator. Cap retained text for unusually long names, but always
// search the entire string and keep the same Unicode case semantics.
func (o *gridOverview) lowercase(columns []datasession.Column) []gridOverviewKey {
	if o.index == nil {
		o.index = &gridOverviewIndex{}
	}
	if o.index.keys != nil {
		return o.index.keys
	}
	keys, retain := lowercaseGridColumns(columns)
	if retain {
		o.index.keys = keys
	}
	return keys
}

// Overview and record search share case folding and the text budget.
// Each inspector owns its index and releases it on close.
func lowercaseGridColumns(columns []datasession.Column) ([]gridOverviewKey, bool) {
	keys := make([]gridOverviewKey, len(columns))
	size := 0
	for i, col := range columns {
		key := gridOverviewKey{strings.ToLower(col.Name), strings.ToLower(col.Label), strings.ToLower(col.Type)}
		keys[i] = key
		size += len(key.name) + len(key.label) + len(key.kind)
	}
	return keys, size <= gridOverviewTextLimit
}

// Keep the accepted schema untouched. Order indices once, with the original
// ordinal as final tie-breaker, then intersect the permutation with the
// matching columns. Exact #ordinals never need this sort.
func (o *gridOverview) arrange(columns []datasession.Column, keys []gridOverviewKey) {
	o.shown = o.shown[:0]
	if o.order == gridOverviewSchema || len(o.matches) < 2 {
		return
	}
	if o.order == gridOverviewMissing {
		o.shown = o.rates.arrange(o.shown, o.matches)
		return
	}
	if o.index == nil || o.index.order != o.order {
		if keys == nil {
			keys = o.lowercase(columns)
		}
		idx := o.index
		if idx.sorted == nil {
			idx.sorted = make([]int, len(columns))
			idx.matched = make([]bool, len(columns))
			o.shown = make([]int, 0, len(columns))
		}
		for i := range idx.sorted {
			idx.sorted[i] = i
		}
		idx.order = o.order
		slices.SortFunc(idx.sorted, func(a, b int) int {
			left, right := keys[a], keys[b]
			if idx.order == gridOverviewType {
				if cmp := strings.Compare(left.kind, right.kind); cmp != 0 {
					return cmp
				}
			}
			if cmp := strings.Compare(left.name, right.name); cmp != 0 {
				return cmp
			}
			return a - b
		})
	}
	idx := o.index
	for _, n := range o.matches {
		idx.matched[n] = true
	}
	for _, n := range idx.sorted {
		if idx.matched[n] {
			o.shown = append(o.shown, n)
			idx.matched[n] = false
		}
	}
}

func (o *gridOverview) setOrder(g *scienceGrid, order gridOverviewOrder) {
	if g == nil || order > gridOverviewMissing || order == o.order ||
		order == gridOverviewMissing && !g.canOrderMissing() {
		return
	}
	if rows := o.display(); len(rows) > 0 {
		if sel := o.fields.Selected(); sel >= 0 && sel < len(rows) {
			o.keepColumn = rows[sel]
			o.keep = true
		}
	}
	o.order = order
	if order == gridOverviewMissing {
		o.updateRates(g)
	} else {
		o.rates = nil
	}
	columns, _ := g.overviewColumns()
	o.arrange(columns, nil)
}

// pendingSelection resolves the list row to highlight. A fresh filter result
// wins. Otherwise the previously selected field stays selected after the list
// is reordered, instead of keeping the old list index.
func (o *gridOverview) pendingSelection(initial int) int {
	if initial >= 0 {
		o.keep = false
		return initial
	}
	if !o.keep {
		return -1
	}
	o.keep = false
	rows := o.display()
	if len(rows) == 0 {
		return -1
	}
	at := slices.Index(rows, o.keepColumn)
	if at < 0 {
		return 0
	}
	return at
}

func gridOverviewOrderLabel(lang i18n.Language, order gridOverviewOrder) string {
	switch order {
	case gridOverviewName:
		return i18n.Shared(lang, "desktop.science.grid.catalog.orderName")
	case gridOverviewType:
		return i18n.Shared(lang, "desktop.science.grid.catalog.orderType")
	case gridOverviewMissing:
		return i18n.Shared(lang, "desktop.science.grid.catalog.orderMissing")
	default:
		return i18n.Shared(lang, "desktop.science.grid.catalog.orderPosition")
	}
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

// Only an explicit missing-rate sort reads cells in the catalog. An R profile receives
// one bounded session summary. Other bridges use a single column read if
// the complete source fits, without replacing the accepted page.
func (a *App) scienceGridOverview(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	o, lang := &g.overview, g.language
	title := i18n.Shared(lang, "desktop.science.grid.overview")
	trigger, clicked := a.toolIconButton(c, title, icons.ListOrdered, o.open, len(g.page.Columns) == 0)
	if clicked {
		o.open = !o.open
		if o.open {
			o.profile, o.quality, o.refocus = nil, nil, false
			o.book = nil
			o.duplicateOpen = false
			o.duplicateScan = nil
			o.search.SetText("")
		}
	}
	if !o.open {
		// A scan may hold up to 100,000 source positions. Closing the
		// popover releases the answer and invalidates pending tokens.
		o.profile, o.quality, o.duplicateScan, o.duplicateOpen = nil, nil, nil, false
		o.index, o.shown = nil, nil
		if o.order == gridOverviewMissing {
			o.order, o.rates = gridOverviewSchema, nil
		}
		o.book = nil
		return
	}
	bounds := c.Bounds()
	o.sas = a.gridUsingSAS()
	searchID := ui.ID(c.Part("search"))
	if o.quality != nil && !o.quality.current(g) {
		o.quality = nil
	}
	if o.duplicateOpen && (g.page == nil || g.stale || g.page.Stale || o.duplicateScan == nil) {
		o.duplicateOpen = false
		o.duplicateScan = nil
	}
	spec := ui.PopoverSpec{Width: min(364, max(1, bounds.Width-16)), Align: ui.End, Padding: 6, InitialFocusID: searchID}
	if o.profile != nil || o.quality != nil || o.duplicateOpen || o.book != nil {
		spec.InitialFocusID = gfx.ID{}
	}
	ui.Popover(c, trigger, &o.open, spec, func() {
		if o.book != nil {
			a.gridValueLabelBook(c, g, bounds.Height)
			return
		}
		if o.duplicateOpen {
			a.scienceGridDuplicates(c, g, busy, send)
			return
		}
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
			placeholder := search
			if g.page.TotalColumns > gridCatalogLimit {
				placeholder = i18n.Shared(lang, "desktop.science.grid.catalog.numberHint")
			}
			field := ui.TextField(c, &o.search, search, placeholder, ui.WithID(searchID)).FillWidth().Icon(icons.Search).OnKey(o.navigate)
			if placeholder != search {
				field.Tooltip(placeholder)
			}
			if o.refocus {
				c.Canvas().RequestFocusOnce(searchID)
				o.refocus = false
			}
			if o.search.Text() != "" && field.Action(icons.X, i18n.Shared(lang, "ui.clear")).ActionClicked() {
				o.search.SetText("")
				c.Canvas().RequestFocusOnce(searchID)
			}
			a.gridOverviewOrder(c, g)
			// Loaded rows only. A wider catalog has no cells here, so it is not rated.
			rates := i18n.Shared(lang, "desktop.science.grid.quality.open")
			if a.gridOverviewAction(c.Part("quality"), rates, icons.CircleAlert, icons.ChevronRight, len(g.page.Columns) == 0 || g.stale || g.page.Stale) {
				o.showQuality(g)
			}
			duplicates := i18n.Shared(lang, "desktop.science.grid.duplicates.open")
			ready := a.duplicateGroupsReady(g, busy)
			if a.gridOverviewAction(c.Part("duplicates"), duplicates, icons.Copy, icons.ChevronRight, !ready) && ready {
				a.performed("science.grid.duplicateGroups", surfaceButton)
				o.showDuplicates(g)
				// Send in this build. The panel itself is drawn on the next
				// one, and a later paint must not start a second scan.
				a.offerDuplicateGroups(g, busy, send)
			}
			reserved := float32(326)
			if len(g.valueLabels.fields) > 0 {
				reserved += 34
			}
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
			if o.rates != nil {
				reserved += a.gridOverviewRateScope(c, g)
			}
			if len(o.matches) == 0 {
				o.keep = false
				if g.catalogByNumber(o.ordinal - 1) {
					a.gridCatalogJump(c.Part("locate"), g, o.ordinal, busy, field.Submitted(), send)
					return
				}
				ui.Text(c, i18n.Shared(lang, "native.noMatches")).Color(a.colors.Subtle).Pad(8)
				return
			}
			highlight := o.pendingSelection(initial)
			if highlight >= 0 {
				o.fields.ScrollIntoView(highlight)
			}
			o.fields.Label = func(i int) string {
				index := o.display()[i]
				name := strconv.Itoa(offset+index+1) + "  " + g.overviewTitle(columns[index], offset+index+1)
				return o.rates.label(index, name)
			}
			visible := min(len(o.matches), 8, max(1, int((bounds.Height-reserved)/28)))
			ui.List(c.Part("columns"), &o.fields, len(o.matches), func(row ui.ListRow) {
				index := o.display()[row.Index]
				col := columns[index]
				absolute := offset + index + 1
				box := row.Element.FillWidth().Height(28).Items(ui.Center).PadX(6).Gap(7).
					Radius(a.theme.Metrics.RadiusItem()).Tooltip(o.rates.label(index, a.scienceColumnTooltip(col)))
				detail := a.colors.Subtle
				if row.Index == highlight || highlight < 0 && row.Index == o.fields.Selected() {
					box = box.Background(a.theme.Selection)
					detail = a.colors.Text
				} else {
					box = box.Hover(ui.Look{}.Background(a.colors.Hover))
				}
				box.Children(func() {
					if o.rates != nil {
						a.gridOverviewRateRow(row.C, g, index, col, absolute, detail, bounds.Width)
						return
					}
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
			if highlight >= 0 {
				o.fields.Select(highlight)
			}
			selected := o.fields.Selected()
			rows := o.display()
			if selected < 0 || selected >= len(rows) {
				return
			}
			index := rows[selected]
			ui.Divider(c)
			absolute := offset + index + 1
			a.scienceColumnDetails(c, g, columns[index], absolute)
			_, submitted := o.fields.Submitted()
			if _, local := queryPageColumn(g.page, absolute); !local {
				a.gridCatalogJump(c.Part("locate"), g, absolute, busy, submitted || field.Submitted(), send)
				return
			}
			index = absolute - g.page.ColumnOffset - 1
			if g.valueLabelField(index+1) != nil {
				dictionary := i18n.Shared(lang, "desktop.science.grid.valueLabels.title")
				if a.gridOverviewAction(c.Part("value-labels"), dictionary, icons.BookOpen, icons.ChevronRight, false) {
					o.book = &gridValueBook{column: index + 1, focus: true}
				}
			}
			profile := g.profileLabel()
			if a.gridOverviewAction(c.Part("statistics"), profile, icons.ChartColumn, icons.ChevronRight, false) {
				a.performed("science.grid.profile.open", surfaceButton)
				a.showGridProfile(g, index, busy, send)
			}
			pick := g.selectColumnLabel()
			chosen := a.gridOverviewAction(c.Part("select-column"), pick, icons.Columns2, icons.CornerDownRight, g.Len() == 0)
			if g.Len() > 0 && (chosen || submitted || field.Submitted()) {
				o.open = false
				if g.viewport < 580 {
					g.inspecting = false
				}
				g.selectOverviewCell(g.Len()-1, index+1)
				g.extendCells(0, index+1)
				g.state.Scroll.ScrollTo(0)
				g.focusLoadedRow(c.Canvas(), 0)
			}
		})
	})
}

// A header can open the same profile without first painting the catalog.
// Establish the provider before interpreting blanks or numeric NaN.
func (a *App) showGridProfile(g *scienceGrid, index int, busy bool, send func(datasession.Request)) {
	g.overview.sas = a.gridUsingSAS()
	g.overview.showProfile(g, index)
	if a.columnRangeReady(g) {
		// R accepts one request at a time. A concurrent table read
		// would suppress the profile reply.
		a.offerColumnProfile(g, busy, send)
	} else if req, remote := g.prepareWholeProfile(g.overview.sas); remote && !busy && a.gridProfileCanRead() && send != nil {
		g.armWholeProfile(req)
		send(req)
	}
}

func (a *App) gridOverviewOrder(c ui.C, g *scienceGrid) {
	o, lang := &g.overview, g.language
	hint := i18n.Shared(lang, "desktop.science.grid.catalog.orderHint")
	orders := []gridOverviewOrder{gridOverviewSchema, gridOverviewName, gridOverviewType, gridOverviewMissing}
	compact := c.Bounds().Width < 306
	ui.Row(c.Part("catalog-order")).FillWidth().Gap(4).Children(func() {
		for i, order := range orders {
			label := gridOverviewOrderLabel(lang, order)
			button := ui.Button(c.Part("catalog-order-"+strconv.Itoa(i)), label).Small().Grow(1)
			if order == gridOverviewMissing {
				hint = i18n.Shared(lang, "desktop.science.grid.catalog.orderMissingHint")
				button.Disabled(!g.canOrderMissing())
			}
			if compact {
				icon := [...]gfx.Icon{icons.ListOrdered, icons.ArrowDownAZ, icons.Tag, icons.Percent}
				button.Icon(icon[i]).IconOnly().MinWidth(0).Shrink(1)
			}
			button.Tooltip(label + "\n" + hint)
			if order == o.order {
				button = button.Ghost().Background(a.colors.Selection).Color(a.colors.Text)
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				o.setOrder(g, order)
			}
		}
	})
}

func (a *App) gridCatalogJump(c ui.C, g *scienceGrid, absolute int, busy, submitted bool, send func(datasession.Request)) {
	label := i18n.SharedFormat(g.language, "desktop.science.grid.catalog.jump", map[string]string{"column": strconv.Itoa(absolute)})
	disabled := busy || g.stale || g.page.Stale || g.scrollPending() || g.catalog.token != 0 || g.overview.search.GetEditor().CompositionActive() || send == nil
	chosen := a.gridOverviewAction(c, label, icons.Columns2, icons.ArrowRight, disabled)
	if !disabled && (chosen || submitted) {
		if request, ok := g.catalogJump(absolute - 1); ok {
			send(request)
		} else {
			g.catalog.failed = true
		}
	}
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
		// Both the overview and the record inspector give this scope a
		// stable identity. Keep it on a container even in the text-only case.
		ui.Row(c).FillWidth().Height(24).Items(ui.Center).PadX(6).Children(func() {
			label := i18n.Shared(lang, "desktop.science.grid.catalog.limit")
			ui.Text(c, label).MinWidth(0).Grow(1).Shrink(1).Ellipsis().Color(a.colors.Subtle).
				HitWith(ui.ID(c.Part("limit")), label, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true}).Tooltip(label)
		})
	default:
		text := i18n.SharedFormat(lang, "desktop.science.grid.catalog.load", map[string]string{"total": total})
		var clicked bool
		if g.viewport > 0 && g.viewport < 230 {
			// The scope label is more useful than either icon in a split pane.
			button := ui.Button(c, text).Small().Ghost().FillWidth().MinWidth(0).Tooltip(text).Disabled(busy)
			button.Children(func() {
				ui.Text(c, text).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Shrink(1).Ellipsis()
			})
			clicked = button.Clicked()
		} else {
			clicked = a.gridOverviewAction(c, text, icons.ListTree, icons.ChevronRight, busy)
		}
		if clicked && !busy {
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
