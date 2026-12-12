package workbench

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/documentio"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/icons"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type gridExport struct {
	omitHeaders, raw bool
	pending          *gridSelection
}

// Retain the immutable accepted page while a native save dialog is open.
// A later selection, filter, or page request must not change the export.
type gridSelection struct {
	page       *datasession.Table
	rows       []int
	first, end int // zero-based columns, end exclusive, zero end means whole rows
}

func (g *scienceGrid) selection() *gridSelection {
	s := &gridSelection{page: g.page, rows: make([]int, 0, g.selected.Len())}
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

func (s *gridSelection) encode(ctx context.Context, delimiter rune, headers, safe bool) (string, error) {
	var output strings.Builder
	writer := csv.NewWriter(&output)
	writer.Comma = delimiter
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	record := make([]string, end-s.first)
	write := func() error {
		if safe {
			for i, value := range record {
				record[i] = spreadsheetText(value)
			}
		}
		// csv.Writer emits a bare newline for one empty field, which CSV
		// readers skip. Flush earlier records before quoting this one.
		if len(record) == 1 && record[0] == "" {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			output.WriteString("\"\"\n")
			return nil
		}
		return writer.Write(record)
	}
	if headers {
		for i, column := range s.page.Columns[s.first:end] {
			record[i] = column.Name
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
		values := s.page.Rows[row]
		for i := s.first; i < min(end, len(values)); i++ {
			if values[i] != nil {
				record[i-s.first] = *values[i]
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
	s := g.selection()
	if g.cells.anchorColumn > 0 {
		first, end := g.cellColumns()
		s.first, s.end = first-1, end
	}
	return s.tsv()
}

func (s *gridSelection) tsv() (string, error) {
	value, err := s.encode(context.Background(), '\t', false, false)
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
	if g.export.pending != nil || g.selected.Len() == 0 {
		return
	}
	s := g.selection()
	headers, safe := !g.export.omitHeaders, !g.export.raw
	lang := a.language()
	extension := "csv"
	title := i18n.Shared(lang, "desktop.scienceGrid.exportCSV")
	if delimiter == '\t' {
		extension = "tsv"
		title = i18n.Shared(lang, "desktop.scienceGrid.exportTSV")
	}
	options := app.SaveFileOptions{Title: title, DefaultExtension: extension,
		SuggestedName: i18n.SharedFormat(lang, "desktop.scienceGrid.filename", map[string]string{"extension": extension}),
		Filters:       []app.FileFilter{{Name: title, Pattern: "*." + extension}}}
	g.export.pending = s
	a.background(a.project, 0, func(ctx context.Context) func(*App) {
		path, err := app.SaveFile(options)
		if err == nil && path != "" {
			err = s.save(ctx, path, delimiter, headers, safe)
		}
		return func(a *App) {
			if g.export.pending != s {
				return
			}
			g.export.pending = nil
			if errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled) || err == nil && path == "" {
				return
			}
			if err != nil {
				a.operationFailed("table_export", documentLogError(err))
				a.notifyError(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exportFailed", map[string]string{"reason": treeErrorReason(err)}))
				return
			}
			a.notifySuccess(i18n.SharedFormat(a.language(), "desktop.scienceGrid.exported", map[string]string{"count": strconv.Itoa(len(s.rows))}))
		}
	})
}

func (a *App) scienceGridActions(c ui.C, g *scienceGrid) {
	lang := a.language()
	trigger, clicked := a.toolIconButton(c, i18n.Shared(lang, "desktop.scienceGrid.actions"), icons.Ellipsis, g.actionsOpen, false)
	if clicked {
		g.actionsOpen = !g.actionsOpen
	}
	ui.Popover(c, trigger, &g.actionsOpen, ui.PopoverSpec{Width: 274, Align: ui.End}, func() {
		ui.Column(c).FillWidth().Pad(6).Gap(4).Children(func() {
			if ui.Button(c.Part("copy-selection"), i18n.Shared(lang, "desktop.science.grid.copySelection")).Ghost().Icon(icons.Copy).FillWidth().Disabled(g.selected.Len() == 0).Clicked() {
				g.actionsOpen = false
				a.copyScienceSelection(g)
			}
			_, cell := g.currentCell()
			if ui.Button(c.Part("copy-cell"), i18n.Shared(lang, "desktop.scienceGrid.copyCell")).Ghost().Icon(icons.Copy).FillWidth().Disabled(!cell).Clicked() {
				g.actionsOpen = false
				a.copyScienceCell(g)
			}
			if ui.Button(c.Part("copy"), i18n.Shared(lang, "desktop.scienceGrid.copy")).Ghost().Icon(icons.Copy).FillWidth().Disabled(g.selected.Len() == 0).Clicked() {
				g.actionsOpen = false
				a.copyGridText(g.selection().tsv())
			}
			if ui.Button(c.Part("select-page"), i18n.Shared(lang, "desktop.science.grid.selectPage")).Ghost().FillWidth().Disabled(g.Len() == 0).Clicked() {
				g.actionsOpen = false
				g.selectPage()
				canvas := c.Canvas()
				canvas.RequestFocusOnce(g.state.Rows().At(max(g.currentRow(), 0)))
			}
			ui.Divider(c)
			if ui.Button(c.Part("fit"), i18n.Shared(lang, "desktop.scienceGrid.fit")).Ghost().Icon(icons.Columns2).FillWidth().Clicked() {
				g.actionsOpen = false
				g.widths = nil
				g.measured = false
			}
			ui.Checkbox(c.Part("density"), &g.wideRows, i18n.Shared(lang, "desktop.scienceGrid.spacious"))
			ui.Divider(c)
			ui.Text(c, i18n.Shared(lang, "desktop.scienceGrid.export")).Bold().PadX(4)
			ui.Checkbox(c.Part("omit-header"), &g.export.omitHeaders, i18n.Shared(lang, "desktop.scienceGrid.omitHeaders"))
			ui.Checkbox(c.Part("raw"), &g.export.raw, i18n.Shared(lang, "desktop.scienceGrid.raw")).Tooltip(i18n.Shared(lang, "desktop.scienceGrid.rawHint"))
			ui.Row(c).FillWidth().Gap(4).Children(func() {
				disabled := g.export.pending != nil || g.selected.Len() == 0
				if ui.Button(c.Part("csv"), i18n.Shared(lang, "desktop.scienceGrid.exportCSV")).Icon(icons.Download).Outline().Grow(1).Disabled(disabled).Clicked() {
					g.actionsOpen = false
					c.After(func() { a.exportScienceRows(g, ',') })
				}
				if ui.Button(c.Part("tsv"), i18n.Shared(lang, "desktop.scienceGrid.exportTSV")).Icon(icons.Download).Outline().Grow(1).Disabled(disabled).Clicked() {
					g.actionsOpen = false
					c.After(func() { a.exportScienceRows(g, '\t') })
				}
			})
		})
	})
}
