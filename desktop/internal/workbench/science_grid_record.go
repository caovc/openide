package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// A record field is one column of the open row. Local is the 1-based index
// inside the loaded window, or 0 when that column is only known from the
// catalog. Value is set only for a loaded cell; an unread column stays empty
// instead of borrowing another row or another window.
type gridRecordField struct {
	Column          datasession.Column
	Number          int
	Local           int
	Value           string
	Loaded, Missing bool
}

// recordFields matches column names and labels. An empty query stays inside
// the loaded window. A catalog that still describes this page can name
// columns outside that window, but it does not supply their values.
func (g *scienceGrid) recordFields(query string) []gridRecordField {
	if g == nil || g.page == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	columns, offset := g.page.Columns, g.page.ColumnOffset
	if query != "" && gridCatalogMatches(g.catalog.columns, g.page) {
		columns, offset = g.catalog.columns, 0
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
	for index, col := range columns {
		number := offset + index + 1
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
		col.Label = strings.TrimSpace(col.Label)
		field := gridRecordField{Column: col, Number: number}
		local := number - g.page.ColumnOffset - 1
		if local >= 0 && local < len(g.page.Columns) {
			field.Local = local + 1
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
	outside, number := g.detail.outside, g.detail.outsideNumber
	g.startCells(next, column, true)
	g.detail.outside, g.detail.outsideNumber = outside, number
	return true
}

// closeDetail returns to the cell that was current when the record opened.
func (g *scienceGrid) closeDetail() {
	row, column := g.detail.originRow, g.detail.originColumn
	g.inspecting = false
	g.detail.outside = false
	g.detail.outsideNumber = 0
	if g.page == nil || column < 1 || row < 0 || row >= g.Len() || column >= len(g.columns) {
		return
	}
	g.startCells(row, column, true)
}
