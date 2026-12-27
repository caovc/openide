package workbench

import (
	"cmp"
	"slices"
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

// A match carries just enough metadata for list navigation and accessible
// labels. Local is zero for a catalog entry. Resolve projected fields and
// cell values when a row becomes visible, never from a previous record.
type gridRecordMatch struct {
	number, local int
	name          string
}

type gridRecordIndex struct {
	query   string
	schema  *datasession.Column
	keys    []gridOverviewKey
	matches []gridRecordMatch
	resync  bool
}

func (g *scienceGrid) recordMatches() []gridRecordMatch {
	d := &g.detail
	query := d.search.Text()
	if d.search.GetEditor().CompositionActive() {
		query = d.index.query
	}
	return g.matchRecordColumns(query)
}

// A nonempty search can use the accepted dictionary. Its columns are
// immutable, whereas visible pins can change as the same page is displayed.
// Recheck the small local window and pins, cache only the catalog search.
func (g *scienceGrid) matchRecordColumns(query string) []gridRecordMatch {
	if g == nil || g.page == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	cache := &g.detail.index
	var schema *datasession.Column
	count := gridFieldCount(g.page)
	if query != "" && gridCatalogMatches(g.catalog.columns, g.page) {
		schema = &g.catalog.columns[0]
		count = len(g.catalog.columns)
		if cache.schema == schema && cache.query == query {
			return cache.matches
		}
	}
	if cache.query != query || cache.schema != schema || cache.matches == nil {
		cache.resync = true
	}
	if cache.schema != schema {
		cache.matches, cache.keys = nil, nil
	}
	cache.query, cache.schema = query, schema
	cache.matches = cache.matches[:0]
	exact := 0
	if len(query) > 1 && query[0] == '#' && strings.Trim(query[1:], "0123456789") == "" {
		var err error
		exact, err = strconv.Atoi(query[1:])
		if err != nil || exact <= 0 {
			return nil
		}
		if schema != nil {
			if exact <= count {
				cache.matches = append(cache.matches, gridRecordMatch{number: exact, name: g.catalog.columns[exact-1].Name})
			}
			return cache.matches
		}
	}
	if cap(cache.matches) < count {
		cache.matches = make([]gridRecordMatch, 0, count)
	}
	folded := strings.ToLower(query)
	if schema != nil {
		keys := cache.keys
		if keys == nil {
			var retain bool
			keys, retain = lowercaseGridColumns(g.catalog.columns)
			if retain {
				cache.keys = keys
			}
		}
		for i, key := range keys {
			if strings.Contains(key.name, folded) || strings.Contains(key.label, folded) {
				cache.matches = append(cache.matches, gridRecordMatch{number: i + 1, name: g.catalog.columns[i].Name})
			}
		}
		return cache.matches
	}
	for i := range count {
		local := i + 1
		if g.projected(local) && !g.columnShown(local) {
			continue
		}
		col, number := gridField(g.page, local), gridFieldNumber(g.page, local)
		if exact > 0 {
			if number != exact {
				continue
			}
		} else if folded != "" && !strings.Contains(strings.ToLower(col.Name), folded) &&
			!strings.Contains(strings.ToLower(strings.TrimSpace(col.Label)), folded) {
			continue
		}
		cache.matches = append(cache.matches, gridRecordMatch{number: number, local: local, name: col.Name})
	}
	return cache.matches
}

func (g *scienceGrid) recordField(match gridRecordMatch) gridRecordField {
	number, local := match.number, match.local
	var col datasession.Column
	if local != 0 {
		col = gridField(g.page, local)
	} else {
		col = g.catalog.columns[number-1]
		local = number - g.page.ColumnOffset
		if local < 1 || local > len(g.page.Columns) {
			local = gridProjectedSlot(g.page, gridColumnPin{absolute: number, field: col})
			if local > 0 && !g.columnShown(local) {
				local = 0
			}
		}
	}
	col.Label = strings.TrimSpace(col.Label)
	field := gridRecordField{Column: col, Number: number, Local: local}
	if row := g.currentRow(); local > 0 && row >= 0 && row < g.Len() {
		raw, present := gridFieldValue(g.page, row, local)
		if !present {
			return field
		}
		field.Loaded = true
		if raw == nil {
			field.Missing = true
		} else {
			field.Value = *raw
		}
	}
	return field
}

// The list may have been narrowed by a name or label search. Compare
// absolute ordinals so repeated names and fields pinned from other windows
// cannot take the place of the chosen column.
func (g *scienceGrid) recordListIndex(column int) int {
	if column < 1 || g.page == nil || column > gridFieldCount(g.page) || g.projected(column) && !g.columnShown(column) {
		return -1
	}
	number := gridFieldNumber(g.page, column)
	g.recordMatches()
	return g.detail.index.position(number)
}

// Dictionary results are ordered by absolute position. A loaded window can
// also contain projected pins in user order, so only that short list needs a scan.
func (index *gridRecordIndex) position(number int) int {
	if index.schema != nil {
		if i, found := slices.BinarySearchFunc(index.matches, number, func(item gridRecordMatch, key int) int {
			return cmp.Compare(item.number, key)
		}); found {
			return i
		}
		return -1
	}
	for i, item := range index.matches {
		if item.number == number {
			return i
		}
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
	g.detail.read, g.detail.step, g.detail.pageFailed = nil, nil, false
	outside, number := g.detail.outside, g.detail.outsideNumber
	g.startCells(next, column, true)
	g.detail.outside, g.detail.outsideNumber = outside, number
	return true
}

// closeDetail returns to the cell that was current when the record opened.
func (g *scienceGrid) closeDetail() {
	row, column := g.detail.originRow, g.detail.originColumn
	g.inspecting = false
	g.detail = gridDetail{}
	if g.page == nil || column < 1 || row < 0 || row >= g.Len() || column >= len(g.columns) || g.projected(column) && !g.columnShown(column) {
		return
	}
	g.startCells(row, column, true)
}
