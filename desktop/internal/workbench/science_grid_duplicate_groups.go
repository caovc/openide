package workbench

import (
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// errGridDuplicateGroups is the logged failure when the session does not
// return duplicate groups. The loaded page is left as it was.
var errGridDuplicateGroups = errors.New("grid duplicate groups were not returned")

// Duplicate-group replies stay on the desktop. The interpreter never sees the token.
var scienceDuplicateToken atomic.Uint64

// Off-page key columns past this count share one summary line. The request
// still names every key column.
const duplicateOffPageListCap = 8
const duplicatePreviewRows = 6

// gridDuplicateScan is one duplicateGroups answer for the open grid. It is
// the key columns, not the loaded page. A truncated answer has no group
// list, even when the payload contains one. A later paint does not ask again.
type gridDuplicateScan struct {
	token             uint64
	answered          bool
	truncated, nested bool
	failed            bool
	rows              int
	groups, extra     int
	involved          int
	hasCounts         bool
	lists             [][]int
	keys              []int
	scope             gridProfileScope
	offPage           string
	editing           *gridDuplicateKeys
	groupsList        ui.ListState
	expanded          *gridSourceRecords
}

// The default key is the entire schema, independent of the column window.
func duplicateKeyColumns(page *datasession.Table) []int {
	if page == nil || page.TotalColumns < 1 || page.TotalColumns > gridCatalogLimit {
		return nil
	}
	keys := make([]int, page.TotalColumns)
	for i := range keys {
		keys[i] = i + 1
	}
	return keys
}

func (o *gridOverview) showDuplicates(g *scienceGrid) {
	if g == nil || g.page == nil || g.stale || g.page.Stale {
		return
	}
	keys := duplicateKeyColumns(g.page)
	if len(keys) == 0 {
		return
	}
	o.profile = nil
	o.quality = nil
	o.duplicateOpen = true
	o.compareDuplicates(g, gridProfileScopeSource, keys)
}

func (a *App) duplicateGroupsReady(g *scienceGrid, busy bool) bool {
	return !busy && a != nil && a.gridProfileCanRead() && a.project != nil &&
		a.project.science.active() == &integrations.R && g != nil && g.page != nil &&
		!g.stale && !g.page.Stale && g.page.TotalColumns > 0 && g.page.TotalColumns <= gridCatalogLimit
}

// duplicateGroupsRequest is the one duplicateGroups for this open panel.
// Limit, offset, sort, and code stay out of it: those describe the loaded
// page or a script, and the session compares stored values in the key columns.
func (g *scienceGrid) duplicateGroupsRequest() (datasession.Request, bool) {
	page := g.page
	scan := g.overview.duplicateScan
	if !g.overview.duplicateOpen || page == nil || scan == nil || g.stale || page.Stale {
		return datasession.Request{}, false
	}
	if scan.token != 0 || scan.answered {
		return datasession.Request{}, false
	}
	if len(scan.keys) == 0 {
		scan.keys = duplicateKeyColumns(page)
	}
	if len(scan.keys) == 0 {
		return datasession.Request{}, false
	}
	scan.token = scienceDuplicateToken.Add(1)
	req := datasession.Request{
		Op: "duplicateGroups", Name: page.Name, PreviewID: page.PreviewID,
		KeyColumns: append([]int(nil), scan.keys...), DuplicateToken: scan.token,
		Environment: g.request.Environment, ObjectPath: append([]int(nil), g.request.ObjectPath...), ObjectMembers: append([]string(nil), g.request.ObjectMembers...),
		StableOnly: true, Silent: true,
	}
	if scan.scope == gridProfileScopeMatches {
		req.Query = g.request.Query
		req.Filters = cloneQueryFilters(g.request.Filters)
	}
	return req, true
}

func (a *App) offerDuplicateGroups(g *scienceGrid, busy bool, send func(datasession.Request)) {
	if send == nil || busy || !a.duplicateGroupsReady(g, false) {
		return
	}
	if req, ok := g.duplicateGroupsRequest(); ok {
		send(req)
	}
}

func (scan *gridDuplicateScan) accept(req datasession.Request, reply datasession.Response) bool {
	if scan == nil || req.Op != "duplicateGroups" || req.DuplicateToken == 0 || req.DuplicateToken != scan.token {
		return false
	}
	scan.token = 0
	scan.answered = true
	scan.truncated = false
	scan.nested = false
	scan.failed = false
	scan.hasCounts = false
	scan.rows = 0
	scan.groups, scan.extra, scan.involved = 0, 0, 0
	scan.lists = nil
	if reply.Interrupted {
		return true
	}
	got := reply.DuplicateGroups
	if !reply.OK || reply.Error != "" || got == nil {
		scan.failed = true
		return true
	}
	scan.rows = got.Rows
	// The session stopped. A group list in the same payload is not the table.
	if got.Truncated {
		scan.truncated = true
		return true
	}
	if got.Nested {
		scan.nested = true
		return true
	}
	if got.Groups == nil || got.Extra == nil || got.Involved == nil || got.Duplicates == nil {
		return true
	}
	// A cut-off group list would present some records as unique. Validate
	// the small set of group sizes without walking each record in a group.
	if *got.Groups != len(got.Duplicates) || *got.Involved > got.Rows || *got.Extra != *got.Involved-*got.Groups {
		scan.failed = true
		return true
	}
	remaining := *got.Involved
	for _, group := range got.Duplicates {
		if len(group.Rows) < 2 || len(group.Rows) > remaining {
			scan.failed = true
			return true
		}
		remaining -= len(group.Rows)
	}
	if remaining != 0 {
		scan.failed = true
		return true
	}
	scan.groups = *got.Groups
	scan.extra = *got.Extra
	scan.involved = *got.Involved
	scan.hasCounts = true
	scan.lists = make([][]int, len(got.Duplicates))
	for i, group := range got.Duplicates {
		scan.lists[i] = group.Rows
	}
	return true
}

func (a *App) receiveScienceDuplicateGroups(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	scan := g.overview.duplicateScan
	if !g.overview.duplicateOpen || scan == nil || g.page == nil || g.page != tab.page || g.stale || g.page.Stale ||
		g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return
	}
	if !scan.accept(req, reply) {
		return
	}
	if scan.failed {
		a.operationFailed("grid_duplicate_groups", errGridDuplicateGroups)
	}
}

