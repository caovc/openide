package workbench

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceTableFailedRefreshKeepsLastPage(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	page := scienceGridMenuPage()
	req := datasession.Request{Op: "table", Name: page.Name}
	if !a.showScienceTable(p, nil, page, req) {
		t.Fatal("could not show original table")
	}
	tab := p.science.tables.recent
	p.science.tables.markStale()
	req.Refresh = true
	partial := &datasession.Table{Name: page.Name}
	a.receiveScienceFor(p, req, datasession.Response{Error: "object not found", Table: partial}, nil, tab)
	h.settleChain()
	if tab.page != page || !tab.grid.stale || !tab.grid.refreshFailed {
		t.Fatal("a failed table reply promoted a partial result")
	}
	req.Refresh = false
	if a.showScienceTable(p, tab, partial, req) || !tab.grid.stale || tab.page != page {
		t.Fatal("a late unguarded page displaced stale data")
	}
}

func TestScienceTableStaleRefresh(t *testing.T) {
	first := scienceGridMenuPage()
	first.Columns[2].Storage = "double"
	first.Columns[1].Nested = true
	req := datasession.Request{
		Op: "table", Name: first.Name, Query: "tree", Limit: 50,
		Filters:    []datasession.Filter{{Column: 3, Op: "ge", Value: "5"}},
		SortColumn: 3, Descending: true, SortKeys: []datasession.SortKey{{Column: 2}},
	}
	tab := &scienceTableTab{member: "trees"}
	tab.receivePage(first, req)
	g := &tab.grid
	g.accept(tab.page, tab.request, i18n.English)
	// The next column page is received in the background. Code executes
	// before switching to the tab and painting it.
	other := &datasession.Table{Name: first.Name, ColumnOffset: 4, TotalColumns: 5, Columns: first.Columns[4:]}
	tab.receivePage(other, req)
	closed := &scienceTableTab{member: "closed", page: first}
	preview := &scienceTableTab{member: "preview"}
	preview.receivePage(&datasession.Table{Name: first.Name, PreviewID: "snap", Stale: true}, req)
	views := scienceTables{open: map[string]*scienceTableTab{"trees": tab, "preview": preview}, recent: closed}
	g.openColumnQuery(1)
	g.startCells(0, 3, false)
	g.export.pending = g.selectedFields()
	write, cancel := context.WithCancel(t.Context())
	defer cancel()
	g.export.cancel = cancel
	views.markStale()
	g.accept(tab.page, tab.request, i18n.English)
	if !g.stale || !closed.grid.stale || preview.grid.stale {
		t.Fatal("a delayed paint, closed tab or preview lost its source identity")
	}
	if write.Err() == nil || g.export.pending != nil || g.selected.Len() != 0 || g.active != 0 || g.open {
		t.Fatal("execution retained a pending export, selection or query draft")
	}
	g.openColumnQuery(1)
	if g.open {
		t.Fatal("stale page offered a query draft")
	}
	refresh := g.refreshRequest()
	want := []datasession.ColumnGuard{
		{Column: 3, Name: "ht_m", Type: "numeric", Storage: "double", Format: "8.1"},
		{Column: 2, Name: "species", Type: "factor", Nested: true},
	}
	if !refresh.Refresh || refresh.ColumnOffset != 0 || !slices.Equal(refresh.ColumnGuards, want) ||
		refresh.Query != req.Query || refresh.SortColumn != 3 || len(refresh.Filters) != 1 {
		t.Fatalf("unprotected cross-page refresh: %+v", refresh)
	}
	views.noteReply(refresh, tab, datasession.Response{Error: "object not found"})
	if !g.stale || !g.refreshFailed || tab.page != other {
		t.Fatal("failed refresh made the previous page current")
	}
	next := *first
	next.Total++
	tab.receivePage(&next, refresh)
	g.accept(tab.page, tab.request, i18n.English)
	if g.stale || g.refreshFailed || g.rejected != "" || len(g.request.ColumnGuards) != 0 ||
		!g.request.Descending || len(g.request.SortKeys) != 1 || len(g.request.Filters) != 1 || g.request.Query != req.Query {
		t.Fatalf("safe refresh lost the original query: %+v", g.request)
	}
	next.Stale = true
	tab.receivePage(&next, req)
	if !g.stale {
		t.Fatal("a View followed by reassignment in the same submission was marked current")
	}
}

