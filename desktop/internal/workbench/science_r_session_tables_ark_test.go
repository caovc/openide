package workbench

import (
	"os"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceRSessionTableConcurrentArk(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") == "" || os.Getenv("OPENIDE_TEST_ARK_ADAPTER") == "" {
		t.Skip("set OPENIDE_TEST_R and OPENIDE_TEST_ARK_ADAPTER")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	ready := func() {
		t.Helper()
		awaitStateWithin(t, h, 30*time.Second, "table session reply", func() bool { return !s.busy })
		h.redraw()
		if s.client == nil || !s.rStarted || s.client.ArkDirectory() == "" || s.busy {
			t.Fatalf("session unavailable: %.520s", s.console)
		}
	}
	send := func(req datasession.Request, target *scienceTableTab) {
		t.Helper()
		a.sendScienceTo(p, req, target)
		if !s.busy {
			t.Fatalf("%s was rejected before sending", req.Op)
		}
		ready()
	}
	check := func(tab *scienceTableTab, want string) {
		t.Helper()
		if tab == nil || s.tables.recent != tab || p.selectedScienceTable(p.docs.group) != tab ||
			tab.grid.stale || tab.grid.page != tab.page || tab.grid.raw(0, 1) == nil || *tab.grid.raw(0, 1) != want {
			t.Fatalf("expected %s from the selected console, active %d, output %.500s", want, s.rActive, s.console)
		}
	}
	send(datasession.Request{Op: "execute", Code: "demo <- data.frame(id=1:5, name=letters[1:5])"}, nil)
	send(datasession.Request{Op: "table", Name: "demo", SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 1, Op: "ge", Value: "3"}}}, nil)
	first, client := s.tables.recent, s.client
	check(first, "5")
	if first.page.Total != 3 {
		t.Fatal("filter missing before switching")
	}
	first.grid.filter.SetText("draft")
	first.grid.startCells(1, 1, false)
	_, version := client.ArkInstallation()
	alternate := os.Getenv("OPENIDE_TEST_R_ALTERNATE")
	a.startScienceRSession(p, alternate)
	if s.rActive != 1 || s.tables.recent != nil || s.editorTable(first.member) != first || s.client == client {
		t.Fatal("a table prevented a new session or followed it into a new kernel")
	}
	ready()
	_, otherVersion := s.client.ArkInstallation()
	if version == "" || otherVersion == "" || alternate != "" && version == otherVersion {
		t.Fatalf("unexpected R installations: %s / %s", version, otherVersion)
	}
	send(datasession.Request{Op: "execute", Code: "demo <- data.frame(id=91:95, name=LETTERS[1:5])"}, nil)
	send(datasession.Request{Op: "table", Name: "demo"}, nil)
	second, other := s.tables.recent, s.client
	check(second, "91")
	if second.member == first.member || first.grid.stale || s.openTableCount() != 2 {
		t.Fatal("same-named table crossed sessions")
	}
	if !a.switchToTableOwner(p, first, s.rSessions[0].id, s.rGeneration) || s.client != client {
		t.Fatal("could not return to the first session")
	}
	h.redraw()
	check(first, "5")
	if first.grid.filter.Text() != "draft" || first.grid.selected.Len() != 1 || !first.request.Descending ||
		len(first.request.Filters) != 1 || second.grid.filter.Text() != "" {
		t.Fatal("a selection, query draft, filter or sort was lost or leaked")
	}
	send(datasession.Request{Op: "execute", Code: "demo$id[1] <- 30L"}, nil)
	if !first.grid.stale || second.grid.stale {
		t.Fatal("wrong table invalidated")
	}
	send(first.grid.refreshRequest(), first)
	check(first, "30")
	if first.page.Total != 4 || !a.switchScienceRSession(p, 1) || s.client != other {
		t.Fatal("filter or second session lost after a guarded read")
	}
	h.redraw()
	check(second, "91")
	before := second.page
	send(second.grid.refreshRequest(), second)
	check(second, "91")
	if second.page == before {
		t.Fatal("second console did not replace its page on refresh")
	}
	a.stopActiveRSession(p)
	h.redraw()
	check(first, "30")
	if s.client != client || s.openTableCount() != 1 || s.editorTable(second.member) != nil {
		t.Fatal("stopping a session lost or mixed table owners")
	}
	t.Logf("R %s filtered demo 5 → 30, R %s demo 91 → 91, original console and table retained", version, otherVersion)
}
