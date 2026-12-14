package workbench

import (
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/desktop/internal/rowkey"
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
}

// duplicateKeyColumns is every column of the table, one-based. This slice
// has no business-key editor. The loaded column window is not the key.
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
	o.duplicateScan = &gridDuplicateScan{keys: keys}
}

func (a *App) duplicateGroupsReady(g *scienceGrid, busy bool) bool {
	return !busy && a != nil && a.gridProfileCanRead() && a.project != nil &&
		a.project.science.active() == &integrations.R && g != nil && g.page != nil &&
		!g.stale && !g.page.Stale && len(duplicateKeyColumns(g.page)) > 0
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
	return datasession.Request{
		Op: "duplicateGroups", Name: page.Name, PreviewID: page.PreviewID,
		KeyColumns: append([]int(nil), scan.keys...), DuplicateToken: scan.token,
		Environment: g.request.Environment, ObjectPath: append([]int(nil), g.request.ObjectPath...),
		StableOnly: true, Silent: true,
	}, true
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
	scan.groups = *got.Groups
	scan.extra = *got.Extra
	scan.involved = *got.Involved
	scan.hasCounts = true
	scan.lists = make([][]int, len(got.Duplicates))
	for i, group := range got.Duplicates {
		scan.lists[i] = append([]int(nil), group.Rows...)
	}
	return true
}

func (a *App) receiveScienceDuplicateGroups(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	scan := g.overview.duplicateScan
	if !g.overview.duplicateOpen || scan == nil || g.page == nil || g.stale || g.page.Stale ||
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

func (a *App) scienceGridDuplicates(c ui.C, g *scienceGrid, busy bool, send func(datasession.Request)) {
	o := &g.overview
	scan := o.duplicateScan
	if !o.duplicateOpen || scan == nil {
		o.duplicateOpen = false
		return
	}
	a.offerDuplicateGroups(g, busy, send)
	lang := g.language
	ui.Column(c.Part("duplicate-groups")).FillWidth().Gap(5).Children(func() {
		ui.Row(c.Part("header")).FillWidth().Items(ui.Center).Gap(5).PadX(3).Children(func() {
			_, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.grid.profile.back"), icons.ChevronLeft, false, false)
			if clicked {
				o.duplicateOpen = false
				o.duplicateScan = nil
				o.refocus = true
				return
			}
			ui.Text(c, i18n.Shared(lang, "desktop.science.grid.duplicates.title")).Bold().MinWidth(0).Shrink(1).Ellipsis()
			ui.Button(c.Part("help"), i18n.Shared(lang, "native.moreInformation")).Icon(icons.Info).IconOnly().Ghost().Size(18, 18).Shrink(0).
				Tooltip(i18n.Shared(lang, "desktop.science.grid.duplicates.help"))
		})
		ui.Divider(c)
		a.duplicateGroupsBody(c, g, scan)
	})
}

func (a *App) duplicateGroupsBody(c ui.C, g *scienceGrid, scan *gridDuplicateScan) {
	if scan == nil || !scan.answered {
		return
	}
	lang := g.language
	note := func(text string) {
		if text == "" {
			return
		}
		ui.Paragraph(c, text, 0).FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
	}
	switch {
	case scan.failed:
		note(i18n.Shared(lang, "desktop.science.grid.duplicates.failed"))
	case scan.truncated:
		// A group list carried beside the stop flag stays off this panel.
		note(duplicateStoppedLine(lang, scan.rows))
	case scan.nested:
		note(i18n.Shared(lang, "desktop.science.grid.duplicates.nested"))
	case scan.hasCounts:
		note(duplicateSummaryLine(lang, scan.groups, scan.extra, scan.involved))
		note(duplicateOffPageLine(lang, g.page, scan.keys))
		if len(scan.lists) == 0 {
			return
		}
		ui.Scroll(c.Part("groups")).Scrollbars().FillWidth().MaxHeight(160).Children(func() {
			var keys rowkey.Keys
			for _, rows := range scan.lists {
				ui.Paragraph(c.Key(keys.Next(duplicateJoined(rows))), duplicateRowsLine(lang, rows), 2).
					FillWidth().Shrink(0).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
			}
		})
	}
}
