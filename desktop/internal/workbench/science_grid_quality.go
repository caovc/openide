package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// gridQuality is one pass over the accepted page. It does not read another
// column window, estimate unread rows, or replace the grid's filters.
type gridQuality struct {
	page      *datasession.Table
	list      ui.ListState
	columns   []gridQualityColumn
	rows      int
	stack     bool
	selectAll bool
}

// A loaded-page constant uses the same missing rule as the quality counts.
// Missing values are not a constant. One non-missing value with any missing
// cell is not an entire-column constant. This pass does not read another
// page or change the table.
type gridConstant uint8

const (
	gridConstantNone gridConstant = iota
	gridConstantSame
	gridConstantNonMissing
	gridConstantAllMissing
)

type gridQualityColumn struct {
	index, number, missing, rows, first int
	name, ordinal, share, label, status string
	constantValue                       string
	defined                             bool
	constant                            gridConstant
	rule                                gridMissingRule
}

func (q *gridQuality) current(g *scienceGrid) bool {
	return q != nil && g != nil && g.page != nil && q.page == g.page && !g.stale && !g.page.Stale
}

func (o *gridOverview) showQuality(g *scienceGrid) {
	if g == nil || g.page == nil || len(g.page.Columns) == 0 || g.stale || g.page.Stale {
		return
	}
	o.profile = nil
	o.duplicateOpen = false
	o.duplicateScan = nil
	o.quality = gridQualityOf(g)
}

func gridQualityShare(missing, rows int) string {
	if rows <= 0 {
		return ""
	}
	return strconv.Itoa(missing) + "/" + strconv.Itoa(rows)
}

func qualityHasLoadedConstant(q *gridQuality) bool {
	if q == nil {
		return false
	}
	for _, col := range q.columns {
		if col.constant == gridConstantSame || col.constant == gridConstantNonMissing {
			return true
		}
	}
	return false
}

// hideLoadedConstants takes entire-column and non-missing constants off the
// current view. An all-missing column stays. This reads only the quality
// pass for the accepted page, so it does not scan another window or send a
// table request.
func (g *scienceGrid) hideLoadedConstants() bool {
	q := g.overview.quality
	if !q.current(g) {
		return false
	}
	hide := make([]int, 0, len(q.columns))
	for _, col := range q.columns {
		if col.constant != gridConstantSame && col.constant != gridConstantNonMissing {
			continue
		}
		hide = append(hide, g.page.ColumnOffset+col.index+1)
	}
	if len(hide) == 0 {
		return false
	}
	slices.Sort(hide)
	if slices.Equal(g.suppressedConstants, hide) {
		return false
	}
	g.suppressedConstants = hide
	return true
}

func (g *scienceGrid) showLoadedConstants() {
	g.suppressedConstants = nil
}

func qualityConstantLabel(lang i18n.Language, item gridQualityColumn) string {
	switch item.constant {
	case gridConstantSame:
		return i18n.SharedFormat(lang, "desktop.science.grid.quality.constantSame", map[string]string{"value": item.constantValue})
	case gridConstantNonMissing:
		return i18n.SharedFormat(lang, "desktop.science.grid.quality.constantValues", map[string]string{"value": item.constantValue})
	case gridConstantAllMissing:
		return i18n.Shared(lang, "desktop.science.grid.quality.constantMissing")
	default:
		return ""
	}
}

func gridQualityOf(g *scienceGrid) *gridQuality {
	page := g.page
	q := &gridQuality{page: page, rows: len(page.Rows), columns: make([]gridQualityColumn, len(page.Columns))}
	for i, col := range page.Columns {
		number := page.ColumnOffset + i + 1
		item := gridQualityColumn{
			index: i, number: number, first: -1,
			name: g.overviewTitle(col, number), ordinal: "#" + strconv.Itoa(number),
		}
		only := ""
		distinct := 0
		if q.rows > 0 && !col.Nested {
			item.defined = true
			item.rows = q.rows
			item.rule = gridMissingFor(col, g.overview.sas)
			for r, row := range page.Rows {
				if i >= len(row) {
					item.defined, item.missing, item.rows, item.first = false, 0, 0, -1
					distinct = 0
					break
				}
				if item.rule.matches(row[i]) {
					item.missing++
					if item.first < 0 {
						item.first = r
					}
					continue
				}
				text := *row[i]
				if distinct == 0 {
					only = text
					distinct = 1
				} else if text != only {
					distinct = 2
				}
			}
		}
		if item.defined {
			item.share = gridQualityShare(item.missing, item.rows)
			switch {
			case item.missing == item.rows:
				item.constant = gridConstantAllMissing
			case distinct == 1 && item.missing == 0:
				item.constant = gridConstantSame
				item.constantValue = gridMarkedText(only, g.missing)
			case distinct == 1:
				item.constant = gridConstantNonMissing
				item.constantValue = gridMarkedText(only, g.missing)
			}
		}
		item.label = item.ordinal + "  " + item.name
		switch {
		case item.defined:
			item.status = qualityConstantLabel(g.language, item)
			item.label += "  ·  " + i18n.Shared(g.language, "desktop.science.grid.profile.missing") + " " +
				item.share + " (" + gridProfilePercent(item.missing, item.rows) + ")"
		case q.rows > 0 && col.Nested:
			item.status = i18n.Shared(g.language, "desktop.science.grid.profile.nested")
		case q.rows > 0:
			item.status = i18n.Shared(g.language, "desktop.science.grid.quality.unavailable")
		}
		if item.status != "" {
			item.label += "  ·  " + item.status
			if len(item.name)+len(item.status)+len(item.share) > 40 {
				q.stack = true
			}
		}
		q.columns[i] = item
	}
	slices.SortStableFunc(q.columns, compareQuality)
	return q
}

