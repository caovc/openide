package workbench

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceGridAutoRefreshRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises opt-in refresh against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	execute := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
	}
	execute("demo <- data.frame(id=1:4, group=c('keep','skip','keep','keep'), score=c(0,30,10,20))")
	a.sendScience(p, datasession.Request{Op: "table", Name: "demo", Query: "keep", SortColumn: 1, Descending: true,
		Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "10"}}})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || !gridRefreshable(tab.page) || tab.page.Total != 2 {
		t.Fatalf("no refreshable source: %s", s.console)
	}
	g := &tab.grid
	before := tab.page
	execute("demo$score[1] <- 40")
	if !g.stale || g.auto.pending != nil || tab.page != before {
		t.Fatal("default policy refreshed the table")
	}
	a.sendScienceTo(p, g.refreshRequest(), tab)
	h.settleChain()
	if g.stale || tab.page.Total != 3 {
		t.Fatal("manual refresh failed")
	}
	g.auto.set(true)
	execute("callback <- addTaskCallback(function(...) TRUE, name='auto-test')")
	if g.auto.pending != nil || !g.stale || g.refreshFailed || s.busy {
		t.Fatal("an automatic request would itself invoke the callback")
	}
	g.auto.set(false)
	execute("removeTaskCallback('auto-test')")
	g.auto.set(true)
	refresh := func(code string) {
		t.Helper()
		execute(code)
		h.awaitWithin(25*time.Second, "one automatic named-table read", func() bool {
			return !s.busy && g.auto.pending == nil && (!g.stale || g.refreshFailed) && g.page == tab.page
		})
		if s.tables.recent != tab || !g.auto.enabled || !sameGridQuery(tab.request, g.request) {
			t.Fatal("automatic refresh changed the active table or query")
		}
	}
	refresh("demo <- demo[c(1,3,2)]")
	if g.stale || g.rejected != "" || tab.page.Total != 3 || len(g.request.Filters) != 1 || g.request.Filters[0].Column != 2 ||
		g.request.SortColumn != 1 || !g.request.Descending || g.raw(0, 1) == nil || *g.raw(0, 1) != "4" || g.auto.last.IsZero() {
		t.Fatalf("guarded refresh lost sort or filter: %+v // %s", g.request, s.console)
	}
	refresh("names(demo)[2] <- 'new_score'")
	if g.stale || !strings.Contains(g.rejected, "#2 score") || g.request.Query != "keep" || g.request.SortColumn != 0 || len(g.request.Filters) != 0 || tab.page.Total != 3 {
		t.Fatalf("unavailable key did not invalidate the rule group: %+v", g.request)
	}
	hidden := tab.page
	execute("other <- data.frame(id=9); View(other)")
	first, other := g.auto.pending, s.tables.recent
	if other == nil || other == tab || first == nil || first.sent || first.timer != nil {
		t.Fatal("a hidden tab requested a refresh or took focus from View")
	}
	execute("demo$new_score[1] <- 77")
	if next := g.auto.pending; next == nil || next == first || next.sent || next.timer != nil || s.tables.recent != other || tab.page != hidden {
		t.Fatal("a second execution did not replace the hidden tab's queued read")
	}
	if !a.selectScienceTable(p, tab) {
		t.Fatal("could not reactivate the hidden table")
	}
	group := p.docs.group
	h.redraw()
	h.awaitWithin(25*time.Second, "refresh on reactivation", func() bool {
		return !s.busy && g.auto.pending == nil && !g.stale && g.page == tab.page
	})
	if s.tables.recent != tab || p.docs.group != group || g.raw(0, 2) == nil || *g.raw(0, 2) != "77" {
		t.Fatal("reactivation changed focus or returned stale values")
	}
	last, readAt := tab.page, g.auto.last
	refresh("rm(demo)")
	if !g.stale || !g.refreshFailed || tab.page != last || g.auto.last != readAt {
		t.Fatal("failed refresh lost the last accepted page")
	}
	g.auto.set(false)
	execute("demo <- data.frame(id=9)")
	if s.busy || !g.stale || g.auto.pending != nil || tab.page != last {
		t.Fatal("disabling automatic refresh left a queued read")
	}
}
