package workbench

import (
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
)

var nextFindPageToken atomic.Uint64

// Only an explicit click on a pager or a jump from its popover
// carries Find to another loaded window. The interpreter never sees the
// query or token. Background prefetch stays suspended while Find is open.
type gridFindTurn struct {
	token               uint64
	offset              int
	columns, continuous bool
	top                 int
	arrival             *datasession.Table
}

func (g *scienceGrid) findPageToken(offset int) uint64 {
	return g.findTurnToken(offset, false)
}

func (g *scienceGrid) findTurnToken(offset int, columns bool) uint64 {
	f := g.find.gridFindSession
	if !g.find.open || f == nil || g.stale || f.page != g.page || f.field.Text() == "" || f.field.GetEditor().CompositionActive() {
		return 0
	}
	f.turn = gridFindTurn{token: nextFindPageToken.Add(1), offset: offset, columns: columns}
	if columns && g.continuous {
		f.turn.continuous = true
		f.turn.top = g.scrollTopRow()
	}
	return f.turn.token
}

func (g *scienceGrid) receiveFindPage(next *datasession.Table, req datasession.Request) {
	f := g.find.gridFindSession
	if !g.find.open || f == nil || req.GridFindToken == 0 || f.turn.token != req.GridFindToken {
		return
	}
	turn := f.turn
	f.turn = gridFindTurn{}
	old := g.page
	target := turn.offset
	if old == nil || old != f.page || g.stale || old.Stale || next.Stale || target < 0 ||
		req.Op != "table" || req.Name != old.Name || req.PreviewID != old.PreviewID ||
		req.Refresh || req.ScrollRows || req.SourceRow != 0 || req.CatalogToken != 0 ||
		req.ColumnLimit != g.request.ColumnLimit || !sameGridQuery(g.request, req) ||
		len(next.RemappedColumns) > 0 || len(next.RejectedColumns) > 0 {
		return
	}
	if turn.columns {
		if target != req.ColumnOffset || target >= old.TotalColumns || target == old.ColumnOffset {
			return
		}
		if turn.continuous {
			// The explicit pager starts at the top visible row, not always
			// the first buffered row. An automatic prefetch has no token.
			read := gridScrollRead{page: old, offset: turn.top, limit: min(req.Limit, old.Total-turn.top), columnOffset: target, columnLimit: req.ColumnLimit}
			if !g.continuous || req.ColumnPage || req.Offset != turn.top || !read.validColumns(next) ||
				!scrollRowIdentity(old, next, turn.top) || !sameGridColumnValues(old, next) {
				return
			}
		} else if !req.ColumnPage || !g.holdRow || len(next.Columns) != min(req.ColumnLimit, old.TotalColumns-target) {
			// receivePage validates identity and values for manual pages.
			return
		}
		f.turn = gridFindTurn{columns: true, arrival: next}
		return
	}
	if req.ColumnPage || target != req.Offset || target >= old.Total || req.ColumnOffset != old.ColumnOffset {
		return
	}
	read := gridScrollRead{page: old, offset: target, limit: min(req.Limit, old.Total-target)}
	if read.valid(next) {
		f.turn.arrival = next
	}
}

func (f *gridFindSession) startField() (gridColumnPin, bool) {
	if f.outside != nil {
		return *f.outside, true
	}
	if f.startColumn <= 0 || f.startColumn > gridFieldCount(f.page) {
		return gridColumnPin{}, false
	}
	return gridColumnPin{absolute: gridFieldNumber(f.page, f.startColumn), field: gridField(f.page, f.startColumn)}, true
}

// Run after accepting the new page and resolving its projections. Rebuild
// the search, effect and Escape anchor from scratch. A pin can move among
// other pins, but a missing one cannot silently broaden a scoped search.
func (g *scienceGrid) resumePageFind(old *gridFindSession) {
	if old == nil || old.turn.arrival != g.page || old.field.Text() == "" || old.field.GetEditor().CompositionActive() || g.findDisabled() {
		return
	}
	start := old.startColumn
	var outside *gridColumnPin
	if pin, ok := old.startField(); ok {
		start = pin.absolute - g.page.ColumnOffset
		if start >= 1 && start <= len(g.page.Columns) {
			if gridField(g.page, start) != pin.field {
				return
			}
		} else {
			start = gridProjectedSlot(g.page, pin)
			if !g.columnShown(start) {
				start = 0
			}
			if start == 0 && (old.turn.columns || old.outside != nil) {
				// Preserve only the identity. Returning to the field must
				// validate its metadata again, even with duplicate names.
				outside = &pin
			}
		}
	}
	if start == 0 && old.options.columnOnly && outside == nil {
		return
	}
	g.active = 0
	g.toggleFind()
	g.find.startColumn, g.find.options, g.find.outside = start, old.options, outside
	g.find.field.SetText(old.field.Text())
}
