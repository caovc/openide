package workbench

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
)

func TestScienceGridResultDialogSessionLifetime(t *testing.T) {
	for _, tc := range []struct {
		name       string
		park, exit bool
	}{
		{"close and switch", true, false},
		{"parked exit", true, true},
		{"active exit", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			client := datasession.New(p.ctx, &integrations.R, p.root)
			t.Cleanup(client.Close)
			t.Cleanup(func() { a.closeScience(p) })
			s.client, s.rStarted, s.launcher = client, true, rSessionStubLauncher(p, "old")
			value := "23"
			page := &datasession.Table{
				Name: "demo", Total: 1, TotalColumns: 1, QueryVersion: 1,
				Columns: []datasession.Column{{Name: "age", Type: "integer"}},
				Rows:    [][]*string{{&value}},
			}
			if !a.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name}) {
				t.Fatal("could not open the export source")
			}
			h.redraw()
			h.settleChain()
			tab := s.tables.recent
			done := make(chan struct{})
			release := sync.OnceFunc(func() { close(done) })
			defer release()
			a.exportGridResult(&tab.grid, ',', false, func(app.SaveFileOptions) (string, error) {
				select {
				case <-done:
					return "", app.ErrCanceled
				case <-p.ctx.Done():
					return "", context.Canceled
				}
			})
			if !s.busy || tab.grid.export.result == nil {
				t.Fatal("the native dialog did not reserve the export session")
			}
			if tc.park {
				a.closeScienceTable(p, tab)
				if !a.addScienceRSession(p, rSessionStubLauncher(p, "other")) {
					t.Fatal("could not switch after closing the table")
				}
				s.console = "other session"
			}
			if tc.exit {
				client.Close()
				a.rSessionExited(p, client)
			}
			release()
			h.settleChain()
			if tc.park {
				if s.busy || s.client != nil || s.console != "other session" {
					t.Fatal("export mutated the wrong console")
				}
				if !a.switchScienceRSession(p, 0) {
					t.Fatal("could not restore the original session")
				}
			}
			if s.busy || tab.grid.export.result != nil || (s.client == client) == tc.exit {
				t.Fatalf("dialog left console busy=%t, original client present=%t", s.busy, s.client == client)
			}
		})
	}
}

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
