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
	gridSliceNoticeNotLoaded
	gridSliceNoticeNotRun
)

// gridSlice is one draft plus an optional preview of cells already on the
// page. rows and cols are absolute positions in the order the draft named
// them. Scroll is the grid offset from before the preview, so Back can
// return there. The draft is never sent to a session.
type gridSlice struct {
	open, on bool
	notice   gridSliceNotice
	draft    ui.Field
	seen     string
	scroll   float32
	rows     []int
	cols     []int
}

func (g *scienceGrid) sliceNotice() string {
	if g == nil {
		return ""
	}
	switch g.slice.notice {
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
		"rows":    formatSliceNumbers(g.slice.rows),
		"columns": formatSliceNumbers(g.slice.cols),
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
	rows, cols, notice := parseSliceDraft(g.slice.draft.Text())
	if notice == gridSliceNoticeNone && !g.sliceOnPage(rows, cols) {
		notice = gridSliceNoticeNotLoaded
	}
	if notice != gridSliceNoticeNone {
		g.dismissSlicePreview()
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
	g.slice.notice = gridSliceNoticeNone
	g.slice.rows = rows
	g.slice.cols = cols
	return ""
}

func (g *scienceGrid) sliceOnPage(rows, cols []int) bool {
	if len(rows) == 0 || len(cols) == 0 {
		return false
	}
	for _, abs := range rows {
		if _, ok := g.loadedSliceRow(abs); !ok {
			return false
		}
	}
	for _, abs := range cols {
		if _, ok := g.loadedSliceColumn(abs); !ok {
			return false
		}
	}
	return true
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
	if name := g.rowName(local); name != "" {
		return name
	}
	return strconv.Itoa(abs)
}

func (g *scienceGrid) sliceColumnTitle(abs int) string {
	local, ok := g.loadedSliceColumn(abs)
	if !ok || local >= len(g.titles) {
		return strconv.Itoa(abs)
	}
	return g.titles[local]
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
		return nil, nil, gridSliceNoticeNotLoaded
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
		return nil, nil, gridSliceNoticeNotLoaded
	}
	rows, ok = parseSliceRows(strings.TrimSpace(left))
	if !ok {
		return nil, nil, gridSliceNoticeNotLoaded
	}
	cols, ok = parseSliceColumns(strings.TrimSpace(right))
	if !ok {
		return nil, nil, gridSliceNoticeNotLoaded
	}
	return rows, cols, gridSliceNoticeNone
}

func parseSliceRows(text string) ([]int, bool) {
	if strings.Count(text, "-") == 1 && !strings.Contains(text, ",") {
		startText, endText, ok := strings.Cut(text, "-")
		if !ok {
			return nil, false
		}
		start, okStart := parseSliceNumber(startText)
		end, okEnd := parseSliceNumber(endText)
		if !okStart || !okEnd || end < start || end-start+1 > gridSliceMax {
			return nil, false
		}
		rows := make([]int, 0, end-start+1)
		for n := start; n <= end; n++ {
			rows = append(rows, n)
		}
		return rows, true
	}
	if strings.Contains(text, "-") {
		return nil, false
	}
	return parseSliceList(text)
}

func parseSliceColumns(text string) ([]int, bool) {
	if strings.Contains(text, "-") {
		return nil, false
	}
	return parseSliceList(text)
}

func parseSliceList(text string) ([]int, bool) {
	if text == "" || strings.Contains(text, "-") {
		return nil, false
	}
	parts := strings.Split(text, ",")
	out := make([]int, 0, len(parts))
	seen := make(map[int]struct{}, len(parts))
	for _, part := range parts {
		n, ok := parseSliceNumber(part)
		if !ok {
			return nil, false
		}
		if _, dup := seen[n]; dup {
			return nil, false
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	if len(out) == 0 || len(out) > gridSliceMax {
		return nil, false
	}
	return out, true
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

func formatSliceNumbers(values []int) string {
	if len(values) == 0 {
		return ""
	}
	contiguous := len(values) >= 2
	for i := 1; i < len(values); i++ {
		if values[i] != values[i-1]+1 {
			contiguous = false
			break
		}
	}
	if contiguous {
		return strconv.Itoa(values[0]) + "–" + strconv.Itoa(values[len(values)-1])
	}
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.Itoa(value)
	}
	return strings.Join(parts, ", ")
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
			if !g.slice.on {
				g.slice.notice = gridSliceNoticeNone
			}
		}
		label := i18n.Shared(lang, "desktop.science.grid.slice.input")
		hint := i18n.Shared(lang, "desktop.science.grid.slice.hint")
		field := ui.TextField(c.Part("slice-draft"), &g.slice.draft, label, label).MinWidth(0).Grow(1).Tooltip(hint)
		preview := ui.Button(c.Part("slice-preview"), i18n.Shared(lang, "desktop.science.grid.slice.preview")).Small().Shrink(0).Tooltip(hint)
		// Only the button or Enter previews. A draft change, including text
		// a completion would insert, stores the string and stops there.
		if preview.Clicked() || field.Submitted() {
			a.commitSlice(g)
		}
	})
}

func (a *App) scienceGridSlice(c ui.C, g *scienceGrid) {
	lang := a.language()
	vertical := i18n.Shared(lang, "desktop.scienceGrid.rowsBar")
	horizontal := i18n.Shared(lang, "desktop.scienceGrid.columnsBar")
	ui.Column(c).FillHeight().MinWidth(0).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(6).Shrink(0).Children(func() {
			back := ui.Button(c.Part("slice-back"), i18n.Shared(lang, "desktop.science.grid.slice.back")).Small().Shrink(0).Icon(icons.ChevronLeft)
			if back.Clicked() {
				a.performed("science.grid.slice.back", surfaceButton)
				g.restoreSlice()
			}
			ui.Text(c, g.sliceRangeLabel()).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).
				MinWidth(0).Grow(1).Shrink(1).Ellipsis().EllipsisTooltip(true)
		})
		ui.Scroll(c.Part("slice-cells")).Scrollbars().ScrollbarLabels(vertical, horizontal).
			Fill().MinWidth(0).MinHeight(0).Grow(1).Pad(8).Gap(4).Children(func() {
			ui.Row(c.Part("headers")).Shrink(0).Gap(12).Children(func() {
				ui.Row(c.Part("corner")).Width(88).Shrink(0)
				for i, abs := range g.slice.cols {
					ui.Text(c.Key("h"+strconv.Itoa(i)), g.sliceColumnTitle(abs)).Bold().Shrink(0)
				}
			})
			for r, absRow := range g.slice.rows {
				ui.Row(c.Key("r" + strconv.Itoa(r))).Shrink(0).Gap(12).Children(func() {
					ui.Text(c.Key("title"), g.sliceRowHeader(absRow)).Bold().Width(88).Shrink(0)
					for i, absCol := range g.slice.cols {
						text, missing, ok := g.sliceValue(absRow, absCol)
						shown := gridText(text)
						if !ok || missing {
							shown = g.missing
						}
						cell := ui.Text(c.Key("c"+strconv.Itoa(i)), shown).Shrink(0)
						if !ok || missing {
							cell.Color(a.colors.Subtle)
						}
					}
				})
			}
		})
	})
}
