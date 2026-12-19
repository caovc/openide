package workbench

import (
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceGridAutoRefreshChoice(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		supported, preview, sas bool
	}{
		{name: "older adapter"},
		{name: "preview", supported: true, preview: true},
		{name: "SAS", supported: true, sas: true},
		{name: "stable R", supported: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := scoreAnalysisGrid(i18n.English, false)
			g := &f.tab.grid
			g.page.Refreshable = tc.supported
			if tc.preview {
				g.page.PreviewID = "pinned"
			}
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			d := f.driver(t)
			label := i18n.Shared(g.language, "desktop.science.grid.refresh.enable")
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
			visible := false
			for _, hit := range d.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == label {
					visible = true
					if hit.Checked || hit.Disabled {
						t.Fatal("automatic refresh must start off")
					}
				}
			}
			if visible != (tc.supported && !tc.preview && !tc.sas) {
				t.Fatalf("wrong capability for %s", tc.name)
			}
			if !visible {
				return
			}
			analysisClick(t, d, label)
			if !g.auto.enabled || len(f.sent) != 0 {
				t.Fatal("opting in queried the session")
			}
			f.tab.markStale()
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.refresh.stop"))
			if g.auto.enabled || len(f.sent) != 0 || !g.stale {
				t.Fatal("pausing changed the stale data")
			}
		})
	}
}

func TestScienceGridAutoRefreshLifecycle(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	a, tab := f.app, f.tab
	p, g := a.project, &tab.grid
	p.trust.codeAllowed.Store(true)
	g.page.Refreshable = true
	arm := func() *gridRefreshRead {
		p.science.tables.markStale()
		a.armGridRefresh(p, p.science.client, p.science.rGeneration)
		return g.auto.pending
	}
	if arm() != nil {
		t.Fatal("the default policy scheduled a read")
	}
	g.auto.set(true)
	before := tab.page
	first := arm()
	if first == nil {
		t.Fatal("execution did not arm a stale table")
	}
	next := arm()
	if next == nil || next == first || a.currentGridRefresh(p, tab, first) {
		t.Fatal("multiple executions were not coalesced")
	}
	request := g.autoRefreshRequest(next.key)
	if request.Name != before.Name || request.Op != "refreshTable" || !request.Silent || !request.StableOnly || !request.Refresh ||
		request.RefreshKey == 0 || request.Offset != 0 || request.ColumnOffset != 0 || request.Code != "" || request.PreviewID != "" ||
		request.ExportWindow || len(request.ColumnGuards) != 2 || !sameGridQuery(g.request, request) {
		t.Fatalf("lost guarded query or carried side effects: %+v", request)
	}
	next.sent = true
	answer := *before
	result := datasession.Response{OK: true, Table: &answer}
	old := request
	old.RefreshKey = first.key
	a.receiveGridRefresh(p, tab, old, result)
	if tab.page != before || g.auto.pending != next {
		t.Fatal("late read consumed a current ticket")
	}
	a.receiveGridRefresh(p, tab, request, result)
	if g.stale || tab.page != &answer || !g.auto.enabled || g.auto.pending != nil ||
		tab.request.Op != "table" || tab.request.Silent || tab.request.StableOnly || tab.request.RefreshKey != 0 ||
		!g.auto.last.Equal(time.Unix(1, 0)) {
		t.Fatal("successful automatic refresh changed subsequent manual reads")
	}
	g.acceptArrivedPage(tab, i18n.English)
	failed := arm()
	failed.sent = true
	request = g.autoRefreshRequest(failed.key)
	a.receiveGridRefresh(p, tab, request, datasession.Response{Error: "gone"})
	if !g.stale || !g.refreshFailed || !g.auto.failed || g.auto.pending != nil || tab.page != &answer || !g.auto.last.Equal(time.Unix(1, 0)) {
		t.Fatal("failed automatic read lost the last valid snapshot or retried")
	}
	arm()
	p.science.tables.cancelGridRefresh()
	if !g.stale || g.auto.pending != nil || g.auto.failed || g.refreshFailed {
		t.Fatal("revoked permission for a waiting read must only clear its ticket")
	}
	arm().sent = true
	p.science.tables.cancelGridRefresh()
	if !g.stale || g.auto.pending != nil || !g.auto.failed || !g.refreshFailed || tab.page != &answer {
		t.Fatal("revoked permission for a sent read did not preserve the stale page")
	}
	late := arm()
	late.sent = true
	request = g.autoRefreshRequest(late.key)
	p.science.rGeneration++
	a.receiveGridRefresh(p, tab, request, result)
	if g.auto.pending != late || !g.stale {
		t.Fatal("a restarted session returned an old result")
	}
	p.science.rGeneration--
	p.trust.revision++
	if a.currentGridRefresh(p, tab, late) {
		t.Fatal("a changed trust decision revived a read")
	}
	a.scheduleGridRefresh(p, tab)
	if g.auto.pending != nil {
		t.Fatal("an obsolete ticket kept the stale banner waiting")
	}
	late = arm()
	p.science.client = new(datasession.Client)
	if a.currentGridRefresh(p, tab, late) {
		t.Fatal("another kernel could refresh an old table")
	}
	late = arm()
	delete(p.science.tables.open, tab.member)
	if a.currentGridRefresh(p, tab, late) {
		t.Fatal("a closed tab could be reopened")
	}
}

func TestScienceGridAutoRefreshPriority(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	page, req := scoreTable(nil, 0, 0, nil)
	page.Refreshable = true
	if !a.showScienceTable(p, nil, page, req) {
		t.Fatal("no table")
	}
	tab := p.science.tables.recent
	if !gridRefreshIdle(p, tab) {
		t.Fatal("visible table was not idle")
	}
	check := func(what string) {
		t.Helper()
		if gridRefreshIdle(p, tab) {
			t.Fatalf("automatic read could preempt %s", what)
		}
	}
	s := &p.science
	s.busy = true
	check("another command")
	s.busy = false
	s.jobs.current = &datasession.ScienceJob{State: "running"}
	check("a background job")
	s.jobs.current = nil
	s.jobs.token = 1
	check("a queued job status")
	s.jobs.token = 0
	p.scienceAgent.pending = &scienceAgentCall{}
	check("an agent command")
	p.scienceAgent.pending = nil
	p.debug.preparing = true
	check("debugger startup")
	p.debug.preparing = false
	tab.grid.export.pending = &gridSelection{}
	check("a native save dialog")
	tab.grid.export.pending = nil
	tab.grid.export.preview.open = true
	check("an export preview")
	tab.grid.export.preview.open = false
	tab.grid.export.result = &gridResultJob{}
	check("an export")
	tab.grid.export.result = nil
	d := &document{rNotebook: &scienceNotebook{run: &notebookExecution{}}}
	original := p.docs.list
	p.docs.list = append(p.docs.list, d)
	check("a notebook waiting for cell figures")
	d.rNotebook = nil
	d.rChunks = &scienceRChunks{run: &scienceRChunkRun{}}
	check("a chunk chain between blocks")
	p.docs.list = original
	if !gridRefreshIdle(p, tab) {
		t.Fatal("deferred read remained blocked")
	}
	other := *page
	other.Name = "other"
	if !a.showScienceTable(p, nil, &other, req) {
		t.Fatal("could not switch away")
	}
	check("a hidden tab")
}
