package workbench

import (
	"slices"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// A read belongs to one open record, not to the catalog or grid page. The
// catalog keeps the pending read until its reply so a closed record can never
// turn the one-row result into a column-window jump.
type gridRecordRead struct {
	gridTextPage
	client           *datasession.Client
	page             *datasession.Table
	row, number      int
	search           string
	field            datasession.Column
	value            *string
	structure        string
	drillToken       string
	drillKind        string
	sourceRow        int
	verified, failed bool
}

func (r *gridRecordRead) displayText() *string {
	if r.structure != "" {
		return &r.structure
	}
	return r.value
}

// Nested fields cannot be verified by projecting them alongside anonymous
// records. A child path must address a source row, never a result offset.
func (g *scienceGrid) recordSourceRow(row int) int {
	page := g.page
	if page == nil || page.PreviewID != "" || row < 0 || row >= len(page.Rows) || len(page.SourceRows) != len(page.Rows) {
		return 0
	}
	source := page.SourceRows[row]
	if source < 1 || page.SourceTotal != nil && source > *page.SourceTotal {
		return 0
	}
	return source
}

func (g *scienceGrid) recordReadCurrent(r *gridRecordRead) bool {
	d := &g.detail
	return r != nil && d.read == r && g.inspecting && d.outside && !g.stale &&
		g.page == r.page && !r.page.Stale && g.currentRow() == r.row && d.outsideNumber == r.number && d.search.Text() == r.search &&
		r.number > 0 && r.number <= len(g.catalog.columns) && r.field == g.catalog.columns[r.number-1] &&
		(!r.field.Nested || r.sourceRow == g.recordSourceRow(r.row))
}

// Providers without source-row identities can return the requested value
// alongside this row's original fields in one read. Require a complete
// result and a unique row before doing that. Bounded comparison happens
// only on an explicit load, never while scrolling or editing the search.
func uniqueGridRecord(page *datasession.Table, row int) bool {
	if page.PinVersion != 1 || page.Offset != 0 || len(page.Rows) != page.Total || len(page.Columns) == 0 ||
		len(page.Columns) >= 100 || len(page.Rows[row]) != len(page.Columns) {
		return false
	}
	remaining := 1 << 20
	for i, values := range page.Rows {
		if i == row {
			continue
		}
		if len(values) != len(page.Columns) {
			return false
		}
		for _, v := range values {
			if v != nil {
				remaining -= len(*v)
				if remaining < 0 {
					return false
				}
			}
		}
		if slices.EqualFunc(values, page.Rows[row], gridResultCellEqual) {
			return false
		}
	}
	return true
}

func (g *scienceGrid) recordReadRequest(client *datasession.Client) (datasession.Request, bool) {
	d, page := &g.detail, g.page
	n, row := d.outsideNumber, g.currentRow()
	if client == nil || !g.inspecting || !d.outside || g.stale || page == nil || page.Stale || g.catalog.token != 0 || g.scrollPending() ||
		row < 0 || row >= len(page.Rows) || n < 1 || n > len(g.catalog.columns) || !gridCatalogMatches(g.catalog.columns, page) {
		return datasession.Request{}, false
	}
	if _, loaded := queryPageColumn(page, n); loaded {
		return datasession.Request{}, false
	}
	read := &gridRecordRead{page: page, client: client, row: row, number: n, search: d.search.Text(), field: g.catalog.columns[n-1]}
	d.read = read
	if read.field.Nested {
		read.sourceRow = g.recordSourceRow(row)
		if read.sourceRow == 0 {
			return datasession.Request{}, false
		}
	}
	base := g.request
	req := datasession.Request{
		Op: "table", Name: page.Name, PreviewID: page.PreviewID, Silent: true, StableOnly: true,
		Environment: base.Environment, ObjectPath: slices.Clone(base.ObjectPath), ObjectMembers: slices.Clone(base.ObjectMembers), ObjectKey: base.ObjectKey,
		Query: base.Query, Filters: cloneQueryFilters(base.Filters), SortColumn: base.SortColumn, Descending: base.Descending, SortKeys: slices.Clone(base.SortKeys),
		Offset: page.Offset + row, Limit: 1, ColumnOffset: n - 1, ColumnLimit: 1,
	}
	if req.PreviewID == "" {
		guards, rejected := g.refreshColumns()
		if len(rejected) != 0 {
			return datasession.Request{}, false
		}
		req.ColumnGuards = guards
	}
	switch {
	case len(page.SourceRows) > 0:
		if len(page.SourceRows) != len(page.Rows) || page.SourceRows[row] < 1 {
			return datasession.Request{}, false
		}
	case len(page.RowNames) > 0:
		// A label unique in this window may identify another row outside it.
		if page.Offset != 0 || len(page.Rows) != page.Total || len(page.RowNames) != len(page.Rows) || page.RowNames[row] == "" ||
			slices.Contains(page.RowNames[:row], page.RowNames[row]) || slices.Contains(page.RowNames[row+1:], page.RowNames[row]) {
			return datasession.Request{}, false
		}
	default:
		if read.field.Ambiguous || !uniqueGridRecord(page, row) {
			return datasession.Request{}, false
		}
		req.ColumnOffset, req.ColumnLimit = page.ColumnOffset, len(page.Columns)
		req.PinColumns = []datasession.PinRequest{{Column: n, Field: read.field}}
	}
	req.CatalogToken = nextCatalogToken.Add(1)
	g.catalog.token, g.catalog.record = req.CatalogToken, read
	return req, true
}

func (g *scienceGrid) receiveRecordRead(read *gridRecordRead, req datasession.Request, reply datasession.Response) {
	if !g.recordReadCurrent(read) {
		return
	}
	if !reply.OK || reply.Error != "" || reply.Interrupted {
		read.failed = true
		return
	}
	old, next := read.page, reply.Table
	if req.Op != "table" || !gridCatalogMatches(g.catalog.columns, next) || !gridCatalogMatches(g.catalog.columns, old) ||
		next.Name != old.Name || next.PreviewID != old.PreviewID || next.Stale || next.Total != old.Total ||
		next.QueryVersion != old.QueryVersion || len(next.RejectedColumns) > 0 || next.Offset != old.Offset+read.row ||
		len(next.Rows) != 1 || len(next.Rows[0]) != len(next.Columns) || !gridCatalogRowNames(old, next) ||
		(old.SourceTotal == nil) != (next.SourceTotal == nil) || old.SourceTotal != nil && *old.SourceTotal != *next.SourceTotal {
		return
	}
	if len(old.SourceRows) == 0 && len(old.RowNames) == 0 {
		if read.field.Nested || next.PinVersion != 1 || next.ColumnOffset != old.ColumnOffset || !slices.Equal(old.Columns, next.Columns) ||
			!slices.EqualFunc(old.Rows[read.row], next.Rows[0], gridResultCellEqual) || len(next.PinColumns) != 1 {
			return
		}
		projection := next.PinColumns[0]
		if projection.Column != read.number || projection.Field != read.field || len(projection.Values) != 1 {
			return
		}
		read.value = projection.Values[0]
	} else {
		if next.ColumnOffset != read.number-1 || len(next.Columns) != 1 || next.Columns[0] != read.field {
			return
		}
		if read.field.Nested {
			// The first nested column may be outside the main window. Keep
			// the token specific to this read and leave the page untouched.
			if read.sourceRow == 0 || len(next.SourceRows) != 1 || next.SourceRows[0] != read.sourceRow ||
				old.DrillToken != "" && old.DrillToken != next.DrillToken || len(next.CellDetails) > 1 {
				return
			}
			if len(next.CellDetails) == 1 {
				detail := next.CellDetails[0]
				// R may attach a typed structure to NA_integer_ or
				// NA_character_. Neither missing scalar can have children.
				if detail.Row != 1 || detail.Column != 1 || next.Rows[0][0] == nil && detail.DrillKind != "" {
					return
				}
				read.structure = detail.Text
				if next.DrillToken != "" && gridDrillKind(detail.DrillKind) {
					read.drillToken, read.drillKind = next.DrillToken, detail.DrillKind
				} else if detail.DrillKind == gridDrillUnverified {
					read.drillKind = gridDrillUnverified
				}
			}
		}
		read.value = next.Rows[0][0]
	}
	read.verified = true
	if text := read.displayText(); text != nil && *text != "" {
		read.load(*text, 0)
	}
}
