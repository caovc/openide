package workbench

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func sessionTable(t *testing.T, a *App, name string) *scienceTableTab {
	t.Helper()
	p := a.project
	page := gridFindData(12)
	page.Name = name
	page.Refreshable = true
	if !a.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: name}) {
		t.Fatalf("unable to open %s", name)
	}
	return p.science.tables.recent
}

func TestScienceRSessionTableOwnership(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	first := sessionTable(t, a, "stations")
	if got := a.tabLabel(shownTab{table: first}); got != "stations" {
		t.Fatalf("changed single-session title %q", got)
	}
	h.redraw()
	first.grid.filter.SetText("Beijing")
	if !a.addScienceRSession(p, "") || !p.scienceTableOpen() || s.tables.recent != nil ||
		len(s.tables.open) != 0 || p.selectedScienceTable(p.docs.group) != nil || s.editorTable(first.member) != first {
		t.Fatal("parked tab became a data source in the second console")
	}
	owner := s.rSessions[0].id
	old := s.rGeneration
	if got := a.tabLabel(shownTab{table: first}); !strings.Contains(got, s.rSessions[0].name) {
		t.Fatalf("missing owner in parked title %q", got)
	}
	// Simulate an already-queued command and a delayed reply.
	a.sendScienceTo(p, first.request, first)
	if s.client != nil || s.busy || a.showScienceTable(p, first, gridFindData(1), first.request) {
		t.Fatal("a parked command queried the second console or accepted its result")
	}
	second := sessionTable(t, a, "stations")
	if second == first || second.member == first.member || s.openTableCount() != 2 ||
		a.tabLabel(shownTab{table: first}) == a.tabLabel(shownTab{table: second}) {
		t.Fatal("same-named tables collided")
	}
	if !a.selectScienceTable(p, first) || s.tables.recent != second || s.rActive != 1 || p.selectedScienceTable(p.docs.group) != nil {
		t.Fatal("selecting the parked editor changed the console or its reopen target")
	}
	h.redraw()
	h.clickLabeled(i18n.SharedFormat(a.language(), "desktop.science.session.switchTable", map[string]string{"name": s.rSessions[0].name}))
	if s.rActive != 0 || s.tables.recent != first || p.selectedScienceTable(p.docs.group) != first ||
		first.grid.filter.Text() != "Beijing" || second.grid.filter.Text() != "" {
		t.Fatal("switch action did not restore the owner, grid and query draft")
	}
	if !a.switchScienceRSession(p, 1) || a.switchToTableOwner(p, first, owner, old) {
		t.Fatal("old return action was accepted after switching twice")
	}
	generation := s.rGeneration
	if a.switchToTableOwner(p, first, s.activeRRecord().id, generation) {
		t.Fatal("wrong owner accepted")
	}
	a.closeScienceTable(p, first)
	if s.openTableCount() != 1 || p.terms.bench.GroupOf(first.member) != nil || s.tables.recent != second ||
		a.switchToTableOwner(p, first, owner, generation) || !a.switchScienceRSession(p, 0) {
		t.Fatal("closing a parked editor changed the other session")
	}
	a.openScienceTable(p)
	if p.selectedScienceTable(p.docs.group) != first || s.openTableCount() != 2 {
		t.Fatal("closed tab was not reopenable by its owner")
	}
	if !a.switchScienceRSession(p, 1) || !a.selectScienceTable(p, second) || !a.switchScienceRSession(p, 0) ||
		p.selectedScienceTable(p.docs.group) != first || !a.switchScienceRSession(p, 1) ||
		p.selectedScienceTable(p.docs.group) != second {
		t.Fatal("selected table did not follow each console")
	}
}

func TestScienceRSessionTableGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	tab := sessionTable(t, a, "demo")
	g := &tab.grid
	for _, operation := range []struct {
		name       string
		begin, end func()
	}{
		{"pending read", func() { s.busy = true }, func() { s.busy = false }},
		{"column list", func() { g.catalog.token = 1 }, func() { g.catalog.token = 0 }},
		{"query code", func() { g.queryCodeToken = 1 }, func() { g.queryCodeToken = 0 }},
		{"filter", func() { g.open = true }, func() { g.open = false }},
		{"selection drag", func() { g.cells.dragging = true }, func() { g.cells.dragging = false }},
		{"export preview", func() { g.export.preview.open = true }, func() { g.export.preview.open = false }},
		{"refresh", func() { g.auto.pending = &gridRefreshRead{sent: true} }, func() { g.auto.cancel() }},
	} {
		operation.begin()
		if a.addScienceRSession(p, "") || s.openTableCount() != 1 || len(s.rSessions) != 0 {
			t.Fatalf("switched during %s", operation.name)
		}
		operation.end()
	}
	if !a.addScienceRSession(p, "") {
		t.Fatal("idle table blocked switching")
	}
	for i := 1; i < scienceTableLimit; i++ {
		sessionTable(t, a, "other"+strconv.Itoa(i))
	}
	if s.openTableCount() != scienceTableLimit || a.showScienceTable(p, nil, gridFindData(1), datasession.Request{Op: "table"}) {
		t.Fatal("project-wide table cap ignored")
	}
	preview := s.tables.newTab(nil)
	preview.receivePage(gridFindData(1), datasession.Request{Op: "table"})
	if a.presentScienceTable(p, preview) || p.terms.bench.GroupOf(preview.member) != nil {
		t.Fatal("reopening a preview exceeded the cap")
	}
	if !s.rSessions[0].rDocumentInUse(s) {
		t.Fatal("document console with parked tables was not protected")
	}
	a.closeScienceTable(p, tab)
	if s.rSessions[0].rDocumentInUse(s) || !a.presentScienceTable(p, preview) {
		t.Fatal("parked close did not release its slot")
	}
	a.closeScience(p)
	if p.scienceTableOpen() || p.terms.bench.GroupOf(preview.member) != nil {
		t.Fatal("orphaned editor after closing project")
	}
}

func TestScienceRSessionTableLifecycle(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	first := sessionTable(t, a, "demo")
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the first console")
	}
	second := sessionTable(t, a, "demo")
	a.restartActiveRSession(p, nil)
	if s.openTableCount() != 1 || s.editorTable(first.member) != first || p.terms.bench.GroupOf(second.member) != nil ||
		s.tables.recent != nil || s.client != nil {
		t.Fatal("restart affected another console")
	}
	third := sessionTable(t, a, "demo")
	a.stopActiveRSession(p)
	if s.openTableCount() != 1 || s.client != client || s.tables.open[first.member] != first ||
		p.terms.bench.GroupOf(third.member) != nil || a.tabLabel(shownTab{table: first}) != "demo" {
		t.Fatal("stop did not transfer focus back to the surviving console")
	}
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the surviving console")
	}
	other := sessionTable(t, a, "demo")
	a.deliverScienceResult(p, client, datasession.Request{Silent: true}, datasession.Response{}, errors.New("exit"), nil)
	if s.openTableCount() != 1 || s.tables.recent != other || p.terms.bench.GroupOf(first.member) != nil ||
		s.rSessions[0].away.recent != nil || p.selectedScienceTable(p.docs.group) != other {
		t.Fatal("failed kernel left a parked tab or removed the foreground tab")
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not select failed session")
	}
	a.closeScience(p)
	if p.terms.bench.GroupOf(other.member) != nil {
		t.Fatal("closing all sessions left a parked editor")
	}
}

func TestScienceRSessionTableRefresh(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	tab := sessionTable(t, a, "demo")
	h.redraw()
	tab.grid.auto.set(true)
	tab.markStale()
	a.armGridRefresh(p, client, s.rGeneration)
	old := tab.grid.auto.pending
	if !a.currentGridRefresh(p, tab, old) || !a.addScienceRSession(p, "") || a.currentGridRefresh(p, tab, old) {
		t.Fatal("old refresh remained active")
	}
	next := tab.grid.auto.pending
	if next == nil || next.key == old.key || next.timer != nil || !a.switchScienceRSession(p, 0) ||
		!a.currentGridRefresh(p, tab, next) || a.currentGridRefresh(p, tab, old) {
		t.Fatal("return did not renew the pending read")
	}
	// Finishing a readline in a parked console must renew only its own
	// auto-refresh permit. Never issue the read before returning.
	s.live = &scienceRExecution{input: &scienceRInput{}}
	s.busy = true
	if !a.addScienceRSession(p, "") {
		t.Fatal("waiting for input must not strand a console")
	}
	other := sessionTable(t, a, "demo")
	a.deliverScienceResult(p, client, datasession.Request{Op: "execute"}, datasession.Response{OK: true, AllowAutoRefresh: true}, nil, nil)
	parked := tab.grid.auto.pending
	if parked == nil || parked == next || parked.sent || parked.timer != nil || other.grid.auto.pending != nil ||
		a.currentGridRefresh(p, tab, parked) || !a.switchScienceRSession(p, 0) || !a.currentGridRefresh(p, tab, parked) {
		t.Fatal("parked execution's refresh was lost or crossed consoles")
	}
	if !a.switchScienceRSession(p, 1) {
		t.Fatal("could not leave again")
	}
	a.deliverScienceResult(p, client, datasession.Request{Op: "execute"}, datasession.Response{OK: true}, nil, nil)
	if tab.grid.auto.pending != nil {
		t.Fatal("withheld permission did not cancel the parked refresh")
	}
}

