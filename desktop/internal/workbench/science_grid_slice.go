package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// gridSliceMax is the largest row range the bar will expand. A wider draft
// cannot fit a loaded page, so it is refused before any allocation.
const gridSliceMax = 2048

type gridSliceNotice uint8

const (
	gridSliceNoticeNone gridSliceNotice = iota
	gridSliceNoticeIncomplete
	gridSliceNoticeNotLoaded
	gridSliceNoticeNotRun
	gridSliceNoticeSyntax
	gridSliceNoticeDuplicate
	gridSliceNoticeTooMany
)

// gridSlice is one draft plus an optional preview of cells already on the
// page. rows and cols are absolute positions in the order the draft named
// them. Scroll is the grid offset from before the preview, so Back can
// return there. The draft is never sent to a session.
type gridSlice struct {
	view          *gridPreviewTable
	open, on      bool
	notice        gridSliceNotice
	draft         ui.Field
	seen, applied string
	scroll        float32
	rows          []int
	cols          []int
}

func (s *gridSlice) unapplied() bool {
	return s.on && s.draft.Text() != s.applied
}

func (g *scienceGrid) sliceCopyLabel() string {
	if g.slice.unapplied() {
		return i18n.SharedFormat(g.language, "desktop.science.grid.slice.copyPrevious", map[string]string{
			"rows": strconv.Itoa(len(g.slice.rows)), "columns": strconv.Itoa(len(g.slice.cols)),
		})
	}
	return i18n.Shared(g.language, "desktop.science.grid.slice.copy")
}

func (g *scienceGrid) sliceNotice() string {
	if g == nil {
		return ""
	}
	reason := g.sliceIssue()
	if !g.slice.unapplied() {
		return reason
	}
	if reason == "" {
		return i18n.Shared(g.language, "desktop.science.grid.slice.pending")
	}
	return i18n.SharedFormat(g.language, "desktop.science.grid.slice.previous", map[string]string{"reason": reason})
}

func (g *scienceGrid) sliceIssue() string {
	switch g.slice.notice {
	case gridSliceNoticeSyntax:
		return i18n.Shared(g.language, "desktop.science.grid.slice.syntax")
	case gridSliceNoticeDuplicate:
		return i18n.Shared(g.language, "desktop.science.grid.slice.duplicate")
	case gridSliceNoticeTooMany:
		return i18n.SharedFormat(g.language, "desktop.science.grid.slice.tooMany", map[string]string{"limit": strconv.Itoa(gridSliceMax)})
	case gridSliceNoticeIncomplete:
		return i18n.Shared(g.language, "desktop.science.grid.cell.incomplete")
	case gridSliceNoticeNotLoaded:
		return i18n.Shared(g.language, "desktop.science.grid.slice.notLoaded")
	case gridSliceNoticeNotRun:
		return i18n.Shared(g.language, "desktop.science.grid.slice.notRun")
	default:
		return ""
	}
}

func (g *scienceGrid) sliceRangeLabel() string {
	return i18n.SharedFormat(g.language, "desktop.science.grid.slice.range", map[string]string{
		"rows":    formatSliceNumbers(g.slice.rows, ", ", "–"),
		"columns": formatSliceNumbers(g.slice.cols, ", ", "–"),
	})
}

// dismissSlicePreview drops the preview and puts the grid scroll back.
// The draft stays, so a refusal does not look like a new query.
func (g *scienceGrid) dismissSlicePreview() {
	if g == nil || !g.slice.on {
		return
	}
	offset := g.slice.scroll
	g.slice.on = false
	g.slice.applied = ""
	g.slice.view = nil
	g.slice.rows = nil
	g.slice.cols = nil
	g.state.Scroll.ScrollTo(offset)
}

// restoreSlice is the breadcrumb back to the loaded grid.
func (g *scienceGrid) restoreSlice() {
	if g == nil || !g.slice.on {
		return
	}
	g.slice.notice = gridSliceNoticeNone
	g.dismissSlicePreview()
}

