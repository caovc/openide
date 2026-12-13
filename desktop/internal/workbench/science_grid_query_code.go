package workbench

import (
	"slices"
	"sync/atomic"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Query-code replies stay on the desktop. The interpreter never sees the token.
var scienceQueryCodeToken atomic.Uint64

// queryCodeRequest asks the R session to translate the accepted filters, sort
// and search. The request carries no code, so this path cannot run an expression.
func (g *scienceGrid) queryCodeRequest() (datasession.Request, bool) {
	if g == nil || g.page == nil || g.stale {
		return datasession.Request{}, false
	}
	g.queryCodeToken = scienceQueryCodeToken.Add(1)
	return datasession.Request{
		Op: "queryCode", Silent: true, QueryToken: g.queryCodeToken,
		Name: g.page.Name, PreviewID: g.page.PreviewID,
		Environment: g.request.Environment, ObjectPath: slices.Clone(g.request.ObjectPath),
		Query: g.request.Query, Filters: cloneQueryFilters(g.request.Filters),
		SortColumn: g.request.SortColumn, Descending: g.request.Descending,
		SortKeys: slices.Clone(g.request.SortKeys),
	}, true
}

func (a *App) receiveScienceQueryCode(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if p == nil || p != a.project || tab == nil || p.science.tables.open[tab.member] != tab {
		return
	}
	g := &tab.grid
	if g.page == nil || req.QueryToken == 0 || g.queryCodeToken != req.QueryToken ||
		g.page.Name != req.Name || g.page.PreviewID != req.PreviewID {
		return
	}
	g.queryCodeToken = 0
	if reply.QueryUnnamed {
		a.notifyInfo(i18n.Shared(a.language(), "desktop.science.grid.copyQuery.unnamed"))
		return
	}
	if !reply.OK || reply.QueryCode == "" {
		if reply.Error != "" {
			a.notifyError(reply.Error)
		}
		return
	}
	a.copyMenuText(reply.QueryCode)
}
