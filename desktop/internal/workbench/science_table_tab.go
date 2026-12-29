package workbench

import (
	"slices"
	"strconv"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Table members are ephemeral. Object names can contain arbitrary text and
// never double as editor IDs. Only the last closed page is kept for Reopen.
const scienceTableMember = "science:table:"
const scienceTableLimit = 8

type scienceTableTab struct {
	member      string
	page        *datasession.Table
	request     datasession.Request
	grid        scienceGrid
	pendingOpen bool // the session's single Reopen slot holds an unseen View result
}

type scienceTables struct {
	open   map[string]*scienceTableTab
	next   uint64
	recent *scienceTableTab
}

// Arbitrary R or SAS code can mutate an object in place or fail after a
// partial assignment. The object list and dimensions cannot prove freshness.
func (v *scienceTables) markStale() {
	for _, tab := range v.open {
		tab.markStale()
	}
	if tab := v.recent; tab != nil && v.open[tab.member] != tab {
		tab.markStale()
	}
}

func (tab *scienceTableTab) markStale() {
	tab.grid.auto.cancel()
	if tab.page == nil || tab.page.PreviewID != "" {
		return
	}
	g := &tab.grid
	g.resetScroll()
	g.resetSelectionTools()
	g.catalog = gridCatalog{}
	g.scale, g.scaleRead = nil, gridColumnRange{}
	g.stale, g.refreshFailed = true, false
	g.export.invalidate()
	g.scienceQuery = scienceQuery{}
	g.actionsOpen, g.inspecting = false, false
	g.rowJump.open, g.columnJump.open = false, false
	g.overview, g.detail = gridOverview{}, gridDetail{}
	g.cells, g.active = gridCells{}, 0
	g.selected.Clear()
	g.state.Selection = &g.selected
	g.state.Select(-1)
}

// Only an accepted reply can make a named page current. A hidden tab may
// first paint a previously accepted page after a subsequent execution.
func (tab *scienceTableTab) receivePage(page *datasession.Table, req datasession.Request) {
	// A guarded page may have been sorted under new ordinals or returned
	// without filters. Keep the accepted window until an explicit refresh
	// reconciles its saved rules.
	if !req.Refresh && tab.page != nil && page.PreviewID == "" &&
		((req.ColumnPage || req.GridFindToken != 0) && gridSourceReplaced(tab.page, page) ||
			len(req.ColumnGuards) > 0 && (len(page.RemappedColumns) != 0 || len(page.RejectedColumns) != 0)) {
		tab.markStale()
		return
	}
	g := &tab.grid
	g.auto.cancel()
	if !gridRefreshable(page) {
		g.auto.set(false)
	}
	g.resetScroll()
	g.holdRow = req.ColumnPage && g.page == tab.page && g.sameManualRows(page, req)
	if req.GridFindToken != 0 {
		g.receiveFindPage(page, req)
		req.GridFindToken = 0
	}
	req.ColumnPage = false
	g.stale, g.refreshFailed, g.rejected = false, false, ""
	g.remapFrom, g.remapPage = nil, nil
	if req.Refresh && page.PreviewID == "" {
		rejected := page.RejectedColumns
		if len(rejected) == 0 && len(req.Filters) == 0 && req.SortColumn == 0 {
			// An ambiguous or missing original field stopped the rules locally.
			_, rejected = g.refreshColumns()
		}
		if len(rejected) > 0 {
			g.rejected = g.rejectedNames(rejected)
			clearGridRules(&req)
		} else if shifted, from, ok := followRemappedColumns(req, page); ok {
			// The loaded rows already follow the new ordinals.
			req = shifted
			g.remapFrom, g.remapPage = from, page
		}
	}
	req.ColumnGuards = nil
	tab.page, tab.request = page, req
	if page.Stale {
		tab.markStale()
	}
}

func (v *scienceTables) noteReply(req datasession.Request, tab *scienceTableTab, r datasession.Response) {
	if tab == nil || v.open[tab.member] != tab || !req.Refresh || req.Op != "table" ||
		tab.page == nil || tab.page.PreviewID != "" || req.Name != tab.page.Name {
		return
	}
	if !r.OK || r.Table == nil {
		tab.markStale()
		tab.grid.refreshFailed = true
	}
}

func (p *project) scienceTableOpen() bool {
	return p != nil && p.science.openTableCount() != 0
}

func (p *project) selectedScienceTable(group string) *scienceTableTab {
	if g := p.terms.bench.Group(group); g != nil {
		return p.science.tables.open[g.Selected]
	}
	return nil
}

// Each preview belongs to one R kernel. Keep the most recently closed
// editor available for Reopen, but never include another console's IDs.
// A non-nil empty slice releases all pins at the next RPC.
func (v *scienceTables) livePreviewIDs() []string {
	ids := make([]string, 0)
	for _, tab := range v.open {
		if tab.page != nil && tab.page.PreviewID != "" {
			ids = append(ids, tab.page.PreviewID)
		}
	}
	if tab := v.recent; tab != nil && v.open[tab.member] != tab && tab.page != nil && tab.page.PreviewID != "" {
		ids = append(ids, tab.page.PreviewID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// Pinned expressions can share their title with live data and other tabs.
func (v *scienceTables) find(page *datasession.Table) *scienceTableTab {
	for _, tab := range v.open {
		if page.PreviewID != "" {
			if tab.page.PreviewID == page.PreviewID {
				return tab
			}
		} else if tab.page.PreviewID == "" && tab.page.Name == page.Name {
			return tab
		}
	}
	return nil
}

func scienceTableRequest(page *datasession.Table, req datasession.Request) datasession.Request {
	if req.Op != "table" {
		req = datasession.Request{Op: "table"}
	}
	req.AgentCall, req.FlowStep = "", ""
	req.Name, req.PreviewID = page.Name, page.PreviewID
	if page.PreviewID != "" {
		// Continue paging a pinned value even after leaving its package.
		req.Environment, req.ObjectPath, req.ObjectMembers, req.ObjectKey = "", nil, nil, 0
	}
	return req
}

// Member IDs are unique in the project's editor, including pages that
// finished in the background and can be reopened in their own R session.
func (v *scienceTables) newTab(recent *scienceTableTab) *scienceTableTab {
	v.next++
	tab := &scienceTableTab{member: scienceTableMember + strconv.FormatUint(v.next, 10)}
	if recent != nil {
		tab.grid.continuous = recent.grid.continuous
	}
	return tab
}

// An unseen result takes precedence over an ordinary close or tab switch.
// Still use only one Reopen slot (eight visible tables plus one retained ID).
func (tab *scienceTableTab) keepUntilOpened(next *scienceTableTab) *scienceTableTab {
	if tab != nil && tab.pendingOpen {
		return tab
	}
	return next
}

func (v *scienceTables) pendingTable(recent *scienceTableTab, page *datasession.Table, req datasession.Request) *scienceTableTab {
	tab := v.newTab(recent)
	tab.receivePage(page, scienceTableRequest(page, req))
	tab.pendingOpen = true
	return tab
}

// Validate the document before either the foreground or parked kernel can
// publish its table. A parked client may outlive the file that started it.
func (a *App) reportTableSource(p *project, client *datasession.Client, req datasession.Request) *document {
	if p == nil || p != a.project || a.closingProject || !p.trust.allowed() || req.Op != "execute" || req.ChunkToken == 0 {
		return nil
	}
	d := p.docs.find(req.ChunkDocument)
	if !scienceRChunkDocument(p, d) || d.rSessionClosing || !d.rChunks.current(p, d) || d.rChunks.token != req.ChunkToken {
		return nil
	}
	v := d.rChunks
	if v.owner != client && (v.owner != nil || client != p.science.client) {
		return nil
	}
	run := v.run
	if run == nil || run.stopAfterBlock || run.op != req.Op || len(run.chunks) == 0 || run.chunks[0].Code != req.Code ||
		!run.snapshot.Same(d.view.TextSnapshot()) {
		return nil
	}
	return d
}

// Running all blocks must not stop at the first View(). Keep the report
// selected while its queue is active. A single block still opens its table.
func (a *App) showScienceReplyTable(p *project, target *scienceTableTab, page *datasession.Table, req datasession.Request) bool {
	if req.ChunkToken == 0 {
		return a.showScienceTable(p, target, page, req)
	}
	if p == nil || page == nil {
		return false
	}
	d := a.reportTableSource(p, p.science.client, req)
	if d == nil {
		return false
	}
	run := d.rChunks.run
	if a.selectedEditorDocument() != d || run.generation != p.science.rGeneration {
		// Keep a late preview available for Reopen, without switching the
		// user's editor or replacing the grid they may be reading now.
		v := &p.science.tables
		v.recent = v.pendingTable(v.recent, page, req)
		return false
	}
	shown := a.showScienceTable(p, target, page, req)
	if !shown && target == nil && p.science.openTableCount() >= scienceTableLimit {
		v := &p.science.tables
		v.recent = v.pendingTable(v.recent, page, req)
	}
	if shown && (run.span != rChunksAtCursor || len(run.chunks) > 1) {
		a.selectDocument(p, d.id)
	}
	return shown
}

// A page request initiated inside a grid must not steal focus or resurrect
// the tab if the user closed it while the session was busy.
func (a *App) showScienceTable(p *project, target *scienceTableTab, page *datasession.Table, req datasession.Request) bool {
	if p == nil || p != a.project || page == nil {
		return false
	}
	v := &p.science.tables
	interactive := req.AgentCall == "" && !req.Silent
	req = scienceTableRequest(page, req)
	if target != nil {
		if v.open[target.member] != target || page.Name != target.page.Name || page.PreviewID != target.page.PreviewID ||
			target.grid.stale && !req.Refresh {
			return false
		}
		target.receivePage(page, req)
		return true
	}
	tab := v.find(page)
	if tab == nil {
		var recent *scienceTableTab
		if interactive {
			recent = v.recent
		}
		tab = v.newTab(recent)
	} else if !interactive {
		// Agent-approved reads must stay within their requested bounds.
		tab.grid.setContinuous(false)
	}
	tab.receivePage(page, req)
	return a.presentScienceTable(p, tab)
}

func (a *App) openScienceTable(p *project) {
	if p == nil || p != a.project {
		return
	}
	v := &p.science.tables
	tab := v.recent
	if tab != nil && tab.pendingOpen {
		// A named result may already have an editor. Do not replace it in
		// the background or regress a later refresh when the user returns.
		if open := v.find(tab.page); open != nil {
			if a.presentScienceTable(p, open) && open.grid.stale && !tab.grid.stale {
				open.receivePage(tab.page, tab.request)
			}
			return
		}
	}
	a.presentScienceTable(p, tab)
}

func (a *App) presentScienceTable(p *project, tab *scienceTableTab) bool {
	if tab == nil || tab.page == nil {
		return false
	}
	v := &p.science.tables
	if v.open[tab.member] == nil {
		if p.science.editorTable(tab.member) != nil {
			return false
		}
		if p.science.openTableCount() >= scienceTableLimit {
			a.notify(i18n.Shared(a.language(), "desktop.science.tableLimit"))
			return false
		}
		if _, ok := a.placeEditorMember(p, tab.member); !ok {
			return false
		}
		if v.open == nil {
			v.open = make(map[string]*scienceTableTab)
		}
		v.open[tab.member] = tab
	}
	p.scienceLayout.expanded = ""
	if !a.selectScienceTable(p, tab) {
		return false
	}
	// An explicit open supersedes an older result. A failed attempt at
	// the editor limit leaves that result available after closing a tab.
	tab.pendingOpen = false
	v.recent = tab
	return true
}

func (a *App) selectScienceTable(p *project, tab *scienceTableTab) bool {
	g := p.terms.bench.GroupOf(tab.member)
	if g == nil || p.science.editorTable(tab.member) != tab {
		return false
	}
	if g.Selected != tab.member && !a.reduceTerminals(p, p.terms.bench, core.ActivateEditor(g.ID, tab.member)) {
		return false
	}
	if p.science.tables.open[tab.member] == tab {
		v := &p.science.tables
		v.recent = v.recent.keepUntilOpened(tab)
	}
	p.docs.group = g.ID
	a.focus = focusTarget{}
	return true
}

// Discard one session's tables only when the session itself is ending.
// Ordinary tab closes keep the latest page for Reopen. Frame storage can
// retain pointers into a table or field after it disappears, so dropping
// the session's map alone would still pin a page and its preview cache.
func (a *App) discardSessionTables(p *project, open map[string]*scienceTableTab, recent *scienceTableTab) {
	retired := make([]*scienceTableTab, 0, len(open)+1)
	if recent != nil && open[recent.member] != recent {
		retired = append(retired, recent)
	}
	for _, tab := range open {
		if tab != nil {
			a.closeScienceTable(p, tab)
			retired = append(retired, tab)
		}
	}
	// Closing one editor can focus another. Wait until all are closed
	// before releasing their references. Keep the member for late replies
	// and never mutate an immutable page borrowed by an ongoing export.
	for _, tab := range retired {
		*tab = scienceTableTab{member: tab.member}
	}
}

func (a *App) closeScienceTables(p *project) {
	a.discardSessionTables(p, p.science.tables.open, p.science.tables.recent)
	// A failed kernel loses its pages, but other consoles can still
	// reopen theirs. Only closing the whole project session resets IDs.
	p.science.tables = scienceTables{next: p.science.tables.next}
}

func (a *App) closeScienceTable(p *project, tab *scienceTableTab) {
	if p == nil || tab == nil || p.science.editorTable(tab.member) != tab {
		return
	}
	g := p.terms.bench.GroupOf(tab.member)
	if g == nil {
		return
	}
	group := g.ID
	active := p.docs.group == group && g.Selected == tab.member
	if !a.reduceTerminals(p, p.terms.bench, core.CloseEditor(group, tab.member, emptyPolicy(group), core.SelectAdjacent)) {
		return
	}
	tab.grid.auto.set(false)
	tab.grid.resetScroll()
	tab.grid.resetSelectionTools()
	tab.grid.overview, tab.grid.catalog = gridOverview{}, gridCatalog{}
	// Reopen keeps the cursor and search text. Release the dictionary,
	// its folded labels and any field read tied to that dictionary.
	detail := &tab.grid.detail
	detail.index, detail.read = gridRecordIndex{}, nil
	detail.fields.Label = nil
	detail.outside, detail.outsideNumber = false, 0
	tab.grid.scienceQuery = scienceQuery{}
	tab.grid.export.invalidate()
	if rec := p.science.parkedTableOwner(tab); rec != nil {
		delete(rec.away.openTables, tab.member)
		rec.away.recent = rec.away.recent.keepUntilOpened(tab)
		if rec.away.selectedTable == tab {
			rec.away.selectedTable = nil
		}
	} else {
		delete(p.science.tables.open, tab.member)
		v := &p.science.tables
		v.recent = v.recent.keepUntilOpened(tab)
	}
	if !active || a.project != p {
		return
	}
	if p.terms.bench.Group(group) == nil {
		group = p.terms.bench.FocusedGroup
		if !p.terms.layout.contains(group) {
			group = firstEditorGroup(p.terms.layout)
		}
	}
	p.docs.group = group
	a.focusSelected(p, group)
}
