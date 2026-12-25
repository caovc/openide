package workbench

import (
	"os"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridViewSubmissionRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises named and temporary View pages in one R submission")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	execute := func(code string) *scienceTableTab {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
		tab := s.tables.recent
		if s.busy || tab == nil || tab.page == nil || tab.grid.page != tab.page || p.selectedScienceTable(p.docs.group) != tab {
			t.Fatalf("no visible View page after %s: %.400s", code, s.console)
		}
		return tab
	}

	tab := execute("demo <- data.frame(id=1:3); View(demo)")
	g := &tab.grid
	check := func(column, first string, stale bool) {
		t.Helper()
		page := g.page
		if s.tables.recent != tab || tab.page != page || page == nil || page.Name != "demo" || page.PreviewID != "" ||
			page.Stale != stale || g.stale != stale || g.refreshFailed || g.auto.pending != nil ||
			len(page.Columns) != 1 || page.Columns[0].Name != column || g.Len() != 3 ||
			g.raw(0, 1) == nil || *g.raw(0, 1) != first {
			t.Fatalf("want %s=%s, stale=%v in the same named tab, got stale=%v failed=%v page=%+v", column, first, stale, g.stale, g.refreshFailed, page)
		}
	}
	refresh := func() {
		t.Helper()
		if !g.stale || !g.findDisabled() || g.selected.Len() != 0 {
			t.Fatal("a stale View retained live commands or a selection")
		}
		// Other tool windows also expose Refresh. Only click the action in
		// the notice immediately above the selected table.
		for _, hit := range h.driver.Snapshot().Hits {
			at := center(hit.Bounds)
			if hit.IsLabel || hit.Disabled || hit.Label != h.shared("ui.refresh") ||
				at.X < g.body.X || at.X > g.body.Right() || at.Y > g.body.Y || at.Y < g.body.Y-2*logToolbarHeight {
				continue
			}
			h.sendClick(at)
			h.settleChain()
			return
		}
		t.Fatal("stale View has no refresh action")
	}

	check("id", "1", false)
	g.selectPage()
	execute("View(demo); demo$id <- 21:23")
	check("id", "1", true)
	refresh()
	check("id", "21", false)

	// The last View displays a scalar. It must not validate the earlier
	// named table whose source changed in the same submission.
	execute("View(demo); names(demo) <- 'key'; View(1L)")
	check("id", "21", true)
	refresh()
	check("key", "21", false)

	execute("View(demo); rm(demo); stop('after removal')")
	check("key", "21", true)
	last := tab.page
	refresh()
	if !g.refreshFailed || !g.stale || g.page != last || tab.page != last || s.tables.recent != tab {
		t.Fatal("refresh of a removed object replaced or reactivated its snapshot")
	}

	// A real terminal View of the recreated source supersedes the old
	// page, including its failed refresh. An expression owns a snapshot.
	execute("demo <- data.frame(id=7:9); View(demo); demo$id <- 9:11; View(demo)")
	check("id", "9", false)
	preview := execute("View(head(demo, 2)); rm(demo); View(FALSE)")
	id := preview.page.PreviewID
	if preview == tab || id == "" || preview.grid.stale || preview.page.Stale || !g.stale || preview.page.Total != 2 {
		t.Fatal("a temporary View lost its identity or made the named source current")
	}
	req := preview.request
	req.Limit, req.Offset = 1, 1
	a.sendScienceTo(p, req, preview)
	h.settleChain()
	if preview.grid.stale || preview.page.PreviewID != id || preview.page.Offset != 1 || preview.grid.Len() != 1 ||
		preview.grid.raw(0, 1) == nil || *preview.grid.raw(0, 1) != "10" || !g.stale {
		t.Fatal("a paged temporary View followed the removed binding")
	}

	pinned := preview.page
	execute("demo <- data.frame(id=31:33); View(demo)")
	check("id", "31", false)
	h.sendNamed(h.shared("desktop.scienceGrid.actions"))
	h.sendNamed(h.shared("desktop.science.grid.refresh.enable"))
	h.key(gfx.KeyEscape)
	if !g.auto.enabled || g.actionsOpen {
		t.Fatal("could not opt the named table into automatic refresh")
	}
	// A final scalar View must not suppress the read for an earlier
	// named View whose source was then changed in this submission.
	a.sendScience(p, datasession.Request{Op: "execute", Code: "View(demo); demo$id <- 41:43; View(1L)"})
	h.awaitWithin(25*time.Second, "automatic refresh after View and mutation", func() bool {
		return !s.busy && g.auto.pending == nil && !g.stale && g.page == tab.page && !g.auto.last.IsZero()
	})
	check("id", "41", false)
	if preview.page != pinned || preview.grid.stale || preview.grid.page != pinned {
		t.Fatal("refresh of the named source replaced the independent View snapshot")
	}
}
