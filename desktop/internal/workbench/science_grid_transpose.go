package workbench

import (
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// A swapped view is one short rectangle of cells already on this page.
// Twelve keeps the fixed grid small. A larger selection is refused here,
// and nothing outside the loaded page is requested.
const (
	gridTransposeMaxSelectedRows = 12
	gridTransposeMaxSelectedCols = 12
)

type gridTransposeNotice uint8

const (
	gridTransposeNoticeNone gridTransposeNotice = iota
	gridTransposeNoticeNeedRange
	gridTransposeNoticeTooLarge
)

// gridTranspose is a display-only swap of one loaded rectangle. Headers are
// the selected rows' names, or the absolute row number when a row has none.
// Values are the text the session returned. The accepted page is not copied
// into a new result, and the range is not a source total.
type gridTranspose struct {
	on                bool
	notice            gridTransposeNotice
	headers           []string
	lines             []gridTransposeLine
	rowFirst, rowLast int
	colFirst, colLast int
	order             *gridCellOrder
}

type gridTransposeLine struct {
	title   string
	values  []string
	missing []bool
}

func (g *scienceGrid) toggleTranspose() {
	if g == nil || g.page == nil {
		return
	}
	if g.transpose.on {
		g.transpose = gridTranspose{}
		return
	}
	next := g.captureTranspose()
	if next.on {
		// The swapped view replaces the slice and a list drill. Put the
		// grid scroll back first so leaving the swap does not keep either
		// offset.
		g.dismissSlicePreview()
		g.closeLoadedList()
	}
	g.transpose = next
}

// captureTranspose reads only the current loaded rectangle. A row selection
// without a column span, a selection with holes, or a rectangle past the
// short-view limit does not start a table read.
func (g *scienceGrid) captureTranspose() gridTranspose {
	if g.cells.anchorColumn <= 0 || g.selected.Len() == 0 || !g.contiguousCellRows() {
		return gridTranspose{notice: gridTransposeNoticeNeedRange}
	}
	lo, hi := min(g.cells.anchorRow, g.cells.row), max(g.cells.anchorRow, g.cells.row)
	if lo < 0 || hi >= g.Len() {
		return gridTranspose{notice: gridTransposeNoticeNeedRange}
	}
	left, right := g.cellColumns()
	if left < 1 || right > gridFieldCount(g.page) || right < left || right >= len(g.titles) {
		return gridTranspose{notice: gridTransposeNoticeNeedRange}
	}
	nRows, nCols := hi-lo+1, right-left+1
	if nRows > gridTransposeMaxSelectedRows || nCols > gridTransposeMaxSelectedCols {
		return gridTranspose{notice: gridTransposeNoticeTooLarge}
	}
	headers := make([]string, nRows)
	for i := range headers {
		headers[i] = g.transposeRowHeader(lo + i)
	}
	lines := make([]gridTransposeLine, nCols)
	for col := range lines {
		local := g.selectedColumn(left + col)
		line := gridTransposeLine{
			title:   g.titles[local],
			values:  make([]string, nRows),
			missing: make([]bool, nRows),
		}
		for row := range nRows {
			raw := g.raw(lo+row, local)
			if raw == nil {
				line.missing[row] = true
				continue
			}
			line.values[row] = *raw
		}
		lines[col] = line
	}
	return gridTranspose{
		on:       true,
		headers:  headers,
		lines:    lines,
		rowFirst: g.page.Offset + lo + 1,
		rowLast:  g.page.Offset + hi + 1,
		colFirst: g.page.ColumnOffset + left,
		colLast:  g.page.ColumnOffset + right,
		order:    g.cells.order,
	}
}

func (g *scienceGrid) transposeRowHeader(local int) string {
	if name := g.rowName(local); name != "" {
		return name
	}
	if g.page == nil {
		return ""
	}
	return strconv.Itoa(g.page.Offset + local + 1)
}

func (g *scienceGrid) transposeRangeLabel() string {
	return i18n.SharedFormat(g.language, "desktop.science.grid.transpose.range", map[string]string{
		"rows":    gridAxisSpan(g.transpose.rowFirst, g.transpose.rowLast),
		"columns": g.transpose.order.label(g.transpose.colFirst, g.transpose.colLast),
	})
}

func (g *scienceGrid) transposeNotice() string {
	switch g.transpose.notice {
	case gridTransposeNoticeNeedRange:
		return i18n.Shared(g.language, "desktop.science.grid.transpose.needRange")
	case gridTransposeNoticeTooLarge:
		return i18n.Shared(g.language, "desktop.science.grid.transpose.tooLarge")
	default:
		return ""
	}
}

func gridAxisSpan(first, last int) string {
	if first == last {
		return strconv.Itoa(first)
	}
	return strconv.Itoa(first) + "–" + strconv.Itoa(last)
}

// selectionText is the swapped rectangle in display order. The first line
// names the loaded range. A loaded empty string is quoted and a missing
// cell stays blank. The text is already on the page; a decimal preview on
// the original grid is left untouched.
func (t gridTranspose) selectionText(rangeLine string) (string, error) {
	var buf strings.Builder
	writer := csv.NewWriter(&buf)
	writer.Comma = '\t'
	record := make([]string, 1+len(t.headers))
	copy(record[1:], t.headers)
	if err := writer.Write(record); err != nil {
		return "", err
	}
	for _, line := range t.lines {
		clear(record)
		record[0] = line.title
		copy(record[1:], line.values)
		quote := make([]bool, len(record))
		for i, value := range line.values {
			if i+1 >= len(record) || value != "" {
				continue
			}
			if i < len(line.missing) && line.missing[i] {
				continue
			}
			quote[i+1] = true
		}
		if recordQuotesEmpty(quote) {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return "", err
			}
			encoded, err := quotedEmptyRecord('\t', record, quote)
			if err != nil {
				return "", err
			}
			buf.WriteString(encoded)
			continue
		}
		if err := writer.Write(record); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return rangeLine + "\n" + strings.TrimSuffix(buf.String(), "\n"), nil
}

func (a *App) scienceGridTranspose(c ui.C, g *scienceGrid) {
	vertical := i18n.Shared(g.language, "desktop.scienceGrid.rowsBar")
	horizontal := i18n.Shared(g.language, "desktop.scienceGrid.columnsBar")
	ui.Column(c).FillHeight().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
		ui.Text(c, g.transposeRangeLabel()).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
			FillWidth().Shrink(0).PadX(8).PadY(4)
		ui.Scroll(c.Part("axes")).Scrollbars().ScrollbarLabels(vertical, horizontal).
			Fill().MinWidth(0).MinHeight(0).Grow(1).Pad(8).Gap(4).Children(func() {
			ui.Row(c.Part("headers")).Shrink(0).Gap(12).Children(func() {
				ui.Row(c.Part("corner")).Width(88).Shrink(0)
				for _, header := range g.transpose.headers {
					ui.Text(c, gridText(header)).Bold().Shrink(0)
				}
			})
			for r, line := range g.transpose.lines {
				ui.Row(c.Key("r" + strconv.Itoa(r))).Shrink(0).Gap(12).Children(func() {
					ui.Text(c, line.title).Bold().Width(88).Shrink(0)
					for i, value := range line.values {
						shown := gridText(value)
						if line.missing[i] {
							shown = g.missing
						}
						cell := ui.Text(c, shown).Shrink(0)
						if line.missing[i] {
							cell.Color(a.colors.Subtle)
						}
					}
				})
			}
		})
	})
}
