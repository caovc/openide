package workbench

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// A dictionary belongs to its accepted page. Only the display preference
// can outlive a row or column window, keyed by absolute position and schema.
type gridValueLabels struct {
	fields []*datasession.ValueLabels
	shown  map[int]datasession.Column
}

func gridLabelFields(page *datasession.Table) []*datasession.ValueLabels {
	if page == nil || len(page.ValueLabels) == 0 || len(page.ValueLabels) > len(page.Columns) {
		return nil
	}
	fields := make([]*datasession.ValueLabels, len(page.Columns)+1)
	for index := range page.ValueLabels {
		field := &page.ValueLabels[index]
		local := field.Column - page.ColumnOffset
		if local < 1 || local >= len(fields) || fields[local] != nil {
			return nil
		}
		if gridValidLabelField(page, local, field) {
			fields[local] = field
		}
	}
	return fields
}

func gridValidLabelField(page *datasession.Table, local int, field *datasession.ValueLabels) bool {
	kind := page.Columns[local-1].Type
	if kind != "haven_labelled" && kind != "haven_labelled_spss" ||
		len(field.Entries) > 256 || len(field.MissingValues) > 3 ||
		len(field.MissingRange) != 0 && len(field.MissingRange) != 2 ||
		len(field.Entries) != 0 && len(field.Codes) != len(page.Rows) ||
		len(field.Entries) == 0 && len(field.Codes) != 0 {
		return false
	}
	for _, entry := range field.Entries {
		if len(entry.Code) > 512 || len(entry.Label) == 0 || len(entry.Label) > 512 {
			return false
		}
	}
	for _, group := range [][]string{field.MissingValues, field.MissingRange} {
		for _, code := range group {
			if len(code) > 512 {
				return false
			}
		}
	}
	for _, code := range field.Codes {
		if code < 0 || code > len(field.Entries) {
			return false
		}
	}
	last := 0
	for _, missing := range field.UserMissing {
		if kind != "haven_labelled_spss" || missing.Row <= last || missing.Row > len(page.Rows) ||
			len(missing.Code) > 512 || len(page.Rows[missing.Row-1]) < local || page.Rows[missing.Row-1][local-1] != nil {
			return false
		}
		if len(field.Codes) != 0 {
			id := field.Codes[missing.Row-1]
			if id > 0 && (field.Entries[id-1].Missing || field.Entries[id-1].Code != missing.Code) {
				return false
			}
		}
		last = missing.Row
	}
	return true
}

func (g *scienceGrid) loadValueLabels(page *datasession.Table, reset bool) {
	state := &g.valueLabels
	state.fields = gridLabelFields(page)
	if reset {
		state.shown = nil
		return
	}
	for absolute, expected := range state.shown {
		local := absolute - page.ColumnOffset
		if absolute > page.TotalColumns || local >= 1 && local <= len(page.Columns) &&
			(page.Columns[local-1] != expected || !g.hasValueLabels(local)) {
			delete(state.shown, absolute)
		}
	}
}

func (g *scienceGrid) valueLabelField(column int) *datasession.ValueLabels {
	if column < 1 || column >= len(g.valueLabels.fields) {
		return nil
	}
	return g.valueLabels.fields[column]
}

func (g *scienceGrid) hasValueLabels(column int) bool {
	field := g.valueLabelField(column)
	return field != nil && (len(field.Entries) > 0 || len(field.MissingValues) > 0 ||
		len(field.MissingRange) > 0 || len(field.UserMissing) > 0)
}

func (g *scienceGrid) showingValueLabels(column int) bool {
	if len(g.valueLabels.shown) == 0 || g.projected(column) {
		return false
	}
	_, shown := g.valueLabels.shown[column+g.page.ColumnOffset]
	return shown
}

func (g *scienceGrid) toggleValueLabels(column int) {
	if !g.hasValueLabels(column) {
		return
	}
	absolute := column + g.page.ColumnOffset
	if g.showingValueLabels(column) {
		delete(g.valueLabels.shown, absolute)
	} else {
		if g.valueLabels.shown == nil {
			g.valueLabels.shown = make(map[int]datasession.Column)
		}
		g.valueLabels.shown[absolute] = g.page.Columns[column-1]
	}
	g.previews = make([][]string, g.Len())
	g.measured = false
}

