package workbench

import "testing"

func TestScienceGridRecordIndexClose(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	open := func(name string) *scienceTableTab {
		t.Helper()
		f := wideRecordFixture()
		page, req := f.tab.page, f.tab.request
		page.Name, req.Name = name, name
		if !a.showScienceTable(p, nil, page, req) {
			t.Fatal("could not open wide table")
		}
		h.redraw()
		tab := s.tables.recent
		g := &tab.grid
		g.catalog.columns = f.tab.grid.catalog.columns
		g.startCells(1, 2, false)
		g.showDetail()
		g.detail.search.SetText("study")
		h.redraw()
		if len(g.detail.index.keys) != gridCatalogLimit || len(g.detail.index.matches) != gridCatalogLimit || g.currentRow() != 1 || g.active != 2 {
			t.Fatal("wide inspector was not indexed")
		}
		return tab
	}
	parked := open("parked")
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the first console")
	}
	active := open("active")
	checkClosed := func(tab *scienceTableTab) {
		t.Helper()
		g := &tab.grid
		idx := &g.detail.index
		if s.editorTable(tab.member) != nil || g.catalog.columns != nil || idx.keys != nil || idx.matches != nil || idx.schema != nil || g.detail.fields.Label != nil || g.detail.read != nil {
			t.Fatal("closed table retained its dictionary or record index")
		}
		if !g.inspecting || g.detail.search.Text() != "study" || g.currentRow() != 1 || g.active != 2 || !g.selected.Has(1) {
			t.Fatal("lost the selected record or field search")
		}
	}
	a.closeScienceTable(p, parked)
	checkClosed(parked)
	if len(active.grid.detail.index.keys) != gridCatalogLimit || s.tables.recent != active {
		t.Fatal("closing a parked tab discarded the current inspector")
	}
	a.closeScienceTable(p, active)
	checkClosed(active)
	reopen := func(tab *scienceTableTab) {
		t.Helper()
		a.openScienceTable(p)
		h.redraw()
		g := &tab.grid
		if p.selectedScienceTable(p.docs.group) != tab || g.currentRow() != 1 || g.active != 2 || g.detail.search.Text() != "study" ||
			len(g.detail.index.matches) != len(g.page.Columns) || g.detail.index.keys != nil || g.detail.fields.Selected() != 1 {
			t.Fatal("reopen did not rebuild the local matches at the selected field")
		}
	}
	reopen(active)
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not return to parked console")
	}
	reopen(parked)
}
