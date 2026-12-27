package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Keep the normal table's remembered scope unchanged. A slice is strictly
// local to the accepted page, including for SAS and unnamed R previews.
func (a *App) gridSliceExportAction(menu *ui.MenuItems, g *scienceGrid) {
	disabled := !g.appliedSliceReady() || g.export.pending != nil || g.export.result != nil
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.slice.export")).Icon(icons.Download).
		Description(i18n.Shared(g.language, "desktop.science.grid.slice.exportHint")).Disabled(disabled).Clicked() && !disabled {
		a.performed("science.grid.exportPreview", surfaceMenu)
		p := &g.export.preview
		p.open, p.page, p.slice, p.askedSchema = true, g.page, g.slice.view, false
	}
}

func (g *scienceGrid) exportAxesCurrent(slice *gridPreviewTable) bool {
	if slice == nil {
		return !g.slice.on
	}
	return g.slice.view == slice && g.appliedSliceReady()
}

// Convert both axes to page positions only after verifying the page and the
// applied view. Copy each vector so the native save dialog can outlive the
// preview. The regular writer keeps escaping, formula protection, row names,
// missing-value checks and the file replacement guard identical.
func (g *scienceGrid) sliceExportSelection(labels, names bool) *gridSelection {
	rows := make([]int, len(g.slice.rows))
	for i, r := range g.slice.rows {
		rows[i] = r - 1 - g.page.Offset
	}
	cols := make([]int, len(g.slice.cols))
	for i, c := range g.slice.cols {
		cols[i] = c - g.page.ColumnOffset
	}
	return &gridSelection{
		slice: true, page: g.page, rows: rows, end: len(cols), order: &gridCellOrder{columns: cols},
		labels: labels, includeRowNames: names, distinguishEmpty: g.export.distinguishEmpty, markMissing: g.export.markMissing,
	}
}
