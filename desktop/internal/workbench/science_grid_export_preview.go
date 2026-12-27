package workbench

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type gridExportScope uint8

const (
	gridExportScopeSelection gridExportScope = iota
	gridExportScopeLoaded
	gridExportScopeMatching
	gridExportScopeSlice
)

type gridExportBlock uint8

const (
	gridExportReady gridExportBlock = iota
	gridExportNoSelection
	gridExportUnstable
	gridExportNoPage
	gridExportMarkerConflict
)

type gridExportPreviewKind uint8

const (
	gridExportPreviewExact gridExportPreviewKind = iota
	gridExportPreviewPrefix
	gridExportPreviewUnavailable
)

const (
	gridExportPreviewLines = 5
	gridExportPreviewBytes = 4096
)

// Choices survive closing the dialog. page is the accepted table the open
// preview was built from; a replacement closes the dialog instead of mixing
// the two sources into one file.
type gridExportPreview struct {
	open, labels, tsv, askedSchema bool
	scope                          gridExportScope
	page                           *datasession.Table
	slice                          *gridPreviewTable
	duplicates                     ui.ListState
}

func (p gridExportPreview) delimiter() rune {
	if p.tsv {
		return '\t'
	}
	return ','
}

func (p *gridExportPreview) close() {
	p.open, p.askedSchema, p.page, p.slice = false, false, nil, nil
}

func (g *scienceGrid) dropExportPreview() { g.export.preview.close() }

func (g *scienceGrid) keepExportPreview() bool {
	if !g.export.preview.open {
		return false
	}
	if g.stale || g.page == nil || g.page.Stale || g.export.preview.page != g.page ||
		!g.exportAxesCurrent(g.export.preview.slice) {
		g.dropExportPreview()
		return false
	}
	return true
}

type gridExportCheck struct {
	column int // one-based source column, zero for the generated row-name field
	header string
}

func (item gridExportCheck) label(lang i18n.Language) string {
	if item.column == 0 {
		return i18n.Shared(lang, "desktop.science.grid.rowNames") + " · " + item.header
	}
	return i18n.SharedFormat(lang, "desktop.science.grid.exportPreview.duplicate", map[string]string{
		"column": strconv.Itoa(item.column), "header": item.header,
	})
}

type gridExportPlan struct {
	markMissing   bool
	scope         gridExportScope
	block         gridExportBlock
	rows, columns int
	checks        []gridExportCheck
	checksPartial bool
	preview       string
	previewCut    bool
	kind          gridExportPreviewKind
	local         *gridSelection
	slice         *gridPreviewTable
	remote        bool
}

// The writer quotes even a missing field in a one-column record. Count
// every field in the file, including row names when the user requests them.
func (plan gridExportPlan) encodingHint(lang i18n.Language, distinguish bool) string {
	switch {
	case plan.columns < 1:
		return ""
	case plan.markMissing:
		return i18n.Shared(lang, "desktop.science.grid.missing.hint")
	case plan.columns == 1:
		return i18n.Shared(lang, "desktop.science.grid.exportPreview.encodingSingle")
	case distinguish:
		return i18n.Shared(lang, "desktop.scienceGrid.distinguishEmptyHint")
	default:
		return i18n.Shared(lang, "desktop.science.grid.exportPreview.encoding")
	}
}

// Names stay the file default. A label is used only when the preview asks
// for labels and the column actually has one.
func exportColumnHeader(column datasession.Column, labels bool) string {
	if labels {
		if label := strings.TrimSpace(column.Label); label != "" {
			return label
		}
	}
	return column.Name
}

func (s *gridSelection) exportedColumns() ([]datasession.Column, int) {
	if s == nil || s.page == nil {
		return nil, 0
	}
	end := s.end
	if end == 0 {
		end = len(s.page.Columns)
	}
	if s.first < 0 || end < s.first || end > gridFieldCount(s.page) || s.order == nil && end > len(s.page.Columns) {
		return nil, 0
	}
	if s.order != nil {
		cols := make([]datasession.Column, len(s.order.columns))
		for i, local := range s.order.columns {
			if local < 1 || local > gridFieldCount(s.page) {
				return nil, 0
			}
			cols[i] = gridField(s.page, local)
		}
		return cols, s.page.ColumnOffset + 1
	}
	return s.page.Columns[s.first:end], s.page.ColumnOffset + s.first + 1
}

