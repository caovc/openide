package workbench

import (
	"strconv"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
)

// Table members are ephemeral. Object names can contain arbitrary text and
// never double as editor IDs. Only the last closed page is kept for Reopen.
const scienceTableMember = "science:table:"
const scienceTableLimit = 8

type scienceTableTab struct {
	member  string
	page    *datasession.Table
	request datasession.Request
	grid    scienceGrid
}

type scienceTables struct {
	open   map[string]*scienceTableTab
	next   uint64
	recent *scienceTableTab
}

func (p *project) scienceTableOpen() bool {
	return p != nil && len(p.science.tables.open) != 0
}

func (p *project) selectedScienceTable(group string) *scienceTableTab {
	if g := p.terms.bench.Group(group); g != nil {
		return p.science.tables.open[g.Selected]
	}
	return nil
}

// Named tables have independent view state. The interpreter retains only
// one anonymous View() result, so a new preview replaces that preview alone.
func (v *scienceTables) find(page *datasession.Table) *scienceTableTab {
	for _, tab := range v.open {
		if page.PreviewID != "" {
			if tab.page.PreviewID != "" {
				return tab
			}
		} else if tab.page.PreviewID == "" && tab.page.Name == page.Name {
			return tab
		}
	}
	return nil
}

// A page request initiated inside a grid must not steal focus or resurrect
// the tab if the user closed it while the session was busy.
func (a *App) showScienceTable(p *project, target *scienceTableTab, page *datasession.Table, req datasession.Request) bool {
	if p == nil || p != a.project || page == nil {
		return false
	}
	v := &p.science.tables
	if req.Op != "table" {
		req = datasession.Request{Op: "table"}
	}
	req.AgentCall, req.FlowStep = "", ""
	req.Name, req.PreviewID = page.Name, page.PreviewID
	if target != nil {
		if v.open[target.member] != target || page.Name != target.page.Name || page.PreviewID != target.page.PreviewID {
			return false
		}
		target.page, target.request = page, req
		return true
	}
	tab := v.find(page)
	if tab == nil {
		if len(v.open) >= scienceTableLimit {
			a.notify(i18n.Shared(a.language(), "desktop.science.tableLimit"))
			return false
		}
		v.next++
		tab = &scienceTableTab{member: scienceTableMember + strconv.FormatUint(v.next, 10)}
	}
	tab.page, tab.request = page, req
	return a.presentScienceTable(p, tab)
}

func (a *App) openScienceTable(p *project) {
	if p != nil && p == a.project {
		a.presentScienceTable(p, p.science.tables.recent)
	}
}

func (a *App) presentScienceTable(p *project, tab *scienceTableTab) bool {
	if tab == nil || tab.page == nil {
		return false
	}
	v := &p.science.tables
	if v.open[tab.member] == nil {
		if _, ok := a.placeEditorMember(p, tab.member); !ok {
			return false
		}
		if v.open == nil {
			v.open = make(map[string]*scienceTableTab)
		}
		v.open[tab.member] = tab
	}
	p.scienceLayout.expanded = ""
	return a.selectScienceTable(p, tab)
}

func (a *App) selectScienceTable(p *project, tab *scienceTableTab) bool {
	g := p.terms.bench.GroupOf(tab.member)
	if g == nil || p.science.tables.open[tab.member] != tab {
		return false
	}
	if g.Selected != tab.member && !a.reduceTerminals(p, p.terms.bench, core.ActivateEditor(g.ID, tab.member)) {
		return false
	}
	p.science.tables.recent = tab
	p.docs.group = g.ID
	a.focus = focusTarget{}
	return true
}

func (a *App) closeScienceTables(p *project) {
	for _, tab := range p.science.tables.open {
		a.closeScienceTable(p, tab)
	}
	p.science.tables = scienceTables{}
}

func (a *App) closeScienceTable(p *project, tab *scienceTableTab) {
	if p == nil || tab == nil || p.science.tables.open[tab.member] != tab {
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
	tab.grid.scienceQuery = scienceQuery{}
	delete(p.science.tables.open, tab.member)
	p.science.tables.recent = tab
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
