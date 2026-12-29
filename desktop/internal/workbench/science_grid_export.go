package workbench

import (
	"context"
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

const gridMissingMarker = "<NA>"

var errGridMarkerCollision = errors.New("missing value marker already present in the exported data")

type gridExport struct {
	result                                              *gridResultJob
	omitHeaders, raw, includeRowNames, distinguishEmpty bool
	markMissing                                         bool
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
	e.preview.close()
}

// Retain the immutable accepted page while a native save dialog is open.
// A later selection, filter, or page request must not change the export.
type gridSelection struct {
	page            *datasession.Table
	rows            []int
	first, end      int            // zero-based columns, end exclusive, zero end means whole rows
	order           *gridCellOrder // an immutable snapshot of a reordered cell selection
	includeRowNames bool
	labels          bool
	slice           bool
	// File options are frozen before the save dialog opens. Clipboard
	// encoding has a separate contract, independent of these options.
	distinguishEmpty, markMissing bool
}

// Absolute coordinates in the current result, excluding an optional row-name
// field. Do not describe a disjoint selection as one contiguous interval.
func (s *gridSelection) rangeLabel(lang i18n.Language) string {
	if s.slice {
		width := s.end
		if s.includeRowNames {
			width++
		}
		return i18n.Shared(lang, "desktop.science.grid.slice.exportTitle") + " · " +
			i18n.SharedFormat(lang, "desktop.science.grid.exportPreview.count", map[string]string{
				"rows": strconv.Itoa(len(s.rows)), "columns": strconv.Itoa(width),
			})
	}
	if len(s.rows) == 0 || len(s.page.Columns) == 0 {
		return i18n.Shared(lang, "desktop.scienceGrid.export")
	}
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	cols := s.order.label(s.page.ColumnOffset+s.first+1, s.page.ColumnOffset+end)
	first, last := s.rows[0], s.rows[len(s.rows)-1]
	if last-first+1 != len(s.rows) {
		return i18n.SharedFormat(lang, "desktop.science.grid.exportGaps", map[string]string{"count": strconv.Itoa(len(s.rows)), "cols": cols})
	}
	rows := gridAxisSpan(s.page.Offset+first+1, s.page.Offset+last+1)
	return i18n.SharedFormat(lang, "desktop.science.grid.exportSpan", map[string]string{"rows": rows, "cols": cols})
}

func (g *scienceGrid) includeRowNames() bool {
	return g.export.includeRowNames && len(g.page.RowNames) > 0
}

func (g *scienceGrid) selection() *gridSelection {
	s := &gridSelection{page: g.page, rows: make([]int, 0, g.selected.Len()), includeRowNames: g.includeRowNames(), distinguishEmpty: g.export.distinguishEmpty, markMissing: g.export.markMissing}
	for row := range g.page.Rows {
		if g.selected.Has(row) {
			s.rows = append(s.rows, row)
		}
	}
	return s
}

func (s *gridSelection) sourceIndex(index int) int {
	if s.order != nil {
		return s.order.columns[index] - 1
	}
	return index
}

func (s *gridSelection) encode(ctx context.Context, delimiter rune, headers, safe bool) (string, error) {
	return s.encodeLimit(ctx, delimiter, headers, safe, 0)
}

func (s *gridSelection) encodeLimit(ctx context.Context, delimiter rune, headers, safe bool, limit int) (string, error) {
	writer, err := newGridCSVText(delimiter, limit)
	if err != nil {
		return "", err
	}
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	if s.first < 0 || end < s.first || s.order == nil && end > len(s.page.Columns) ||
		s.order != nil && end > len(s.order.columns) {
		return "", errors.New("invalid grid selection bounds")
	}
	if s.order != nil {
		for _, local := range s.order.columns[s.first:end] {
			if local < 1 || local > gridFieldCount(s.page) {
				return "", errors.New("invalid grid selection column")
			}
		}
	}
	// Row names are page-relative metadata. They never change the column
	// offsets of a selected rectangle, nor depend on the visible index.
	prefix := 0
	if s.includeRowNames {
		prefix = 1
	}
	record := make([]string, prefix+end-s.first)
	var quoteEmpty []bool
	if s.distinguishEmpty || s.markMissing {
		quoteEmpty = make([]bool, len(record))
	}
	if headers {
		if s.includeRowNames {
			record[0] = "row.names"
		}
		for i := s.first; i < end; i++ {
			record[prefix+i-s.first] = exportColumnHeader(gridField(s.page, s.sourceIndex(i)+1), s.labels)
		}
		if !writer.record(record, quoteEmpty, safe) {
			return writer.output.String(), nil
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
			if s.markMissing && record[0] == gridMissingMarker {
				return "", errGridMarkerCollision
			}
		}
		for i := s.first; i < end; i++ {
			value, loaded := gridFieldValue(s.page, row, s.sourceIndex(i)+1)
			if !loaded {
				return "", errScienceResultChanged
			}
			if value == nil {
				if s.markMissing {
					record[prefix+i-s.first] = gridMissingMarker
				}
			} else {
				if s.markMissing && *value == gridMissingMarker {
					return "", errGridMarkerCollision
				}
				record[prefix+i-s.first] = *value
				if quoteEmpty != nil && *value == "" {
					quoteEmpty[prefix+i-s.first] = true
				}
			}
		}
		if !writer.record(record, quoteEmpty, safe) {
			return writer.output.String(), nil
		}
	}
	return writer.output.String(), nil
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
		s.first, s.end, s.order = first-1, end, g.cells.order
	}
	return s
}

