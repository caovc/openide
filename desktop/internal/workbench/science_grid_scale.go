package workbench

import (
	"math"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// One source column per grid. The endpoints and denominator never come
// from a loaded window. Only its current cells have cached intensities.
type gridColorScale struct {
	absolute         int
	field            datasession.Column
	rows, valid      int
	minimum, maximum float64
	levels           []float32
}

func (s *gridColorScale) level(raw *string) float32 {
	if raw == nil {
		return -1
	}
	v, ok := gridProfileNumber(*raw)
	if !ok || v < s.minimum || v > s.maximum {
		return -1
	}
	return gridNumericPosition(v, s.minimum, s.maximum)
}

// Both a heat map and a scatter plot can span both ends of binary64.
// Center constants and halve first when the full range would overflow.
func gridNumericPosition(v, minimum, maximum float64) float32 {
	if minimum == maximum {
		return 0.5
	}
	span := maximum - minimum
	if math.IsInf(span, 0) {
		return float32((v/2 - minimum/2) / (maximum/2 - minimum/2))
	}
	return float32((v - minimum) / span)
}

// Rebuild at page acceptance, never while drawing. Moving horizontally
// keeps the scale dormant until the same absolute field returns.
func (g *scienceGrid) refreshScale() {
	s, page := g.scale, g.page
	if s == nil {
		return
	}
	if page == nil || page.Stale || s.absolute > page.TotalColumns || page.SourceTotal != nil && *page.SourceTotal != s.rows {
		g.scale = nil
		return
	}
	local := s.absolute - page.ColumnOffset
	if local < 1 || local > len(page.Columns) {
		s.levels = nil
		return
	}
	if page.Columns[local-1] != s.field {
		g.scale = nil
		return
	}
	// Continuous scrolling replaces a bounded window repeatedly. Keep the
	// buffer for a window of the same size and overwrite every entry.
	if cap(s.levels) < len(page.Rows) {
		s.levels = make([]float32, len(page.Rows))
	} else {
		s.levels = s.levels[:len(page.Rows)]
	}
	for i := range s.levels {
		s.levels[i] = s.level(g.raw(i, local))
	}
}

func (g *scienceGrid) scaleColumn() int {
	if g.scale == nil || g.page == nil || g.stale || g.page.Stale {
		return 0
	}
	col := g.scale.absolute - g.page.ColumnOffset
	if col < 1 || col > len(g.page.Columns) || !g.columnShown(col) {
		return 0
	}
	return col
}

func (g *scienceGrid) enableScale(absolute int, r gridColumnRange) bool {
	if g.page == nil || g.stale || g.page.Stale || !r.hasEndpoints || r.truncated || r.failed ||
		r.valid < 1 || r.valid > r.rows || r.minimum > r.maximum || g.page.SourceTotal != nil && *g.page.SourceTotal != r.rows {
		return false
	}
	local := absolute - g.page.ColumnOffset
	if local < 1 || local > len(g.page.Columns) || gridKindOf(g.page.Columns[local-1]) != gridNumber {
		return false
	}
	g.scale = &gridColorScale{absolute: absolute, field: g.page.Columns[local-1], rows: r.rows, valid: r.valid, minimum: r.minimum, maximum: r.maximum}
	g.refreshScale()
	return g.scale != nil
}

// Header activation does not open the summary panel or start a second
// profile read. A separate token belongs to this accepted page only.
func (a *App) gridScaleMenu(menu *ui.MenuItems, g *scienceGrid, column int, send func(datasession.Request)) {
	if !a.gridProfileCanRead() || a.project.science.active() != &integrations.R || gridKindOf(g.page.Columns[column-1]) != gridNumber {
		return
	}
	if g.scaleColumn() == column {
		if menu.Item(i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOff")).Icon(icons.X).Clicked() {
			a.performed("science.grid.scale.off", surfaceButton)
			g.scale = nil
		}
		return
	}
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOn")).Icon(icons.ChartColumn).
		Disabled(g.scaleRead.token != 0 || g.overview.open || g.scrollPending()).Clicked() {
		a.performed("science.grid.scale.on", surfaceButton)
		send(g.newColumnRangeRequest(&g.scaleRead, g.page.ColumnOffset+column))
	}
}

func (a *App) acceptScaleRead(g *scienceGrid, req datasession.Request, reply datasession.Response) {
	r := g.scaleRead
	g.scaleRead = gridColumnRange{}
	if !r.accept(req, reply) || reply.Interrupted {
		return
	}
	switch {
	case r.failed:
		a.operationFailed("grid_column_range", errGridColumnRange)
		a.notify(i18n.Shared(g.language, "desktop.science.grid.columnRange.failed"))
	case r.truncated:
		a.notify(i18n.SharedFormat(g.language, "desktop.science.grid.columnRange.truncated", map[string]string{"rows": strconv.Itoa(r.rows)}))
	case !g.enableScale(req.RangeColumn, r):
		a.notify(i18n.Shared(g.language, "desktop.science.grid.columnRange.none"))
	}
}

// A source profile already provides exactly the same scale. A filtered
// profile can never override the unfiltered column endpoints.
func (g *scienceGrid) profileScaleRange() gridColumnRange {
	p := g.overview.profile
	if p.columnRange.answered {
		return p.columnRange
	}
	m := g.sessionProfile(gridProfileScopeSource)
	if m.answered && m.hasCounts && m.mode == gridProfileNumbers && m.hasRange {
		return gridColumnRange{answered: true, known: true, hasEndpoints: true, rows: m.rows, valid: m.valid, minimum: m.minimum, maximum: m.maximum}
	}
	return gridColumnRange{}
}

func (a *App) gridScaleButton(c ui.C, g *scienceGrid) {
	p := g.overview.profile
	if g.scale != nil && g.scale.absolute == p.absolute {
		if ui.Button(c.Part("remove-scale"), i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOff")).Small().Ghost().Icon(icons.X).Clicked() {
			a.performed("science.grid.scale.off", surfaceButton)
			g.scale = nil
		}
		return
	}
	r := g.profileScaleRange()
	if r.hasEndpoints && r.valid > 0 && ui.Button(c.Part("enable-scale"), i18n.Shared(g.language, "desktop.science.grid.analysis.scaleOn")).Small().Outline().Icon(icons.ChartColumn).Clicked() {
		a.performed("science.grid.scale.on", surfaceButton)
		if !g.enableScale(p.absolute, r) {
			a.operationRejected("science_grid_scale", "unavailable")
			a.notify(i18n.Shared(g.language, "desktop.science.grid.columnRange.failed"))
		}
	}
}

func (a *App) gridScaleColor(level float32) gfx.Color {
	tint := a.colors.Accent
	tint.Alpha *= 0.07 + 0.23*level
	return tint
}

// Foreground interactions and outliers take precedence over a scale.
func (a *App) gridScaleCell(g *scienceGrid, row, column int) (gfx.Color, bool) {
	if column <= 0 || column != g.scaleColumn() || row < 0 || row >= len(g.scale.levels) ||
		g.scale.levels[row] < 0 || g.selected.Has(row) || g.outlierCell(row, column) {
		return gfx.Color{}, false
	}
	return a.gridScaleColor(g.scale.levels[row]), true
}

func (a *App) gridScaleLegend(c ui.C, g *scienceGrid) {
	col := g.scaleColumn()
	if col == 0 || g.slice.on || g.listDrill.on || g.transpose.on || g.inspecting && g.viewport < 580 {
		return
	}
	s, lang := g.scale, g.language
	lo, hi := profileNumberText(s.minimum), profileNumberText(s.maximum)
	valid, rows := strconv.Itoa(s.valid), strconv.Itoa(s.rows)
	title := "#" + strconv.Itoa(s.absolute) + "  " + g.titles[col]
	tip := i18n.SharedFormat(lang, "desktop.science.grid.analysis.scaleHelp", map[string]string{
		"column": title, "minimum": lo, "maximum": hi, "valid": valid, "rows": rows,
	})
	ui.Row(c).FillWidth().Height(26).Shrink(0).Items(ui.Center).PadX(8).Gap(6).Clip().Children(func() {
		small := a.theme.Metrics.FontSizeS
		ui.Text(c, title).MinWidth(0).MaxWidthPercent(32).Shrink(1).FontSize(small).Ellipsis().EllipsisTooltip(true)
		end := func(v string) {
			ui.Text(c, v).Mono().MinWidth(0).Shrink(1).FontSize(small).Ellipsis().EllipsisTooltip(true)
		}
		if s.minimum != s.maximum {
			end(lo)
		}
		ui.Row(c).Gap(1).Shrink(0).Items(ui.Center).Children(func() {
			for i := range 5 {
				level := float32(i) / 4
				if s.minimum == s.maximum {
					level = 0.5
				}
				ui.Row(c).Size(9, 9).Radius(2).Background(a.gridScaleColor(level))
			}
		})
		end(hi)
		scope := valid + "/" + rows
		if g.viewport >= 425 {
			scope = i18n.SharedFormat(lang, "desktop.science.grid.analysis.scaleScope", map[string]string{"valid": valid, "rows": rows})
		}
		ui.Text(c, scope).FontSize(small).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		ui.Button(c.Part("scale-help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).Tooltip(tip)
		ui.Spacer(c)
		if _, clicked := a.toolIconButton(c.Part("clear-scale"), i18n.Shared(lang, "desktop.science.grid.analysis.scaleOff"), icons.X, false, false); clicked {
			a.performed("science.grid.scale.off", surfaceButton)
			g.scale = nil
		}
	})
}
