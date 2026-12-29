package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The menu belongs to the selection of one accepted page. A header has
// row -1, a row number has column 0, and data columns are one-based.
type gridContext struct {
	row, column int
	at          gfx.Point
	focus       gfx.ID
	open        bool
	source      *datasession.Table
	keep        *gridKeepSelection
}

func (g *scienceGrid) selectGridRow(row int) {
	g.occurrenceRows = nil
	g.cells = gridCells{}
	g.state.Select(-1)
	g.state.Select(g.tableSlot(row))
	g.selected.Clear()
	g.selected.Add(row)
	g.syncGridSelection()
	g.focusColumn(0, false)
}

// Keep a disjoint row selection when opening a menu from one of its
// labels. A rectangle of cells does not own its row labels.
func (g *scienceGrid) selectContextRow(row int) {
	if g.cells.anchorColumn != 0 || !g.selected.Has(row) || g.selected.Len() < 2 {
		g.selectGridRow(row)
	}
}

// A secondary press outside the selection picks the new cell. Inside a
// rectangle, keep the selection for Copy Selection and separately remember
// the exact cell under the pointer for the single-value operations.
func (g *scienceGrid) gridContextAt(c ui.C, controls gridControls) *gridContext {
	canvas := c.Canvas()
	rows := g.state.Rows()
	for _, scope := range [...]gfx.Scope{controls.frozen, rows, controls.sort, controls.filter} {
		i, e, ok := canvas.PointerIn(scope)
		if !ok || e.Kind != gfx.PointerDown || e.Button != gfx.PointerButtonSecondary {
			continue
		}
		canvas.Consume()
		at := gfx.Point{X: e.X, Y: e.Y}
		if scope == controls.frozen {
			local := g.frozenLocal()
			if local < 0 || i < 0 || i >= len(g.columns) {
				return nil
			}
			if i == 0 {
				g.selectContextRow(local)
			} else if !g.selected.Has(local) || !g.columnSelected(i) {
				g.startCells(local, i, false)
			}
			return &gridContext{row: local, column: i, at: at, focus: scope.At(i), open: true}
		}
		if scope != rows {
			if i > 0 && i < len(g.columns) {
				return &gridContext{row: -1, column: i, at: at, focus: scope.At(i), open: true}
			}
			return nil
		}
		if i < 0 || i >= g.tableLen() {
			return nil
		}
		source := g.dataRow(i)
		column := g.columnAt(i, e.X)
		if column == 0 {
			if e.X >= g.body.X+g.columns[0].Width {
				return nil // the unused area to the right of the final column
			}
			g.selectContextRow(source)
		} else if !g.selected.Has(source) || !g.columnSelected(column) {
			g.startCells(source, column, false)
		}
		return &gridContext{row: source, column: column, at: at, focus: rows.At(i), open: true}
	}

	// Register shortcuts only while this grid owns focus. Two splits can
	// paint different pages of the same table at the same time.
	focus := canvas.Focused()
	row, focused := focus.In(rows)
	column := g.active
	if focused {
		if row < 0 || row >= g.tableLen() {
			return nil
		}
		row = g.dataRow(row)
	} else if g.frozenCellTarget(focus) {
		row = g.frozenLocal()
		// Dismissing a secondary click inside a selection returns focus to
		// that exact cell. The range endpoint (or row index) stays put.
		column, _ = focus.In(g.frozenCells)
	} else {
		column, focused = focus.In(controls.sort)
		if !focused {
			column, focused = focus.In(controls.filter)
		}
		if !focused || !ui.Shortcut(c, ui.Shift, "f10") {
			return nil
		}
		row = -1
	}
	if row >= 0 {
		switch {
		case ui.Shortcut(c, ui.Ctrl|ui.Shift, "f10"):
			// A row number has no associated field. Use the leftmost
			// visible heading, following pins, hiding and horizontal scroll.
			if column == 0 {
				column = g.columnAt(row, g.body.X+g.columns[0].Width)
				if column == 0 {
					return nil
				}
			}
			row = -1
		case ui.Shortcut(c, ui.Alt|ui.Shift, "f10"):
			column = 0
		case !ui.Shortcut(c, ui.Shift, "f10"):
			return nil
		}
	}
	var rect gfx.Rect
	var ok bool
	if row < 0 {
		rect, ok = g.headerRect(column)
	} else {
		rect, ok = g.cellRect(row, column)
	}
	if !ok || column < 0 || column >= len(g.columns) {
		return nil
	}
	x := rect.X
	if column > 0 {
		x = max(x, g.body.X+g.columns[0].Width)
	}
	return &gridContext{row: row, column: column, at: gfx.Point{X: x, Y: rect.Y + rect.Height}, focus: focus, open: true}
}