// Highest missing rate first. Columns with no denominator stay in column
// order after the rated ones. The cross-product avoids a floating quotient.
func compareQuality(a, b gridQualityColumn) int {
	if a.defined != b.defined {
		if a.defined {
			return -1
		}
		return 1
	}
	if a.defined {
		left := int64(a.missing) * int64(b.rows)
		right := int64(b.missing) * int64(a.rows)
		if left != right {
			if left > right {
				return -1
			}
			return 1
		}
	}
	return a.index - b.index
}

// Keep the first missing cell as the cursor in both selection modes.
// The column window, filters, and sort stay where they are.
func (g *scienceGrid) jumpQualityMissing(index int) bool {
	q := g.overview.quality
	if !q.current(g) {
		return false
	}
	var item gridQualityColumn
	found := false
	for _, col := range q.columns {
		if col.index == index {
			item, found = col, true
			break
		}
	}
	if !found || !item.defined || item.missing <= 0 || item.first < 0 || item.first >= g.Len() {
		return false
	}
	row, column := item.first, index+1
	var selected []int
	if q.selectAll && item.missing > 1 {
		// A single explicit command scans one loaded field. Do not keep
		// row lists for every column in the quality panel.
		selected = make([]int, 0, item.missing)
		for i, values := range q.page.Rows {
			if index >= len(values) {
				return false
			}
			if item.rule.matches(values[index]) {
				selected = append(selected, i)
			}
		}
		if len(selected) != item.missing || selected[0] != row {
			return false
		}
	}
	g.commitOverviewSelection(row, column, selected)
	return true
}

// Both local summaries validate their row positions before closing the
// panel. The first match owns focus, even when it is a frozen record.
func (g *scienceGrid) commitOverviewSelection(row, column int, selected []int) {
	g.overview.open = false
	g.overview.quality = nil
	g.overview.profile = nil
	g.commitLoadedColumn(row, column, selected)
}

// Both overview and selection charts can reduce an existing selection to
// one field. A live projected pin already has a visible slot of its own.
func (g *scienceGrid) commitLoadedColumn(row, column int, selected []int) {
	if g.viewport < 580 {
		g.inspecting = false
	}
	if g.projected(column) {
		g.find = gridFind{}
		g.startCells(row, column, true)
	} else {
		g.selectOverviewCell(row, column)
	}
	if len(selected) > 0 {
		for _, match := range selected {
			g.selected.Add(match)
		}
		g.syncGridSelection()
	}
	g.revealLoadedRow(row)
}