func duplicateJoined(values []int) string {
	var b strings.Builder
	for i, value := range values {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(value))
	}
	return b.String()
}

func duplicateSummaryLine(lang i18n.Language, groups, extra, involved int) string {
	return i18n.SharedFormat(lang, "desktop.science.grid.duplicates.summary", map[string]string{
		"groups": strconv.Itoa(groups), "extra": strconv.Itoa(extra), "involved": strconv.Itoa(involved),
	})
}

func duplicateRowsLine(lang i18n.Language, rows []int) string {
	if len(rows) > duplicatePreviewRows {
		return i18n.SharedFormat(lang, "desktop.science.grid.analysis.groupSummary", map[string]string{
			"count": strconv.Itoa(len(rows)), "rows": duplicateJoined(rows[:duplicatePreviewRows]),
		})
	}
	return i18n.SharedFormat(lang, "desktop.science.grid.duplicates.rows", map[string]string{
		"rows": duplicateJoined(rows),
	})
}

func duplicateStoppedLine(lang i18n.Language, rows int) string {
	return i18n.SharedFormat(lang, "desktop.science.grid.duplicates.truncated", map[string]string{
		"rows": strconv.Itoa(rows),
	})
}

func duplicateOffPageColumns(page *datasession.Table, keys []int) []int {
	if page == nil {
		return append([]int(nil), keys...)
	}
	start := page.ColumnOffset + 1
	end := page.ColumnOffset + len(page.Columns)
	off := make([]int, 0)
	for _, key := range keys {
		if key < start || key > end {
			off = append(off, key)
		}
	}
	return off
}

func duplicateOffPageLine(lang i18n.Language, page *datasession.Table, keys []int) string {
	off := duplicateOffPageColumns(page, keys)
	if len(off) == 0 {
		return ""
	}
	if len(off) > duplicateOffPageListCap {
		return i18n.SharedFormat(lang, "desktop.science.grid.duplicates.offPageMany", map[string]string{
			"count": strconv.Itoa(len(off)), "column": strconv.Itoa(off[0]),
		})
	}
	return i18n.SharedFormat(lang, "desktop.science.grid.duplicates.offPage", map[string]string{
		"columns": duplicateJoined(off),
	})
}

// Edits stay in a draft. A new scan replaces the request token and all
// previously loaded groups together; closing the editor keeps the results.
type gridDuplicateKeys struct {
	picked []bool
	count  int
	list   ui.ListState
}

func (o *gridOverview) compareDuplicates(g *scienceGrid, scope gridProfileScope, keys []int) {
	o.duplicateScan = &gridDuplicateScan{
		scope: scope, keys: keys, offPage: duplicateOffPageLine(g.language, g.page, keys),
	}
}

func (scan *gridDuplicateScan) editKeys(width int) {
	editor := &gridDuplicateKeys{picked: make([]bool, width)}
	for _, n := range scan.keys {
		if n > 0 && n <= width {
			editor.picked[n-1] = true
			editor.count++
		}
	}
	scan.editing = editor
}

func (e *gridDuplicateKeys) toggle(at int) {
	if e.picked[at] {
		e.count--
	} else {
		e.count++
	}
	e.picked[at] = !e.picked[at]
}

func (e *gridDuplicateKeys) selectAll(value bool) {
	for i := range e.picked {
		e.picked[i] = value
	}
	e.count = 0
	if value {
		e.count = len(e.picked)
	}
}

func (e *gridDuplicateKeys) columns() []int {
	columns := make([]int, 0, e.count)
	for i, selected := range e.picked {
		if selected {
			columns = append(columns, i+1)
		}
	}
	return columns
}

func (scan *gridDuplicateScan) expand(page *datasession.Table, at int) {
	if !scan.hasCounts || at < 0 || at >= len(scan.lists) || len(scan.lists[at]) < 2 {
		return
	}
	scan.expanded = newGridSourceRecords(page, scan.lists[at], 0)
}
