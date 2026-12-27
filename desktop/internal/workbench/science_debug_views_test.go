package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestDebugRViewParked(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	owner := sessionTable(t, a, "demo")
	// A console with no open grid can switch while the catalog is busy.
	a.closeScienceTable(p, owner)
	s.busy = true
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the pending catalog")
	}
	other := sessionTable(t, a, "demo")
	page := gridFindData(5)
	page.Name, page.PreviewID = "demo", "101"
	req := datasession.Request{Op: "objects", AfterDebug: true, Silent: true}
	reply := datasession.Response{ID: 101, OK: true, Table: page, Widget: scienceWidgetFixture(t, t.TempDir(), "view-debug")}
	reply.PreviousWidgets = []string{scienceWidgetFixture(t, t.TempDir(), "earlier")}
	a.deliverScienceResult(p, client, req, reply, nil, nil)
	if s.tables.recent != other || p.selectedScienceTable(p.docs.group) != other || owner.page == page || s.widgetPreview != nil ||
		len(s.tables.livePreviewIDs()) != 0 || a.chrome.isOpen(catalogIndex[itemScienceViewer]) || s.openTableCount() != 1 {
		t.Fatal("a deferred View result modified the foreground session")
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not return to the original console")
	}
	pending := s.tables.recent
	if pending == nil || !pending.pendingOpen || pending.page != page || !slices.Equal(s.tables.livePreviewIDs(), []string{"101"}) ||
		s.widgetIndex != 1 || !slices.Equal(s.widgetPaths, []string{reply.PreviousWidgets[0], reply.Widget}) || s.openTableCount() != 1 {
		t.Fatal("the parked preview was not retained for Reopen")
	}
	a.openScienceTable(p)
	if pending.pendingOpen || p.selectedScienceTable(p.docs.group) != pending || s.openTableCount() != 2 || owner.page == page {
		t.Fatal("the pinned preview replaced the same-named data frame")
	}
}

func TestDebugRViewGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	page := gridFindData(5)
	page.Name, page.PreviewID = "demo", "102"
	req := datasession.Request{Op: "objects", AfterDebug: true, Silent: true}
	reply := datasession.Response{ID: 102, OK: true, Table: page}
	for _, bad := range []datasession.Request{
		{Op: "objects", Silent: true},
		{Op: "objects", AfterDebug: true},
		{Op: "execute", AfterDebug: true, Silent: true},
		{Op: "objects", AfterDebug: true, Silent: true, AgentCall: "read"},
	} {
		a.receiveDebugViews(p, nil, bad, &reply)
	}
	for _, bad := range []datasession.Response{
		{ID: 102, Table: page}, {ID: 101, OK: true, Table: page}, {ID: 102, OK: true, Interrupted: true, Table: page},
	} {
		a.receiveDebugViews(p, nil, req, &bad)
	}
	if s.tables.recent != nil || s.openTableCount() != 0 {
		t.Fatal("invalid debug reply created an editor")
	}
	var last *scienceTableTab
	for i := range scienceTableLimit {
		last = sessionTable(t, a, strconv.Itoa(i+1))
	}
	a.receiveDebugViews(p, nil, req, &reply)
	pending := s.tables.recent
	if pending == nil || !pending.pendingOpen || pending.page != page || !slices.Equal(s.tables.livePreviewIDs(), []string{"102"}) ||
		p.selectedScienceTable(p.docs.group) != last || s.openTableCount() != scienceTableLimit {
		t.Fatal("View at the editor limit must retain a single unseen preview")
	}
	a.closeScienceTable(p, last)
	a.openScienceTable(p)
	if pending.pendingOpen || p.selectedScienceTable(p.docs.group) != pending || s.openTableCount() != scienceTableLimit {
		t.Fatal("closing a visible table displaced the pending preview")
	}
}
