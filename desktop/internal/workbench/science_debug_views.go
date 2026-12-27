package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// Explicit View() calls cross the debugger boundary with the first catalog.
// A local or overwritten binding is always a pinned value. Never fall back
// to looking up a same-named global after the frame has gone away.
func (a *App) receiveDebugViews(p *project, away *rSessionAway, req datasession.Request, reply *datasession.Response) {
	if !req.AfterDebug || !req.Silent || req.Op != "objects" || req.AgentCall != "" ||
		!reply.OK || reply.Interrupted || reply.ID <= 0 || p == nil || a.project != p || a.closingProject || !p.trust.allowed() {
		return
	}
	s := &p.science
	page := reply.Table
	if page != nil && page.PreviewID != strconv.Itoa(reply.ID) {
		page = nil
	}
	if away != nil {
		if page != nil {
			away.recent = s.tables.pendingTable(away.recent, page, req)
		}
		if reply.Widget != "" {
			away.viewers.recordWidgets(reply.PreviousWidgets, reply.Widget, true)
		}
		return
	}
	if s.active() != &integrations.R || s.client == nil {
		return
	}
	if page != nil {
		tab := s.tables.pendingTable(s.tables.recent, page, req)
		if s.debugRerun != nil || !a.presentScienceTable(p, tab) {
			// Do not steal focus between runs. The same Reopen slot
			// keeps the last unseen page pinned at the tab limit.
			s.tables.recent = tab
		}
	}
	if reply.Widget != "" {
		s.recordWidgets(reply.PreviousWidgets, reply.Widget, s.debugRerun == nil || len(s.widgetPaths) == 0)
		if page == nil && s.debugRerun == nil {
			a.selectScienceTool(p, itemScienceViewer)
		}
	}
}