func (a *App) gridContextMenu(c ui.C, g *scienceGrid, grid ui.Box, controls gridControls, busy bool, send func(datasession.Request)) {
	m := g.cells.menu
	if g.stale || g.page == nil || g.page.Stale || m != nil && m.source != g.page {
		g.cells.menu = nil
		return
	}
	// A dismissed menu can lend focus to a profile or a filter draft. An
	// outstanding read blocks new menus, not focus returning to this page.
	if m != nil && !m.open {
		if g.overview.open || g.open {
			return
		}
		if !m.focus.IsZero() {
			c.Canvas().RequestFocusOnce(m.focus)
			c.Canvas().RequestFrame()
		}
		g.cells.menu = nil
		return
	}
	if busy {
		g.cells.menu = nil
		return
	}
	if g.open {
		return
	}
	if m == nil {
		m = g.gridContextAt(c, controls)
		if m == nil {
			return
		}
		m.source = g.page
		if m.row >= 0 && m.column > 0 && g.selected.Has(m.row) &&
			(g.selected.Len() > 1 || g.cells.anchorColumn != 0 && g.cells.anchorColumn != g.active) {
			m.keep = g.gridKeepRule(m, a.gridUsingSAS())
		}
		g.cells.menu = m
	}
	ui.ContextMenuAt(c, grid.LabelFor(m.focus), &m.open, m.at, func(menu *ui.MenuItems) {
		width := min(float32(340), max(128, c.Bounds().Width-16))
		menu.WidthRange(min(width, 236), width)
		caption := c.Canvas().FitLine(m.caption(g), a.theme.Metrics.FontSizeM, gfx.WeightMedium, width-40)
		menu.Label(caption)
		switch {
		case m.column == 0:
			a.gridRowMenu(c, menu, g, m.row)
		case m.row < 0:
			a.gridColumnMenu(c, menu, g, m.column)
			if !g.projected(m.column) {
				if menu.Item(i18n.Shared(g.language, "desktop.science.grid.analysis.summary")).Icon(icons.ChartColumn).
					Disabled(g.page.Stale || g.scrollPending()).Clicked() {
					a.performed("science.grid.profile.open", surfaceMenu)
					g.overview.open, g.overview.refocus = true, false
					g.overview.search.SetText("#" + strconv.Itoa(g.page.ColumnOffset+m.column))
					a.showGridProfile(g, m.column-1, busy, send)
					c.Canvas().RequestFrame()
				}
				g.gridValueLabelMenu(menu, m.column)
				a.gridScaleMenu(menu, g, m.column, send)
			}
		default:
			if level, ok := a.gridDrillTarget(g, m.row, m.column); ok {
				if menu.Item(i18n.Shared(g.language, "desktop.science.grid.drill.open")).Icon(icons.ListTree).
					Disabled(busy || g.scrollPending()).Clicked() {
					a.openGridDrill(g, level, send)
				}
			} else if g.drillUnverified(m.row, m.column) {
				menu.Item(i18n.Shared(g.language, "desktop.science.grid.drill.open")).Icon(icons.ListTree).
					Description(i18n.Shared(g.language, "desktop.science.grid.drill.unverified")).Disabled(true)
			}
			a.gridCellMenu(c, menu, g, m, width)
		}
		if g.projected(m.column) {
			menu.Separator()
			if menu.Item(g.referenceLabel(m.column)).Icon(icons.CornerDownRight).Disabled(g.scrollPending()).Clicked() {
				g.goToPinnedField(m.column, send)
			}
			g.gridFreezeMenu(menu, m.column)
			if m.row >= 0 {
				g.gridFreezeRowMenu(menu, m.row)
			}
			return
		}
		if m.column > 0 {
			g.gridHideMenu(menu, m.column)
			g.gridFreezeMenu(menu, m.column)
			g.gridDecimalMenu(menu, m.column)
		}
		if m.row >= 0 {
			g.gridFreezeRowMenu(menu, m.row)
		}
		if m.column > 0 {
			g.gridSortMenu(menu, m.column, send)
		}
	})
}

func (m *gridContext) caption(g *scienceGrid) string {
	if m.column == 0 {
		return i18n.SharedFormat(g.language, "desktop.science.grid.context.row", map[string]string{"n": g.rowTitle(m.row)})
	}
	name := g.titles[m.column]
	if g.projected(m.column) {
		name = "#" + strconv.Itoa(gridFieldNumber(g.page, m.column)) + "  " + name
	}
	if m.row < 0 {
		return name
	}
	value := g.missing
	if raw, present := gridFieldValue(g.page, m.row, m.column); !present {
		value = i18n.Shared(g.language, "desktop.science.grid.cell.unavailable")
	} else if raw != nil {
		value = strconv.Quote(gridText(*raw))
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.context.cell", map[string]string{"column": name, "value": value})
}

func (a *App) gridRowMenu(c ui.C, menu *ui.MenuItems, g *scienceGrid, row int) {
	lang := g.language
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.context.copyRow")).Icon(icons.Copy).Clicked() {
		record := gridSelection{page: g.page, rows: []int{row}, includeRowNames: g.includeRowNames()}
		a.copyGridText(record.tsv())
	}
	if name := g.rowName(row); name != "" && menu.Item(i18n.Shared(lang, "desktop.science.grid.context.copyRowName")).Icon(icons.Tag).Clicked() {
		a.copyMenuText(name)
	}
	if g.selected.Len() > 1 && g.selected.Has(row) {
		a.gridSelectedNamesMenu(menu, g)
	}
	menu.Separator()
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.context.selectRow")).Icon(icons.SquareDashedMousePointer).Clicked() {
		g.selectGridRow(row)
		g.focusLoadedRow(c.Canvas(), row)
	}
	if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.details")).Icon(icons.PanelRight).Disabled(len(g.page.Columns) == 0).Clicked() {
		g.selectGridRow(row)
		g.showDetail()
	}
}

