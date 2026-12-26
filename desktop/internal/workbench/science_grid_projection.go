package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// A field in the ordinary window uses its original local ordinal. References
// follow that window in memory only; the display places them in pin order.
// Neither a reference nor its value contributes to a page count or a full
// record export. A selected rectangle may include either kind of field.
func gridFieldCount(page *datasession.Table) int {
	return len(page.Columns) + len(page.PinColumns)
}

func gridField(page *datasession.Table, local int) datasession.Column {
	if local <= len(page.Columns) {
		return page.Columns[local-1]
	}
	return page.PinColumns[local-len(page.Columns)-1].Field
}

func gridFieldNumber(page *datasession.Table, local int) int {
	if local <= len(page.Columns) {
		return page.ColumnOffset + local
	}
	return page.PinColumns[local-len(page.Columns)-1].Column
}

func gridFieldValue(page *datasession.Table, row, local int) (*string, bool) {
	if local < 1 || row < 0 || row >= len(page.Rows) {
		return nil, false
	}
	if local <= len(page.Columns) {
		if local > len(page.Rows[row]) {
			return nil, false
		}
		return page.Rows[row][local-1], true
	}
	at := local - len(page.Columns) - 1
	if at >= len(page.PinColumns) || row >= len(page.PinColumns[at].Values) {
		return nil, false
	}
	return page.PinColumns[at].Values[row], true
}

func (g *scienceGrid) projected(local int) bool {
	return g.page != nil && local > len(g.page.Columns) && local <= gridFieldCount(g.page)
}

// A new read always builds its own bounded list. No projection is sent
// for another table, an export, or a bridge without explicit support.
func (g *scienceGrid) addColumnPins(req *datasession.Request) {
	if req.CatalogToken != 0 && req.CatalogToken == g.catalog.token && g.catalog.record != nil {
		// This single-record read carries its own verification fields.
		return
	}
	req.PinColumns = nil
	if g.page == nil || g.page.PinVersion != 1 || g.page.Name != req.Name || g.page.PreviewID != req.PreviewID ||
		req.Op != "table" && req.Op != "refreshTable" || req.ExportWindow || req.ExportStart {
		return
	}
	width := req.ColumnLimit
	if width < 1 {
		width = 30
	}
	budget := 32 << 10
	for _, pin := range g.pins {
		if len(req.PinColumns) >= 32 {
			break
		}
		if local := pin.absolute - req.ColumnOffset; local > 0 && local <= width {
			continue
		}
		f := pin.field
		if f.Nested {
			continue
		}
		// Bound names coming back from the provider before serializing them.
		cost := len(f.Name) + len(f.Label) + len(f.Type) + len(f.Format) + len(f.Storage) + 160
		if cost > budget {
			continue
		}
		budget -= cost
		req.PinColumns = append(req.PinColumns, datasession.PinRequest{Column: pin.absolute, Field: f})
	}
}

func gridProjectedSlot(page *datasession.Table, pin gridColumnPin) int {
	for i, field := range page.PinColumns {
		if field.Column == pin.absolute && field.Field == pin.field && len(field.Values) == len(page.Rows) {
			return len(page.Columns) + i + 1
		}
	}
	return 0
}

func (g *scienceGrid) missingPins(page *datasession.Table) string {
	if len(g.pins) == len(g.pinLocals) {
		return ""
	}
	var b strings.Builder
	n := 0
	for _, pin := range g.pins {
		if pos := pin.absolute - page.ColumnOffset; pos >= 1 && pos <= len(page.Columns) {
			continue
		}
		if gridProjectedSlot(page, pin) != 0 {
			continue
		}
		if n >= 5 {
			b.WriteString(" …")
			break
		}
		if n > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('#')
		b.WriteString(strconv.Itoa(pin.absolute))
		n++
	}
	return b.String()
}

// Size the second header line only for data that is still available.
// Retired references stay in the immutable snapshot for pending exports.
func (g *scienceGrid) updateHeadingLabels(page *datasession.Table) {
	g.labelled = false
	for i := range gridFieldCount(page) {
		if i < len(page.Columns) || slices.Contains(g.pinLocals, i+1) {
			if strings.TrimSpace(gridField(page, i+1).Label) != "" {
				g.labelled = true
				return
			}
		}
	}
}

// A projected field is part of the horizontal selection only while its
// pin is active. Do not leave a hidden reference in keyboard focus.
func (g *scienceGrid) dropProjectedSelection(all bool) bool {
	if g.page == nil || len(g.page.PinColumns) == 0 {
		return false
	}
	if !all {
		g.updateHeadingLabels(g.page)
	}
	for i := range g.page.PinColumns {
		local := len(g.page.Columns) + i + 1
		if !all && slices.Contains(g.pinLocals, local) {
			continue
		}
		// End the search before inspecting the selection. A hidden match
		// was revealed temporarily and cannot remain the copy target.
		// Retired pins from a previous search are still in the page.
		if g.find.open && g.find.gridFindSession != nil && slices.Contains(g.find.pins, local) {
			g.toggleFind()
		}
		if g.active == local || g.cells.anchorColumn > 0 && g.columnSelected(local) {
			g.cells = gridCells{}
			g.active = 0
			g.selected.Clear()
			g.syncGridSelection()
			g.state.Select(-1)
			g.detail = gridDetail{}
			g.inspecting = false
			g.occurrenceRows, g.occurrenceBase = nil, 0
			g.pendingColumn = 0
			g.find.restoreFocus = false
			g.selectionDropped = all
			return true
		}
	}
	return false
}

