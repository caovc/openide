package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceTableGuardedRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises named table refresh with Rscript")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request, target *scienceTableTab) {
		t.Helper()
		a.sendScienceTo(p, req, target)
		h.settleChain()
		if s.busy || s.client == nil {
			t.Fatalf("session unavailable after %s: %s", req.Op, s.console)
		}
	}
	execute := func(code string) {
		t.Helper()
		send(datasession.Request{Op: "execute", Code: code}, nil)
	}
	execute("demo <- data.frame(id=1:4, group=c('keep','skip','keep','keep'), score=c(0,30,10,20))")
	send(datasession.Request{
		Op: "table", Name: "demo", Query: "keep", SortColumn: 1, Descending: true,
		Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "10"}},
	}, nil)
	tab := s.tables.recent
	if tab == nil || tab.grid.page != tab.page || tab.page.Total != 2 {
		t.Fatalf("initial query failed: %s", s.console)
	}
	g := &tab.grid
	g.startCells(0, 3, false)
	execute("demo$score[1] <- 40")
	if !g.stale || g.selected.Len() != 0 {
		t.Fatal("same-size mutation retained a live selection")
	}
	send(g.refreshRequest(), tab)
	if g.stale || g.rejected != "" || tab.page.Total != 3 || !g.request.Descending || len(g.request.Filters) != 1 {
		t.Fatalf("unchanged schema lost its filters or sort: %+v // %s", tab.request, s.console)
	}
	execute("demo <- demo[c(1,3,2)]")
	send(g.refreshRequest(), tab)
	if g.stale || g.rejected != "" || g.request.Query != "keep" || len(g.request.Filters) != 1 ||
		g.request.Filters[0].Column != 2 || g.request.SortColumn != 1 || !g.request.Descending || tab.page.Total != 3 ||
		g.raw(0, 1) == nil || *g.raw(0, 1) != "4" || g.raw(0, 2) == nil || *g.raw(0, 2) != "20" {
		t.Fatalf("incorrect result for remapped table: %+v, notice %q // %s", tab.page, g.rejected, s.console)
	}
	execute("names(demo)[2] <- 'new_score'")
	send(g.refreshRequest(), tab)
	if g.stale || !strings.Contains(g.rejected, "#2 score") || g.request.Query != "keep" ||
		len(g.request.Filters) != 0 || g.request.SortColumn != 0 || tab.page.Total != 3 ||
		g.raw(0, 1) == nil || *g.raw(0, 1) != "1" || g.raw(0, 2) == nil || *g.raw(0, 2) != "40" {
		t.Fatalf("incorrect result for renamed table: %+v, notice %q // %s", tab.page, g.rejected, s.console)
	}
	last := tab.page
	execute("rm(demo)")
	send(g.refreshRequest(), tab)
	if !g.stale || !g.refreshFailed || tab.page != last {
		t.Fatal("removing the source left the old result available as a current table")
	}
}

// Exercise the actual R page encoder, column kind inference and missing filter
// together. A displayed NaN can be either a missing number or literal text.
func TestScienceGridProfileRMissingSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 checks page statistics against R filters")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "sample_na <- data.frame(n=c(NA_real_,NaN,Inf,1), label=c('NaN','',NA_character_,'NA'), stringsAsFactors=FALSE)"})
	h.settleChain()
	check := func(filtered bool, column, rows, missing, valid, excluded int) {
		t.Helper()
		req := datasession.Request{Op: "table", Name: "sample_na"}
		if filtered {
			req.Filters = []datasession.Filter{{Column: column, Op: "missing"}}
		}
		a.sendScience(p, req)
		h.settleChain()
		tab := p.science.tables.recent
		if tab == nil || tab.page == nil || tab.grid.page != tab.page || tab.page.Total != rows || len(tab.page.Columns) != 2 {
			t.Fatalf("unexpected R result for column %d filtered=%v: %s", column, filtered, p.science.console)
		}
		tab.grid.overview.showProfile(&tab.grid, column-1)
		stats := tab.grid.overview.profile
		if stats.rows != rows || stats.valid != valid || stats.missing != missing || stats.excluded != excluded {
			t.Fatalf("column %d filtered=%v disagrees with is.na: %+v", column, filtered, stats.gridColumnProfile)
		}
	}
	check(false, 1, 4, 2, 1, 1)
	check(false, 2, 4, 1, 3, 0)
	check(true, 1, 2, 2, 0, 0)
	check(true, 2, 1, 1, 0, 0)
}
