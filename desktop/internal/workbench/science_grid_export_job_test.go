package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/app"
)

func TestScienceGridResultJobRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 uses a live R subprocess")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "demo <- data.frame(id=1:220, value=rep('same', 220))"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "demo", Offset: 100, Limit: 10, ColumnLimit: 1})
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil {
		t.Fatalf("missing live table: %s", s.console)
	}
	g := &tab.grid
	page, client := g.page, s.client
	path := filepath.Join(t.TempDir(), "accepted.csv")
	release := make(chan struct{})
	a.exportGridResult(g, ',', false, func(app.SaveFileOptions) (string, error) { <-release; return path, nil })
	if !s.busy || g.export.result == nil || g.export.cancel == nil || a.gridResultTab(g) != nil {
		close(release)
		t.Fatal("job must reserve the active R session")
	}
	g.export.cancel()
	close(release)
	h.settleChain()
	if _, err := os.Stat(path); !os.IsNotExist(err) || s.busy || s.client != client || g.export.result != nil || g.stale {
		t.Fatalf("cancel changed session or destination: %v", err)
	}
	a.exportGridResult(g, ',', false, func(app.SaveFileOptions) (string, error) { return path, nil })
	h.settleChain()
	got := readGridExport(t, path, ',')
	if len(got) != 221 || len(got[0]) != 2 || got[0][0] != "id" || got[1][0] != "1" || got[220][0] != "220" || got[220][1] != "same" {
		t.Fatalf("export did not span both dimensions: %d records", len(got))
	}
	if s.busy || g.export.result != nil || s.client != client || g.page != page || g.stale {
		t.Fatal("export replaced the active viewport or R session")
	}
	tab.markStale()
	if a.gridResultTab(g) != nil {
		t.Fatal("stale tables must not start new result jobs")
	}
}
