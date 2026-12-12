package workbench

import (
	"math"
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Only one adjacent read may be in flight. A key identifies one attempt,
// including retries of the same offset. Pages are immutable after acceptance.
type gridScroll struct {
	continuous, selectionDropped bool
	sasWindow                    bool
	scrollError                  string
	scrollKey                    uint64
	pendingRows                  *gridScrollRead
	focusShift                   int
}

type gridScrollRead struct {
	page                    *datasession.Table
	key                     uint64
	offset, limit, capacity int
	replace                 bool
}

func (g *scienceGrid) resetScroll() {
	g.gridScroll = gridScroll{continuous: g.continuous, scrollKey: g.scrollKey}
}

func (g *scienceGrid) setContinuous(enabled bool) {
	g.continuous = enabled
	g.resetScroll()
	g.rowJump = gridJump{}
}

func (g *scienceGrid) scrollTopRow() int {
	return g.page.Offset + min(max(0, int(g.state.Scroll.Offset/g.rowHeight())), max(0, g.Len()-1))
}

func (g *scienceGrid) scrollPending() bool { return g.pendingRows != nil }
func (g *scienceGrid) retryScroll()        { g.scrollError = "" }

func (g *scienceGrid) scrollFailed() {
	g.pendingRows = nil
	g.scrollError = i18n.Shared(g.language, "desktop.science.grid.scroll.failed")
}

func (g *scienceGrid) scrollBlocked() bool {
	return g.find.open || g.gridInteractionBlocked()
}

func (g *scienceGrid) gridInteractionBlocked() bool {
	if g.aggregate.open || g.compare.open || g.catalog.token != 0 {
		return true
	}
	return g.open || g.actionsOpen || g.overview.open || g.rowJump.open || g.columnJump.open ||
		g.cells.menu != nil || g.cells.dragging || g.state.Scroll.Dragging() || g.resize.column != 0
}

func (g *scienceGrid) scrollMatches(req datasession.Request) bool {
	r := g.pendingRows
	return r != nil && g.continuous && !g.stale && req.ScrollRows && req.ScrollKey == r.key &&
		g.page == r.page && req.Name == r.page.Name && req.PreviewID == r.page.PreviewID &&
		req.ColumnOffset == r.page.ColumnOffset && req.Offset == r.offset && req.Limit == r.limit
}

// DrawOver observes the final viewport, including fractional wheel offsets.
// Keep the total row count out of all allocations and pixel calculations.
func (g *scienceGrid) nextScrollRows() (datasession.Request, bool) {
	var req datasession.Request
	if !g.continuous || g.stale || g.page == nil || g.Len() == 0 || g.pendingRows != nil ||
		g.scrollError != "" || g.state.Scroll.Viewport <= 0 || g.scrollBlocked() {
		return req, false
	}
	n, start := g.Len(), g.page.Offset
	step := max(1, min(g.request.Limit, 500, 25000/max(1, len(g.page.Columns))))
	visible := int(math.Ceil(float64(g.state.Scroll.Viewport/g.rowHeight()))) + 1
	first := g.scrollTopRow() - start
	below := max(0, n-first-visible)
	margin := max(1, min(step/3, visible*2, 40))
	// A short configured page may be smaller than the viewport. Leave
	// enough room for both margins to avoid alternating reads at rest.
	capacity := min(1500, max(step*3, visible+step+margin*2+1))
	if g.sasWindow {
		capacity = min(capacity, 500)
		margin = min(margin, max(0, (capacity-visible)/2-1))
	}
	up := first <= margin && start > 0
	down := below <= margin && n < g.page.Total-start
	if !up && !down {
		return req, false
	}
	if n >= capacity && first <= margin && below <= margin {
		return req, false
	}
	req = g.request
	if up && (!down || first < below) {
		req.Limit = min(step, start)
		req.Offset = start - req.Limit
	} else {
		req.Offset = start + n
		req.Limit = min(step, g.page.Total-req.Offset)
	}
	if req.PreviewID == "" {
		guards, rejected := g.refreshColumns()
		if len(rejected) > 0 {
			// Never extend a named result by silently dropping a guard,
			// a filter, or a sort key. Explicit refresh can reset the rules.
			g.scrollFailed()
			return datasession.Request{}, false
		}
		req.ColumnGuards = guards
	}
	g.scrollKey++
	req.ScrollRows, req.ScrollKey, req.Silent = true, g.scrollKey, true
	req.AgentCall, req.FlowStep, req.Refresh = "", "", false
	g.pendingRows = &gridScrollRead{page: g.page, key: req.ScrollKey, offset: req.Offset, limit: req.Limit, capacity: capacity}
	return req, true
}

// Queue only on an actual edge transition. Recheck visibility and the
// existing trusted session on the UI thread before touching the transport.
func (a *App) postScienceScroll(p *project, tab *scienceTableTab, req datasession.Request) {
	a.post(func(a *App) {
		g := &tab.grid
		if !g.scrollMatches(req) {
			return
		}
		if a.project != p || a.closingProject || p.science.tables.open[tab.member] != tab ||
			tab.page != g.page || p.science.busy || g.scrollBlocked() {
			g.pendingRows = nil
			return
		}
		group := p.terms.bench.GroupOf(tab.member)
		if group == nil || group.Selected != tab.member {
			g.pendingRows = nil
			return
		}
		if p.science.client != nil && p.trust.allowed() {
			if p.science.active() == &integrations.SAS && !g.prepareSASWindow(&req) {
				return
			}
			a.sendScienceTo(p, req, tab)
		}
		if !p.science.busy && g.scrollMatches(req) {
			g.scrollFailed()
		}
	})
}

// SAS runs each page as a separate query. A non-unique ORDER BY (or no
// ordering) can put equal keys in a different order on the next call.
// Request the entire next window at once, keeping the viewport near its
// center and clipping to the bridge's 500-row limit at both ends.
func (g *scienceGrid) prepareSASWindow(req *datasession.Request) bool {
	r := g.pendingRows
	g.sasWindow = true
	size := min(r.capacity, 500, g.page.Total)
	top := g.scrollTopRow()
	visible := min(size, int(math.Ceil(float64(g.state.Scroll.Viewport/g.rowHeight())))+1)
	start := min(max(0, top-(size-visible)/2), g.page.Total-size)
	if start == g.page.Offset && size == g.Len() {
		// The viewport moved back before this request was dispatched, or
		// the entire fetch budget is already visible.
		g.pendingRows = nil
		return false
	}
	r.replace, r.offset, r.limit = true, start, size
	req.Offset, req.Limit = start, size
	return true
}

// Compare the complete overlap, including non-key fields and missing
// values. A single changed row invalidates coordinates in the old result.
func sameGridOverlap(old, next *datasession.Table) bool {
	first := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	if first >= end {
		return false
	}
	for i := first; i < end; i++ {
		left, right := i-old.Offset, i-next.Offset
		if len(old.RowNames) > 0 && old.RowNames[left] != next.RowNames[right] ||
			!slices.EqualFunc(old.Rows[left], next.Rows[right], gridResultCellEqual) {
			return false
		}
	}
	return true
}

func (r *gridScrollRead) valid(part *datasession.Table) bool {
	old := r.page
	if part == nil || part.Offset != r.offset || len(part.Rows) != r.limit ||
		part.Name != old.Name || part.PreviewID != old.PreviewID ||
		part.QueryVersion != old.QueryVersion || part.Total != old.Total ||
		part.TotalColumns != old.TotalColumns || part.ColumnOffset != old.ColumnOffset ||
		!slices.Equal(part.Columns, old.Columns) ||
		(old.SourceTotal == nil) != (part.SourceTotal == nil) ||
		old.SourceTotal != nil && *old.SourceTotal != *part.SourceTotal ||
		(len(old.RowNames) == 0) != (len(part.RowNames) == 0) ||
		len(old.RowNames) > 0 && (len(old.RowNames) != len(old.Rows) || len(part.RowNames) != len(part.Rows)) {
		return false
	}
	for _, row := range part.Rows {
		if len(row) != len(part.Columns) {
			return false
		}
	}
	for _, d := range part.CellDetails {
		if d.Row < 1 || d.Row > len(part.Rows) || d.Column < 1 || d.Column > len(part.Columns) {
			return false
		}
	}
	return true
}

func (tab *scienceTableTab) receiveScrollRows(req datasession.Request, r datasession.Response) {
	g := &tab.grid
	if !g.scrollMatches(req) || tab.page != g.page {
		return
	}
	read := g.pendingRows
	g.pendingRows = nil
	part := r.Table
	if !r.OK || r.Error != "" || r.Interrupted || part == nil {
		g.scrollFailed()
		return
	}
	if part.Stale || len(part.RejectedColumns) != 0 {
		if g.page.PreviewID == "" {
			tab.markStale()
		} else {
			g.scrollFailed()
		}
		return
	}
	if !read.valid(part) {
		g.scrollFailed()
		return
	}
	if g.scrollBlocked() {
		return
	}
	old := read.page
	start, end := part.Offset, part.Offset+len(part.Rows)
	if !read.replace {
		start, end = min(old.Offset, start), max(old.Offset+len(old.Rows), end)
	}
	if !read.replace && end-start > read.capacity {
		if part.Offset < old.Offset {
			end = start + read.capacity
		} else {
			start = end - read.capacity
		}
	}
	// Do not evict visible rows when a wheel gesture reversed while the
	// request was pending. The next frame can fetch the opposite edge.
	top := g.scrollTopRow()
	bottom := old.Offset + min(len(old.Rows), int(math.Ceil(float64((g.state.Scroll.Offset+g.state.Scroll.Viewport)/g.rowHeight()))))
	if start > top || end < bottom {
		return
	}
	if read.replace {
		if !sameGridOverlap(old, part) {
			tab.markStale()
			return
		}
		g.detail = gridDetail{}
		tab.acceptScrollWindow(part, make([][]string, len(part.Rows)))
		return
	}

	merged := *old
	merged.Offset = start
	merged.Rows = make([][]*string, end-start)
	if len(old.RowNames) > 0 {
		merged.RowNames = make([]string, end-start)
	}
	merged.CellDetails = nil
	previews := make([][]string, end-start)
	for _, src := range [...]*datasession.Table{old, part} {
		from, to := max(src.Offset, start), min(src.Offset+len(src.Rows), end)
		left, right := from-src.Offset, to-src.Offset
		copy(merged.Rows[from-start:], src.Rows[left:right])
		if len(merged.RowNames) > 0 {
			copy(merged.RowNames[from-start:], src.RowNames[left:right])
		}
		if src == old {
			copy(previews[from-start:], g.previews[left:right])
		}
		for _, d := range src.CellDetails {
			if d.Row > left && d.Row <= right {
				d.Row += src.Offset - start
				merged.CellDetails = append(merged.CellDetails, d)
			}
		}
	}
	tab.acceptScrollWindow(&merged, previews)
}

func (tab *scienceTableTab) acceptScrollWindow(page *datasession.Table, previews [][]string) {
	g := &tab.grid
	delta := g.page.Offset - page.Offset
	g.page, g.previews = page, previews
	g.request.Offset = page.Offset
	tab.page, tab.request = g.page, g.request
	g.rowJump, g.status = gridJump{}, gridStatus{}
	g.detail.structures = nil
	g.overview.profile = nil
	g.resetSelectionTools()
	g.rebaseRows(delta)
}

// A selection is a snapshot of specific rows, including Ctrl+A. It never
// expands with a new block or silently shrinks when any part is evicted.
func (g *scienceGrid) rebaseRows(delta int) {
	g.state.Scroll.Prepend(float32(delta) * g.rowHeight())
	g.focusShift += delta
	g.state.Selection = &g.selected
	current := g.state.Selected()
	valid := func(row int) bool { return row+delta >= 0 && row+delta < g.Len() }
	for row := range g.selected.All() {
		if !valid(row) {
			g.selectionDropped = true
			g.selected.Clear()
			g.cells, g.detail = gridCells{}, gridDetail{}
			g.inspecting, g.active = false, 0
			g.state.Select(-1)
			return
		}
	}
	// Control+arrows can move the cursor independently of the selection.
	// Losing only that cursor must not discard a retained selection.
	if current >= 0 && !valid(current) {
		if g.cells.anchorColumn > 0 {
			current = g.cells.anchorRow
			g.state.Select(current)
		} else {
			g.cells, g.detail = gridCells{}, gridDetail{}
			g.inspecting, g.active = false, 0
			g.state.Select(-1)
			current = -1
		}
	}
	if delta == 0 {
		return
	}
	var selected ui.Selection
	for row := range g.selected.All() {
		selected.Add(row + delta)
	}
	g.selected = selected
	if g.detail.lines != nil {
		if valid(g.detail.row) {
			g.detail.row += delta
		} else {
			g.detail = gridDetail{}
		}
	}
	if g.cells.anchorColumn > 0 {
		current = g.cells.anchorRow
		g.cells.anchorRow += delta
		g.cells.row += delta
	}
	if current >= 0 {
		g.state.Select(-1)
		g.state.Select(current + delta)
	}
}

func (g *scienceGrid) selectColumnLabel() string {
	if g.continuous {
		return i18n.Shared(g.language, "desktop.science.grid.scroll.selectColumn")
	}
	return i18n.Shared(g.language, "desktop.science.grid.selectColumn")
}

func (g *scienceGrid) profileLabel() string {
	if g.continuous {
		return i18n.Shared(g.language, "desktop.science.grid.scroll.profile")
	}
	return i18n.Shared(g.language, "desktop.science.grid.profile.open")
}
