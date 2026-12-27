package workbench

import (
	"sync/atomic"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// The preference belongs to one open tab. Only a completed execution
// creates a ticket. Painting, paging and the refresh reply cannot do so.
type gridAutoRefresh struct {
	enabled, failed bool
	pending         *gridRefreshRead
	last            time.Time
}

type gridRefreshRead struct {
	client                 *datasession.Client
	page                   *datasession.Table
	generation, trust, key uint64
	timer                  *time.Timer
	sent                   bool
}

var nextGridRefresh atomic.Uint64

func (r *gridAutoRefresh) cancel() {
	if r.pending != nil && r.pending.timer != nil {
		r.pending.timer.Stop()
	}
	r.pending, r.failed = nil, false
}

func (r *gridAutoRefresh) set(enabled bool) {
	r.cancel()
	*r = gridAutoRefresh{enabled: enabled}
}

func (v *scienceTables) cancelGridRefresh() {
	for _, tab := range v.open {
		g := &tab.grid
		if r := g.auto.pending; r != nil {
			g.auto.cancel()
			// A rejected or oversized reply can omit its permit. A read
			// already sent still needs to leave the failure notice visible.
			if r.sent {
				g.refreshFailed, g.auto.failed = true, true
			}
		}
	}
}

func gridRefreshable(page *datasession.Table) bool {
	return page != nil && page.Refreshable && page.PreviewID == "" && page.Name != ""
}

// A shared debug script can change globals even before the user stops
// it. Its first catalog after a confirmed detach is the completion event.
// Ordinary object lookups must never queue another table read.
func gridRefreshTrigger(req datasession.Request) bool {
	return req.Op == "execute" || req.Op == "objects" && req.Silent && req.AfterDebug
}

// Register after the final View() in the execution has been processed.
// A fresh View already satisfies the request. A later assignment can make
// that same View stale before the submission returns.
func (a *App) armGridRefresh(p *project, client *datasession.Client, generation uint64) {
	if a.project != p || p == nil || a.closingProject || !p.trust.allowed() || client == nil ||
		p.science.client != client || p.science.rGeneration != generation || p.science.active() != &integrations.R {
		return
	}
	p.science.tables.armRefreshes(client, generation, p.trust.revision)
}

func (v *scienceTables) armRefreshes(client *datasession.Client, generation, trust uint64) {
	for _, tab := range v.open {
		g := &tab.grid
		if g.auto.enabled && g.stale && gridRefreshable(tab.page) {
			g.auto.cancel()
			g.auto.pending = &gridRefreshRead{page: tab.page, client: client, generation: generation,
				trust: trust, key: nextGridRefresh.Add(1)}
		}
	}
}

func (a *App) currentGridRefresh(p *project, tab *scienceTableTab, r *gridRefreshRead) bool {
	return r != nil && tab != nil && a.project == p && p != nil && !a.closingProject &&
		p.trust.allowed() && p.trust.revision == r.trust && p.science.client == r.client &&
		p.science.rGeneration == r.generation && p.science.active() == &integrations.R &&
		p.science.tables.open[tab.member] == tab && tab.page == r.page && tab.grid.page == r.page &&
		tab.grid.stale && tab.grid.auto.enabled && tab.grid.auto.pending == r
}

// A notebook may be between two cells and still be collecting the previous
// cell's figures. The session is reserved even though busy is briefly false.
func gridRefreshIdle(p *project, tab *scienceTableTab) bool {
	s := &p.science
	group := p.terms.bench.GroupOf(tab.member)
	if group == nil || group.Selected != tab.member || p.scienceLayout.expanded != "" ||
		p.trust.asking || s.busy || s.live != nil || s.interrupting || s.render != nil || s.rSessionDialogOpen() ||
		p.scienceAgent.pending != nil || p.debug.preparing || p.debug.activeSession() != nil || p.build.operation != nil ||
		s.jobs.token != 0 || s.jobs.current != nil && (s.jobs.current.State == "running" || s.jobs.current.Alive) {
		return false
	}
	for _, other := range s.tables.open {
		e := &other.grid.export
		if e.result != nil || e.preview.open || e.pending != nil || e.cancel != nil {
			return false
		}
	}
	for _, d := range p.docs.list {
		if v := d.rNotebook; v != nil && v.run != nil && (v.run.client == nil || v.run.client == s.client) {
			return false
		}
		if v := d.rChunks; v != nil && v.run != nil && (v.owner == nil || v.owner == s.client) {
			return false
		}
	}
	return true
}

// Give foreground actions priority. A newer submission clears the ticket
// and cancels its one-shot timer. If the tab is hidden or another operation
// owns the session, the next visible idle paint will try the same ticket.
func (a *App) scheduleGridRefresh(p *project, tab *scienceTableTab) {
	r := tab.grid.auto.pending
	if r == nil {
		return
	}
	if !a.currentGridRefresh(p, tab, r) {
		tab.grid.auto.cancel()
		return
	}
	if r.sent || r.timer != nil || !gridRefreshIdle(p, tab) {
		return
	}
	r.timer = time.AfterFunc(350*time.Millisecond, func() {
		a.post(func(a *App) { a.sendGridRefresh(p, tab, r) })
	})
}

func (a *App) sendGridRefresh(p *project, tab *scienceTableTab, r *gridRefreshRead) {
	if !a.currentGridRefresh(p, tab, r) || r.sent {
		return
	}
	r.timer = nil
	if !gridRefreshIdle(p, tab) {
		return
	}
	req := tab.grid.autoRefreshRequest(r.key)
	r.sent = true
	a.sendScienceTo(p, req, tab)
	if !p.science.busy && a.currentGridRefresh(p, tab, r) {
		tab.grid.auto.cancel()
		tab.grid.refreshFailed, tab.grid.auto.failed = true, true
	}
}

func (g *scienceGrid) autoRefreshRequest(key uint64) datasession.Request {
	manual := g.refreshRequest()
	req := gridQuerySnapshot(manual)
	req.Op, req.Name, req.RefreshKey = "refreshTable", g.page.Name, key
	req.Refresh, req.StableOnly, req.Silent = true, true, true
	req.ColumnLimit, req.ColumnGuards = manual.ColumnLimit, manual.ColumnGuards
	return req
}

func (a *App) receiveGridRefresh(p *project, tab *scienceTableTab, req datasession.Request, reply datasession.Response) {
	if tab == nil {
		return
	}
	g := &tab.grid
	r := g.auto.pending
	if !a.currentGridRefresh(p, tab, r) || !r.sent || r.key != req.RefreshKey || r.page.Name != req.Name {
		return
	}
	g.auto.cancel()
	page := reply.Table
	if !reply.OK || reply.Interrupted || reply.Error != "" || !gridRefreshable(page) || page.Stale ||
		page.Name != req.Name || page.QueryVersion != 1 || page.Offset != 0 || page.ColumnOffset != 0 ||
		len(page.Rows) > req.Limit || len(page.Columns) > req.ColumnLimit {
		g.refreshFailed, g.auto.failed = true, true
		return
	}
	// Subsequent user paging must remain an ordinary interactive read.
	req.Op, req.RefreshKey = "table", 0
	req.StableOnly, req.Silent, req.MergeConsole = false, false, false
	tab.receivePage(page, req)
	g.auto.last = a.now()
}
