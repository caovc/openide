package workbench

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type gridExport struct {
	result                                              *gridResultJob
	omitHeaders, raw, includeRowNames, distinguishEmpty bool
	pending                                             *gridSelection
	cancel                                              context.CancelFunc
	preview                                             gridExportPreview
}

// A native save dialog can outlive execution in the console. Cancel the
// write independently of the dialog and ignore its eventual completion.
func (e *gridExport) invalidate() {
	if e.cancel != nil {
		e.cancel()
	}
	e.pending, e.cancel, e.result = nil, nil, nil
	e.preview.open = false
	e.preview.page = nil
	e.preview.askedSchema = false
}

// Retain the immutable accepted page while a native save dialog is open.
// A later selection, filter, or page request must not change the export.
type gridSelection struct {
	page            *datasession.Table
	rows            []int
	first, end      int // zero-based columns, end exclusive, zero end means whole rows
	includeRowNames bool
	labels          bool
	// distinguishEmpty quotes a loaded empty string. A nil cell stays blank.
	distinguishEmpty bool
}

// Absolute coordinates in the current result, excluding an optional row-name
// field. Do not describe a disjoint selection as one contiguous interval.
func (s *gridSelection) rangeLabel(lang i18n.Language) string {
	if len(s.rows) == 0 || len(s.page.Columns) == 0 {
		return i18n.Shared(lang, "desktop.scienceGrid.export")
	}
	span := func(first, last int) string {
		if first == last {
			return strconv.Itoa(first)
		}
		return strconv.Itoa(first) + "–" + strconv.Itoa(last)
	}
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	cols := span(s.page.ColumnOffset+s.first+1, s.page.ColumnOffset+end)
	first, last := s.rows[0], s.rows[len(s.rows)-1]
	if last-first+1 != len(s.rows) {
		return i18n.SharedFormat(lang, "desktop.science.grid.exportGaps", map[string]string{"count": strconv.Itoa(len(s.rows)), "cols": cols})
	}
	rows := span(s.page.Offset+first+1, s.page.Offset+last+1)
	return i18n.SharedFormat(lang, "desktop.science.grid.exportSpan", map[string]string{"rows": rows, "cols": cols})
}

func (g *scienceGrid) includeRowNames() bool {
	return g.export.includeRowNames && len(g.page.RowNames) > 0
}

func (g *scienceGrid) selection() *gridSelection {
	s := &gridSelection{page: g.page, rows: make([]int, 0, g.selected.Len()), includeRowNames: g.includeRowNames(), distinguishEmpty: g.export.distinguishEmpty}
	for row := range g.page.Rows {
		if g.selected.Has(row) {
			s.rows = append(s.rows, row)
		}
	}
	return s
}

// Protect spreadsheet text from formula evaluation by default. Signed
// numeric data stays numeric; raw export and clipboard keep original text.
func spreadsheetText(value string) string {
	text := strings.TrimLeft(value, " ")
	if text == "" || !strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return value
	}
	if text[0] == '+' || text[0] == '-' {
		if _, err := strconv.ParseFloat(text, 64); err == nil {
			return value
		}
	}
	return "'" + value
}