func (g *scienceGrid) loadedExportSelection(labels, names bool) *gridSelection {
	rows := make([]int, g.Len())
	for i := range rows {
		rows[i] = i
	}
	return &gridSelection{page: g.page, rows: rows, includeRowNames: names, labels: labels, distinguishEmpty: g.export.distinguishEmpty, markMissing: g.export.markMissing}
}

// Compare the fields a CSV or TSV reader sees. Delimiters and quotes are
// escaped by the writer, but its spreadsheet protection adds a literal
// apostrophe. The optional row-name field precedes the source columns.
type gridExportHeaders struct {
	order                  *gridCellOrder
	labels, rowNames, safe bool
}

func (h gridExportHeaders) duplicates(cols []datasession.Column, firstAbsolute int) []gridExportCheck {
	if len(cols) == 0 || len(cols) == 1 && !h.rowNames {
		return nil
	}
	const rowHeader = "row.names"
	counts := make(map[string]int, len(cols))
	if h.rowNames {
		counts[rowHeader]++
	}
	headers := make([]string, len(cols))
	for i, col := range cols {
		header := exportColumnHeader(col, h.labels)
		if h.safe && gridSpreadsheetPrefix(header) {
			header = "'" + header
		}
		headers[i] = header
		counts[header]++
	}
	var checks []gridExportCheck
	if h.rowNames && counts[rowHeader] > 1 {
		checks = append(checks, gridExportCheck{header: rowHeader})
	}
	for i, header := range headers {
		if counts[header] > 1 {
			at := firstAbsolute + i
			if h.order != nil {
				at = h.order.position(firstAbsolute, i)
			}
			checks = append(checks, gridExportCheck{column: at, header: header})
		}
	}
	return checks
}

func (plan *gridExportPlan) sample(s *gridSelection, delimiter rune, headers, safe bool) {
	if s == nil || s.page == nil {
		plan.block = gridExportNoPage
		return
	}
	view := *s
	if len(view.rows) > gridExportPreviewLines {
		view.rows = view.rows[:gridExportPreviewLines]
	}
	text, err := view.encodeLimit(context.Background(), delimiter, headers, safe, gridExportPreviewBytes+1)
	switch {
	case errors.Is(err, errGridMarkerCollision):
		plan.block = gridExportMarkerConflict
	case err != nil:
		plan.block = gridExportNoPage
	default:
		plan.block = gridExportReady
		plan.preview, plan.previewCut = trimExportPreview(text)
	}
}

func trimExportPreview(text string) (string, bool) {
	if len(text) <= gridExportPreviewBytes {
		return text, false
	}
	end := gridExportPreviewBytes
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end], true
}

func (g *scienceGrid) matchingExportColumns() ([]datasession.Column, int, bool) {
	if gridCatalogMatches(g.catalog.columns, g.page) {
		return g.catalog.columns, 1, false
	}
	if g.page.ColumnOffset == 0 && len(g.page.Columns) == g.page.TotalColumns {
		return g.page.Columns, 1, false
	}
	return g.page.Columns, g.page.ColumnOffset + 1, true
}

func (g *scienceGrid) exportMatchingUnstable(stable bool) bool {
	page := g.page
	if page == nil {
		return true
	}
	complete := page.Offset == 0 && page.ColumnOffset == 0 && len(page.Rows) == page.Total && len(page.Columns) == page.TotalColumns && page.TotalColumns > 0
	// A page that already holds every cell is written from that snapshot.
	// SAS still must not issue a second query to fill a hole.
	return !stable && !gridResultSinglePage(page) && !complete
}

func (g *scienceGrid) planLocal(plan gridExportPlan, s *gridSelection, headers, safe bool, delimiter rune) gridExportPlan {
	cols, start := s.exportedColumns()
	if cols == nil {
		plan.block = gridExportNoPage
		return plan
	}
	plan.local = s
	plan.rows = len(s.rows)
	plan.columns = len(cols)
	if s.includeRowNames {
		plan.columns++
	}
	if headers {
		fields := gridExportHeaders{labels: s.labels, rowNames: s.includeRowNames, safe: safe, order: s.order}
		plan.checks = fields.duplicates(cols, start)
	}
	plan.sample(s, delimiter, headers, safe)
	plan.kind = gridExportPreviewExact
	plan.remote = false
	plan.checksPartial = false
	return plan
}