func (s *gridSelection) tsv() (string, error) {
	return s.clipboardTSV(false, false)
}

func (s *gridSelection) clipboardTSV(headers, safe bool) (string, error) {
	// Clipboard quotes a loaded empty string. A nil cell stays a blank field.
	// A saved file still follows the option, which defaults to both blank.
	// A one-column record still writes both as "" so the row is kept.
	copied := *s
	copied.distinguishEmpty, copied.markMissing = true, false
	value, err := copied.encode(context.Background(), '\t', headers, safe)
	return strings.TrimSuffix(value, "\n"), err
}

func (a *App) gridCopyNamesMenu(menu *ui.MenuItems, g *scienceGrid) {
	// A preview owns a different set of axes. Do not copy the hidden grid
	// behind it. The transpose command already copies its own headings.
	if g.transpose.on || g.slice.on || g.listDrill.on {
		return
	}
	disabled := g.stale || g.page == nil || g.page.Stale || g.selected.Len() == 0 || len(g.page.Columns) == 0
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.copyNames")).Icon(icons.Columns2).
		Description(i18n.Shared(g.language, "desktop.science.grid.copyNamesHint")).Disabled(disabled).Clicked() && !disabled {
		a.copyGridText(g.selectedFields().clipboardTSV(true, true))
	}
	a.gridSelectedNamesMenu(menu, g)
}

func (a *App) gridSelectedNamesMenu(menu *ui.MenuItems, g *scienceGrid) {
	if g.page == nil || len(g.page.RowNames) == 0 || g.transpose.on || g.slice.on || g.listDrill.on {
		return
	}
	disabled := !g.canCopySelectedRowNames()
	if menu.Item(i18n.Shared(g.language, "desktop.science.grid.context.copyRowNames")).Icon(icons.Tag).
		Description(i18n.Shared(g.language, "desktop.science.grid.context.copyRowNamesHint")).Disabled(disabled).Clicked() && !disabled {
		a.copyGridText(g.selectedRowNamesTSV())
	}
}

func (g *scienceGrid) canCopySelectedRowNames() bool {
	return !g.stale && g.page != nil && !g.page.Stale && len(g.page.RowNames) == len(g.page.Rows) && g.selected.Len() > 0 && !g.transpose.on && !g.slice.on && !g.listDrill.on
}

