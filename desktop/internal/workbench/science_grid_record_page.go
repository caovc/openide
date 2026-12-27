package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// The catalog token routes this one page to the originating inspector.
// Closing it or moving locally invalidates detail.step while the reply is
// in flight. Only coordinates and the field search survive acceptance.
type gridRecordPage struct {
	client                *datasession.Client
	from, target          int
	column, outsideNumber int
	search                string
}

func (g *scienceGrid) canPageRecord(delta int) bool {
	if !g.inspecting || g.continuous || g.stale || g.page == nil || g.page.Stale || g.scrollPending() ||
		g.catalog.token != 0 || g.request.Limit < 1 || g.Len() == 0 || g.detail.search.GetEditor().CompositionActive() {
		return false
	}
	row := g.currentRow()
	return delta == -1 && row == 0 && g.page.Offset > 0 ||
		delta == 1 && row == g.Len()-1 && g.page.Offset+g.Len() < g.page.Total
}

func (a *App) recordStepButton(c ui.C, g *scienceGrid, delta int, busy bool, send func(datasession.Request)) {
	row := g.currentRow()
	local := row >= 0 && row+delta >= 0 && row+delta < g.Len()
	load := !local && g.canPageRecord(delta)
	label, icon := i18n.Shared(g.language, "desktop.science.grid.record.previous"), icons.ChevronUp
	if delta == 1 {
		label, icon = i18n.Shared(g.language, "desktop.science.grid.record.next"), icons.ChevronDown
		if load {
			label = i18n.Shared(g.language, "desktop.science.grid.record.loadNext")
		}
	} else if load {
		label = i18n.Shared(g.language, "desktop.science.grid.record.loadPrevious")
	}
	disabled := !local && (!load || busy || send == nil || !a.gridProfileCanRead())
	if _, clicked := a.toolIconButton(c, label, icon, false, disabled); clicked {
		if local {
			g.stepRecord(delta)
		} else if req, ok := g.recordPageRequest(delta, a.project.science.client); ok {
			send(req)
		}
	}
}

func (g *scienceGrid) recordPageRequest(delta int, client *datasession.Client) (datasession.Request, bool) {
	if client == nil || !g.canPageRecord(delta) {
		return datasession.Request{}, false
	}
	req := g.pagingRequest()
	row := g.currentRow()
	target := g.page.Offset + row + delta
	req.Offset = target
	if delta < 0 {
		req.Offset = max(0, g.page.Offset-req.Limit)
	}
	req.StableOnly, req.Silent = true, true
	req.CatalogToken = nextCatalogToken.Add(1)
	step := &gridRecordPage{client: client, from: row, target: target}
	g.catalog.token, g.catalog.step = req.CatalogToken, step
	g.detail.step, g.detail.pageFailed = step, false
	return req, true
}

func (g *scienceGrid) recordPageCurrent(step *gridRecordPage) bool {
	return g.detail.step == step && g.inspecting && !g.continuous && !g.stale && g.page != nil && !g.page.Stale &&
		g.currentRow() == step.from && g.active > 0 && g.active <= gridFieldCount(g.page)
}

func (tab *scienceTableTab) receiveRecordPage(step *gridRecordPage, req datasession.Request, r datasession.Response) {
	g, old, next := &tab.grid, tab.page, r.Table
	if !g.recordPageCurrent(step) {
		return
	}
	g.detail.step = nil
	if !r.OK || r.Interrupted || r.Error != "" {
		g.detail.pageFailed = true
		return
	}
	// Jumping to a row can leave a partial page before it. Compare every
	// overlapping record and land on the immediate predecessor, which in
	// this case is not the last record of the returned window.
	read := gridScrollRead{page: old, offset: req.Offset, limit: min(req.Limit, old.Total-req.Offset)}
	if req.Op != "table" || !sameGridQuery(g.request, req) || !read.valid(next) || next.Stale ||
		len(next.RejectedColumns) != 0 || step.target < next.Offset || step.target >= next.Offset+len(next.Rows) ||
		next.Offset < old.Offset && next.Offset+len(next.Rows) > old.Offset && !sameGridOverlap(old, next) {
		g.detail.pageFailed = true
		tab.markStale()
		return
	}
	step.column = g.active
	if g.projected(g.active) {
		step.column = gridProjectedSlot(next, gridColumnPin{absolute: gridFieldNumber(old, g.active), field: gridField(old, g.active)})
		if step.column == 0 {
			g.detail.pageFailed = true
			return
		}
	}
	step.search = g.detail.search.Text()
	if g.detail.outside {
		step.outsideNumber = g.detail.outsideNumber
	}
	g.catalog.step, g.catalog.arrival = step, next
	req.CatalogToken = 0
	req.StableOnly, req.Silent = g.request.StableOnly, g.request.Silent
	tab.receivePage(next, req)
}

func (g *scienceGrid) acceptRecordPage(step *gridRecordPage) {
	row := step.target - g.page.Offset
	g.startCells(row, step.column, true)
	g.state.Scroll.ScrollTo(float32(max(0, g.tableSlot(row))) * g.rowHeight())
	g.detail.originRow, g.detail.originColumn = row, step.column
	g.detail.search.SetText(step.search)
	g.detail.outside, g.detail.outsideNumber = step.outsideNumber > 0, step.outsideNumber
}