// applyLoadedSlice previews the draft when it names rows and columns that
// are already on this page. Anything else, including an expression, is
// refused here. Changing the draft does not call this.
func (g *scienceGrid) applyLoadedSlice() string {
	if g == nil || g.page == nil || g.stale || g.page.Stale {
		g.dismissSlicePreview()
		if g != nil {
			g.slice.notice = gridSliceNoticeNotLoaded
		}
		return "not_loaded"
	}
	text := g.slice.draft.Text()
	g.slice.seen = text
	rows, cols, notice := parseSliceDraft(text)
	if notice == gridSliceNoticeNone {
		notice = g.checkLoadedSlice(rows, cols)
	}
	if notice != gridSliceNoticeNone {
		// A failed edit must not discard an intact preview and its cursor.
		// A source that no longer satisfies the old axes cannot be kept.
		if g.slice.on && g.checkLoadedSlice(g.slice.rows, g.slice.cols) != gridSliceNoticeNone {
			g.dismissSlicePreview()
		}
		g.slice.notice = notice
		if notice == gridSliceNoticeNotRun {
			return "expression_not_run"
		}
		return "not_loaded"
	}
	if !g.slice.on {
		g.slice.scroll = g.state.Scroll.Offset
	}
	g.transpose = gridTranspose{}
	// The slice owns the data area. Drop a list drill without moving the
	// scroll this preview just captured.
	g.listDrill = gridListDrill{}
	g.slice.on = true
	g.slice.applied = text
	g.slice.view = nil
	g.slice.notice = gridSliceNoticeNone
	g.slice.rows = rows
	g.slice.cols = cols
	return ""
}

// Check row widths just once before installing a preview. A returned nil
// is a missing value, whereas an absent field must not be copied as one.
func (g *scienceGrid) checkLoadedSlice(rows, cols []int) gridSliceNotice {
	if len(rows) == 0 || len(cols) == 0 {
		return gridSliceNoticeNotLoaded
	}
	end := 0
	for _, abs := range cols {
		column, ok := g.loadedSliceColumn(abs)
		if !ok {
			return gridSliceNoticeNotLoaded
		}
		end = max(end, column)
	}
	for _, abs := range rows {
		row, ok := g.loadedSliceRow(abs)
		if !ok {
			return gridSliceNoticeNotLoaded
		}
		if len(g.page.Rows[row]) < end {
			return gridSliceNoticeIncomplete
		}
	}
	return gridSliceNoticeNone
}

// Copy the applied preview, independent of the current draft and parent
// selection. The TSV has full display headings and spreadsheet protection.
func (g *scienceGrid) sliceTSV() (string, error) {
	if g == nil || !g.slice.on || !(gridPreviewRows{g, g.slice.view}).current() ||
		g.checkLoadedSlice(g.slice.rows, g.slice.cols) != gridSliceNoticeNone {
		return "", errScienceResultChanged
	}
	prefix := 0
	if g.includeRowNames() {
		prefix = 1
	}
	record := make([]string, prefix+len(g.slice.cols))
	empty := make([]bool, len(record))
	if prefix > 0 {
		record[0] = "row.names"
	}
	for i, col := range g.slice.cols {
		record[prefix+i] = g.previewFieldTitle(col - g.page.ColumnOffset)
	}
	writer := gridCSVText{delimiter: "\t"}
	writer.record(record, nil, true)
	for _, abs := range g.slice.rows {
		row := abs - 1 - g.page.Offset
		clear(record)
		clear(empty)
		if prefix > 0 {
			record[0] = g.rowName(row)
		}
		for i, col := range g.slice.cols {
			if p := g.raw(row, col-g.page.ColumnOffset); p != nil {
				record[prefix+i] = *p
				empty[prefix+i] = *p == ""
			}
		}
		writer.record(record, empty, true)
	}
	return strings.TrimSuffix(writer.output.String(), "\n"), nil
}

func (g *scienceGrid) loadedSliceRow(abs int) (int, bool) {
	if g == nil || g.page == nil || abs < 1 {
		return 0, false
	}
	local := abs - 1 - g.page.Offset
	if local < 0 || local >= g.Len() {
		return 0, false
	}
	return local, true
}

func (g *scienceGrid) loadedSliceColumn(abs int) (int, bool) {
	if g == nil || g.page == nil || abs < 1 {
		return 0, false
	}
	local := abs - g.page.ColumnOffset
	if local < 1 || local > len(g.page.Columns) {
		return 0, false
	}
	return local, true
}