func (g *scienceGrid) selectedRowNamesTSV() (string, error) {
	if !g.canCopySelectedRowNames() {
		return "", errScienceResultChanged
	}
	selection := g.selection()
	if len(selection.rows) != g.selected.Len() {
		return "", errScienceResultChanged
	}
	// Use the usual spreadsheet safeguards and quoting, but include only
	// the metadata prefix. Empty data ranges at the end also work for a
	// zero-column matrix, where both endpoints are zero.
	selection.first, selection.end = len(g.page.Columns), len(g.page.Columns)
	selection.includeRowNames = true
	return selection.clipboardTSV(false, true)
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
	// A tab can close or lose its source while the staged file is being
	// synced. Check the same cancellation token immediately before install.
	var expected documentio.Baseline
	if !missing {
		expected = documentio.Bytes(baseline)
	}
	return documentio.WriteAtomicText(ctx, path, documentio.Bytes(value), expected, limit)
}

func (a *App) exportScienceRows(g *scienceGrid, delimiter rune) {
	if g.stale || g.slice.on || g.export.pending != nil || g.export.result != nil || g.selected.Len() == 0 {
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
				if errors.Is(err, errGridMarkerCollision) {
					a.notifyError(i18n.Shared(a.language(), "desktop.science.grid.missing.conflict"))
					return
				}
				a.operationFailed("table_export", documentLogError(err))
				a.notifyError(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exportFailed", map[string]string{"reason": treeErrorReason(err)}))
				return
			}
			count := strconv.Itoa(len(s.rows))
			if neutral {
				a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.science.grid.exportPreview.saved", map[string]string{"count": count}))
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exported", map[string]string{"count": count}))
		}
	})
}

func (a *App) gridActionsMenu(c ui.C, g *scienceGrid, label string, build func(*ui.MenuItems, float32)) {
	lang := a.language()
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
		menu.RowHeight(24)
		build(menu, width)
	})
}

func (a *App) gridSelectPageAction(c ui.C, menu *ui.MenuItems, g *scienceGrid) {
	lang := a.language()
	selectAll := i18n.Shared(lang, "desktop.science.grid.selectPage")
	if g.continuous {
		selectAll = i18n.Shared(lang, "desktop.science.grid.scroll.selectAll")
	}
	if menu.Item(selectAll).Icon(icons.SquareDashedMousePointer).Keys(ui.Primary, "a").Disabled(g.slice.on || g.Len() == 0).Clicked() {
		g.selectPage()
		g.focusLoadedRow(c.Canvas(), max(g.currentRow(), 0))
	}
}

// These actions only change the already loaded window. Keep them together
// so a suspended stack frame never offers an action that reads the console.
func (a *App) gridDisplayActions(menu *ui.MenuItems, g *scienceGrid) {
	lang := a.language()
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
	if len(g.page.RowNames) > 0 && menu.Item(i18n.Shared(lang, "desktop.science.grid.showRowNames")).Checked(!g.hideRowNames).Toggled() {
		g.hideRowNames = !g.hideRowNames
		g.refreshPreviewHeaders()
		g.measured = false
		g.previews = make([][]string, g.Len())
	}
	if menu.Item(i18n.Shared(lang, "desktop.science.grid.whitespace.show")).Checked(g.markWhitespace).Toggled() {
		g.showGridWhitespace(!g.markWhitespace)
	}
	if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.spacious")).Checked(g.wideRows).Toggled() {
		g.wideRows = !g.wideRows
	}
}

