package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// R reports one-based positions in source order. The view shares the
// immutable result and indexes only the bounded, currently loaded page.
type gridSourceRecords struct {
	rows   []int
	column int // absolute column for an outlier, zero for a duplicate record
	loaded map[int]int
	list   ui.ListState
}

func newGridSourceRecords(page *datasession.Table, rows []int, column int) *gridSourceRecords {
	r := &gridSourceRecords{rows: rows, column: column}
	if len(page.SourceRows) == len(page.Rows) {
		r.loaded = make(map[int]int, len(page.Rows))
		for local, source := range page.SourceRows {
			if source > 0 {
				r.loaded[source] = local
			}
		}
	}
	return r
}

func (g *scienceGrid) acceptsSourceRecord(page *datasession.Table, req datasession.Request) bool {
	old := g.page
	return old != nil && page != nil && !page.Stale && page.Name == old.Name && page.PreviewID == old.PreviewID &&
		!gridSourceReplaced(old, page) && page.ColumnOffset == old.ColumnOffset && page.TotalColumns == old.TotalColumns && slices.Equal(page.Columns, old.Columns) &&
		(old.SourceTotal == nil || page.Total == *old.SourceTotal) && page.Offset == req.SourceRow-1 &&
		len(page.SourceRows) == len(page.Rows) && len(page.SourceRows) > 0 && page.SourceRows[0] == req.SourceRow
}

func (g *scienceGrid) selectSourceRecord(row, absoluteColumn int) {
	g.restoreSlice()
	g.closeLoadedList()
	g.transpose = gridTranspose{}
	if g.viewport < 580 {
		g.inspecting = false
	}
	if col := absoluteColumn - g.page.ColumnOffset; col > 0 && col <= len(g.page.Columns) && g.columnShown(col) {
		g.startCells(row, col, true)
	} else {
		g.selectGridRow(row)
	}
	g.revealLoadedRow(row)
}

// Select a loaded position in place, preserving even a filtered or sorted
// page. Open a position outside this window in original source order. The
// accepted reply alone can change the current page and arm Undo filter.
func (g *scienceGrid) locateSourceRecord(records *gridSourceRecords, at int) (datasession.Request, bool) {
	page, o := g.page, &g.overview
	if page == nil || page.Stale || g.stale || !o.open || records == nil || at < 0 || at >= len(records.rows) {
		return datasession.Request{}, false
	}
	if records.column > 0 {
		if o.profile == nil || o.profile.outliers != records {
			return datasession.Request{}, false
		}
	} else if !o.duplicateOpen || o.duplicateScan == nil || o.duplicateScan.expanded != records {
		return datasession.Request{}, false
	}
	source := records.rows[at]
	if source <= 0 || page.SourceTotal != nil && source > *page.SourceTotal {
		return datasession.Request{}, false
	}
	o.open, o.duplicateOpen, o.duplicateScan, o.profile = false, false, nil, nil
	if local, ok := records.loaded[source]; ok && local < len(page.SourceRows) && page.SourceRows[local] == source {
		g.selectSourceRecord(local, records.column)
		return datasession.Request{}, false
	}
	base := g.request
	return datasession.Request{
		Op: "table", Name: page.Name, PreviewID: page.PreviewID,
		Environment: base.Environment, ObjectPath: slices.Clone(base.ObjectPath), ObjectMembers: slices.Clone(base.ObjectMembers), ObjectKey: base.ObjectKey,
		StableOnly: true, Offset: source - 1, Limit: base.Limit,
		ColumnOffset: page.ColumnOffset, ColumnLimit: base.ColumnLimit, SourceRow: source, SourceColumn: records.column,
	}, true
}

func (a *App) gridSourceRecordList(c ui.C, g *scienceGrid, records *gridSourceRecords, busy bool, send func(datasession.Request)) {
	lang, rows, list := g.language, records.rows, &records.list
	title := i18n.Shared(lang, "desktop.science.grid.duplicates.title")
	if records.column > 0 {
		title = i18n.SharedFormat(lang, "desktop.science.grid.analysis.outliers", map[string]string{"count": strconv.Itoa(len(rows))})
	}
	reset := g.request.Query != "" || len(gridSavedFilters(g.request)) > 0 || g.request.SortColumn != 0 || len(g.request.SortKeys) > 0
	list.Label = func(i int) string {
		n := rows[i]
		if _, loaded := records.loaded[n]; !loaded && reset {
			return i18n.SharedFormat(lang, "desktop.science.grid.analysis.jumpSource", map[string]string{"row": strconv.Itoa(n)})
		}
		return i18n.SharedFormat(lang, "desktop.science.grid.analysis.locate", map[string]string{"row": strconv.Itoa(n)})
	}
	jump := func(at int) {
		if busy {
			return
		}
		if records.column > 0 {
			a.performed("science.grid.profile.locate", surfaceButton)
		} else {
			a.performed("science.grid.duplicates.locate", surfaceButton)
		}
		if req, read := g.locateSourceRecord(records, at); read {
			send(req)
		} else {
			g.focusLoadedRow(c.Canvas(), g.currentRow())
		}
	}
	ui.List(c.Part("records"), list, len(rows), func(row ui.ListRow) {
		i := row.Index
		kind := i18n.Shared(lang, "desktop.science.grid.analysis.repeated")
		if records.column > 0 {
			kind = ""
			if local, ok := records.loaded[rows[i]]; ok {
				kind = g.Cell(local, records.column-g.page.ColumnOffset)
			}
		} else if i == 0 {
			kind = i18n.Shared(lang, "desktop.science.grid.analysis.first")
		}
		box := a.scienceListRow(row)
		if _, loaded := records.loaded[rows[i]]; !loaded {
			tip := i18n.Shared(lang, "desktop.science.grid.analysis.notLoaded")
			if reset {
				tip = i18n.Shared(lang, "desktop.science.grid.analysis.jumpHelp")
			}
			box = box.Tooltip(tip)
		}
		box.Children(func() {
			ui.Text(row.C, list.Label(i)).Grow(1).MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
			if kind != "" {
				ui.Text(row.C, kind).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle).MaxWidthPercent(40).Ellipsis().EllipsisTooltip(true)
			}
			ui.Icon(row.C, icons.ArrowRight).Size(14, 14).Color(a.colors.Subtle)
		})
		if box.Clicked() {
			jump(i)
		}
	}).Label(title).FillWidth().Height(gridAnalysisListHeight(c, len(rows))).Scrollbars()
	if i, ok := list.Submitted(); ok && i >= 0 && i < len(rows) {
		jump(i)
	}
}