// stable is true only for the bundled R session. The plan never reads the
// session: a matching range that is not already on screen is marked remote
// and written later as one export, or refused when that export would have
// to stitch independent SAS queries.
func (g *scienceGrid) exportPreviewPlan(stable bool) gridExportPlan {
	if g == nil || g.page == nil || g.stale {
		return gridExportPlan{block: gridExportNoPage}
	}
	chosen := g.export.preview.scope
	plan := gridExportPlan{scope: chosen, markMissing: g.export.markMissing}
	labels := g.export.preview.labels
	names := g.includeRowNames()
	headers := !g.export.omitHeaders
	safe := !g.export.raw
	delimiter := g.export.preview.delimiter()
	if view := g.export.preview.slice; view != nil || g.slice.on {
		plan.scope, plan.slice = gridExportScopeSlice, view
		if !g.exportAxesCurrent(view) || g.export.preview.page != g.page {
			plan.block = gridExportNoPage
			return plan
		}
		return g.planLocal(plan, g.sliceExportSelection(labels, names), headers, safe, delimiter)
	}
	switch chosen {
	case gridExportScopeLoaded:
		return g.planLocal(plan, g.loadedExportSelection(labels, names), headers, safe, delimiter)
	case gridExportScopeMatching:
		return g.planMatching(plan, stable, labels, names, headers, safe, delimiter)
	default:
		plan.scope = gridExportScopeSelection
		if g.selected.Len() == 0 {
			plan.block = gridExportNoSelection
			return plan
		}
		s := g.selectedFields()
		s.labels = labels
		s.includeRowNames = names
		return g.planLocal(plan, s, headers, safe, delimiter)
	}
}

func (g *scienceGrid) planMatching(plan gridExportPlan, stable, labels, names, headers, safe bool, delimiter rune) gridExportPlan {
	page := g.page
	if page.Total < 0 || page.TotalColumns < 1 || page.ColumnOffset < 0 || page.Offset < 0 || len(page.Columns) == 0 || page.Total < page.Offset+len(page.Rows) {
		plan.block = gridExportNoPage
		return plan
	}
	plan.rows = page.Total
	plan.columns = page.TotalColumns
	if names {
		plan.columns++
	}
	complete := page.Offset == 0 && page.ColumnOffset == 0 && len(page.Rows) == page.Total && len(page.Columns) == page.TotalColumns
	if g.exportMatchingUnstable(stable) {
		plan.block = gridExportUnstable
		return plan
	}
	if complete {
		return g.planLocal(plan, g.loadedExportSelection(labels, names), headers, safe, delimiter)
	}
	if headers {
		cols, start, partial := g.matchingExportColumns()
		fields := gridExportHeaders{labels: labels, rowNames: names, safe: safe}
		plan.checks = fields.duplicates(cols, start)
		plan.checksPartial = partial
	}
	fullWidth := page.Offset == 0 && page.ColumnOffset == 0 && len(page.Columns) == page.TotalColumns
	if fullWidth {
		sample := g.loadedExportSelection(labels, names)
		plan.sample(sample, delimiter, headers, safe)
		plan.kind = gridExportPreviewPrefix
		plan.remote = true
		return plan
	}
	plan.kind = gridExportPreviewUnavailable
	plan.remote = true
	plan.block = gridExportReady
	return plan
}

// A matching export can check duplicate names from the column list. That
// read is one schema request, never a chain of data queries.
func (g *scienceGrid) exportPreviewNeedsSchema(plan gridExportPlan) bool {
	return g.exportPreviewSchemaPending(plan) && g.catalog.token == 0
}

func (g *scienceGrid) exportPreviewSchemaPending(plan gridExportPlan) bool {
	return plan.scope == gridExportScopeMatching && plan.block == gridExportReady && plan.checksPartial &&
		g.page != nil && g.page.TotalColumns <= gridCatalogLimit && !g.catalog.failed &&
		(g.catalog.token != 0 || !g.export.preview.askedSchema)
}