func (a *App) scienceGridActions(c ui.C, g *scienceGrid, paneWidth float32, busy bool, send func(datasession.Request)) {
	lang := a.language()
	a.gridActionsMenu(c, g, i18n.Shared(lang, "desktop.scienceGrid.actions"), func(menu *ui.MenuItems, width float32) {
		selected := g.selected.Len() != 0
		fieldValue, fieldLabel, cell := a.gridFieldCopy(g)
		canCopy := selected
		if g.slice.on {
			// The slice has a single-cell cursor. Its original selection
			// belongs to the grid beneath the preview.
			canCopy = cell
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.grid.copySelection")).Icon(icons.Copy).Keys(ui.Primary, "c").Disabled(!canCopy).Clicked() {
			if g.slice.on {
				a.copyScienceCell(g)
			} else {
				a.copyScienceSelection(g)
			}
		}
		if menu.Item(fieldLabel).Icon(icons.FileText).Keys(ui.Primary|ui.Shift, "c").Disabled(!cell).Clicked() {
			a.copyMenuText(fieldValue)
		}
		if g.slice.on {
			unavailable := !(gridPreviewRows{g, g.slice.view}).current()
			if menu.Item(g.sliceCopyLabel()).Icon(icons.TableProperties).
				Description(i18n.Shared(lang, "desktop.science.grid.copyNamesHint")).Disabled(unavailable).Clicked() {
				a.copyGridText(g.sliceTSV())
			}
			a.gridSliceCodeAction(menu, g, busy, send)
			a.gridSliceExportAction(menu, g)
		}
		if menu.Item(i18n.Shared(lang, "desktop.scienceGrid.copy")).Icon(icons.ScrollText).Disabled(!selected || g.slice.on).Clicked() {
			if g.transpose.on {
				a.copyGridText(g.selectionTSV())
			} else {
				a.copyGridText(g.selection().tsv())
			}
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.grid.compare.title")).Icon(icons.GitCompare).Disabled(g.slice.on || !g.canCompareValues()).Clicked() {
			g.openComparison()
		}
		swap := i18n.Shared(lang, "desktop.science.grid.transpose.swap")
		if g.transpose.on {
			swap = i18n.Shared(lang, "desktop.science.grid.transpose.restore")
		}
		if menu.Item(swap).Icon(icons.ArrowUpDown).Chosen(g.transpose.on).Disabled(g.slice.on).Clicked() {
			g.toggleTranspose()
		}
		a.gridSelectPageAction(c, menu, g)

		menu.Separator()
		a.gridToolbarOverflow(menu, g, paneWidth)
		a.gridRefreshChoice(menu, g)
		a.gridDisplayActions(menu, g)
		// The selection beneath a slice is hidden. Only offer the slice's
		// own export, never quick-save the parent selection by mistake.
		if g.slice.on {
			return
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
		menu.Sub(i18n.Shared(lang, "desktop.science.grid.analysis.exportOptions"), func(sub *ui.MenuItems) {
			sub.WidthRange(min(width, 240), width)
			if len(g.page.RowNames) > 0 && sub.Item(i18n.Shared(lang, "desktop.science.grid.includeRowNames")).Checked(g.export.includeRowNames).Disabled(pending).Toggled() {
				g.export.includeRowNames = !g.export.includeRowNames
			}
			if sub.Item(i18n.Shared(lang, "desktop.scienceGrid.omitHeaders")).Checked(g.export.omitHeaders).Disabled(pending).Toggled() {
				g.export.omitHeaders = !g.export.omitHeaders
			}
			if sub.Item(i18n.Shared(lang, "desktop.scienceGrid.raw")).Description(i18n.Shared(lang, "desktop.science.grid.trustedOnly")).
				Checked(g.export.raw).Disabled(pending).Toggled() {
				g.export.raw = !g.export.raw
			}
			if sub.Item(i18n.Shared(lang, "desktop.scienceGrid.distinguishEmpty")).Description(i18n.Shared(lang, "desktop.science.grid.exportPreview.encodingScope")).
				Checked(g.export.distinguishEmpty || g.export.markMissing).Disabled(pending || g.export.markMissing).Toggled() {
				g.export.distinguishEmpty = !g.export.distinguishEmpty
			}
			if sub.Item(i18n.Shared(lang, "desktop.science.grid.missing.option")).Description(i18n.Shared(lang, "desktop.science.grid.missing.hint")).
				Checked(g.export.markMissing).Disabled(pending).Toggled() {
				g.export.markMissing = !g.export.markMissing
			}
			a.gridCopyNamesMenu(sub, g)
		}).Icon(icons.Settings)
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
