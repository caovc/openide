package workbench

import "github.com/1lck/Lithe-IDEA/desktop/internal/core"

// The table belongs to the live interpreter. Its editor tab holds only a
// member ID, so moving, hiding or closing it preserves the grid and its page.
// Editor session persistence ignores non-document members.
const scienceTableMember = "science:table"

func (p *project) scienceTableOpen() bool {
	return p != nil && p.terms.bench.GroupOf(scienceTableMember) != nil
}

func (p *project) selectedScienceTable(group string) bool {
	g := p.terms.bench.Group(group)
	return g != nil && g.Selected == scienceTableMember
}

func (a *App) openScienceTable(p *project) {
	if p == nil || p != a.project || p.science.table == nil {
		return
	}
	p.scienceLayout.expanded = ""
	if !p.scienceTableOpen() {
		if _, ok := a.placeEditorMember(p, scienceTableMember); !ok {
			return
		}
	}
	a.selectScienceTable(p)
}

func (a *App) selectScienceTable(p *project) {
	g := p.terms.bench.GroupOf(scienceTableMember)
	if g == nil {
		return
	}
	if g.Selected != scienceTableMember && !a.reduceTerminals(p, p.terms.bench, core.ActivateEditor(g.ID, scienceTableMember)) {
		return
	}
	p.docs.group = g.ID
	a.focus = focusTarget{}
}

func (a *App) closeScienceTable(p *project) {
	if p == nil {
		return
	}
	g := p.terms.bench.GroupOf(scienceTableMember)
	if g == nil {
		return
	}
	group := g.ID
	active := p.docs.group == group && g.Selected == scienceTableMember
	if !a.reduceTerminals(p, p.terms.bench, core.CloseEditor(group, scienceTableMember, emptyPolicy(group), core.SelectAdjacent)) {
		return
	}
	if !active || a.project != p {
		return
	}
	// Closing the sole tab of a split also removes that group. Put the next
	// file and keyboard focus back into a surviving editor, if any.
	if p.terms.bench.Group(group) == nil {
		group = p.terms.bench.FocusedGroup
		if !p.terms.layout.contains(group) {
			group = firstEditorGroup(p.terms.layout)
		}
	}
	p.docs.group = group
	a.focusSelected(p, group)
}
