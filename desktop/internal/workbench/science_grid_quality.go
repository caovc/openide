package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// gridQuality is one pass over the accepted page. It does not read another
// column window, estimate unread rows, or replace the grid's filters.
type gridQuality struct {
	page    *datasession.Table
	list    ui.ListState
	columns []gridQualityColumn
	rows    int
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
	name, ordinal, share, label         string
	constantValue                       string
	defined                             bool
	constant                            gridConstant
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

// A nil cell is missing for every scalar column. That includes a haven
// user-missing value the provider already reported as missing. An R double
// keeps NaN visible as the text "NaN"; that token is missing, while the
// same text in a character, factor, or native SAS number is not. A native
// SAS character column has a positive length: an empty value or one made
// only of ordinary spaces is missing. A tab or a non-breaking space is not,
// and neither is a character "NA" or a space in an R column.
func gridQualityMissing(col datasession.Column, value *string) bool {
	if value == nil {
		return true
	}
	if gridRDouble(col) && *value == "NaN" {
		return true
	}
	return col.Length > 0 && gridKindOf(col) == gridTextual && strings.Trim(*value, " ") == ""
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
			for r, row := range page.Rows {
				if i >= len(row) {
					item.defined, item.missing, item.rows, item.first = false, 0, 0, -1
					distinct = 0
					break
				}
				if gridQualityMissing(col, row[i]) {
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
				item.constantValue = gridText(only)
			case distinct == 1:
				item.constant = gridConstantNonMissing
				item.constantValue = gridText(only)
			}
		}
		item.label = item.ordinal + "  " + item.name
		if item.share != "" {
			item.label += "  " + item.share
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

// jumpQualityMissing selects the first missing cell in a loaded column.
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
	g.overview.open = false
	g.overview.quality = nil
	g.overview.profile = nil
	if g.viewport < 580 {
		g.inspecting = false
	}
	g.startCells(row, column, true)
	h := g.rowHeight()
	top := float32(row) * h
	scroll := &g.state.Scroll
	if scroll.Viewport <= 0 || top < scroll.Offset || top+h > scroll.Offset+scroll.Viewport {
		scroll.ScrollTo(max(0, top-max(0, scroll.Viewport-h)/2))
	}
	return true
}

func (a *App) scienceGridQuality(c ui.C, g *scienceGrid, height float32) {
	o, lang := &g.overview, g.language
	q := o.quality
	if !q.current(g) {
		o.quality = nil
		return
	}
	ui.Column(c.Part("quality")).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
			_, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.quality, o.refocus = nil, true
				return
			}
			ui.Text(c, i18n.Shared(lang, "desktop.science.grid.quality.title")).Bold().MinWidth(0).Shrink(1).Ellipsis()
			ui.Button(c.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.quality.help"))
		})
		ui.Divider(c)
		if len(g.suppressedConstants) > 0 {
			show := ui.Button(c.Part("constants"), i18n.Shared(lang, "desktop.science.grid.quality.showConstants")).Small().FillWidth().Icon(icons.Undo2).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.quality.constantHideTip"))
			if show.Clicked() {
				g.showLoadedConstants()
			}
		} else if qualityHasLoadedConstant(q) {
			hide := ui.Button(c.Part("constants"), i18n.Shared(lang, "desktop.science.grid.quality.hideConstants")).Small().FillWidth().Icon(icons.EyeOff).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.quality.constantHideTip"))
			if hide.Clicked() {
				g.hideLoadedConstants()
			}
		}
		if q.rows == 0 {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.quality.empty"), 3).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		}
		visible := min(len(q.columns), 8)
		if height > 200 {
			visible = min(visible, max(1, int((height-160)/28)))
		}
		q.list.Label = func(i int) string { return q.columns[i].label }
		jump := func(index int) {
			if g.jumpQualityMissing(index) {
				c.Canvas().RequestFocusOnce(g.state.Rows().At(g.currentRow()))
			}
		}
		ui.List(c.Part("rates"), &q.list, len(q.columns), func(row ui.ListRow) {
			item := q.columns[row.Index]
			box := row.Element.FillWidth().Height(28).Items(ui.Center).PadX(6).Gap(7).Radius(a.theme.Metrics.RadiusItem()).Tooltip(item.label)
			if row.Selected() {
				box = box.Background(a.colors.Selection)
			} else {
				box = box.Hover(ui.Look{}.Background(a.colors.Hover))
			}
			box.Children(func() {
				col := g.page.Columns[item.index]
				icon, color := a.scienceColumnIcon(col)
				ui.Icon(row.C, icon).Size(16, 16).Shrink(0).Color(color)
				ui.Text(row.C, item.ordinal).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(0)
				ui.Text(row.C, item.name).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
				if status := qualityConstantLabel(lang, item); status != "" {
					ui.Text(row.C, status).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Shrink(1).MinWidth(0).Ellipsis()
				}
				if !item.defined {
					if q.rows > 0 {
						ui.Text(row.C, i18n.Shared(lang, "desktop.science.grid.quality.unavailable")).Color(a.colors.Subtle).Shrink(1).MinWidth(0).Ellipsis()
					}
					return
				}
				button := ui.Button(row.C.Part("count"), item.share).Small().Ghost().Disabled(item.missing == 0)
				if item.missing > 0 {
					if tip := i18n.SharedFormat(lang, "desktop.science.grid.quality.jump", map[string]string{"column": item.name}); tip != "" {
						button = button.Tooltip(tip)
					}
				}
				if button.Clicked() {
					jump(item.index)
				}
			})
		}).Label(i18n.Shared(lang, "desktop.science.grid.quality.title")).FillWidth().Height(float32(28 * visible)).Shrink(0).Scrollbars()
		if row, ok := q.list.Submitted(); ok && row >= 0 && row < len(q.columns) {
			jump(q.columns[row].index)
		}
	})
}
