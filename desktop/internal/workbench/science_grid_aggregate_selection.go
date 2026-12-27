package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Repaints consult only the selected bin. Check row membership again on
// submission so a delayed event cannot operate on a replacement selection.
func (g *scienceGrid) canSelectAggregateBar(d *gridAggregateChart, index int) bool {
	s := &g.aggregate
	if d == nil || d != s.chart || !s.open || s.pane != gridSelectionBars ||
		index < 0 || index >= len(d.bins) || g.page == nil || g.page != s.page || g.stale || g.page.Stale ||
		g.scrollPending() || g.cells.dragging || g.slice.on || g.transpose.on || g.listDrill.on ||
		s.column < 1 || s.column > gridFieldCount(g.page) || g.projected(s.column) && !g.columnShown(s.column) {
		return false
	}
	bin := d.bins[index]
	return bin.count > 0 && bin.count <= len(s.rows) && !bin.truncated && bin.others == 0
}

func (g *scienceGrid) selectAggregateBar(d *gridAggregateChart, index int) bool {
	if !g.canSelectAggregateBar(d, index) {
		return false
	}
	s := &g.aggregate
	first, last := g.cellColumns()
	if !s.matches(g, first, last) || !g.columnSelected(s.column) {
		return false
	}
	selection := gridProfileSelection{first: index, end: index + 1, count: d.bins[index].count}
	rows := g.matchProfileRows(s.column, s.sas, s.rows, s.barsMode, d.bins, selection)
	if len(rows) == 0 {
		return false
	}
	g.commitLoadedColumn(rows[0], s.column, rows)
	s.open = false
	return true
}

func (a *App) gridAggregateBarAction(c ui.C, g *scienceGrid, d *gridAggregateChart) {
	index := d.list.Selected()
	if index < 0 || index >= len(d.bins) {
		return
	}
	lang := g.language
	bin := d.bins[index]
	count := strconv.Itoa(bin.count)
	title := i18n.SharedFormat(lang, "desktop.science.grid.aggregate.selectBin", map[string]string{"count": count})
	hint := i18n.Shared(lang, "desktop.science.grid.aggregate.selectHint")
	if bin.others != 0 || bin.truncated {
		hint = i18n.Shared(lang, "desktop.science.grid.aggregate.grouped")
	}
	enabled := g.canSelectAggregateBar(d, index)
	button := ui.Button(c, title).Small().FillWidth().Shrink(0).Tooltip(hint).Disabled(!enabled)
	if c.Bounds().Width < 255 {
		button.Children(func() {
			short := i18n.SharedFormat(lang, "desktop.science.grid.profile.selectShort", map[string]string{"count": count})
			if c.Bounds().Width >= 190 {
				ui.Icon(c, icons.ListChecks).Size(14, 14).Shrink(0)
			}
			ui.Text(c, short).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
	} else {
		button.Icon(icons.ListChecks)
	}
	row, submit := d.list.Submitted()
	if enabled && (button.Clicked() || submit && row == index) && g.selectAggregateBar(d, index) {
		g.focusLoadedRow(c.Canvas(), g.currentRow())
		c.Canvas().RequestFrame()
	}
}
