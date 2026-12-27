package workbench

import (
	"math"
	"slices"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

const gridScrollNoteCap = 16

const (
	parkColumnNone = iota
	parkColumnLeft
	parkColumnRight
)

// Only one adjacent read may be in flight. A key identifies one attempt,
// including retries of the same offset. Pages are immutable after acceptance.
// Column windows replace one another; they are not appended, so a horizontal
// move cannot duplicate fields or leave a gap between column pages.
type gridScroll struct {
	continuous, selectionDropped bool
	sasWindow                    bool
	scrollError                  string
	scrollKey                    uint64
	pendingRows                  *gridScrollRead
	focusShift                   int
	holdRow                      bool
	columnDir                    int
	park                         int
	parkRows                     bool
	parkX, parkY                 float32
	seenX                        float32
	notes                        []gridScrollNote
	peakRows, peakColumns        int
}

type gridScrollRead struct {
	page                      *datasession.Table
	key                       uint64
	offset, limit, capacity   int
	columnOffset, columnLimit int
	dir                       int
	columns, replace          bool
	started                   time.Time
}

// gridScrollNote is one issued read. Wait stays zero until the attempt ends.
type gridScrollNote struct {
	key                       uint64
	rowOffset, rowLimit       int
	columnOffset, columnLimit int
	peakRows, peakColumns     int
	wait                      time.Duration
	done                      bool
}

func (g *scienceGrid) resetScroll() {
	notes, peakRows, peakColumns := g.notes, g.peakRows, g.peakColumns
	g.gridScroll = gridScroll{
		continuous: g.continuous, scrollKey: g.scrollKey,
		notes: notes, peakRows: peakRows, peakColumns: peakColumns,
	}
}

func (g *scienceGrid) setContinuous(enabled bool) {
	if enabled != g.continuous {
		// Switching back before the reply arrives must not revive an
		// inspector step requested under an abandoned navigation mode.
		g.detail.step = nil
	}
	g.continuous = enabled
	g.resetScroll()
	g.rowJump = gridJump{}
}

func (g *scienceGrid) scrollTopRow() int {
	n := g.tableLen()
	if n <= 0 {
		if local := g.frozenLocal(); local >= 0 {
			return g.page.Offset + local
		}
		return g.page.Offset
	}
	slot := min(max(0, int(g.state.Scroll.Offset/g.rowHeight())), n-1)
	return g.page.Offset + g.dataRow(slot)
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
	if g.aggregate.open || g.compare.open || g.queryPreview != nil || g.previewDetail != nil || g.catalog.token != 0 || g.drill != nil && g.drill.open {
		return true
	}
	return g.open || g.filterPopover || g.actionsOpen || g.overview.open || g.rowJump.open || g.columnJump.open ||
		g.cells.menu != nil || g.cells.dragging || g.state.Scroll.Dragging() || g.resize.column != 0
}

func (g *scienceGrid) scrollMatches(req datasession.Request) bool {
	r := g.pendingRows
	return r != nil && g.continuous && !g.stale && req.ScrollRows && req.ScrollKey == r.key &&
		g.page == r.page && req.Name == r.page.Name && req.PreviewID == r.page.PreviewID &&
		req.ColumnOffset == r.columnOffset && req.ColumnLimit == r.columnLimit &&
		req.Offset == r.offset && req.Limit == r.limit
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
	// A column window lands parked on the opposite horizontal edge and on the
	// row it already showed. That rest is not a scroll, so it must not preload
	// the previous row or column window. The next vertical move reads rows.
	if g.parkRows {
		if g.columnParked() && g.state.Scroll.Offset == g.parkY {
			return req, false
		}
		g.parkRows = false
	}
	up := first <= margin && start > 0
	down := below <= margin && n < g.page.Total-start
	if !up && !down {
		return g.nextScrollColumns(step, visible)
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
	return g.beginScroll(req, capacity, false, 0)
}

// A horizontal edge loads the next or previous column window in one read.
// The window is anchored on the first visible row so that record stays put.
// After the page lands, park inside the opposite edge so the scrollbar does
// not immediately request the window it just left.
func (g *scienceGrid) nextScrollColumns(step, visible int) (datasession.Request, bool) {
	var req datasession.Request
	width := len(g.page.Columns)
	if width == 0 || g.page.TotalColumns <= 0 || g.columnParked() {
		return req, false
	}
	maxX := g.state.Scroll.MaxX()
	offsetX := g.state.Scroll.OffsetX
	if g.state.Scroll.ViewportWidth <= 0 || maxX <= 1 {
		g.seenX = offsetX
		return req, false
	}
	margin := min(float32(80), maxX/3)
	if margin < 1 {
		margin = 1
	}
	// OffsetX rests at zero after a column page opens. Only a leftward move
	// into that edge may load the previous window.
	movedLeft := offsetX < g.seenX-1
	g.seenX = offsetX
	right := g.page.ColumnOffset+width < g.page.TotalColumns && offsetX >= maxX-margin
	left := g.page.ColumnOffset > 0 && offsetX <= margin && movedLeft
	if right && left {
		if offsetX*2 >= maxX {
			left = false
		} else {
			right = false
		}
	}
	if !right && !left {
		return req, false
	}
	start, dir := g.page.ColumnOffset+width, 1
	if left {
		stepCols := g.request.ColumnLimit
		if stepCols <= 0 {
			stepCols = width
		}
		start, dir = max(0, g.page.ColumnOffset-stepCols), -1
	}
	if start == g.page.ColumnOffset || start < 0 || start >= g.page.TotalColumns {
		return req, false
	}
	req = g.request
	req.ColumnOffset = start
	if req.ColumnLimit <= 0 {
		req.ColumnLimit = width
	}
	top := g.scrollTopRow()
	lead := min(top, max(0, min(step/3, visible*2, 40)))
	req.Offset = top - lead
	budget := max(1, 25000/max(1, req.ColumnLimit))
	req.Limit = min(max(step, 1), budget, g.page.Total-req.Offset)
	if req.Limit <= 0 || req.Offset+req.Limit <= top {
		return req, false
	}
	return g.beginScroll(req, 0, true, dir)
}

func (g *scienceGrid) columnParked() bool {
	switch g.park {
	case parkColumnLeft:
		g.seenX = g.state.Scroll.OffsetX
		if g.state.Scroll.OffsetX <= g.parkX+1 {
			return true
		}
	case parkColumnRight:
		g.seenX = g.state.Scroll.OffsetX
		if g.state.Scroll.MaxX() <= 0 || g.state.Scroll.OffsetX >= g.state.Scroll.MaxX()-1 {
			return true
		}
	default:
		return false
	}
	g.park = parkColumnNone
	return false
}

func (g *scienceGrid) beginScroll(req datasession.Request, capacity int, columns bool, dir int) (datasession.Request, bool) {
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
	g.peakRows = max(g.peakRows, g.Len())
	g.peakColumns = max(g.peakColumns, len(g.page.Columns))
	g.pendingRows = &gridScrollRead{
		page: g.page, key: req.ScrollKey,
		offset: req.Offset, limit: req.Limit, capacity: capacity,
		columnOffset: req.ColumnOffset, columnLimit: req.ColumnLimit,
		columns: columns, dir: dir, started: time.Now(),
	}
	g.pushScrollNote(req)
	return req, true
}

func (g *scienceGrid) pushScrollNote(req datasession.Request) {
	g.notes = append(g.notes, gridScrollNote{
		key: req.ScrollKey, rowOffset: req.Offset, rowLimit: req.Limit,
		columnOffset: req.ColumnOffset, columnLimit: req.ColumnLimit,
		peakRows: g.peakRows, peakColumns: g.peakColumns,
	})
	if extra := len(g.notes) - gridScrollNoteCap; extra > 0 {
		g.notes = slices.Clone(g.notes[extra:])
	}
}

func (g *scienceGrid) finishScroll(read *gridScrollRead) {
	if read == nil || len(g.notes) == 0 {
		return
	}
	if g.page != nil {
		g.peakRows = max(g.peakRows, g.Len())
		g.peakColumns = max(g.peakColumns, len(g.page.Columns))
	}
	last := &g.notes[len(g.notes)-1]
	if last.key != read.key || last.done {
		return
	}
	last.done = true
	last.wait = time.Since(read.started)
	last.peakRows, last.peakColumns = g.peakRows, g.peakColumns
}

// Column windows skip SAS recentering. A row read still replaces one window.
func (g *scienceGrid) dispatchScroll(req *datasession.Request, sas bool) bool {
	if sas && (g.pendingRows == nil || !g.pendingRows.columns) {
		return g.prepareSASWindow(req)
	}
	return true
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
			if !g.dispatchScroll(&req, p.science.active() == &integrations.SAS) {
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

// The source positions in two snapshots can coincide even after a
// replacement. Scalar windows need not carry the nested data token.
func gridSourceReplaced(old, next *datasession.Table) bool {
	return old.DrillToken != "" && next.DrillToken != "" && old.DrillToken != next.DrillToken
}

// Source positions are independent of row names and result offsets. Keep
// older providers without positions interoperable, but never splice a page
// with positions to one without them.
func gridSourceRowShape(old, next *datasession.Table) bool {
	if gridSourceReplaced(old, next) {
		return false
	}
	return len(old.SourceRows) == 0 && len(next.SourceRows) == 0 ||
		len(old.SourceRows) == len(old.Rows) && len(next.SourceRows) == len(next.Rows)
}

func gridSourceOverlap(old, next *datasession.Table) bool {
	if !gridSourceRowShape(old, next) {
		return false
	}
	if len(old.SourceRows) == 0 && len(next.SourceRows) == 0 {
		return true
	}
	first := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	return first < end && slices.Equal(old.SourceRows[first-old.Offset:end-old.Offset], next.SourceRows[first-next.Offset:end-next.Offset])
}

// Compare the complete overlap, including non-key fields and missing
// values. A single changed row invalidates coordinates in the old result.
func sameGridOverlap(old, next *datasession.Table) bool {
	first := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	if first >= end || !gridSourceOverlap(old, next) || !sameGridPinOverlap(old, next, first, end) {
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
		!gridSourceRowShape(old, part) || (len(old.RowNames) == 0) != (len(part.RowNames) == 0) ||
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

func (r *gridScrollRead) validColumns(part *datasession.Table) bool {
	old := r.page
	expect := r.columnLimit
	if part == nil || old == nil {
		return false
	}
	if remain := part.TotalColumns - r.columnOffset; remain < expect {
		expect = remain
	}
	if expect <= 0 || part.Offset != r.offset || len(part.Rows) != r.limit ||
		part.ColumnOffset != r.columnOffset || len(part.Columns) != expect ||
		part.Name != old.Name || part.PreviewID != old.PreviewID ||
		part.QueryVersion != old.QueryVersion || part.Total != old.Total ||
		part.TotalColumns != old.TotalColumns ||
		(old.SourceTotal == nil) != (part.SourceTotal == nil) ||
		old.SourceTotal != nil && *old.SourceTotal != *part.SourceTotal ||
		!gridSourceRowShape(old, part) || (len(old.RowNames) == 0) != (len(part.RowNames) == 0) ||
		len(part.RowNames) > 0 && len(part.RowNames) != len(part.Rows) {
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

// Shared row names are the record identity across column windows. Tables
// without row names keep the requested coordinates and are not spliced.
func scrollRowIdentity(old, next *datasession.Table, top int) bool {
	if !gridSourceOverlap(old, next) {
		return false
	}
	if len(old.RowNames) == 0 && len(next.RowNames) == 0 {
		return true
	}
	if len(old.RowNames) != len(old.Rows) || len(next.RowNames) != len(next.Rows) {
		return false
	}
	if top < old.Offset || top >= old.Offset+len(old.Rows) || top < next.Offset || top >= next.Offset+len(next.Rows) {
		return false
	}
	start := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	if start >= end {
		return false
	}
	for i := start; i < end; i++ {
		if old.RowNames[i-old.Offset] != next.RowNames[i-next.Offset] {
			return false
		}
	}
	return true
}

func (tab *scienceTableTab) receiveScrollColumns(read *gridScrollRead, part *datasession.Table) {
	g := &tab.grid
	if !read.validColumns(part) {
		g.scrollFailed()
		return
	}
	if g.scrollBlocked() {
		return
	}
	top := g.scrollTopRow()
	if part.Offset > top || top >= part.Offset+len(part.Rows) {
		// The wheel left this window before the columns arrived.
		return
	}
	if !scrollRowIdentity(read.page, part, top) {
		if read.page.PreviewID == "" {
			tab.markStale()
		} else {
			g.scrollFailed()
		}
		return
	}
	g.peakRows = max(g.peakRows, len(part.Rows))
	g.peakColumns = max(g.peakColumns, len(part.Columns))
	g.holdRow = true
	g.columnDir = read.dir
	stored := g.request
	stored.Offset = part.Offset
	stored.ColumnOffset = part.ColumnOffset
	stored.ScrollRows, stored.ScrollKey, stored.Silent = false, 0, false
	stored.ColumnGuards = nil
	stored.AgentCall, stored.FlowStep, stored.Refresh = "", "", false
	tab.page, tab.request = part, stored
}

// acceptArrivedPage keeps the first visible row when a column window replaces
// the page. A normal page still goes through accept unchanged.
func (g *scienceGrid) acceptArrivedPage(tab *scienceTableTab, lang i18n.Language) {
	if tab == nil || tab.page == nil {
		var request datasession.Request
		if tab != nil {
			request = tab.request
		}
		g.accept(nil, request, lang)
		return
	}
	page, request := tab.page, tab.request
	if request.SourceRow > 0 && g.page != nil && page != g.page && !g.acceptsSourceRecord(page, request) {
		// A missing or shifted source identity must not clear a saved
		// predicate, change the sort order or select a different record.
		tab.page, tab.request = g.page, g.request
		tab.markStale()
		return
	}
	hold, dir := g.holdRow, g.columnDir
	var top int
	var frac float32
	inspected := -1
	if hold && g.page != nil && page != g.page {
		top = g.scrollTopRow()
		if dir == 0 && g.inspecting {
			inspected = g.currentRow()
		}
		if top < page.Offset || top >= page.Offset+len(page.Rows) {
			tab.page, tab.request = g.page, g.request
			g.holdRow, g.columnDir = false, 0
			return
		}
		frac = g.state.Scroll.Offset - float32(max(0, g.tableSlot(top-g.page.Offset)))*g.rowHeight()
	} else if g.page != nil && page != g.page {
		g.notes = nil
		g.peakRows, g.peakColumns = 0, 0
	}
	if hold && page == g.page {
		g.holdRow, g.columnDir = false, 0
		hold = false
	}
	g.accept(page, request, lang)
	tab.request.SourceRow, tab.request.SourceColumn, tab.request.PinColumns = 0, 0, nil
	if !hold || g.page == nil || page != g.page || top < g.page.Offset || top >= g.page.Offset+g.Len() {
		return
	}
	g.state.Scroll.ScrollTo(float32(max(0, g.tableSlot(top-g.page.Offset)))*g.rowHeight() + frac)
	if g.find.open && g.find.gridFindSession != nil && g.find.page == page {
		g.find.before.table.Scroll.ScrollTo(g.state.Scroll.Offset)
	}
	switch dir {
	case 0:
		// The inspector follows the same record into the new columns.
		// A cell range from the previous window never becomes a new range.
		if g.inspecting && inspected >= 0 && inspected < g.Len() {
			g.startCells(inspected, 1, true)
			g.detail.originRow, g.detail.originColumn = inspected, 1
		}
	case 1:
		g.state.Scroll.ScrollToX(0)
		g.park, g.parkX = parkColumnLeft, 0
		g.parkRows, g.parkY = true, g.state.Scroll.Offset
	case -1:
		g.state.Scroll.ScrollToX(math.MaxFloat32)
		g.park = parkColumnRight
		g.parkRows, g.parkY = true, g.state.Scroll.Offset
	}
}

func (tab *scienceTableTab) receiveScrollRows(req datasession.Request, r datasession.Response) {
	g := &tab.grid
	if !g.scrollMatches(req) || tab.page != g.page {
		return
	}
	read := g.pendingRows
	g.pendingRows = nil
	defer g.finishScroll(read)
	part := r.Table
	if !r.OK || r.Error != "" || r.Interrupted || part == nil {
		g.scrollFailed()
		return
	}
	if part.Stale || len(part.RejectedColumns) != 0 || len(part.RemappedColumns) != 0 ||
		gridSourceReplaced(g.page, part) {
		if g.page.PreviewID == "" {
			tab.markStale()
		} else {
			g.scrollFailed()
		}
		return
	}
	if read.columns {
		tab.receiveScrollColumns(read, part)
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
	// Even one visible pixel keeps its record. Map the final scrolling
	// slot back to the data row, since a pinned row occupies no slot.
	lastSlot := min(g.tableLen(), int(math.Ceil(float64((g.state.Scroll.Offset+g.state.Scroll.Viewport)/g.rowHeight())))) - 1
	last := max(top, old.Offset+g.dataRow(lastSlot))
	if start > top || end <= last {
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

	next, previews := g.mergeScrollRows(part, start, end)
	tab.acceptScrollWindow(next, previews)
}

// Both an automatic row read and a record step in a narrow inspector
// extend an existing R window. The caller verifies adjacency and decides
// which edge to evict before merging names, projections and value labels.
func (g *scienceGrid) mergeScrollRows(part *datasession.Table, start, end int) (*datasession.Table, [][]string) {
	old := g.page
	merged := *old
	merged.Offset = start
	merged.Rows = make([][]*string, end-start)
	if len(old.SourceRows) > 0 {
		merged.SourceRows = make([]int, end-start)
	}
	if len(old.RowNames) > 0 {
		merged.RowNames = make([]string, end-start)
	}
	merged.CellDetails = nil
	merged.PinColumns = mergeGridPins(old, part, start, end)
	merged.PinVersion = part.PinVersion
	var reusePreviews bool
	merged.ValueLabels, reusePreviews = g.mergedValueLabels(part, start, end)
	previews := make([][]string, end-start)
	for _, src := range [...]*datasession.Table{old, part} {
		from, to := max(src.Offset, start), min(src.Offset+len(src.Rows), end)
		left, right := from-src.Offset, to-src.Offset
		copy(merged.Rows[from-start:], src.Rows[left:right])
		if len(merged.SourceRows) > 0 {
			copy(merged.SourceRows[from-start:], src.SourceRows[left:right])
		}
		if len(merged.RowNames) > 0 {
			copy(merged.RowNames[from-start:], src.RowNames[left:right])
		}
		if src == old && reusePreviews {
			copy(previews[from-start:], g.previews[left:right])
		}
		for _, d := range src.CellDetails {
			if d.Row > left && d.Row <= right {
				d.Row += src.Offset - start
				merged.CellDetails = append(merged.CellDetails, d)
			}
		}
	}
	return &merged, previews
}

func (tab *scienceTableTab) acceptScrollWindow(page *datasession.Table, previews [][]string) {
	g := &tab.grid
	delta := g.page.Offset - page.Offset
	current := g.cursorRow()
	// The pinned record occupied no scrolling slot. If it leaves at
	// the top, one fewer body row has been evicted than source rows.
	bodyDelta := delta
	if g.frozenRow != 0 && !frozenRowOnPage(page, g.frozenRow) {
		if g.frozenLocal() >= 0 && g.frozenRow <= page.Offset {
			bodyDelta++
		}
		g.frozenRow = 0
	}
	if !sameGridPinLayout(g.page, page) {
		if g.dropProjectedSelection(true) {
			current = -1
		}
		g.retainColumnPins(page)
		g.fixedCount = 0
		g.display, g.displayOf = g.display[:0], g.displayOf[:0]
		g.configureGridColumns(page, g.language)
		previews = make([][]string, len(page.Rows))
	}
	g.page, g.previews = page, previews
	g.loadValueLabels(page, false)
	g.scaleRead = gridColumnRange{}
	g.refreshScale()
	g.request.Offset = page.Offset
	tab.page, tab.request = g.page, g.request
	g.rowJump, g.status = gridJump{}, gridStatus{}
	g.detail.structures, g.detail.drillKinds = nil, nil
	g.overview.profile = nil
	g.resetSelectionTools()
	g.rebaseRows(delta, bodyDelta, current)
}

// A selection is a snapshot of specific rows, including Ctrl+A. It never
// expands with a new block or silently shrinks when any part is evicted.
func (g *scienceGrid) rebaseRows(delta, bodyDelta, current int) {
	g.state.Scroll.Prepend(float32(bodyDelta) * g.rowHeight())
	g.focusShift += bodyDelta
	defer g.syncGridSelection()
	valid := func(row int) bool { return row+delta >= 0 && row+delta < g.Len() }
	for row := range g.selected.All() {
		if !valid(row) {
			g.selectionDropped = true
			g.selected.Clear()
			g.occurrenceRows = nil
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
			g.state.Select(g.tableSlot(current))
		} else {
			g.cells, g.detail = gridCells{}, gridDetail{}
			g.occurrenceRows = nil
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
	g.shiftOccurrenceRows(delta)
	if current >= 0 {
		g.state.Select(-1)
		g.state.Select(g.tableSlot(current + delta))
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
