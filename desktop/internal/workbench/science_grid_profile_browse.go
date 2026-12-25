package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) gridProfileField(c ui.C, g *scienceGrid, p *gridProfileView) {
	icon, color := a.scienceColumnIcon(p.field)
	ui.Icon(c, icon).Size(15, 15).Color(color).Shrink(0)
	name := strconv.Itoa(p.absolute) + "  " + g.titles[p.local+1]
	ui.Text(c, name).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
}

// Walk the loaded schema by position, including hidden columns. Keep the
// current query, selection and column order intact. A profile read owns
// its outstanding tokens until it finishes or the popover is dismissed.
func (a *App) gridProfileBrowse(c ui.C, g *scienceGrid, p *gridProfileView, busy bool, send func(datasession.Request)) {
	disabled := busy || g.stale || g.page.Stale || g.scrollPending() || p.loadedPage != g.page || p.loadedSAS != g.overview.sas ||
		p.loading || p.wholeLoading || p.matched.token != 0 || p.source.token != 0 || p.columnRange.token != 0 || p.preview >= 0
	_, previous := a.toolIconButton(c.Part("previous"), i18n.Shared(g.language, "desktop.science.grid.profile.previous"), icons.ChevronLeft, false, disabled || p.local <= 0)
	_, next := a.toolIconButton(c.Part("next"), i18n.Shared(g.language, "desktop.science.grid.profile.next"), icons.ChevronRight, false, disabled || p.local+1 >= len(g.page.Columns))
	index := p.local
	switch {
	case previous:
		index--
	case next:
		index++
	default:
		return
	}
	o := &g.overview
	if m := g.cells.menu; m != nil && m.row < 0 && o.search.Text() == "#"+strconv.Itoa(p.absolute) {
		o.search.SetText("#" + strconv.Itoa(g.page.ColumnOffset+index+1))
	}
	a.showGridProfile(g, index, busy, send)
	o.profile.resetScroll = true
	// Keep the invoking arrow focused while it can move another step.
	o.profile.focus = previous && index == 0 || next && index+1 == len(g.page.Columns)
	c.Canvas().RequestFrame()
}
