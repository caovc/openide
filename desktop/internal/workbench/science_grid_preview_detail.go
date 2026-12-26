package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep the preview table mounted behind the dialog so neither its cursor
// nor its scroll position has to be reconstructed from source coordinates.
type gridPreviewDetail struct {
	gridTextPage
	open                             bool
	view                             *gridPreviewTable
	row, column                      int
	location, compactLocation, field string
}

func (s gridPreviewRows) openDetail(row, column int) {
	g := s.grid
	d := &gridPreviewDetail{open: true, view: s.view, row: row, column: column}
	var r, c int
	if g.slice.on {
		r, c = g.slice.rows[row], g.slice.cols[column-1]
		d.field = s.view.columns[column].Title
	} else {
		t := &g.transpose
		r, c = t.rowFirst+column-1, t.colFirst+row
		if t.order != nil {
			c = t.order.position(t.colFirst, row)
		}
		d.field = t.lines[row].title
	}
	sourceRow, sourceColumn := strconv.Itoa(r), strconv.Itoa(c)
	d.location = i18n.SharedFormat(g.language, "desktop.science.grid.compare.location", map[string]string{"row": sourceRow, "column": sourceColumn})
	d.compactLocation = i18n.SharedFormat(g.language, "desktop.science.grid.detail.positionCompact", map[string]string{"row": sourceRow, "column": sourceColumn})
	if value, missing := s.value(row, column); !missing && value != "" {
		d.load(value, 0)
	}
	g.previewDetail = d
}

func (g *scienceGrid) closePreviewDetail() {
	if d := g.previewDetail; d != nil {
		*d = gridPreviewDetail{}
		g.previewDetail = nil
	}
}

func (d *gridPreviewDetail) current(g *scienceGrid) bool {
	source := gridPreviewRows{g, d.view}
	return g.previewDetail == d && d.open && d.view != nil && d.row >= 0 && d.row < source.Len() &&
		d.view.state.Selected() == d.row && d.view.active == d.column
}

func (a *App) gridPreviewDialog(c ui.C, g *scienceGrid, d *gridPreviewDetail) {
	if !d.current(g) {
		g.closePreviewDetail()
		return
	}
	source := gridPreviewRows{g, d.view}
	value, missing := source.value(d.row, d.column)
	title := i18n.Shared(g.language, "desktop.science.grid.preview.value")
	copyLabel := i18n.Shared(g.language, "desktop.science.grid.preview.copyOriginal")
	nested := source.nested(d.row, d.column)
	if nested {
		title = i18n.Shared(g.language, "desktop.science.grid.preview.summary")
		copyLabel = gridCopyCellLabel(g.language, true)
	}
	ui.Modal(c, &d.open, title, ui.ModalSpec{Width: 640, Height: 400}, func() {
		ui.Column(c.Part("body")).Fill().Gap(6).Clip().Children(func() {
			ui.Row(c.Part("source")).FillWidth().Height(28).PadRight(4).Gap(6).Items(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, d.field).MinWidth(0).Grow(1).Shrink(1).Bold().Ellipsis().EllipsisTooltip(true)
				if _, clicked := a.toolIconButton(c.Part("copy"), copyLabel, icons.Copy, false, missing); clicked && d.current(g) {
					a.copyScienceCell(g)
				}
			})
			location := d.location
			if c.Bounds().Width < 224 {
				location = d.compactLocation
			}
			ui.Wrap(c, location).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
				HitWith(ui.ID(c.Part("position")), d.location, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Value: location}).Tooltip(d.location).TooltipOn(ui.TooltipTop)
			if nested {
				notice := i18n.Shared(g.language, "desktop.science.grid.preview.summaryOnly")
				ui.Wrap(c, notice).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
					HitWith(ui.ID(c.Part("summary-only")), notice, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
			}
			if missing || value == "" {
				message := i18n.Shared(g.language, "desktop.scienceGrid.emptyString")
				if missing {
					message = i18n.Shared(g.language, "desktop.scienceGrid.missingValue")
				}
				ui.Wrap(c, message).FillWidth().Color(a.colors.Subtle)
				return
			}
			ui.Column(c.Part("text")).FillWidth().MinHeight(0).Grow(1).Clip().Background(a.colors.Editor).Children(func() {
				a.gridPagedText(c, &d.gridTextPage, value, d.field, nil)
			})
		})
	}, func() {
		if ui.Button(c.Part("close"), i18n.Shared(g.language, "ui.close")).Outline().Clicked() {
			d.open = false
		}
	})
	if !d.open {
		if source.current() {
			c.Canvas().RequestFocusOnce(d.view.state.Rows().At(d.row))
		}
		g.closePreviewDetail()
		c.Canvas().RequestFrame()
	}
}
