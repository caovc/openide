package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// A record field is one column of the open row. Local is the 1-based index
// of a loaded field or pinned reference, or 0 when the field is only in the
// catalog. Value is set only for a loaded cell; an unread column stays empty
// instead of borrowing another row or another window.
type gridRecordField struct {
	Column          datasession.Column
	Number          int
	Local           int
	Value           string
	Loaded, Missing bool
}

// recordFields matches names and labels. Without a query, list the loaded
// window and active references. The catalog can name other fields but never
// supplies their values.
func (g *scienceGrid) recordFields(query string) []gridRecordField {
	if g == nil || g.page == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	catalog := query != "" && gridCatalogMatches(g.catalog.columns, g.page)
	count := gridFieldCount(g.page)
	if catalog {
		count = len(g.catalog.columns)
	}
	folded := strings.ToLower(query)
	exact := 0
	if len(folded) > 1 && folded[0] == '#' && strings.Trim(folded[1:], "0123456789") == "" {
		exact, _ = strconv.Atoi(folded[1:])
		if exact <= 0 {
			return nil
		}
	}
	row := g.currentRow()
	var out []gridRecordField
	for index := range count {
		var col datasession.Column
		var number int
		local := index + 1
		if catalog {
			number = index + 1
			col = g.catalog.columns[index]
			local = number - g.page.ColumnOffset
		} else {
			if g.projected(local) && !g.columnShown(local) {
				continue
			}
			col = gridField(g.page, local)
			number = gridFieldNumber(g.page, local)
		}
		if query != "" {
			if exact > 0 {
				if number != exact {
					continue
				}
			} else if !strings.Contains(strings.ToLower(col.Name), folded) &&
				!strings.Contains(strings.ToLower(strings.TrimSpace(col.Label)), folded) {
				continue
			}
		}
		if catalog && (local < 1 || local > len(g.page.Columns)) {
			local = gridProjectedSlot(g.page, gridColumnPin{absolute: number, field: col})
			if local > 0 && !g.columnShown(local) {
				local = 0
			}
		}
		col.Label = strings.TrimSpace(col.Label)
		field := gridRecordField{Column: col, Number: number}
		if local > 0 {
			field.Local = local
			if row >= 0 && row < g.Len() {
				field.Loaded = true
				if raw := g.raw(row, field.Local); raw == nil {
					field.Missing = true
				} else {
					field.Value = *raw
				}
			}
		}
		out = append(out, field)
	}
	return out
}

// recordListIndex is the field list row for a loaded column. A name search
// drops columns that did not match, so the row is not the page index.
func (g *scienceGrid) recordListIndex(column int) int {
	if column < 1 {
		return -1
	}
	for i, field := range g.recordFields(g.detail.search.Text()) {
		if field.Local == column {
			return i
		}
	}
	if strings.TrimSpace(g.detail.search.Text()) == "" {
		return column - 1
	}
	return -1
}

// stepRecord moves one loaded row. That order is the accepted sort, so the
// neighbor is the previous or next record without a new query.
func (g *scienceGrid) stepRecord(delta int) bool {
	if !g.inspecting || g.stale || g.page == nil || delta == 0 || g.Len() == 0 {
		return false
	}
	row := g.currentRow()
	next := row + delta
	if row < 0 || next < 0 || next >= g.Len() {
		return false
	}
	column := g.active
	if column < 1 || column >= len(g.columns) {
		column = 1
	}
	g.detail.read = nil
	outside, number := g.detail.outside, g.detail.outsideNumber
	g.startCells(next, column, true)
	g.detail.outside, g.detail.outsideNumber = outside, number
	return true
}

// closeDetail returns to the cell that was current when the record opened.
func (g *scienceGrid) closeDetail() {
	row, column := g.detail.originRow, g.detail.originColumn
	g.inspecting = false
	g.detail.read = nil
	g.detail.outside = false
	g.detail.outsideNumber = 0
	if g.page == nil || column < 1 || row < 0 || row >= g.Len() || column >= len(g.columns) || g.projected(column) && !g.columnShown(column) {
		return
	}
	g.startCells(row, column, true)
}