// csvField encodes one field the way encoding/csv would, without the record newline.
func csvField(delimiter rune, field string) (string, error) {
	var buf strings.Builder
	writer := csv.NewWriter(&buf)
	writer.Comma = delimiter
	if err := writer.Write([]string{field}); err != nil {
		return "", err
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

func recordQuotesEmpty(quote []bool) bool {
	for _, on := range quote {
		if on {
			return true
		}
	}
	return false
}

// quotedEmptyRecord quotes only the marked empty strings. Other fields,
// including a blank missing cell, keep encoding/csv's usual form.
func quotedEmptyRecord(delimiter rune, record []string, quote []bool) (string, error) {
	var line strings.Builder
	for i, field := range record {
		if i > 0 {
			line.WriteRune(delimiter)
		}
		if i < len(quote) && quote[i] && field == "" {
			line.WriteString(`""`)
			continue
		}
		encoded, err := csvField(delimiter, field)
		if err != nil {
			return "", err
		}
		line.WriteString(encoded)
	}
	line.WriteByte('\n')
	return line.String(), nil
}

func (s *gridSelection) encode(ctx context.Context, delimiter rune, headers, safe bool) (string, error) {
	var output strings.Builder
	writer := csv.NewWriter(&output)
	writer.Comma = delimiter
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	// Row names are page-relative metadata. They never change the column
	// offsets of a selected rectangle, nor depend on the visible index.
	prefix := 0
	if s.includeRowNames {
		prefix = 1
	}
	record := make([]string, prefix+end-s.first)
	var quoteEmpty []bool
	if s.distinguishEmpty {
		quoteEmpty = make([]bool, len(record))
	}
	write := func() error {
		if safe {
			for i, value := range record {
				record[i] = spreadsheetText(value)
			}
		}
		// csv.Writer emits a bare newline for one empty field, which CSV
		// readers skip. Flush earlier records before quoting this one.
		// A one-column missing value and a one-column empty string both
		// stay quoted here so the row is kept.
		if len(record) == 1 && record[0] == "" {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			output.WriteString("\"\"\n")
			return nil
		}
		if recordQuotesEmpty(quoteEmpty) {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			line, err := quotedEmptyRecord(writer.Comma, record, quoteEmpty)
			if err != nil {
				return err
			}
			output.WriteString(line)
			return nil
		}
		return writer.Write(record)
	}
	if headers {
		if s.includeRowNames {
			record[0] = "row.names"
		}
		for i, column := range s.page.Columns[s.first:end] {
			record[prefix+i] = exportColumnHeader(column, s.labels)
		}
		if err := write(); err != nil {
			return "", err
		}
	}
	for _, row := range s.rows {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		clear(record)
		clear(quoteEmpty)
		if s.includeRowNames && row < len(s.page.RowNames) {
			record[0] = s.page.RowNames[row]
		}
		values := s.page.Rows[row]
		for i := s.first; i < min(end, len(values)); i++ {
			if values[i] != nil {
				record[prefix+i-s.first] = *values[i]
				if quoteEmpty != nil && *values[i] == "" {
					quoteEmpty[prefix+i-s.first] = true
				}
			}
		}
		if err := write(); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return output.String(), writer.Error()
}

func (g *scienceGrid) selectionTSV() (string, error) {
	if g.transpose.on {
		// Copy follows the swapped direction and names the loaded range.
		// The original rectangle is what copy returns after axes are restored.
		return g.transpose.selectionText(g.transposeRangeLabel())
	}
	return g.selectedFields().tsv()
}

// Snapshot both axes before opening the native file dialog. The separate
// copy-whole-rows command intentionally ignores the column range.
func (g *scienceGrid) selectedFields() *gridSelection {
	s := g.selection()
	if g.cells.anchorColumn > 0 {
		first, end := g.cellColumns()
		s.first, s.end = first-1, end
	}
	return s
}

func (s *gridSelection) tsv() (string, error) {
	// Clipboard quotes a loaded empty string. A nil cell stays a blank field.
	// A saved file still follows the option, which defaults to both blank.
	// A one-column record still writes both as "" so the row is kept.
	copied := *s
	copied.distinguishEmpty = true
	value, err := copied.encode(context.Background(), '\t', false, false)
	return strings.TrimSuffix(value, "\n"), err
}

// Use the same guarded native write as other workbench exports, distinguishing
// exclusive creation from replacement of a previously observed regular file.
func (s *gridSelection) save(ctx context.Context, path string, delimiter rune, headers, safe bool) error {
	const limit = 32 << 20
	if err := ctx.Err(); err != nil {
		return err
	}
	baseline, err := documentio.ReadFileLimit(path, limit)
	missing := errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return err
	}
	value, err := s.encode(ctx, delimiter, headers, safe)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if missing {
		return documentio.WriteMissingText(path, documentio.Bytes(value), limit)
	}
	return documentio.WriteGuardedText(path, documentio.Bytes(value), documentio.Bytes(baseline), nil, limit)
}

func (a *App) exportScienceRows(g *scienceGrid, delimiter rune) {
	if g.stale || g.export.pending != nil || g.export.result != nil || g.selected.Len() == 0 {
		return
	}
	// The quick command keeps field names. Labels are chosen only in the preview.
	s := g.selectedFields()
	s.labels = false
	a.exportFrozenSelection(g, s, delimiter, false)
}

// The selection already freezes the accepted page, the row list and the header
// choice. A later click in the grid must not change this write.
func (a *App) exportFrozenSelection(g *scienceGrid, s *gridSelection, delimiter rune, neutral bool) {
	if g == nil || s == nil || s.page == nil || g.stale || g.export.pending != nil || g.export.result != nil || a.project == nil {
		return
	}
	headers, safe := !g.export.omitHeaders, !g.export.raw
	lang := a.language()
	extension := "csv"
	title := i18n.Shared(lang, "desktop.scienceGrid.exportCSV")
	if delimiter == '\t' {
		extension = "tsv"
		title = i18n.Shared(lang, "desktop.scienceGrid.exportTSV")
	}
	options := app.SaveFileOptions{Title: title + " · " + s.rangeLabel(lang), DefaultExtension: extension,
		SuggestedName: i18n.SharedFormat(lang, "desktop.scienceGrid.filename", map[string]string{"extension": extension}),
		Filters:       []app.FileFilter{{Name: title, Pattern: "*." + extension}}}
	writeCtx, cancel := context.WithCancel(a.project.ctx)
	g.export.pending, g.export.cancel = s, cancel
	a.background(a.project, 0, func(context.Context) func(*App) {
		defer cancel()
		path, err := app.SaveFile(options)
		if err == nil && path != "" {
			err = s.save(writeCtx, path, delimiter, headers, safe)
		}
		return func(a *App) {
			if g.export.pending != s {
				return
			}
			g.export.pending, g.export.cancel = nil, nil
			// log-exempt: 用户取消：关闭另存对话框或取消预览不写文件。
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || err == nil && path == "" {
				return
			}
			if err != nil {
				a.operationFailed("table_export", documentLogError(err))
				a.notifyError(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exportFailed", map[string]string{"reason": treeErrorReason(err)}))
				return
			}
			count := map[string]string{"count": strconv.Itoa(len(s.rows))}
			if neutral {
				a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.grid.exportPreview.saved", count))
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exported", count))
		}
	})
}

func (a *App) scienceGridActions(c ui.C, g *scienceGrid) {
	lang := a.language()
	label := i18n.Shared(lang, "desktop.scienceGrid.actions")
	hint := label
	if g.export.raw {
		hint += "\n" + i18n.Shared(lang, "desktop.scienceGrid.rawHint")
	}
	trigger, clicked := a.iconButtonWithTooltip(c, label, hint, icons.Ellipsis, g.actionsOpen, false)
	if clicked {
		g.actionsOpen = !g.actionsOpen
	}
	ui.Menu(c, trigger, &g.actionsOpen, func(menu *ui.MenuItems) {
		width := min(float32(328), max(128, c.Bounds().Width-16))
		menu.WidthRange(min(width, 240), width)
		selected := g.selected.Len() != 0
		_, cell := g.currentCell()
		if menu.Item(i18n.Shared(lang, "desktop.science.grid.copySelection")).Icon(icons.Copy).Keys(ui.Primary, "c").Disabled(!selected).Clicked() {
			a.copyScienceSelection(g)
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.copyCell")).Icon(icons.FileText).Keys(ui.Primary|ui.Shift, "c").Disabled(!cell).Clicked() {
			a.copyScienceCell(g)
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.copy")).Icon(icons.ScrollText).Disabled(!selected).Clicked() {
			if g.transpose.on {
				a.copyGridText(g.selectionTSV())
			} else {
				a.copyGridText(g.selection().tsv())
			}
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.grid.compare.title")).Icon(icons.GitCompare).Disabled(!g.canCompareValues()).Clicked() {
			g.openComparison()
		}
		swap := i18n.Shared(lang, "desktop.science.grid.transpose.swap")
		if g.transpose.on {
			swap = i18n.Shared(lang, "desktop.science.grid.transpose.restore")
		}
		if menu.Item(swap).Icon(icons.ArrowUpDown).Chosen(g.transpose.on).Clicked() {
			g.toggleTranspose()
		}
		selectAll := i18n.Shared(lang, "desktop.science.grid.selectPage")
		if g.continuous {
			selectAll = i18n.Shared(lang, "desktop.science.grid.scroll.selectAll")
		}
		if menu.Item(selectAll).Icon(icons.SquareDashedMousePointer).Keys(ui.Primary, "a").Disabled(g.Len() == 0).Clicked() {
			g.selectPage()
			c.Canvas().RequestFocusOnce(g.state.Rows().At(max(g.currentRow(), 0)))
		}

		menu.Separator()
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.fit")).Icon(icons.ArrowLeftRight).Disabled(len(g.page.Columns) == 0).Clicked() {
			g.widths = nil
			g.measured = false
		}
		if g.hasColumnLabels() {
			menu.Sub(i18n.Shared(lang, "desktop.science.grid.headers"), func(sub *ui.MenuItems) {
				sub.WidthRange(164, 248)
				mode := g.headerMode()
				if sub.Item(i18n.Shared(lang, "desktop.science.grid.headerNames")).Chosen(mode == gridHeaderNames).Clicked() {
					g.setHeaderMode(gridHeaderNames)
				}
				if sub.Item(i18n.Shared(lang, "desktop.science.grid.headerLabels")).Chosen(mode == gridHeaderLabels).Clicked() {
					g.setHeaderMode(gridHeaderLabels)
				}
				if sub.Item(i18n.Shared(lang, "desktop.science.grid.headerBoth")).Chosen(mode == gridHeaderBoth).Clicked() {
					g.setHeaderMode(gridHeaderBoth)
				}
			}).Icon(icons.Tag)
		}
		hasRowNames := len(g.page.RowNames) > 0
		if hasRowNames && menu.Item(i18n.Shared(lang, "desktop.science.grid.showRowNames")).Checked(!g.hideRowNames).Toggled() {
			g.hideRowNames = !g.hideRowNames
			g.measured = false
			g.previews = make([][]string, g.Len())
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.spacious")).Checked(g.wideRows).Toggled() {
			g.wideRows = !g.wideRows
		}

		menu.Separator()
		if selected {
			menu.Label(g.selectedFields().rangeLabel(lang))
		} else if g.continuous {
			menu.Label(i18n.Shared(lang, "desktop.science.grid.scroll.export"))
		} else {
			menu.Label(i18n.Shared(lang, "desktop.scienceGrid.export"))
		}
		pending := g.export.pending != nil || g.export.result != nil
		if hasRowNames && menu.Item(i18n.Shared(lang, "desktop.science.grid.includeRowNames")).Checked(g.export.includeRowNames).Disabled(pending).Toggled() {
			g.export.includeRowNames = !g.export.includeRowNames
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.omitHeaders")).Checked(g.export.omitHeaders).Disabled(pending).Toggled() {
			g.export.omitHeaders = !g.export.omitHeaders
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.raw")).Description(i18n.Shared(lang, "desktop.science.grid.trustedOnly")).
			Checked(g.export.raw).Disabled(pending).Toggled() {
			g.export.raw = !g.export.raw
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.distinguishEmpty")).Description(i18n.Shared(lang, "desktop.scienceGrid.distinguishEmptyHint")).
			Checked(g.export.distinguishEmpty).Disabled(pending).Toggled() {
			g.export.distinguishEmpty = !g.export.distinguishEmpty
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.grid.exportPreview.open")).Icon(icons.Eye).Disabled(pending || g.page == nil).Clicked() {
			a.performed("science.grid.exportPreview", surfaceMenu)
			if g.export.preview.scope == gridExportScopeSelection && g.selected.Len() == 0 {
				g.export.preview.scope = gridExportScopeLoaded
			}
			g.export.preview.askedSchema = false
			g.export.preview.page = g.page
			g.export.preview.open = true
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.exportCSV")).Icon(icons.Download).Disabled(pending || !selected).Clicked() {
			c.After(func() { a.exportScienceRows(g, ',') })
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.exportTSV")).Icon(icons.Download).Disabled(pending || !selected).Clicked() {
			c.After(func() { a.exportScienceRows(g, '\t') })
		}
		a.gridResultMenu(c, menu, g, pending)
	})
}