func (a *App) scienceGridQuality(c ui.C, g *scienceGrid, height float32) {
	o, lang := &g.overview, g.language
	q := o.quality
	if !q.current(g) {
		o.quality = nil
		return
	}
	narrow := c.Bounds().Width < 310
	stacked := narrow || q.stack
	separateCount := c.Bounds().Width < 250
	compact := c.Bounds().Width < 190
	// Every rated column uses the same denominator, sorted by descending rate.
	canSelectAll := len(q.columns) != 0 && q.columns[0].missing > 1
	ui.Column(c.Part("quality")).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
			_, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.quality, o.refocus = nil, true
				return
			}
			title := i18n.Shared(lang, "desktop.science.grid.quality.title")
			if compact {
				title = i18n.Shared(lang, "desktop.science.grid.quality.shortTitle")
			}
			ui.Text(c, title).Bold().Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if !narrow {
				ui.Text(c, i18n.Shared(lang, "desktop.science.grid.profileScope.loaded")+" · "+strconv.Itoa(q.rows)).
					FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).Shrink(0)
			}
			help := i18n.Shared(lang, "desktop.science.grid.quality.help")
			if canSelectAll {
				help = i18n.Shared(lang, "desktop.science.grid.quality.selectAllHint") + "\n" + help
			}
			ui.Button(c.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(help)
		})
		ui.Divider(c)
		show := len(g.suppressedConstants) > 0
		if show || qualityHasLoadedConstant(q) {
			label := i18n.Shared(lang, "desktop.science.grid.quality.hideConstants")
			short := i18n.Shared(lang, "desktop.science.grid.quality.hideShort")
			icon := icons.EyeOff
			if show {
				label = i18n.Shared(lang, "desktop.science.grid.quality.showConstants")
				short = i18n.Shared(lang, "desktop.science.grid.quality.showShort")
				icon = icons.Undo2
			}
			button := ui.Button(c.Part("constants"), label).Small().FillWidth().
				Tooltip(i18n.Shared(lang, "desktop.science.grid.quality.constantHideTip"))
			if separateCount {
				// Retain the full accessible label while fitting the visible caption.
				button.Children(func() {
					if !compact {
						ui.Icon(c, icon).Size(14, 14).Shrink(0)
					}
					ui.Text(c, short).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				})
			} else {
				button.Icon(icon)
			}
			if button.Clicked() {
				if show {
					g.showLoadedConstants()
				} else {
					g.hideLoadedConstants()
				}
			}
		}
		if q.rows == 0 {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.quality.empty"), 3).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		}
		rowHeight := 28
		if separateCount {
			rowHeight = 68
		} else if stacked {
			rowHeight = 50
		}
		reserved := 160
		if canSelectAll {
			ui.Checkbox(c.Part("all-missing"), &q.selectAll, i18n.Shared(lang, "desktop.science.grid.quality.selectAll")).FillWidth()
			reserved += 30
		}
		visible := min(len(q.columns), 8, max(1, (int(height)-reserved)/rowHeight))
		q.list.Label = func(i int) string { return q.columns[i].label }
		jump := func(index int) {
			if g.jumpQualityMissing(index) {
				g.focusLoadedRow(c.Canvas(), g.currentRow())
			}
		}
		ui.List(c.Part("rates"), &q.list, len(q.columns), func(row ui.ListRow) {
			item := q.columns[row.Index]
			box := row.Element.FillWidth().Height(float32(rowHeight)).Items(ui.Center).PadX(6).Gap(7).Radius(a.theme.Metrics.RadiusItem())
			if stacked {
				box = box.Column().Gap(0)
			}
			if row.Selected() {
				box = box.Background(a.colors.Selection)
			} else {
				box = box.Hover(ui.Look{}.Background(a.colors.Hover))
			}
			heading := func() {
				col := g.page.Columns[item.index]
				icon, color := a.scienceColumnIcon(col)
				ui.Icon(row.C, icon).Size(16, 16).Shrink(0).Color(color)
				ui.Text(row.C, item.ordinal).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
				ui.Text(row.C, item.name).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			}
			statusLine := func() {
				if item.status != "" || stacked && item.defined {
					status := item.status
					if status == "" {
						status = i18n.Shared(lang, "desktop.science.grid.profile.missing")
					}
					text := ui.Text(row.C, status).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
					if stacked {
						text.Grow(1)
					}
				}
			}
			count := func() {
				if !item.defined {
					return
				}
				if separateCount {
					ui.Progress(row.C, float32(item.missing)/float32(item.rows)).Height(4).Grow(1).Basis(0).MinWidth(0)
				}
				button := ui.Button(row.C.Part("count"), item.share).Small().Ghost().Shrink(0).Disabled(item.missing == 0)
				if q.selectAll && item.missing > 0 {
					button = button.Tooltip(i18n.SharedFormat(lang, "desktop.science.grid.quality.selectColumn", map[string]string{
						"column": item.ordinal + " " + item.name, "count": strconv.Itoa(item.missing),
					}))
				} else if item.missing > 0 {
					if tip := i18n.SharedFormat(lang, "desktop.science.grid.quality.jump", map[string]string{"column": item.name}); tip != "" {
						button = button.Tooltip(tip)
					}
				}
				if button.Clicked() {
					jump(item.index)
				}
			}
			box.Children(func() {
				if stacked {
					ui.Row(row.C).FillWidth().Items(ui.Center).Gap(5).Height(22).Children(heading)
					if separateCount {
						ui.Row(row.C).FillWidth().Items(ui.Center).Height(18).Children(statusLine)
						ui.Row(row.C).FillWidth().Items(ui.Center).Gap(5).Height(28).Children(count)
						return
					}
					ui.Row(row.C).FillWidth().Items(ui.Center).Gap(5).Height(28).Children(func() {
						statusLine()
						count()
					})
					return
				}
				heading()
				statusLine()
				count()
			})
		}).Label(i18n.Shared(lang, "desktop.science.grid.quality.title")).FillWidth().Height(float32(rowHeight * visible)).Shrink(0).Scrollbars()
		if row, ok := q.list.Submitted(); ok && row >= 0 && row < len(q.columns) {
			jump(q.columns[row].index)
		}
	})
}