// sliceValue is one preview cell. ok is false when that absolute position
// was not named, so a column between two named columns is not shown.
// missing is a nil loaded cell. text is the returned value, not a display
// rounding of it.
func (g *scienceGrid) sliceValue(absRow, absCol int) (text string, missing, ok bool) {
	if g == nil || !g.slice.on || !sliceListed(g.slice.rows, absRow) || !sliceListed(g.slice.cols, absCol) {
		return "", false, false
	}
	row, okRow := g.loadedSliceRow(absRow)
	col, okCol := g.loadedSliceColumn(absCol)
	if !okRow || !okCol {
		return "", false, false
	}
	raw := g.raw(row, col)
	if raw == nil {
		return "", true, true
	}
	return *raw, false, true
}

func (g *scienceGrid) sliceRowHeader(abs int) string {
	local, ok := g.loadedSliceRow(abs)
	if !ok {
		return strconv.Itoa(abs)
	}
	if name := g.rowName(local); !g.hideRowNames && name != "" {
		return name
	}
	return strconv.Itoa(abs)
}

func (g *scienceGrid) sliceColumnTitle(abs int) string {
	local, ok := g.loadedSliceColumn(abs)
	if !ok || local >= len(g.titles) {
		return strconv.Itoa(abs)
	}
	return gridText(g.previewFieldTitle(local))
}

func sliceListed(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// parseSliceDraft accepts "2-4 | 1,3" and nothing that could be read as an
// expression. A colon, a letter, or a bracket is refused without being
// evaluated. A hyphen on the column side is refused so a column range is
// not expanded through the columns in between.
func parseSliceDraft(text string) (rows, cols []int, notice gridSliceNotice) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil, gridSliceNoticeSyntax
	}
	for _, r := range text {
		switch {
		case r == ' ' || r == '\t' || r == ',' || r == '-' || r == '|' || r >= '0' && r <= '9':
			continue
		default:
			return nil, nil, gridSliceNoticeNotRun
		}
	}
	left, right, ok := strings.Cut(text, "|")
	if !ok || strings.Contains(right, "|") {
		return nil, nil, gridSliceNoticeSyntax
	}
	rows, notice = parseSliceList(left, true)
	if notice != gridSliceNoticeNone {
		return nil, nil, notice
	}
	cols, notice = parseSliceList(right, false)
	if notice != gridSliceNoticeNone {
		return nil, nil, notice
	}
	return rows, cols, gridSliceNoticeNone
}

// Ranges apply to rows only. A column list always means exactly the fields
// written, in that order, without expanding through omitted fields.
func parseSliceList(text string, ranges bool) ([]int, gridSliceNotice) {
	var out []int
	seen := make(map[int]struct{})
	for part := range strings.SplitSeq(text, ",") {
		first, last, span := strings.Cut(part, "-")
		start, ok := parseSliceNumber(first)
		if !ok || span && !ranges {
			return nil, gridSliceNoticeSyntax
		}
		end := start
		if span {
			end, ok = parseSliceNumber(last)
			if !ok || end < start {
				return nil, gridSliceNoticeSyntax
			}
		}
		if end-start+1 > gridSliceMax-len(out) {
			return nil, gridSliceNoticeTooMany
		}
		for n := start; n <= end; n++ {
			if _, dup := seen[n]; dup {
				return nil, gridSliceNoticeDuplicate
			}
			seen[n] = struct{}{}
			out = append(out, n)
		}
	}
	return out, gridSliceNoticeNone
}