func gridLabelCode(code string, missing, character bool) string {
	if character && !missing {
		return strconv.Quote(code)
	}
	return code
}

// Look up page-row indexes assigned from the stored R vector. Formatted
// doubles can coincide, and a user-defined missing code has no raw text.
func (g *scienceGrid) valueLabelText(row, column int) (string, bool) {
	field := g.valueLabelField(column)
	if field == nil || row < 0 || row >= g.Len() {
		return "", false
	}
	character := g.page.Columns[column-1].Storage == "character"
	text := ""
	if len(field.Codes) != 0 {
		if id := field.Codes[row]; id > 0 {
			entry := field.Entries[id-1]
			text = gridLabelCode(entry.Code, entry.Missing, character) + " · " + entry.Label
		}
	}
	if len(field.UserMissing) != 0 && g.raw(row, column) == nil {
		index, user := slices.BinarySearchFunc(field.UserMissing, row+1, func(item datasession.ValueMissing, target int) int {
			return cmp.Compare(item.Row, target)
		})
		if user {
			if text == "" {
				text = gridLabelCode(field.UserMissing[index].Code, false, character)
			}
			return text + " · " + i18n.Shared(g.language, "desktop.science.grid.valueLabels.user"), true
		}
	}
	return text, false
}

func (g *scienceGrid) displayedValueLabel(row, column int) string {
	if g.showingValueLabels(column) {
		if text, _ := g.valueLabelText(row, column); text != "" {
			return gridText(text)
		}
	}
	return ""
}

// Adjacent row windows carry the same column dictionary, but indexes and
// SPSS missing rows refer to just one window. Slice both sides when the
// scroll buffer evicts rows. An unavailable or changed dictionary cannot
// be applied to an earlier window, even if its rendered cells compare equal.
func (g *scienceGrid) mergedValueLabels(part *datasession.Table, start, end int) ([]datasession.ValueLabels, bool) {
	old := g.page
	if len(old.ValueLabels) == 0 && len(part.ValueLabels) == 0 {
		return nil, true
	}
	first, second := old, part
	left, right := g.valueLabels.fields, gridLabelFields(part)
	if part.Offset < old.Offset {
		first, second, left, right = part, old, right, left
	}
	if first.Offset+len(first.Rows) != second.Offset || len(left) != len(right) || len(left) == 0 {
		return nil, false
	}
	fields := make([]datasession.ValueLabels, 0, len(old.ValueLabels))
	reuse := true
	for i, a := range left {
		b := right[i]
		if a == nil && b == nil {
			continue
		}
		if a == nil || b == nil || a.Truncated != b.Truncated || !slices.Equal(a.Entries, b.Entries) ||
			!slices.Equal(a.MissingValues, b.MissingValues) || !slices.Equal(a.MissingRange, b.MissingRange) {
			fields = append(fields, datasession.ValueLabels{Column: old.ColumnOffset + i, Truncated: true})
			reuse = false
			continue
		}
		merged := *a
		merged.Codes, merged.UserMissing = nil, nil
		if len(a.Entries) != 0 {
			merged.Codes = make([]int, end-start)
		}
		add := func(page *datasession.Table, field *datasession.ValueLabels) {
			from, to := max(page.Offset, start), min(page.Offset+len(page.Rows), end)
			if from >= to {
				return
			}
			if len(merged.Codes) != 0 {
				copy(merged.Codes[from-start:], field.Codes[from-page.Offset:to-page.Offset])
			}
			for _, item := range field.UserMissing {
				item.Row += page.Offset - start
				if item.Row >= 1 && item.Row <= end-start {
					merged.UserMissing = append(merged.UserMissing, item)
				}
			}
		}
		add(first, a)
		add(second, b)
		fields = append(fields, merged)
	}
	return fields, reuse
}