func (g *scienceGrid) removeAllPins() {
	g.pins, g.pinLocals = nil, nil
	g.pinWarning = ""
	g.dropProjectedSelection(false)
}

func (g *scienceGrid) referenceLabel(local int) string {
	return i18n.SharedFormat(g.language, "desktop.science.grid.catalog.jump", map[string]string{"column": strconv.Itoa(gridFieldNumber(g.page, local))})
}

func (g *scienceGrid) catalogPin(index int) *datasession.PinValues {
	p := g.page
	if p == nil || p.PinVersion != 1 || index < 0 || index >= p.TotalColumns {
		return nil
	}
	for i := range p.PinColumns {
		item := &p.PinColumns[i]
		if item.Column != index+1 || item.Field.Nested || len(item.Values) != len(p.Rows) {
			continue
		}
		pin := gridColumnPin{absolute: item.Column, field: item.Field}
		if g.columnShown(len(p.Columns)+i+1) && slices.Contains(g.pins, pin) {
			return item
		}
	}
	return nil
}

// An ordinal and even a duplicate name can survive a source change. Check
// the projected values against the ordinary column across the shared rows.
func gridPinJumpMatches(old, next *datasession.Table, pin *datasession.PinValues) bool {
	if len(next.Columns) == 0 || pin.Column != next.ColumnOffset+1 || pin.Field != next.Columns[0] || len(pin.Values) != len(old.Rows) {
		return false
	}
	first := max(old.Offset, next.Offset)
	end := min(old.Offset+len(old.Rows), next.Offset+len(next.Rows))
	for n := first; n < end; n++ {
		value, ok := gridFieldValue(next, n-next.Offset, 1)
		if !ok || !gridResultCellEqual(pin.Values[n-old.Offset], value) {
			return false
		}
	}
	return first < end || old.Total == 0
}

func (g *scienceGrid) retryPinJump(absolute int) {
	g.catalog.failed = true
	g.overview.open = true
	g.overview.refocus = true
	g.overview.search.SetText("#" + strconv.Itoa(absolute))
}

func (g *scienceGrid) goToPinnedField(local int, send func(datasession.Request)) {
	if !g.projected(local) || g.stale || g.page.Stale || g.scrollPending() || g.catalog.token != 0 || send == nil {
		return
	}
	at := gridFieldNumber(g.page, local) - 1
	if pin := g.catalogPin(at); pin == nil || pin != &g.page.PinColumns[local-len(g.page.Columns)-1] {
		return
	}
	if req, ok := g.catalogJump(at); ok {
		send(req)
	} else {
		g.retryPinJump(at + 1)
	}
}

func (a *App) scienceGridPinNotice(c ui.C, g *scienceGrid, busy bool) {
	if g.pinWarning == "" {
		return
	}
	note := i18n.SharedFormat(g.language, "desktop.science.grid.context.pinUnavailable", map[string]string{"columns": g.pinWarning})
	ui.Row(c).Height(logToolbarHeight).FillWidth().MinWidth(0).PadX(8).Shrink(0).Items(ui.Center).Gap(6).Background(a.colors.Panel).Children(func() {
		ui.Icon(c, icons.Pin).Size(14, 14).Color(a.colors.Warning).Shrink(0)
		ui.Text(c, note).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if _, clicked := a.toolIconButton(c.Part("clear"), i18n.Shared(g.language, "desktop.science.grid.context.unfreezeAllColumns"), icons.Undo2, false, busy); clicked {
			g.removeAllPins()
		}
	})
}

// Reference fields are part of the row identity for overlapping
// windows. Clear all optional values if the provider omits a projection
// partway through scrolling. Never fill an absent value from an old page.
func sameGridPinLayout(a, b *datasession.Table) bool {
	if len(a.PinColumns) != len(b.PinColumns) {
		return false
	}
	for i, x := range a.PinColumns {
		y := b.PinColumns[i]
		if x.Column != y.Column || x.Field != y.Field {
			return false
		}
	}
	return true
}

func sameGridPinOverlap(a, b *datasession.Table, first, end int) bool {
	for _, x := range a.PinColumns {
		for _, y := range b.PinColumns {
			if x.Column != y.Column {
				continue
			}
			if x.Field != y.Field || len(x.Values) != len(a.Rows) || len(y.Values) != len(b.Rows) {
				return false
			}
			for row := first; row < end; row++ {
				if !gridResultCellEqual(x.Values[row-a.Offset], y.Values[row-b.Offset]) {
					return false
				}
			}
		}
	}
	return true
}

func mergeGridPins(a, b *datasession.Table, first, end int) []datasession.PinValues {
	if len(a.PinColumns) == 0 || !sameGridPinLayout(a, b) {
		return nil
	}
	budget := 1 << 20
	result := slices.Clone(a.PinColumns)
	for i := range result {
		values := make([]*string, end-first)
		for _, page := range [...]*datasession.Table{a, b} {
			from, to := max(first, page.Offset), min(end, page.Offset+len(page.Rows))
			if len(page.PinColumns[i].Values) != len(page.Rows) || from >= to {
				return nil
			}
			copy(values[from-first:], page.PinColumns[i].Values[from-page.Offset:to-page.Offset])
		}
		for _, v := range values {
			if v != nil {
				budget -= len(*v)
			}
		}
		if budget < 0 {
			return nil
		}
		result[i].Values = values
	}
	return result
}
