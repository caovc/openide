package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// A transposed source row becomes a preview column. Bound both axes
// before allocating, up to one 25,000-cell block already in memory.
const (
	gridTransposeMaxSelectedRows = 500
	gridTransposeMaxSelectedCols = 50
)

type gridTransposeNotice uint8

const (
	gridTransposeNoticeNone gridTransposeNotice = iota
	gridTransposeNoticeNeedRange
	gridTransposeNoticeTooLarge
	gridTransposeNoticeIncomplete
)

// gridTranspose is a display-only swap of one loaded rectangle. Headers are
// the selected rows' names, or the absolute row number when a row has none.
// Values are the text the session returned. The accepted page is not copied
// into a new result, and the range is not a source total.
type gridTranspose struct {
	view              *gridPreviewTable
	on                bool
	notice            gridTransposeNotice
	headers           []string
	lines             []gridTransposeLine
	rowFirst, rowLast int
	colFirst, colLast int
	order             *gridCellOrder
}

type gridTransposeLine struct {
	local   int
	title   string
	nested  bool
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
// local preview limit does not start a table read.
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
			local:   local,
			title:   g.previewFieldTitle(local),
			nested:  gridField(g.page, local).Nested,
			values:  make([]string, nRows),
			missing: make([]bool, nRows),
		}
		for row := range nRows {
			raw, present := gridFieldValue(g.page, lo+row, local)
			if !present {
				return gridTranspose{notice: gridTransposeNoticeIncomplete}
			}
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
	if name := g.rowName(local); !g.hideRowNames && name != "" {
		return name
	}
	if g.page == nil {
		return ""
	}
	return strconv.Itoa(g.page.Offset + local + 1)
}

// Both preview modes use the grid's name/label preference. Keep full
// headers for TSV, shorten only the single-line preview and inspector.
func (g *scienceGrid) previewFieldTitle(local int) string {
	field := gridField(g.page, local)
	title := field.Name
	if title == "" {
		title = g.titles[local]
	}
	label := strings.TrimSpace(field.Label)
	if g.mode == gridHeaderNames || label == "" || label == field.Name {
		return title
	}
	if g.mode == gridHeaderLabels {
		return label
	}
	return title + " · " + label
}

func (g *scienceGrid) refreshPreviewHeaders() {
	if g.transpose.on {
		for i := range g.transpose.lines {
			line := &g.transpose.lines[i]
			line.title = g.previewFieldTitle(line.local)
		}
		start := g.transpose.rowFirst - g.page.Offset - 1
		for i := range g.transpose.headers {
			g.transpose.headers[i] = g.transposeRowHeader(start + i)
		}
	}
	// Invalidate measurements without replacing the cursor or scroll state.
	for _, view := range []*gridPreviewTable{g.transpose.view, g.slice.view} {
		if view != nil {
			view.font = 0
		}
	}
}

func (g *scienceGrid) transposeRangeLabel() string {
	return i18n.SharedFormat(g.language, "desktop.science.grid.transpose.range", map[string]string{
		"rows":    gridAxisSpan(g.transpose.rowFirst, g.transpose.rowLast),
		"columns": g.transpose.order.label(g.transpose.colFirst, g.transpose.colLast),
	})
}

func (g *scienceGrid) transposeNotice() string {
	switch g.transpose.notice {
	case gridTransposeNoticeIncomplete:
		return i18n.Shared(g.language, "desktop.science.grid.cell.incomplete")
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
	// Use the same clipboard quoting as the source grid. Reserve room for
	// the unescaped values and separators, without building a second TSV.
	size := len(rangeLine) + 1
	for _, header := range t.headers {
		size += 1 + len(header)
	}
	for _, line := range t.lines {
		if len(line.values) != len(t.headers) || len(line.missing) != len(t.headers) {
			return "", errScienceResultChanged
		}
		size += 1 + len(line.title)
		for i, value := range line.values {
			size += 1 + len(value)
			if value == "" && !line.missing[i] {
				size += 2
			}
		}
	}
	writer := gridCSVText{delimiter: "\t"}
	writer.output.Grow(size)
	writer.output.WriteString(rangeLine)
	writer.output.WriteByte('\n')
	for _, header := range t.headers {
		writer.output.WriteByte('\t')
		writer.field(header, false, false)
	}
	for _, line := range t.lines {
		writer.output.WriteByte('\n')
		writer.field(line.title, false, false)
		for i, value := range line.values {
			writer.output.WriteByte('\t')
			// A full, raw TSV copy has no byte limit or formula escaping.
			// Printable ASCII starts need only the delimiter and quote scan,
			// except for the Postgres end marker handled by encoding/csv.
			if value != "" && value[0] >= '!' && value[0] <= '~' && value != `\.` && !gridCSVSpecial(value, writer.delimiter) {
				writer.output.WriteString(value)
			} else {
				writer.field(value, !line.missing[i], false)
			}
		}
	}
	return writer.output.String(), nil
}

func (a *App) scienceGridTranspose(c ui.C, g *scienceGrid) {
	a.gridPreviewCells(c, g)
}
