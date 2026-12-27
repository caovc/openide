package workbench

import "github.com/caovc/openide/desktop/internal/datasession"

// Manual column pages keep the vertical position only when they still
// describe the same ordered records. A provider without source positions
// or row names can only establish coordinates and shared field values.
func (g *scienceGrid) sameManualRows(next *datasession.Table, req datasession.Request) bool {
	old := g.page
	if old == nil || next == nil || g.continuous || req.Refresh || req.ScrollRows || req.SourceRow != 0 ||
		g.stale || old.Stale || next.Stale || old.Name != next.Name || old.PreviewID != next.PreviewID ||
		old.QueryVersion != next.QueryVersion || !sameGridQuery(g.request, req) {
		return false
	}
	if old.Offset != req.Offset || old.Offset != next.Offset || old.ColumnOffset == next.ColumnOffset ||
		req.ColumnOffset != next.ColumnOffset || len(next.Columns) == 0 ||
		len(old.Rows) == 0 || len(old.Rows) != len(next.Rows) || old.Total != next.Total || old.TotalColumns != next.TotalColumns {
		return false
	}
	if (old.SourceTotal == nil) != (next.SourceTotal == nil) || old.SourceTotal != nil && *old.SourceTotal != *next.SourceTotal ||
		!gridCatalogRowNames(old, next) {
		return false
	}
	return sameGridColumnValues(old, next)
}

// An explicit horizontal click in continuous mode can shift both axes.
// Compare only their shared rows, including values provided by frozen pins.
func sameGridColumnValues(old, next *datasession.Table) bool {
	first := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	if first >= end {
		return false
	}
	for i := range gridFieldCount(old) {
		before := i + 1
		n := gridFieldNumber(old, before)
		after := n - next.ColumnOffset
		if after < 1 || after > len(next.Columns) {
			after = 0
			for j, pin := range next.PinColumns {
				if pin.Column == n {
					after = len(next.Columns) + j + 1
					break
				}
			}
			if after == 0 {
				continue
			}
		}
		if gridField(old, before) != gridField(next, after) {
			return false
		}
		for row := first; row < end; row++ {
			x, ok := gridFieldValue(old, row-old.Offset, before)
			y, loaded := gridFieldValue(next, row-next.Offset, after)
			if !ok || !loaded || !gridResultCellEqual(x, y) {
				return false
			}
		}
	}
	return true
}