func TestScienceTableRejectedRules(t *testing.T) {
	for _, reason := range []string{"moved", "ambiguous", "unknown"} {
		t.Run(reason, func(t *testing.T) {
			page := scienceGridMenuPage()
			ordinal := 3
			if reason == "ambiguous" {
				page.Columns[2].Ambiguous = true
			} else if reason == "unknown" {
				ordinal, page.TotalColumns = 7, 8
			}
			req := datasession.Request{Op: "table", Name: page.Name, Query: "a", SortColumn: 2, Descending: true,
				Filters: []datasession.Filter{{Column: ordinal, Op: "present"}}}
			tab := &scienceTableTab{page: page, request: req}
			g := &tab.grid
			g.accept(page, req, i18n.English)
			tab.markStale()
			refresh := g.refreshRequest()
			next := scienceGridMenuPage()
			next.Columns[1], next.Columns[2] = next.Columns[2], next.Columns[1]
			if reason == "moved" {
				if len(refresh.ColumnGuards) != 2 {
					t.Fatal("missing guards for a named refresh")
				}
				next.RejectedColumns = []int{3, 2}
			} else if len(refresh.ColumnGuards) != 0 || len(refresh.Filters) != 0 || refresh.SortColumn != 0 {
				t.Fatal("partial or ambiguous metadata sent a query without full protection")
			}
			tab.receivePage(next, refresh)
			g.accept(tab.page, tab.request, i18n.English)
			if g.stale || g.request.Query != "a" || len(g.request.Filters) != 0 || g.request.SortColumn != 0 ||
				g.request.Descending || len(g.queryMetadata) != 0 || len(g.request.ColumnGuards) != 0 {
				t.Fatalf("source change left invalid rules active: %+v", g.request)
			}
			want := "#3 ht_m"
			if reason == "unknown" {
				want = "#7"
			}
			if !strings.Contains(g.rejected, want) {
				t.Fatalf("warning omitted original column %q: %q", want, g.rejected)
			}
			if reason != "moved" && strings.Contains(g.rejected, "species") {
				t.Fatal("warning mislabeled a known secondary field as ambiguous")
			}
		})
	}
}

func TestScienceGridStaleToolbar(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	tab := &scienceTableTab{page: scienceGridMenuPage()}
	g := &tab.grid
	g.accept(tab.page, datasession.Request{SortColumn: 3}, a.language())
	tab.markStale()
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 350, Height: 320}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	var clicked bool
	for _, hit := range driver.Snapshot().Hits {
		if hit.IsLabel {
			continue
		}
		switch hit.Label {
		case i18n.Shared(a.language(), "desktop.scienceGrid.actions"), i18n.Shared(a.language(), "desktop.scienceQuery.title"):
			t.Fatal("stale page exposed unguarded commands")
		case i18n.Shared(a.language(), "ui.refresh"):
			point := center(hit.Bounds)
			if err := driver.Click(point.X, point.Y); err != nil {
				t.Fatal(err)
			}
			clicked = true
		}
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if !clicked || len(sent) != 1 || !sent[0].Refresh || len(sent[0].ColumnGuards) != 1 || !g.stale {
		t.Fatalf("refresh must wait for a guarded reply: %+v", sent)
	}
}

func TestScienceTableOldSASBridgeCannotReplacePage(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	original := scienceGridMenuPage()
	req := datasession.Request{Op: "table", Name: original.Name}
	if !a.showScienceTable(p, nil, original, req) {
		t.Fatal("failed to display initial page")
	}
	tab := p.science.tables.recent
	next := scienceGridMenuPage()
	req.Filters = []datasession.Filter{{Column: 1, Op: "present"}}
	a.receiveScienceFor(p, req, datasession.Response{OK: true, Table: next}, nil, tab)
	h.settleChain()
	if tab.page != original || len(tab.request.Filters) > 0 {
		t.Fatal("legacy SAS page was incorrectly shown as filtered")
	}
	next.QueryVersion = 1
	a.receiveScienceFor(p, req, datasession.Response{OK: true, Table: next}, nil, tab)
	h.settleChain()
	if tab.page != next || len(tab.request.Filters) != 1 {
		t.Fatal("a supported bridge could not retry the query")
	}
}
