package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// Only editor chrome may look through all the sessions. Requests, keyboard
// actions and delayed replies must continue to use the active open map.
func (s *scienceState) editorTable(member string) *scienceTableTab {
	if tab := s.tables.open[member]; tab != nil {
		return tab
	}
	if strings.HasPrefix(member, scienceTableMember) {
		for i := range s.rSessions {
			if away := s.rSessions[i].away; away != nil && away.openTables[member] != nil {
				return away.openTables[member]
			}
		}
	}
	return nil
}

// Never retain a pointer into rSessions. Stopping a document console can
// move the records even while an editor tab is still open.
func (s *scienceState) parkedTableOwner(tab *scienceTableTab) *rSessionRecord {
	if tab != nil {
		for i := range s.rSessions {
			rec := &s.rSessions[i]
			if rec.away != nil && rec.away.openTables[tab.member] == tab {
				return rec
			}
		}
	}
	return nil
}

func (s *scienceState) openTableCount() int {
	total := len(s.tables.open)
	for i := range s.rSessions {
		if away := s.rSessions[i].away; away != nil {
			total += len(away.openTables)
		}
	}
	return total
}

func (a *App) scienceTableTitle(tab *scienceTableTab, name string) string {
	if a.project == nil {
		return name
	}
	s := &a.project.science
	open := s.tables.open
	rec := s.parkedTableOwner(tab)
	if rec == nil {
		rec = s.activeRRecord()
	} else {
		open = rec.away.openTables
	}
	if tab != nil && tab.page != nil && tab.page.PreviewID != "" {
		for _, other := range open {
			if other != tab && other.page != nil && other.page.Name == tab.page.Name {
				name = i18n.SharedFormat(a.language(), "desktop.science.session.previewTab", map[string]string{"table": name, "id": tab.page.PreviewID})
				break
			}
		}
	}
	if len(s.rSessions) < 2 || rec.name == "" {
		return name
	}
	return i18n.SharedFormat(a.language(), "desktop.science.session.tableTab", map[string]string{"table": name, "name": rec.name})
}

// In-flight reads and native save dialogs keep their owning console. Do
// not strand a posted request, a live editor composition or a filter draft.
// A waiting readline can still be visited in another console and resumed.
func (s *scienceState) tableSwitchBlocked() bool {
	if len(s.tables.open) == 0 {
		return false
	}
	if s.busy && (s.live == nil || s.live.input == nil) {
		return true
	}
	for _, tab := range s.tables.open {
		if tab == nil || tab.page == nil {
			return true
		}
		g := &tab.grid
		e := &g.export
		if e.cancel != nil || e.pending != nil || e.result != nil || e.preview.open ||
			g.scrollPending() || g.scrollBlocked() || g.queryCodeToken != 0 || g.auto.pending != nil && g.auto.pending.sent {
			return true
		}
		if editor := g.detail.search.GetEditor(); editor != nil && editor.CompositionActive() {
			return true
		}
		if editor := g.filter.GetEditor(); editor != nil && editor.CompositionActive() {
			return true
		}
	}
	return false
}

// A timer callback may already be queued on the UI thread. Replace the
// ticket itself so an old callback cannot send on return to this session.
func (v *scienceTables) pauseRefreshes() {
	for _, tab := range v.open {
		if r := tab.grid.auto.pending; r != nil {
			tab.grid.auto.cancel()
			if !r.sent {
				tab.grid.auto.pending = &gridRefreshRead{client: r.client, page: r.page,
					trust: r.trust, key: nextGridRefresh.Add(1)}
			}
		}
	}
}

func (a *App) resumeRSessionTables(p *project, selected *scienceTableTab) {
	s := &p.science
	for _, tab := range s.tables.open {
		if pending := tab.grid.auto.pending; pending != nil && !pending.sent {
			pending.generation = s.rGeneration
		}
	}
	if selected == nil || s.tables.open[selected.member] != selected {
		return
	}
	// Restore a session's selected table only within the focused split,
	// never over a selected document or an unrelated editor.
	if group := p.terms.bench.GroupOf(selected.member); group != nil && group.ID == p.docs.group &&
		s.tables.open[group.Selected] == nil && s.editorTable(group.Selected) != nil {
		a.selectScienceTable(p, selected)
	}
}

func (a *App) closeParkedTables(p *project, away *rSessionAway) {
	a.discardSessionTables(p, away.openTables, away.recent)
	away.openTables, away.recent, away.selectedTable = nil, nil, nil
}

func (a *App) switchToTableOwner(p *project, tab *scienceTableTab, owner string, generation uint64) bool {
	if a.project != p || p == nil || tab == nil || !p.trust.allowed() || p.science.rGeneration != generation {
		return false
	}
	for i := range p.science.rSessions {
		rec := &p.science.rSessions[i]
		if rec.id == owner && rec.away != nil && rec.away.openTables[tab.member] == tab {
			return a.switchScienceRSession(p, i) && a.selectScienceTable(p, tab)
		}
	}
	return false
}

// A paused editor stays in its split and can be moved or closed. It never
// draws a previous console's rows under another runtime's active tools.
func (a *App) parkedTablePanel(c ui.C, p *project, tab *scienceTableTab) {
	s, lang := &p.science, a.language()
	rec := s.parkedTableOwner(tab)
	if rec == nil {
		return
	}
	owner, generation := rec.id, s.rGeneration
	label := i18n.SharedFormat(lang, "desktop.science.session.tableOwner", map[string]string{"name": rec.name})
	action := i18n.SharedFormat(lang, "desktop.science.session.switchTable", map[string]string{"name": rec.name})
	blocked := s.tableSwitchBlocked()
	ui.Column(c.Part("parked-table")).Fill().Center().Gap(8).PadX(shellContentPad).Children(func() {
		ui.Icon(c, icons.Sheet).Size(24, 24).Color(a.colors.Subtle)
		ui.Text(c, label).FillWidth().MinWidth(0).TextCenter().Ellipsis().EllipsisTooltip(true)
		if rec.version != "" {
			ui.Text(c, rec.version).FillWidth().MinWidth(0).TextCenter().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		btn := ui.Button(c.Part("return"), action).Small().Icon(icons.RConsole).
			Disabled(blocked || s.rSessionDialogOpen() || p.trust.asking || !p.trust.allowed())
		if blocked {
			btn.Tooltip(i18n.Shared(lang, "desktop.science.session.tables"))
		}
		if btn.Clicked() {
			c.After(func() { a.switchToTableOwner(p, tab, owner, generation) })
		}
	})
}

func (s *scienceState) acceptParkedTable(away *rSessionAway, req datasession.Request, page *datasession.Table) {
	tables := scienceTables{open: away.openTables}
	tab := tables.find(page)
	if tab == nil {
		tab = s.tables.newTab(away.recent)
	}
	tab.receivePage(page, scienceTableRequest(page, req))
	away.recent = tab
}
