package workbench

import (
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
)

var nextFindPageToken atomic.Uint64

// Only an explicit click on the row pager or a jump from its popover
// carries Find to another loaded window. The interpreter never sees the
// query or token. Background prefetch stays suspended while Find is open.
type gridFindTurn struct {
	token   uint64
	offset  int
	arrival *datasession.Table
}

func (g *scienceGrid) findPageToken(offset int) uint64 {
	f := g.find.gridFindSession
	if !g.find.open || f == nil || g.stale || f.page != g.page || f.field.Text() == "" || f.field.GetEditor().CompositionActive() {
		return 0
	}
	f.turn = gridFindTurn{token: nextFindPageToken.Add(1), offset: offset}
	return f.turn.token
}

func (g *scienceGrid) receiveFindPage(next *datasession.Table, req datasession.Request) {
	f := g.find.gridFindSession
	if !g.find.open || f == nil || req.GridFindToken == 0 || f.turn.token != req.GridFindToken {
		return
	}
	target := f.turn.offset
	f.turn = gridFindTurn{}
	old := g.page
	if old == nil || old != f.page || g.stale || old.Stale || next.Stale || target != req.Offset || target < 0 || target >= old.Total ||
		req.Op != "table" || req.Name != old.Name || req.PreviewID != old.PreviewID ||
		req.Refresh || req.ScrollRows || req.ColumnPage || req.SourceRow != 0 || req.CatalogToken != 0 ||
		req.ColumnOffset != old.ColumnOffset || req.ColumnLimit != g.request.ColumnLimit || !sameGridQuery(g.request, req) ||
		len(next.RemappedColumns) > 0 || len(next.RejectedColumns) > 0 {
		return
	}
	read := gridScrollRead{page: old, offset: target, limit: min(req.Limit, old.Total-target)}
	if read.valid(next) {
		f.turn.arrival = next
	}
}

// Run after accepting the new page and resolving its projections. Rebuild
// the search, effect and Escape anchor from scratch. A pin can move among
// other pins, but a missing one cannot silently broaden a scoped search.
func (g *scienceGrid) resumePageFind(old *gridFindSession) {
	if old == nil || old.turn.arrival != g.page || old.field.Text() == "" || old.field.GetEditor().CompositionActive() || g.findDisabled() {
		return
	}
	start := old.startColumn
	if start > len(old.page.Columns) {
		pin := gridColumnPin{absolute: gridFieldNumber(old.page, start), field: gridField(old.page, start)}
		start = gridProjectedSlot(g.page, pin)
		if !g.columnShown(start) {
			start = 0
		}
	}
	if start == 0 && old.options.columnOnly {
		return
	}
	g.active = 0
	g.toggleFind()
	g.find.startColumn, g.find.options = start, old.options
	g.find.field.SetText(old.field.Text())
}