func (a *App) saveExportPreview(g *scienceGrid, plan gridExportPlan, schemaPending bool) {
	if g.page == nil || g.page != g.export.preview.page || g.stale || g.page.Stale ||
		plan.slice != g.export.preview.slice || !g.exportAxesCurrent(plan.slice) {
		a.operationRejected("table_export", "source_changed")
		a.notifyError(i18n.Shared(a.language(), "desktop.science.result.changed"))
		g.dropExportPreview()
		return
	}
	if plan.block != gridExportReady || schemaPending || plan.remote && a.gridResultTab(g) == nil || !plan.remote && plan.local == nil {
		a.operationRejected("table_export", "range_unavailable")
		return
	}
	a.performed("science.grid.exportPreview.save", surfaceButton)
	delimiter := g.export.preview.delimiter()
	labels := g.export.preview.labels
	g.dropExportPreview()
	if plan.remote {
		a.exportGridResult(g, delimiter, labels, app.SaveFile)
		return
	}
	a.exportFrozenSelection(g, plan.local, delimiter, true)
}

// Changing the scope or restoring headers can make the schema necessary
// on a passive repaint. That repaint has no input event to run c.After.
// Recheck the queued read against the page and current modal on the UI thread.
func (a *App) postExportSchema(p *project, tab *scienceTableTab, req datasession.Request) {
	page := tab.grid.page
	a.post(func(a *App) {
		g := &tab.grid
		if req.CatalogToken == 0 || req.CatalogToken != g.catalog.token {
			return
		}
		preview := &g.export.preview
		if a.project != p || a.closingProject || p.science.tables.open[tab.member] != tab ||
			g.stale || page == nil || page.Stale || g.page != page || tab.page != page ||
			!preview.open || preview.page != page || preview.slice != nil || preview.scope != gridExportScopeMatching ||
			g.export.omitHeaders || p.science.busy {
			// The next idle paint can retry if the same check is still needed.
			g.catalog.token = 0
			preview.askedSchema = false
			return
		}
		if p.science.client != nil && p.trust.allowed() {
			a.sendScienceTo(p, req, tab)
		}
		if !p.science.busy {
			tab.receiveCatalog(req, datasession.Response{Interrupted: true})
		}
	})
}

func (a *App) scienceGridExportPreview(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	if !g.keepExportPreview() {
		return
	}
	lang := a.language()
	stable := a.project != nil && a.project.science.active() == &integrations.R
	plan := g.exportPreviewPlan(stable)
	if !busy && send != nil && g.exportPreviewNeedsSchema(plan) {
		g.export.preview.askedSchema = true
		send(g.catalogRequest())
	}
	schemaPending := send != nil && g.exportPreviewSchemaPending(plan)
	saveDisabled := plan.block != gridExportReady || schemaPending || g.export.pending != nil || g.export.result != nil || plan.remote && a.gridResultTab(g) == nil || !plan.remote && plan.local == nil
	title := i18n.Shared(lang, "desktop.science.grid.exportPreview.title")
	if plan.scope == gridExportScopeSlice {
		title = i18n.Shared(lang, "desktop.science.grid.slice.exportTitle")
	}
	if title == "" {
		// The accessible name has to be present before the shared catalog is regenerated.
		title = i18n.Shared(lang, "desktop.scienceGrid.export")
	}
	ui.Modal(c, &g.export.preview.open, title, ui.ModalSpec{Width: 640}, func() {
		ui.Scroll(c.Part("body")).Scrollbars().FillWidth().MaxHeight(460).Gap(8).Children(func() {
			if plan.scope != gridExportScopeSlice {
				a.exportPreviewScopes(c, g, lang, stable)
			}
			a.exportPreviewFormat(c, g, lang)
			ui.Text(c, i18n.SharedFormat(lang, "desktop.science.grid.exportPreview.count", map[string]string{
				"rows": strconv.Itoa(plan.rows), "columns": strconv.Itoa(plan.columns),
			})).Bold().FillWidth()
			if plan.scope == gridExportScopeSlice {
				ui.Text(c, g.sliceRangeLabel()).FillWidth().Color(a.colors.Subtle).Ellipsis().EllipsisTooltip(true)
			} else if plan.local != nil {
				ui.Text(c, plan.local.rangeLabel(lang)).FillWidth().Color(a.colors.Subtle)
			} else if plan.scope == gridExportScopeMatching && g.page != nil && plan.block != gridExportNoPage {
				ui.Text(c, gridResultScope(lang, g.page)).FillWidth().Color(a.colors.Subtle)
			}
			a.exportPreviewOptions(c, g, lang)
			if hint := plan.encodingHint(lang, g.export.distinguishEmpty); hint != "" {
				ui.Paragraph(c, hint, 3).FillWidth().Color(a.colors.Subtle)
			}
			a.exportPreviewChecks(c, g, lang, plan, schemaPending)
			a.exportPreviewBody(c, lang, plan)
		})
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			g.dropExportPreview()
		}
		ui.Spacer(c)
		save := i18n.Shared(lang, "desktop.scienceGrid.exportCSV")
		if g.export.preview.tsv {
			save = i18n.Shared(lang, "desktop.scienceGrid.exportTSV")
		}
		if ui.Button(c.Part("save"), save).Disabled(saveDisabled).Clicked() {
			a.saveExportPreview(g, plan, schemaPending)
		}
	})
	if !g.export.preview.open {
		g.dropExportPreview()
	}
}

