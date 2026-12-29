package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/integrations"
)

// Complete one synthetic View reply through the same report ownership checks
// as a real block without a timer or a race against an R process.
func armReportTable(p *project, d *document) datasession.Request {
	req := datasession.Request{Op: "execute", Code: "View(x)", ChunkToken: 1, ChunkDocument: d.id}
	d.rChunks = &scienceRChunks{
		token: req.ChunkToken, path: d.path, generation: p.science.rGeneration, revision: d.view.Revision(),
		documentID: d.id, owner: p.science.client,
		run: &scienceRChunkRun{op: req.Op, generation: p.science.rGeneration, snapshot: d.view.TextSnapshot(),
			span: rChunksAll, chunks: []datasession.RChunk{{Line: 2, EndLine: 4, Code: req.Code}}},
	}
	return req
}

func TestScienceTablePendingSlot(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	var first *scienceTableTab
	for i := range scienceTableLimit {
		tab := sessionTable(t, a, "table"+strconv.Itoa(i))
		if i == 0 {
			first = tab
		}
	}
	_, d := openSyncDocumentText(t, h, p.root, "report.qmd", scienceRAllReport)
	req := armReportTable(p, d)
	_, other := openSyncDocument(t, h, p.root, "notes.txt")
	page := &datasession.Table{Name: "snapshot", PreviewID: "1"}
	if a.showScienceReplyTable(p, nil, page, req) || a.selectedEditorDocument() != other {
		t.Fatal("an inactive report took focus")
	}
	v := &s.tables
	pending := v.recent
	a.openScienceTable(p)
	if v.recent != pending || !pending.pendingOpen || v.open[pending.member] != nil || s.openTableCount() != scienceTableLimit {
		t.Fatal("an attempt at the tab limit lost the deferred result")
	}
	a.selectScienceTable(p, first)
	a.closeScienceTable(p, first)
	if v.recent != pending || !slices.Equal(v.livePreviewIDs(), []string{"1"}) {
		t.Fatal("closing an unrelated table displaced the deferred result")
	}
	a.openScienceTable(p)
	if v.recent != pending || pending.pendingOpen || v.open[pending.member] != pending || s.openTableCount() != scienceTableLimit {
		t.Fatal("a new slot did not accept the deferred View")
	}
	a.closeScienceTable(p, pending)
	if v.recent != pending || pending.pendingOpen || v.open[pending.member] != nil {
		t.Fatal("ordinary last-closed behavior was not restored")
	}
}

func TestScienceTablePendingNamed(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		t.Run(strconv.FormatBool(refresh), func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			x := sessionTable(t, a, "x")
			y := sessionTable(t, a, "y")
			_, d := openSyncDocumentText(t, h, p.root, "report.qmd", scienceRAllReport)
			req := armReportTable(p, d)
			s.tables.markStale()
			a.selectScienceTable(p, y)
			page := gridFindData(25)
			page.Name = "x"
			prior := x.page
			if a.showScienceReplyTable(p, nil, page, req) || x.page != prior || p.selectedScienceTable(p.docs.group) != y || !x.grid.stale {
				t.Fatal("a deferred View(x) changed a grid before Reopen")
			}
			want := page
			if refresh {
				want = gridFindData(34)
				want.Name = "x"
				if !a.showScienceTable(p, x, want, datasession.Request{Op: "table", Name: "x", Refresh: true}) {
					t.Fatal("refresh failed")
				}
			}
			a.openScienceTable(p)
			if x.page != want || x.grid.stale || s.tables.recent != x || p.selectedScienceTable(p.docs.group) != x || len(s.tables.open) != 2 {
				t.Fatal("Reopen duplicated a named page or chose an older result")
			}
		})
	}
}

func TestScienceTablePendingParkedReport(t *testing.T) {
	for _, change := range []string{"intact", "edited", "closed", "expired", "wrong-owner", "interrupted"} {
		t.Run(change, func(t *testing.T) {
			h, s := scienceConsoleHarness(t)
			a, p := h.app, h.app.project
			t.Cleanup(func() { a.closeScience(p) })
			_, d := openSyncDocumentText(t, h, p.root, "report.Rmd", scienceRAllReport)
			client := datasession.New(p.ctx, &integrations.R, p.root)
			s.client = client
			old := sessionTable(t, a, "same")
			a.selectDocument(p, d.id)
			req := armReportTable(p, d)
			// An open grid can leave a running kernel only while it waits for input.
			s.live = &scienceRExecution{input: &scienceRInput{}}
			s.busy = true
			if !a.addScienceRSession(p, "") {
				t.Fatal("could not park the report kernel")
			}
			active := sessionTable(t, a, "same")
			page := &datasession.Table{Name: "same", PreviewID: "2"}
			switch change {
			case "edited":
				if !d.view.ApplyEdit(editorview.Edit{Text: "# changed\n"}, true) {
					t.Fatal("could not edit the report")
				}
			case "closed":
				// Simulate the close after confirming the running report dialog.
				a.removeDocument(p, d)
				if p.docs.find(d.id) != nil {
					t.Fatal("report did not close")
				}
			case "expired":
				d.rChunks.token++
			case "wrong-owner":
				d.rChunks.owner = nil
			}
			a.deliverScienceResult(p, client, req, datasession.Response{OK: true, Table: page, Interrupted: change == "interrupted"}, nil, nil)
			if s.tables.recent != active || p.selectedScienceTable(p.docs.group) != active {
				t.Fatal("a parked reply changed the active grid")
			}
			away := s.parkedByClient(client).away
			if change != "intact" {
				if away.recent != old {
					t.Fatal("a stale report replaced the parked session's table")
				}
				return
			}
			if away.recent == nil || away.recent.page != page || !away.recent.pendingOpen {
				t.Fatal("lost a valid parked response")
			}
			a.closeScienceTable(p, old)
			if !a.switchScienceRSession(p, 0) {
				t.Fatal("could not restore the parked report")
			}
			a.openScienceTable(p)
			if s.tables.recent.page != page || s.tables.recent.pendingOpen || p.selectedScienceTable(p.docs.group) != s.tables.recent {
				t.Fatal("could not revisit a valid parked report")
			}
		})
	}
}
