package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/ui"
)

// Filtering the visible rows does not change the projection. Only a check
// change invalidates the query and the previous overwrite confirmation.
type scienceImportProjection struct {
	table   int
	checked []bool
	count   int
	shown   []int
	query   string
}

func (d *scienceImportDraft) resetSelection(index, count int) {
	d.projection = scienceImportProjection{table: index, checked: make([]bool, count), count: count}
	for i := range d.projection.checked {
		d.projection.checked[i] = true
	}
	d.filterColumns("")
}

func (d *scienceImportDraft) chooseTable(index int) {
	table := d.db.Tables[index]
	d.expanded, d.table = index, table.Name
	d.resetSelection(index, len(table.Columns))
	d.showSQL = false
	d.projectionRevision++
}

// Build a visible index on text edits only. The stable tree keys still
// use the positions in the original SQLite catalog, including after search.
func (d *scienceImportDraft) filterColumns(query string) {
	v := &d.projection
	v.query, v.shown = query, v.shown[:0]
	term := strings.ToLower(strings.TrimSpace(query))
	columns := d.columns
	if d.db != nil {
		columns = d.db.Tables[v.table].Columns
	}
	for i, column := range columns {
		if term == "" || strings.Contains(strings.ToLower(column.Name), term) {
			v.shown = append(v.shown, i)
		}
	}
	if d.db == nil {
		d.fields = ui.ListState{}
		return
	}
	d.expanded = v.table
	d.catalog = ui.TreeState{}
	d.catalog.ScrollTo(v.table, ui.ListStart)
}

func (d *scienceImportDraft) checkColumn(index int, checked bool) {
	v := &d.projection
	if index < 0 || index >= len(v.checked) || v.checked[index] == checked {
		return
	}
	v.checked[index] = checked
	if checked {
		v.count++
	} else {
		v.count--
	}
	d.projectionRevision++
}

// The count covers the whole table. The buttons act on filtered rows only.
func (v *scienceImportProjection) visibleChecks() int {
	if len(v.shown) == len(v.checked) {
		return v.count
	}
	n := 0
	for _, i := range v.shown {
		if v.checked[i] {
			n++
		}
	}
	return n
}

func (d *scienceImportDraft) checkShown(checked bool) {
	for _, index := range d.projection.shown {
		d.checkColumn(index, checked)
	}
	if d.db != nil {
		d.expanded = d.projection.table
	}
}

func (d *scienceImportDraft) selectedColumns() []string {
	v := &d.projection
	if d.db == nil || v.table < 0 || v.table >= len(d.db.Tables) || v.count == 0 {
		return nil
	}
	table := d.db.Tables[v.table]
	if table.Name != d.table || len(v.checked) != len(table.Columns) {
		return nil
	}
	names := make([]string, 0, v.count)
	for i, checked := range v.checked {
		if checked {
			names = append(names, table.Columns[i].Name)
		}
	}
	return names
}

// A response for another table, column set or ordering is never safe to
// show next to the current selection, even on the same connection.
func (d *scienceImportDraft) matchesSQLitePreview(sample *datasession.ImportPreview) bool {
	if d.db == nil || sample.Connection != d.db.ID || sample.Table != d.table || sample.SQL == "" {
		return false
	}
	names := d.selectedColumns()
	if len(names) != len(sample.Columns) {
		return false
	}
	for i, name := range names {
		if sample.Columns[i].Name != name {
			return false
		}
	}
	return true
}

func (d *scienceImportDraft) copyExpression() string {
	if !d.ready() {
		return ""
	}
	if d.showSQL && d.db != nil {
		return d.preview.SQL
	}
	return d.preview.Code
}
