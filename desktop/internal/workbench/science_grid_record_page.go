package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Below this width the inspector replaces the table. No scroll viewport
// remains to prefetch the next record, so the step buttons can read it.
const gridDetailSplitWidth = 580

// The catalog token routes this one page to the originating inspector.
// Closing it or moving locally invalidates detail.step while the reply is
// in flight. Only coordinates and the field search survive acceptance.
type gridRecordPage struct {
	client                *datasession.Client
	from, target          int
	continuous, extend    bool
	column, outsideNumber int
	search                string
}

func (g *scienceGrid) canPageRecord(delta int) bool {
	if g.continuous && (g.viewport <= 0 || g.viewport >= gridDetailSplitWidth || g.find.open) {
		return false
	}
	if !g.inspecting || g.stale || g.page == nil || g.page.Stale || g.scrollPending() ||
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
		} else if req, ok := g.recordPageRequest(delta, &a.project.science); ok {
			send(req)
		}
	}
}

func (g *scienceGrid) recordPageRequest(delta int, owner *scienceState) (datasession.Request, bool) {
	if owner == nil || owner.client == nil || !g.canPageRecord(delta) {
		return datasession.Request{}, false
	}
	req := g.pagingRequest()
	// SAS uses independent queries. As with the scroll viewport, never
	// splice two SAS result sets together.
	extend := g.continuous && owner.active() == &integrations.R
	if extend && req.PreviewID == "" && len(req.ColumnGuards) == 0 {
		if _, rejected := g.refreshColumns(); len(rejected) > 0 {
			g.detail.pageFailed = true
			return datasession.Request{}, false
		}
	}
	row := g.currentRow()
	target := g.page.Offset + row + delta
	req.Offset = target
	if delta < 0 {
		if extend {
			// After a jump the prefix may be shorter than a full block.
			req.Limit = min(req.Limit, g.page.Offset)
		}
		req.Offset = max(0, g.page.Offset-req.Limit)
	}
	req.StableOnly, req.Silent = true, true
	req.CatalogToken = nextCatalogToken.Add(1)
	step := &gridRecordPage{client: owner.client, from: row, target: target, continuous: g.continuous, extend: extend}
	g.catalog.token, g.catalog.step = req.CatalogToken, step
	g.detail.step, g.detail.pageFailed = step, false
	return req, true
}

func (g *scienceGrid) recordPageCurrent(step *gridRecordPage) bool {
	return g.detail.step == step && g.inspecting && step.continuous == g.continuous && !g.stale && g.page != nil && !g.page.Stale &&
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
	query := g.request
	if step.extend && step.target < old.Offset {
		query.Limit = min(query.Limit, old.Offset)
	}
	if req.Op != "table" || !sameGridQuery(query, req) || !read.valid(next) || next.Stale ||
		len(next.RejectedColumns) != 0 || step.target < next.Offset || step.target >= next.Offset+len(next.Rows) ||
		next.Offset < old.Offset && next.Offset+len(next.Rows) > old.Offset && !sameGridOverlap(old, next) {
		g.detail.pageFailed = true
		tab.markStale()
		return
	}
	var previews [][]string
	if step.extend {
		start, end, ok := recordWindow(old, next, g.request.Limit)
		if !ok {
			g.detail.pageFailed = true
			tab.markStale()
			return
		}
		next, previews = g.mergeScrollRows(next, start, end)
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
	if step.extend {
		g.detail = gridDetail{}
		tab.acceptScrollWindow(next, previews)
		g.inspecting = true
		g.acceptRecordPage(step)
		return
	}
	g.catalog.step, g.catalog.arrival = step, next
	req.CatalogToken = 0
	req.StableOnly, req.Silent = g.request.StableOnly, g.request.Silent
	tab.receivePage(next, req)
}

// Keep adjacent records available for a local step back. Respect the
// same 1,500-row ceiling as the scrolling table. A repeated source row
// across the boundary is not a second result in a sorted or filtered R table.
func recordWindow(old, next *datasession.Table, limit int) (int, int, bool) {
	seen := make(map[int]struct{}, len(old.SourceRows)+len(next.SourceRows))
	for _, page := range [...]*datasession.Table{old, next} {
		for _, source := range page.SourceRows {
			if _, exists := seen[source]; exists || source < 1 || old.SourceTotal != nil && source > *old.SourceTotal {
				return 0, 0, false
			}
			seen[source] = struct{}{}
		}
	}
	capacity := min(1500, max(len(old.Rows), 3*min(500, limit)))
	if next.Offset == old.Offset+len(old.Rows) {
		end := next.Offset + len(next.Rows)
		return max(old.Offset, end-capacity), end, capacity > len(next.Rows)
	}
	if next.Offset+len(next.Rows) == old.Offset {
		return next.Offset, min(old.Offset+len(old.Rows), next.Offset+capacity), capacity > len(next.Rows)
	}
	return 0, 0, false
}

func (g *scienceGrid) acceptRecordPage(step *gridRecordPage) {
	row := step.target - g.page.Offset
	g.startCells(row, step.column, true)
	g.state.Scroll.ScrollTo(float32(max(0, g.tableSlot(row))) * g.rowHeight())
	g.detail.originRow, g.detail.originColumn = row, step.column
	g.detail.search.SetText(step.search)
	g.detail.outside, g.detail.outsideNumber = step.outsideNumber > 0, step.outsideNumber
}