func (a *App) gridColumnMenu(c ui.C, menu *ui.MenuItems, g *scienceGrid, column int) {
	lang := g.language
	name := gridField(g.page, column).Name
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.context.copyColumn")).Icon(icons.Copy).Disabled(name == "").Clicked() {
		a.copyMenuText(name)
	}
	if menu.Item(g.selectColumnLabel()).Icon(icons.Columns2).Disabled(g.Len() == 0).Clicked() {
		g.startCells(g.Len()-1, column, true)
		g.extendCells(0, column)
		g.state.Scroll.ScrollTo(0)
		g.focusLoadedRow(c.Canvas(), 0)
	}
	g.toggleHeaderColumnMenu(c, menu, column)
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.context.fit")).Icon(icons.ArrowLeftRight).Clicked() {
		g.widths[column] = 0
		g.measured = false
	}
	if !g.projected(column) && menu.Item(i18n.Shared(lang, "desktop.scienceGrid.columnFilter")).Icon(icons.ListFilter).Clicked() {
		g.openColumnQuery(column)
	}
}

func (a *App) gridCellMenu(c ui.C, menu *ui.MenuItems, g *scienceGrid, m *gridContext, width float32) {
	lang := g.language
	value, present := gridFieldValue(g.page, m.row, m.column)
	if menu.Item(gridCopyCellLabel(lang, gridField(g.page, m.column).Nested)).Icon(icons.Copy).Disabled(!present).Clicked() {
		if value != nil {
			a.copyMenuText(*value)
		} else {
			a.copyMenuText(g.missing)
		}
	}
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.copySelection")).Icon(icons.SquareDashedMousePointer).Keys(ui.Primary, "c").Disabled(g.selected.Len() == 0).Clicked() {
		a.copyScienceSelection(g)
	}
	a.gridCopyNamesMenu(menu, g)
	modifiers, key := gridNextOccurrenceChord()
	if menu.Item(i18n.Shared(lang, "desktop.command.addNextOccurrence")).Icon(icons.ListPlus).Keys(modifiers, key).Disabled(!g.hasNextEqualRow()).Clicked() {
		g.selectNextOccurrence()
	}
	undoModifiers, undoKey := gridUnselectOccurrenceChord()
	if menu.Item(i18n.Shared(lang, "desktop.command.unselectOccurrence")).Icon(icons.Undo2).Keys(undoModifiers, undoKey).Disabled(!g.canUnselectOccurrence()).Clicked() {
		g.unselectOccurrence()
	}
	allModifiers, allKey := gridSelectAllOccurrencesChord()
	if menu.Item(i18n.Shared(lang, "desktop.command.selectAllOccurrences")).Icon(icons.ListChecks).Keys(allModifiers, allKey).Disabled(!g.hasNextEqualRow()).Clicked() {
		g.selectAllOccurrences()
	}
	if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.details")).Icon(icons.PanelRight).Keys(0, "enter").Clicked() {
		g.startCells(m.row, m.column, false)
		g.showDetail()
	}
	if g.projected(m.column) && !g.canFilterField(m.column) {
		return
	}
	menu.Separator()
	if m.keep != nil {
		a.gridKeepMenu(c, menu, g, m, width)
		menu.Separator()
	}
	rule, issue := g.gridValueRuleFor(m.row, m.column, a.gridUsingSAS())
	if issue == "" {
		if _, ok := gridIntersectFilters(gridSavedFilters(g.request), rule); !ok {
			issue = i18n.Shared(lang, "desktop.science.grid.context.combine")
		}
	}
	if issue != "" {
		menu.Label(issue)
	} else if len(g.request.Filters) > 0 || g.request.Query != "" {
		menu.Label(i18n.Shared(lang, "desktop.science.grid.context.and"))
	}
	only, exclude := i18n.Shared(lang, "desktop.science.grid.context.only"), i18n.Shared(lang, "desktop.science.grid.context.exclude")
	if rule.Op == "missing" {
		only, exclude = i18n.Shared(lang, "desktop.science.grid.context.missing"), i18n.Shared(lang, "desktop.science.grid.context.present")
	}
	keep := menu.Item(only).Icon(icons.ListFilter).Disabled(issue != "").Clicked()
	drop := menu.Item(exclude).Icon(icons.EyeOff).Disabled(issue != "").Clicked()
	if keep || drop {
		if drop {
			switch rule.Op {
			case "missing":
				rule.Op = "present"
			case "in":
				rule.Op = "not_in"
			default:
				rule.Op = "ne"
			}
		}
		g.openGridIntersection(rule)
	}
}