func (a *App) exportPreviewScopes(c ui.C, g *scienceGrid, lang i18n.Language, stable bool) {
	labels := [3]string{
		i18n.Shared(lang, "desktop.science.grid.exportPreview.selection"),
		i18n.Shared(lang, "desktop.science.grid.exportPreview.loaded"),
		i18n.Shared(lang, "desktop.science.grid.exportPreview.matching"),
	}
	ui.Row(c.Part("scopes")).FillWidth().Gap(4).Children(func() {
		for i, scope := range []gridExportScope{gridExportScopeSelection, gridExportScopeLoaded, gridExportScopeMatching} {
			disabled := false
			tip := ""
			switch scope {
			case gridExportScopeSelection:
				if g.selected.Len() == 0 {
					disabled = true
					tip = i18n.Shared(lang, "desktop.science.grid.exportPreview.noSelection")
				}
			case gridExportScopeMatching:
				if g.exportMatchingUnstable(stable) {
					disabled = true
					tip = i18n.Shared(lang, "desktop.science.result.sasLimit")
				}
			}
			button := ui.Button(c.Part("scope-"+strconv.Itoa(i)), labels[i]).Small().Grow(1)
			if scope == g.export.preview.scope {
				button = button.Color(a.colors.Accent)
			} else {
				button = button.Ghost()
			}
			if tip != "" {
				button = button.Tooltip(tip)
			}
			if button.Disabled(disabled).Clicked() {
				g.export.preview.scope = scope
			}
		}
	})
}

func (a *App) exportPreviewFormat(c ui.C, g *scienceGrid, lang i18n.Language) {
	ui.Row(c.Part("formats")).FillWidth().Gap(4).Children(func() {
		for _, tsv := range []bool{false, true} {
			label := i18n.Shared(lang, "desktop.science.grid.exportPreview.csv")
			part := "csv"
			if tsv {
				label = i18n.Shared(lang, "desktop.science.grid.exportPreview.tsv")
				part = "tsv"
			}
			button := ui.Button(c.Part(part), label).Small()
			if tsv == g.export.preview.tsv {
				button = button.Color(a.colors.Accent)
			} else {
				button = button.Ghost()
			}
			if button.Clicked() {
				g.export.preview.tsv = tsv
			}
		}
		names := ui.Button(c.Part("names"), i18n.Shared(lang, "desktop.science.grid.headerNames")).Small()
		labels := ui.Button(c.Part("labels"), i18n.Shared(lang, "desktop.science.grid.headerLabels")).Small()
		if g.export.preview.labels {
			names = names.Ghost()
			labels = labels.Color(a.colors.Accent)
		} else {
			names = names.Color(a.colors.Accent)
			labels = labels.Ghost()
		}
		if names.Clicked() {
			g.export.preview.labels = false
		}
		if labels.Clicked() {
			g.export.preview.labels = true
		}
	})
}

