package workbench

import "testing"

func TestScienceGridDiscardSessionTables(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })

	// A native save dialog may already own a frozen selection when the
	// session exits. Retiring a tab must detach its references without
	// emptying the source object or changing an in-progress export.
	freeze := func(tab *scienceTableTab) func() {
		t.Helper()
		tab.grid.selectPage()
		selection := tab.grid.selection()
		before, err := selection.tsv()
		if err != nil || before == "" {
			t.Fatalf("cannot capture export: %v", err)
		}
		return func() {
			t.Helper()
			if after, err := selection.tsv(); err != nil || after != before {
				t.Fatalf("retiring a table mutated the saved page: %v", err)
			}
		}
	}
	shown := func(name string) *scienceTableTab {
		t.Helper()
		tab := sessionTable(t, a, name)
		h.redraw()
		if tab.page == nil || tab.grid.page != tab.page {
			t.Fatalf("%s was not painted", name)
		}
		return tab
	}
	closed := func(name string) *scienceTableTab {
		t.Helper()
		tab := shown(name)
		a.closeScienceTable(p, tab)
		if s.tables.recent != tab || tab.page == nil || tab.grid.page != tab.page {
			t.Fatal("ordinary close discarded the reopenable page")
		}
		return tab
	}
	retired := func(tab *scienceTableTab, member string) {
		t.Helper()
		if tab.member != member || tab.page != nil || tab.grid.page != nil || tab.request.Name != "" ||
			tab.grid.request.Name != "" || len(tab.grid.previews) != 0 || tab.grid.filter.Text() != "" ||
			s.editorTable(member) != nil || p.terms.bench.GroupOf(member) != nil || a.presentScienceTable(p, tab) {
			t.Fatalf("retired editor %s retained its source, lost its identity or could be reopened", member)
		}
	}

	first := shown("stations")
	first.grid.filter.SetText("kept draft")
	checkFirst := freeze(first)
	previous := closed("parked_recent")
	firstID, previousID := first.member, previous.member
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the first console")
	}
	second := shown("stations")
	second.grid.filter.SetText("retiring draft")
	checkSecond := freeze(second)
	recent := closed("active_recent")
	secondID, recentID := second.member, recent.member
	a.restartActiveRSession(p, nil)
	h.redraw()
	retired(second, secondID)
	retired(recent, recentID)
	checkSecond()
	if s.editorTable(firstID) != first || first.grid.page == nil || first.grid.filter.Text() != "kept draft" ||
		previous.page == nil || s.rSessions[0].away == nil || s.rSessions[0].away.recent != previous {
		t.Fatal("restarting one console discarded a parked page, filter or reopen target")
	}
	a.closeScience(p)
	retired(first, firstID)
	retired(previous, previousID)
	checkFirst()
}
