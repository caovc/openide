package workbench

import (
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Query-code replies stay on the desktop. The interpreter never sees the token.
var scienceQueryCodeToken atomic.Uint64

// queryCodeRequest asks the R session to translate the accepted filters, sort
// and search. The request carries no code, so this path cannot run an expression.
func (g *scienceGrid) queryCodeRequest(preview bool) (datasession.Request, bool) {
	if g == nil || g.page == nil || g.stale || g.page.Stale || g.queryPreview != nil {
		return datasession.Request{}, false
	}
	g.queryCodeToken = scienceQueryCodeToken.Add(1)
	g.previewQueryCode, g.querySlice = preview, nil
	return datasession.Request{
		Op: "queryCode", Silent: true, QueryToken: g.queryCodeToken,
		Name: g.page.Name, PreviewID: g.page.PreviewID,
		Environment: g.request.Environment, ObjectPath: slices.Clone(g.request.ObjectPath), ObjectMembers: slices.Clone(g.request.ObjectMembers),
		Query: g.request.Query, Filters: cloneQueryFilters(g.request.Filters),
		SortColumn: g.request.SortColumn, Descending: g.request.Descending,
		SortKeys: slices.Clone(g.request.SortKeys),
	}, true
}

// Localize only adapter-owned reasons. Field diagnostics also require a valid source column.
// Older adapters and errors raised by R packages retain their own text.
func gridQueryCodeError(lang i18n.Language, reply datasession.Response, columns int) string {
	if reply.ErrorCode == "queryMatrixType" {
		return i18n.Shared(lang, "desktop.science.grid.copyQuery.matrixType")
	}
	if reply.QueryColumn < 1 || reply.QueryColumn > columns {
		return reply.Error
	}
	column := strconv.Itoa(reply.QueryColumn)
	switch reply.ErrorCode {
	case "queryFilterType":
		return i18n.SharedFormat(lang, "desktop.science.grid.copyQuery.filterType", map[string]string{"column": column})
	case "querySortType":
		return i18n.SharedFormat(lang, "desktop.science.grid.copyQuery.sortType", map[string]string{"column": column})
	case "querySearchType":
		return i18n.SharedFormat(lang, "desktop.science.grid.copyQuery.searchType", map[string]string{"column": column})
	case "queryTimeZone":
		return i18n.SharedFormat(lang, "desktop.science.grid.copyQuery.timeZone", map[string]string{"column": column})
	}
	return reply.Error
}

func (a *App) receiveScienceQueryCode(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	if g.page == nil || g.stale || g.page.Stale || tab.page != g.page || req.QueryToken == 0 || g.queryCodeToken != req.QueryToken ||
		g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return
	}
	preview, slice := g.previewQueryCode, g.querySlice
	g.queryCodeToken, g.previewQueryCode, g.querySlice = 0, false, nil
	if slice != nil && (slice != g.slice.view || !g.sliceCodeReady()) {
		return
	}
	if reply.QueryUnnamed {
		a.notifyInfo(i18n.Shared(a.language(), "desktop.science.grid.copyQuery.unnamed"))
		return
	}
	if !reply.OK || reply.Interrupted || reply.QueryCode == "" {
		if msg := gridQueryCodeError(a.language(), reply, g.page.TotalColumns); msg != "" {
			a.notifyError(msg)
		}
		return
	}
	if preview {
		g.queryPreview = &gridQueryPreview{open: true, code: reply.QueryCode}
		g.queryPreview.load(reply.QueryCode, 0)
		return
	}
	if slice != nil {
		a.copyMenuText(gridSliceCode(reply.QueryCode, g.slice.rows, g.slice.cols))
		return
	}
	a.copyMenuText(reply.QueryCode)
}