func (a *App) exportPreviewOptions(c ui.C, g *scienceGrid, lang i18n.Language) {
	ui.Column(c.Part("options")).FillWidth().Gap(4).Children(func() {
		if len(g.page.RowNames) > 0 {
			ui.Checkbox(c.Part("row-names"), &g.export.includeRowNames, i18n.Shared(lang, "desktop.science.grid.includeRowNames"))
		}
		ui.Checkbox(c.Part("omit-headers"), &g.export.omitHeaders, i18n.Shared(lang, "desktop.scienceGrid.omitHeaders"))
		ui.Checkbox(c.Part("raw"), &g.export.raw, i18n.Shared(lang, "desktop.scienceGrid.raw")).Tooltip(i18n.Shared(lang, "desktop.scienceGrid.rawHint"))
		distinguish := g.export.distinguishEmpty || g.export.markMissing
		if ui.Checkbox(c.Part("distinguish-empty"), &distinguish, i18n.Shared(lang, "desktop.scienceGrid.distinguishEmpty")).
			Disabled(g.export.markMissing).Tooltip(i18n.Shared(lang, "desktop.science.grid.exportPreview.encodingScope")).Changed() {
			g.export.distinguishEmpty = distinguish
		}
		ui.Checkbox(c.Part("mark-missing"), &g.export.markMissing, i18n.Shared(lang, "desktop.science.grid.missing.option")).Tooltip(i18n.Shared(lang, "desktop.science.grid.missing.hint"))
	})
}

func (a *App) exportPreviewChecks(c ui.C, g *scienceGrid, lang i18n.Language, plan gridExportPlan, schemaPending bool) {
	if g.export.omitHeaders {
		return
	}
	if len(plan.checks) > 0 {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.duplicates")).FillWidth().Bold()
		visible := min(len(plan.checks), 6)
		g.export.preview.duplicates.Label = func(i int) string {
			if i < 0 || i >= len(plan.checks) {
				return ""
			}
			return plan.checks[i].label(lang)
		}
		ui.List(c.Part("duplicates"), &g.export.preview.duplicates, len(plan.checks), func(row ui.ListRow) {
			if row.Index < 0 || row.Index >= len(plan.checks) {
				return
			}
			line := plan.checks[row.Index].label(lang)
			row.Element.FillWidth().Height(22).PadX(4).Items(ui.Center).Children(func() {
				ui.Text(row.C, line).FillWidth().Ellipsis().EllipsisTooltip(true)
			})
		}).Scrollbars().FillWidth().Height(float32(22 * visible))
	}
	switch {
	case schemaPending:
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.readingColumns"), 2).FillWidth().Color(a.colors.Subtle)
	case plan.checksPartial:
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.partialColumns"), 3).FillWidth().Color(a.colors.Warning)
	case plan.block == gridExportReady && len(plan.checks) == 0:
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.unique")).FillWidth().Color(a.colors.Subtle)
	}
}

func (a *App) exportPreviewBody(c ui.C, lang i18n.Language, plan gridExportPlan) {
	switch plan.block {
	case gridExportUnstable:
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.result.sasLimit"), 3).FillWidth().Color(a.colors.Warning)
		return
	case gridExportNoSelection:
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.noSelection"), 2).FillWidth().Color(a.colors.Subtle)
		return
	case gridExportMarkerConflict:
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.missing.conflict"), 3).FillWidth().Color(a.colors.Warning)
		return
	case gridExportNoPage:
		return
	}
	if plan.preview != "" {
		ui.Text(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.fileStart")).FillWidth().Bold()
		ui.Paragraph(c, plan.preview, 8).Mono().FillWidth()
		if plan.previewCut {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.previewCut"), 2).FillWidth().Color(a.colors.Subtle)
		}
		if plan.kind == gridExportPreviewPrefix {
			ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.partialFile"), 2).FillWidth().Color(a.colors.Subtle)
		}
		return
	}
	if plan.kind == gridExportPreviewUnavailable {
		ui.Paragraph(c, i18n.Shared(lang, "desktop.science.grid.exportPreview.notLoaded"), 3).FillWidth().Color(a.colors.Subtle)
	}
}
