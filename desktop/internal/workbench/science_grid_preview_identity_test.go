package workbench

import (
	"os"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridPreviewPageIdentity(t *testing.T) {
	f := gridPreviewFixture(24, 6, i18n.English, false)
	d := f.driver(t)
	g := &f.tab.grid
	previewGridSlice(t, g)
	analysisPaint(t, d)
	old := gridPreviewRows{g, g.slice.view}
	if old.Len() != 24 || old.Cell(0, 1) != "Seattle" {
		t.Fatal("missing original slice")
	}
	// A replacement page with the same name and dimensions is a new source.
	next := gridPreviewFixture(24, 6, i18n.English, false).tab.page
	next.Rows[0][0] = new("Paris")
	f.tab.receivePage(next, f.tab.request)
	g.acceptArrivedPage(f.tab, i18n.English)
	analysisPaint(t, d)
	if g.slice.on || g.slice.view != nil || old.Len() != 0 || old.Cell(0, 1) != "" {
		t.Fatal("old slice survived an accepted page")
	}
	previewGridSlice(t, g)
	analysisPaint(t, d)
	fresh := gridPreviewRows{g, g.slice.view}
	if fresh.Len() != 24 || fresh.Cell(0, 1) != "Paris" || old.Cell(0, 1) != "" {
		t.Fatal("old slice exposed a new page by position")
	}
	g.startCells(0, 1, false)
	g.extendCells(2, 2)
	g.toggleTranspose()
	analysisPaint(t, d)
	swap := gridPreviewRows{g, g.transpose.view}
	if fresh.Len() != 0 || swap.Len() != 2 || swap.Cell(0, 1) != "Paris" {
		t.Fatal("transpose did not replace the slice")
	}
	f.tab.markStale()
	analysisPaint(t, d)
	if !g.stale || g.transpose.on || g.transpose.view != nil || g.transpose.lines != nil || swap.Len() != 0 ||
		swap.Cell(0, 1) != "" || len(f.sent) != 0 {
		t.Fatal("stale tab retained a transposed view")
	}
}

func TestScienceGridPreviewScrollArrival(t *testing.T) {
	tab := newGridScrollTab(0)
	g := &tab.grid
	offset := float32(g.Len()-6)*g.rowHeight() + 7
	g.state.Scroll.Offset = offset
	request := requireGridScroll(t, g, 30)
	// A local slice can open while a previously requested block is in flight.
	g.slice.draft.SetText("27-30 | 3,4")
	if issue := g.applyLoadedSlice(); issue != "" {
		t.Fatal(issue)
	}
	tab.receiveScrollRows(request, datasession.Response{OK: true, Table: gridScrollRows(30, request.Limit)})
	if g.Len() != 60 || g.slice.on || g.slice.rows != nil || g.slice.cols != nil ||
		g.slice.draft.Text() != "27-30 | 3,4" || g.state.Scroll.Offset != offset {
		t.Fatal("appending the page retained the old slice or moved the original viewport")
	}
}

func TestScienceGridPreviewSessionOwners(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	first := sessionTable(t, a, "stations")
	h.redraw()
	previewGridSlice(t, &first.grid)
	h.redraw()
	owner := gridPreviewRows{&first.grid, first.grid.slice.view}
	if owner.Len() != 12 || !a.addScienceRSession(p, "") {
		t.Fatal("could not park a table with an open slice")
	}
	second := sessionTable(t, a, "stations")
	h.redraw()
	second.grid.startCells(0, 1, false)
	second.grid.extendCells(2, 2)
	second.grid.toggleTranspose()
	h.redraw()
	other := gridPreviewRows{&second.grid, second.grid.transpose.view}
	if other.Len() != 2 || owner.Len() != 12 || second.grid.slice.on || first.grid.transpose.on ||
		p.selectedScienceTable(p.docs.group) != second || s.parkedTableOwner(first) == nil {
		t.Fatal("same-named previews crossed sessions")
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not return to the slice")
	}
	h.redraw()
	if current := p.selectedScienceTable(p.docs.group); current != first || first.grid.slice.view != owner.view || other.Len() != 2 {
		t.Fatal("returning to a parked slice discarded the other view")
	}
	a.closeScienceTable(p, second)
	if other.Len() != 0 || second.grid.transpose.on || owner.Len() != 12 {
		t.Fatal("closing a parked transpose disturbed the active slice")
	}
	a.closeScienceTable(p, first)
	if owner.Len() != 0 || first.grid.slice.on || first.grid.slice.view != nil || first.grid.slice.rows != nil {
		t.Fatal("closed tab retained its preview")
	}
}

func TestScienceGridPreviewRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises preview identity against a live R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "visits <- data.frame(id=1:4, note=c('Seattle', NA, '', 'Paris'))"})
	read := datasession.Request{Op: "table", Name: "visits", SortColumn: 1, Descending: true, Limit: 10, ColumnLimit: 2}
	send(read)
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 4 {
		t.Fatal("expected four sorted visits")
	}
	g, page := &tab.grid, tab.page
	// A disjoint selection names positions in the current sorted result.
	// Filling the bar is local; the user can still revise the field order.
	g.slice.open = true
	g.startCells(0, 1, false)
	g.extendCells(0, 2)
	g.selected.Add(2)
	g.selected.Add(3)
	g.syncGridSelection()
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.grid.slice.fill"))
	h.redraw()
	if draft := g.slice.draft.Text(); draft != "1,3-4 | 1-2" || g.slice.on || p.science.busy || g.page != page {
		t.Fatalf("filling %q ran or changed the view", draft)
	}
	h.clickLabeled(h.shared("desktop.science.grid.slice.preview"))
	h.redraw()
	if tsv, err := g.sliceTSV(); err != nil || tsv != "id\tnote\n4\tParis\n2\t\n1\tSeattle" || p.science.busy || g.page != page {
		t.Fatalf("wrong sorted range %q, %v", tsv, err)
	}
	g.slice.draft.SetText("1,3-4 | 2,1")
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.grid.slice.preview"))
	h.redraw()
	if tsv, err := g.sliceTSV(); err != nil || tsv != "note\tid\nParis\t4\n\t2\nSeattle\t1" || p.science.busy || g.page != page {
		t.Fatalf("wrong sorted slice %q, %v", tsv, err)
	}
	g.slice.draft.SetText("1-4 | 2,1")
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.grid.slice.preview"))
	h.redraw()
	s := gridPreviewRows{g, g.slice.view}
	if s.Len() != 4 || s.Cell(0, 1) != "Paris" || s.Cell(0, 2) != "4" || s.Cell(1, 1) != "" || s.Cell(2, 1) != g.missing {
		t.Fatal("the sorted slice changed axis order, missingness or an empty string")
	}
	save, copied := treeCopyText, ""
	t.Cleanup(func() { treeCopyText = save })
	treeCopyText = func(value string) error { copied = value; return nil }
	previewGridClick(t, h.driver, s.view, 0, 1)
	if err := h.driver.Chord(ui.Primary|ui.Shift, "c"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if copied != "Paris" || g.page != page || p.science.busy {
		t.Fatalf("copying the sorted slice returned %q or submitted a query", copied)
	}
	send(datasession.Request{Op: "execute", Code: "visits$note[4] <- 'Tallinn'"})
	if !g.stale || s.Len() != 0 || s.Cell(0, 1) != "" || g.slice.on {
		t.Fatal("execution left the previous slice accessible")
	}
	read.Refresh = true
	send(read)
	h.redraw()
	if g.stale || g.page == page || g.page == nil || g.Len() != 4 || g.raw(0, 2) == nil || *g.raw(0, 2) != "Tallinn" || s.Len() != 0 {
		t.Fatal("refresh exposed the previous version of the named table")
	}
}
