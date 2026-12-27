package workbench

import (
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// Full metadata is read only on demand. The same bound applies to both
// providers. Larger tables can still be browsed one column window at a time.
const gridCatalogLimit = 4096

var nextCatalogToken atomic.Uint64

type gridCatalog struct {
	columns []datasession.Column
	record  *gridRecordRead
	step    *gridRecordPage
	pin     *datasession.PinValues
	token   uint64
	failed  bool
	// A successful jump carries the column dictionary and viewport into
	// this one accepted page only. A refresh starts from a clean slate.
	arrival *datasession.Table
	top     float32
}

func (g *scienceGrid) catalogRequest() datasession.Request {
	g.catalog.token = nextCatalogToken.Add(1)
	g.catalog.failed = false
	return datasession.Request{
		Op: "schema", Name: g.page.Name, PreviewID: g.page.PreviewID,
		StableOnly: true, Silent: true, CatalogToken: g.catalog.token,
	}
}

// Locate a known reference or an explicit ordinal beyond the dictionary
// limit. Never infer a name, type or value from another column.
func (g *scienceGrid) catalogByNumber(index int) bool {
	p := g.page
	return p != nil && g.catalog.columns == nil &&
		index >= 0 && index < p.TotalColumns &&
		(index < p.ColumnOffset || index >= p.ColumnOffset+len(p.Columns)) &&
		(p.TotalColumns > gridCatalogLimit || g.catalogPin(index) != nil)
}

// Keep the search, ordering, paused rules and source preview intact. Put
// the requested field first, even if a duplicate has the same name.
func (g *scienceGrid) catalogJump(index int) (datasession.Request, bool) {
	if g.stale || g.page == nil || g.page.Stale || g.scrollPending() || g.catalog.token != 0 ||
		index < 0 || index >= len(g.catalog.columns) && !g.catalogByNumber(index) {
		return datasession.Request{}, false
	}
	pin := g.catalogPin(index)
	if pin != nil && g.catalog.columns != nil && (!gridCatalogMatches(g.catalog.columns, g.page) || g.catalog.columns[index] != pin.Field) {
		return datasession.Request{}, false
	}
	r := g.request
	if r.PreviewID == "" {
		guards, rejected := g.refreshColumns()
		if len(rejected) != 0 {
			return datasession.Request{}, false
		}
		r.ColumnGuards = guards
	}
	g.catalog.token = nextCatalogToken.Add(1)
	g.catalog.failed = false
	g.catalog.pin = pin
	g.catalog.top = max(0, g.state.Scroll.Offset)
	if g.continuous {
		r.Offset = g.scrollTopRow()
		g.catalog.top = 0
	}
	r.ColumnOffset = index
	r.CatalogToken = g.catalog.token
	r.StableOnly, r.Silent = true, true
	return r, true
}

// Reject the entire dictionary when even one already-visible column no
// longer matches. Names alone cannot identify a renamed or reordered field.
func gridCatalogMatches(cols []datasession.Column, t *datasession.Table) bool {
	return t != nil && len(cols) > 0 && len(cols) <= gridCatalogLimit && len(cols) == t.TotalColumns &&
		t.ColumnOffset >= 0 && len(t.Columns) <= len(cols)-t.ColumnOffset &&
		slices.Equal(cols[t.ColumnOffset:t.ColumnOffset+len(t.Columns)], t.Columns)
}

// Column windows can have different starting rows while scrolling. Compare
// explicit row names at each shared position before changing the viewport.
func gridCatalogRowNames(old, next *datasession.Table) bool {
	if !gridSourceOverlap(old, next) {
		return false
	}
	if len(old.RowNames) == 0 && len(next.RowNames) == 0 {
		return true
	}
	if len(old.RowNames) != len(old.Rows) || len(next.RowNames) != len(next.Rows) {
		return false
	}
	start := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	return start < end && slices.Equal(old.RowNames[start-old.Offset:end-old.Offset], next.RowNames[start-next.Offset:end-next.Offset])
}

func (g *scienceGrid) catalogJumpMatches(req datasession.Request, next *datasession.Table) bool {
	if !g.catalogByNumber(req.ColumnOffset) {
		return gridCatalogMatches(g.catalog.columns, next)
	}
	// A direct ordinal has no full schema to compare. Validate the same
	// bounded window as a horizontal scroll, plus any overlapping fields.
	old := g.page
	read := gridScrollRead{page: old, offset: req.Offset, limit: min(req.Limit, old.Total-req.Offset),
		columnOffset: req.ColumnOffset, columnLimit: req.ColumnLimit}
	if !read.validColumns(next) {
		return false
	}
	first := max(old.ColumnOffset, next.ColumnOffset)
	end := min(old.ColumnOffset+len(old.Columns), next.ColumnOffset+len(next.Columns))
	return first >= end || slices.Equal(old.Columns[first-old.ColumnOffset:end-old.ColumnOffset], next.Columns[first-next.ColumnOffset:end-next.ColumnOffset])
}

func (tab *scienceTableTab) receiveCatalog(req datasession.Request, r datasession.Response) {
	g, prev := &tab.grid, tab.page
	if prev == nil || g.page != prev || g.stale || req.CatalogToken == 0 || g.catalog.token != req.CatalogToken ||
		req.Name != prev.Name || req.PreviewID != prev.PreviewID {
		return
	}
	// Only a refresh may move saved rules to different columns. A jump
	// or a one-record read must never accept new ordinals under the old
	// query, even when all visible source rows still coincide.
	if req.Op == "table" && r.Table != nil && len(r.Table.RemappedColumns) != 0 {
		g.catalog = gridCatalog{failed: true}
		tab.markStale()
		return
	}
	g.catalog.token = 0
	if step := g.catalog.step; step != nil {
		g.catalog.step = nil
		tab.receiveRecordPage(step, req, r)
		return
	}
	if read := g.catalog.record; read != nil {
		g.catalog.record = nil
		g.receiveRecordRead(read, req, r)
		return
	}
	pin := g.catalog.pin
	g.catalog.pin = nil
	if pin != nil && g.catalogPin(req.ColumnOffset) != pin {
		return
	}
	if !r.OK || r.Interrupted || r.Error != "" {
		g.catalog.failed = true
		if pin != nil && !g.overview.open {
			g.retryPinJump(pin.Column)
		}
		return
	}
	if req.Op == "schema" {
		if !gridCatalogMatches(r.Schema, prev) {
			g.catalog.failed = true
			if len(r.Schema) > 0 && prev.PreviewID == "" {
				tab.markStale()
			}
			return
		}
		g.catalog.columns = r.Schema
		g.overview.matches = nil
		g.overview.refocus = true
		return
	}
	next := r.Table
	if req.Op != "table" || !g.catalogJumpMatches(req, next) ||
		pin != nil && !gridPinJumpMatches(prev, next, pin) ||
		next.Name != prev.Name || next.PreviewID != prev.PreviewID ||
		next.Total != prev.Total || next.Stale || len(next.RejectedColumns) != 0 ||
		next.QueryVersion != prev.QueryVersion || next.Offset != req.Offset ||
		next.ColumnOffset != req.ColumnOffset || len(next.Columns) == 0 ||
		len(next.Rows) != min(req.Limit, prev.Total-req.Offset) || !gridCatalogRowNames(prev, next) ||
		(prev.SourceTotal == nil) != (next.SourceTotal == nil) ||
		prev.SourceTotal != nil && *prev.SourceTotal != *next.SourceTotal {
		g.catalog.failed = true
		tab.markStale()
		return
	}
	g.catalog.arrival = next
	req.CatalogToken = 0
	req.Silent, req.StableOnly = false, g.request.StableOnly
	tab.receivePage(next, req)
}