func parseSliceNumber(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 9 {
		return 0, false
	}
	n, err := strconv.Atoi(text)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func formatSliceNumbers(values []int, separator, span string) string {
	var b strings.Builder
	for i := 0; i < len(values); {
		first := values[i]
		if i > 0 {
			b.WriteString(separator)
		}
		b.WriteString(strconv.Itoa(first))
		i++
		for span != "" && i < len(values) && values[i] == values[i-1]+1 {
			i++
		}
		if values[i-1] != first {
			b.WriteString(span)
			b.WriteString(strconv.Itoa(values[i-1]))
		}
	}
	return b.String()
}

// Build a draft only on explicit request. Whole rows use the visible
// fields in display order. For a cell selection keep the captured order,
// rejecting a field that moved off this page or has since been hidden.
func (g *scienceGrid) fillSliceDraft() bool {
	if g == nil || g.page == nil || g.stale || g.page.Stale || g.slice.on || g.transpose.on || g.listDrill.on || g.selected.Len() == 0 || g.selected.Len() > gridSliceMax {
		return false
	}
	rows := make([]int, 0, g.selected.Len())
	for i := range g.page.Rows {
		if g.selected.Has(i) {
			rows = append(rows, g.page.Offset+i+1)
		}
	}
	if len(rows) != g.selected.Len() {
		return false
	}
	first, end := g.cellColumns()
	whole := g.cells.anchorColumn == 0
	if whole {
		end = g.visibleSlots() - 1
	}
	if first < 1 || end < first || end-first+1 > gridSliceMax {
		return false
	}
	cols := make([]int, 0, end-first+1)
	for i := first; i <= end; i++ {
		local := g.selectedColumn(i)
		if whole {
			local = g.dataColumn(i)
		}
		if local < 1 || local > len(g.page.Columns) {
			return false
		}
		if !g.columnShown(local) {
			if whole {
				continue
			}
			return false
		}
		cols = append(cols, g.page.ColumnOffset+local)
	}
	draft := formatSliceNumbers(rows, ",", "-") + " | " + formatSliceNumbers(cols, ",", "")
	// Share the parser's bounds and uniqueness checks. Unrepresentable
	// coordinates must never replace a working draft.
	rows, cols, notice := parseSliceDraft(draft)
	if notice != gridSliceNoticeNone || g.checkLoadedSlice(rows, cols) != gridSliceNoticeNone {
		return false
	}
	g.slice.draft.SetText(draft)
	g.slice.seen = draft
	g.slice.notice = gridSliceNoticeNone
	return true
}

func (a *App) commitSlice(g *scienceGrid) {
	a.performed("science.grid.slice", surfaceButton)
	if reason := g.applyLoadedSlice(); reason != "" {
		a.operationRejected("science_grid_slice", reason)
	}
}

func (a *App) scienceGridSliceBar(c ui.C, g *scienceGrid) {
	if g == nil || !g.slice.open || g.page == nil || g.stale {
		return
	}
	lang := a.language()
	ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(6).Shrink(0).Background(a.colors.Panel).Children(func() {
		// Editing the draft drops a previous refusal. It does not preview.
		if text := g.slice.draft.Text(); text != g.slice.seen {
			g.slice.seen = text
			g.slice.notice = gridSliceNoticeNone
		}
		if !g.slice.on && !g.transpose.on && !g.listDrill.on {
			title := i18n.Shared(lang, "desktop.science.grid.slice.fill")
			hint := i18n.Shared(lang, "desktop.science.grid.slice.fillHint")
			if _, click := a.iconButtonWithTooltip(c.Part("slice-fill"), title, hint, icons.SquareDashedMousePointer, false, g.selected.Len() == 0 || g.page.Stale); click {
				if !g.fillSliceDraft() {
					g.slice.notice = gridSliceNoticeNotLoaded
				}
			}
		}
		label := i18n.Shared(lang, "desktop.science.grid.slice.input")
		hint := i18n.Shared(lang, "desktop.science.grid.slice.hint")
		field := ui.TextField(c.Part("slice-draft"), &g.slice.draft, label, label).MinWidth(0).Grow(1).Tooltip(hint)
		labelPreview := i18n.Shared(lang, "desktop.science.grid.slice.preview")
		preview := ui.Button(c.Part("slice-preview"), labelPreview).Small().Shrink(0).Tooltip(hint)
		if g.viewport > 0 && g.viewport < 360 {
			preview.Icon(icons.Eye).IconOnly().Size(shellHideSize, shellHideSize).Tooltip(labelPreview + "\n" + hint)
		}
		// Only the button or Enter previews. A draft change, including text
		// a completion would insert, stores the string and stops there.
		if preview.Clicked() || field.Submitted() {
			a.commitSlice(g)
		}
	})
}

func (a *App) scienceGridSlice(c ui.C, g *scienceGrid) {
	a.gridPreviewCells(c, g)
}
