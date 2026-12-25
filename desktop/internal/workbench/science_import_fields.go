package workbench

import "github.com/caovc/openide/desktop/internal/datasession"

func (d *scienceImportDraft) emptySelection() bool {
	return d.projection.count == 0 && (d.db != nil || len(d.projection.checked) != 0)
}

// Only checked fields enter the sample grid. The type list needs the full
// schema so a user can re-enable a field without rereading a different file.
func (d *scienceImportDraft) acceptSourceColumns(sample *datasession.ImportPreview) bool {
	if scienceImportSource(d.path) == importHaven {
		d.columns = sample.Columns
		return true
	}
	v := &d.projection
	if len(sample.SourceColumns) == 0 {
		if v.count != len(v.checked) {
			return false
		}
		reset := len(d.columns) != len(sample.Columns) || len(v.checked) != len(sample.Columns)
		for i, col := range sample.Columns {
			if reset || col.Name != d.columns[i].Name {
				reset = true
				break
			}
		}
		d.columns = sample.Columns
		if reset {
			d.resetSelection(-1, len(d.columns))
		}
		return true
	}
	if len(sample.SourceColumns) != len(d.columns) || len(v.checked) != len(d.columns) ||
		v.count != len(sample.Columns) || v.count == len(d.columns) {
		return false
	}
	j := 0
	for i, col := range sample.SourceColumns {
		if col.Name != d.columns[i].Name {
			return false
		}
		if v.checked[i] {
			if j >= len(sample.Columns) || sample.Columns[j] != col {
				return false
			}
			j++
		}
	}
	if j != len(sample.Columns) {
		return false
	}
	d.columns = sample.SourceColumns
	return true
}