// Detach releases the console before its object snapshot returns. Switching
// workspaces in that gap must never queue a read in the new interpreter.
func TestScienceRSessionTableDebugRefresh(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	tab := sessionTable(t, a, "shared")
	h.redraw()
	tab.grid.auto.set(true)
	tab.markStale()
	// An open grid blocks interactive switching during an RPC. Park it
	// first, then inject the delayed reply into its own session record.
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the original console")
	}
	s.rSessions[0].away.busy = true
	other := sessionTable(t, a, "shared")
	other.grid.auto.set(true)
	other.markStale()
	catalog := datasession.Request{Op: "objects", Silent: true}
	reply := datasession.Response{OK: true, AllowAutoRefresh: true}
	a.deliverScienceResult(p, client, catalog, reply, nil, nil)
	if tab.grid.auto.pending != nil {
		t.Fatal("an ordinary object lookup requested a table refresh")
	}
	catalog.AfterDebug = true
	for _, ignored := range []datasession.Response{
		{OK: true}, {AllowAutoRefresh: true}, {OK: true, AllowAutoRefresh: true, Interrupted: true},
	} {
		a.deliverScienceResult(p, client, catalog, ignored, nil, nil)
		if tab.grid.auto.pending != nil {
			t.Fatal("an unsuccessful or unapproved reply requested a table refresh")
		}
	}
	a.deliverScienceResult(p, client, catalog, reply, nil, nil)
	pending := tab.grid.auto.pending
	if pending == nil || pending.sent || pending.timer != nil || other.grid.auto.pending != nil ||
		a.currentGridRefresh(p, tab, pending) || !a.switchScienceRSession(p, 0) || !a.currentGridRefresh(p, tab, pending) {
		t.Fatal("the delayed debug refresh escaped the owning interpreter")
	}
}

func TestScienceRSessionTableDelayedReplyAndRevocation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	first := sessionTable(t, a, "stations")
	s.busy = true
	a.closeScienceTable(p, first)
	if !a.addScienceRSession(p, "") {
		t.Fatal("closed table still blocked a switch")
	}
	second := sessionTable(t, a, "stations")
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	s.busy = true
	second.grid.auto.set(true)
	second.markStale()
	a.armGridRefresh(p, s.client, s.rGeneration)
	page, pending := second.page, second.grid.auto.pending
	a.deliverScienceResult(p, client, first.request, datasession.Response{OK: true, Table: gridFindData(1)}, nil, first)
	away := s.rSessions[0].away
	if away.busy || away.recent != first || len(away.openTables) != 0 || first.page.Total != 12 || !s.busy ||
		s.tables.recent != second || p.selectedScienceTable(p.docs.group) != second || second.page != page ||
		pending == nil || second.grid.auto.pending != pending {
		t.Fatal("closed grid reply changed a reopen target or the other console")
	}
	s.busy = false
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not return after the delayed reply")
	}
	a.openScienceTable(p)
	if s.openTableCount() != 2 {
		t.Fatal("missing parked table before revocation")
	}
	a.applyProjectTrust(p, false)
	if s.openTableCount() != 0 || p.terms.bench.GroupOf(first.member) != nil || p.terms.bench.GroupOf(second.member) != nil ||
		second.grid.auto.pending != nil || s.client != nil || len(s.rSessions) != 0 {
		t.Fatal("revoking trust retained an editor, a refresh ticket or its console")
	}
}
