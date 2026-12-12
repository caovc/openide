package workbench

import (
	"encoding/json"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations/bridge"
)

// Defaults and review text come from the same private request that the user
// can authorize once. Keep empty comparison strings and ascending sort flags
// explicit even though the interpreter protocol omits those zero values.
func prepareScienceAgentTable(r *datasession.Request, show bool) (string, error) {
	r.Op, r.Silent = "table", !show
	if r.Limit == 0 {
		r.Limit = 100
	}
	if r.ColumnLimit == 0 {
		r.ColumnLimit = 30
	}
	// Keep the name and requested page above potentially long value lists.
	review := struct {
		Name         string           `json:"name"`
		Show         bool             `json:"show"`
		Offset       int              `json:"offset"`
		Limit        int              `json:"limit"`
		ColumnOffset int              `json:"columnOffset"`
		ColumnLimit  int              `json:"columnLimit"`
		Query        string           `json:"query"`
		SortColumn   int              `json:"sortColumn"`
		Descending   bool             `json:"descending"`
		SortKeys     []map[string]any `json:"sortKeys,omitempty"`
		Filters      []map[string]any `json:"filters,omitempty"`
	}{
		Name: r.Name, Show: show, Offset: r.Offset, Limit: r.Limit, ColumnOffset: r.ColumnOffset, ColumnLimit: r.ColumnLimit,
		Query: r.Query, SortColumn: r.SortColumn, Descending: r.Descending,
	}
	for _, key := range r.SortKeys {
		review.SortKeys = append(review.SortKeys, map[string]any{"column": key.Column, "descending": key.Descending})
	}
	for _, filter := range r.Filters {
		rule := map[string]any{"column": filter.Column, "op": filter.Op}
		switch filter.Op {
		case "missing", "present":
		case "in", "not_in":
			rule["values"] = filter.Values
		case "between":
			rule["value"], rule["upper"] = filter.Value, filter.Upper
		default:
			rule["value"] = filter.Value
		}
		review.Filters = append(review.Filters, rule)
	}
	details, err := json.MarshalIndent(review, "", "  ")
	if err != nil {
		return "", bridge.ErrInvalid
	}
	return string(details), nil
}

// A refresh may fall back to an unfiltered page when column identities
// change. Such a reply, a preview or a different range cannot fulfil a
// named read. Only an empty trailing page may clamp a requested offset.
func validScienceAgentPage(req datasession.Request, page *datasession.Table) bool {
	if page == nil || page.Name != req.Name || page.PreviewID != "" || page.Stale || len(page.RejectedColumns) != 0 ||
		page.Total < 0 || page.TotalColumns < 0 || req.SortColumn > page.TotalColumns ||
		page.Offset != min(req.Offset, page.Total) || page.ColumnOffset != min(req.ColumnOffset, page.TotalColumns) ||
		len(page.Rows) > min(req.Limit, page.Total-page.Offset) || len(page.Columns) > min(req.ColumnLimit, page.TotalColumns-page.ColumnOffset) ||
		len(page.RowNames) > 0 && len(page.RowNames) != len(page.Rows) {
		return false
	}
	// A successful, correctly sized page from an older bridge may still
	// contain unfiltered records. Require an explicit protocol capability.
	if (len(req.Filters) > 0 || len(req.SortKeys) > 0 || req.Query != "" || req.SortColumn > 0) && page.QueryVersion != 1 {
		return false
	}
	for _, key := range req.SortKeys {
		if key.Column > page.TotalColumns {
			return false
		}
	}
	for _, rule := range req.Filters {
		if rule.Column > page.TotalColumns {
			return false
		}
	}
	for _, row := range page.Rows {
		if len(row) != len(page.Columns) {
			return false
		}
	}
	for _, detail := range page.CellDetails {
		if detail.Row < 1 || detail.Row > len(page.Rows) || detail.Column < 1 || detail.Column > len(page.Columns) {
			return false
		}
	}
	return true
}

// Project just the authorized page. In particular, a filtered read never
// grants the source table's unfiltered row count or editor refresh state.
func scienceAgentPageResult(page *datasession.Table) *datasession.Table {
	return &datasession.Table{
		Name: page.Name, Columns: page.Columns, Rows: page.Rows,
		// Expanded details can include a child's rows outside the displayed
		// cells. Keep the approved summary and leave expansion in the IDE.
		RowNames: page.RowNames,
		Offset: page.Offset, ColumnOffset: page.ColumnOffset, Total: page.Total, TotalColumns: page.TotalColumns,
	}
}
