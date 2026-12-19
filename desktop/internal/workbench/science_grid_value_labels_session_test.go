package workbench

import (
	"os"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

// Exercise the wire reader, real R vectors, sort order, page indexing and
// both directions of the desktop's sliding window. A saved R object may
// retain haven attributes even on a machine without that optional package.
func TestScienceGridValueLabelsRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the labelled grid against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `
    survey <- data.frame(batch=1L, id=1:600, score=rep(c(1,1+2^-52,3,NA),150L), stage=rep(c(1,2,8,NA),150L))
    if (requireNamespace("haven", quietly=TRUE)) {
      survey$score <- haven::labelled(survey$score, c(Yes=1, Close=1+2^-52))
      survey$stage <- haven::labelled_spss(survey$stage, c(Done=2), na_values=1, na_range=c(7,9))
    } else {
      class(survey$score) <- "haven_labelled"
      attr(survey$score,"labels") <- c(Yes=1, Close=1+2^-52)
    }`})
	h.settleChain()
	// The first source column is outside this window. Include the sort key
	// so continuous reads can verify it before requesting any more rows.
	req := datasession.Request{Op: "table", Name: "survey", SortColumn: 2, Descending: true, Offset: 250, Limit: 100, ColumnOffset: 1, ColumnLimit: 3}
	a.sendScience(p, req)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.ColumnOffset != 1 || len(tab.page.ValueLabels) == 0 || len(tab.page.Columns) != 3 {
		t.Fatalf("table metadata missing: %s", p.science.console)
	}
	g := &tab.grid
	g.toggleValueLabels(2)
	spss := g.page.Columns[2].Type == "haven_labelled_spss"
	if spss {
		g.toggleValueLabels(3)
	} else {
		t.Log("optional haven package unavailable, reading preserved labels")
	}
	user := i18n.Shared(g.language, "desktop.science.grid.valueLabels.user")
	score := []string{"1 · Yes", "1.0000000000000002 · Close", "3", g.missing}
	stage := []string{"1 · " + user, "2 · Done", "8 · " + user, g.missing}
	check := func() {
		t.Helper()
		if g.stale || g.scrollError != "" || g.scrollPending() || g.Len() == 0 || len(g.page.SourceRows) != g.Len() {
			t.Fatalf("window not ready: %q %s", g.scrollError, p.science.console)
		}
		for i, source := range g.page.SourceRows {
			n := (source - 1) % 4
			if got := g.Cell(i, 2); got != score[n] {
				t.Fatalf("score at source row %d = %q, want %q", source, got, score[n])
			}
			if spss {
				if got := g.Cell(i, 3); got != stage[n] || (g.raw(i, 3) == nil) != (n != 1) {
					t.Fatalf("stage at source row %d = %q, want %q", source, got, stage[n])
				}
			}
		}
	}
	check()
	g.setContinuous(true)
	settle := func() {
		t.Helper()
		a.invalidator.Invalidate()
		h.settleChain()
		check()
	}
	settle()
	if g.page.Offset >= 250 || g.Len() <= 100 {
		t.Fatal("no earlier page in the window")
	}
	for range 2 {
		g.state.Scroll.ScrollTo(float32(g.Len()) * g.rowHeight())
		settle()
	}
	if g.page.Offset < 250 || g.Len() > 300 {
		t.Fatal("the earlier row block was not evicted")
	}
	g.setContinuous(false)
	if spss {
		req.Offset = 0
		req.Filters = []datasession.Filter{{Column: 4, Op: "missing"}}
		a.sendScienceTo(p, req, tab)
		h.settleChain()
		check()
		if g.page.Total != 450 {
			t.Fatal("a display-only label changed the SPSS missing filter")
		}
	}
}
