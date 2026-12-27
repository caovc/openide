package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridRecordPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang i18n.Language
		sas  bool
		size app.Config
	}{
		{"R", i18n.English, false, app.Config{Width: 920, Height: 750}},
		{"SAS", i18n.Chinese, true, app.Config{Width: 300, Height: 480}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pageAt := func(off int) *datasession.Table {
				p := wideScrollPage(off, min(4, 9-off), 0, 4, 9, 4)
				if tc.sas {
					p.RowNames = nil
				}
				return p
			}
			first := pageAt(0)
			query := datasession.Request{Op: "table", Name: first.Name, Limit: 4, ColumnLimit: 4, SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "1"}}}
			f := newAnalysisGrid(first, query, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.startCells(3, 2, true)
			g.showDetail()
			g.detail.search.SetText("#2")
			d, err := app.NewDriver(ui.Configure(f.page, tc.size), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			step := func(label string, offset, row int) {
				t.Helper()
				analysisClick(t, d, label)
				if len(f.sent) != 1 {
					t.Fatalf("sent %d requests", len(f.sent))
				}
				req := f.sent[0]
				f.sent = nil
				if req.Offset != offset || req.CatalogToken == 0 || !req.StableOnly || !req.Silent || !sameGridQuery(query, req) || len(req.ColumnGuards) != 2 {
					t.Fatalf("lost query or target offset %+v", req)
				}
				f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: pageAt(offset)}, nil, f.tab)
				g.acceptArrivedPage(f.tab, tc.lang)
				analysisPaint(t, d)
				if !g.inspecting || g.page.Offset != offset || g.currentRow() != row || g.active != 2 || g.Cell(row, 2) != wideScrollValue(offset+row, 1) ||
					g.detail.search.Text() != "#2" || g.detail.fields.Selected() != 0 || g.detail.originRow != row || g.detail.originColumn != 2 ||
					g.catalog.token != 0 || g.catalog.step != nil || g.request.CatalogToken != 0 || g.request.Silent || g.request.StableOnly || len(f.sent) != 0 {
					t.Fatalf("wrong record after %q: offset %d row %d field %d search %q", label, g.page.Offset, g.currentRow(), g.active, g.detail.search.Text())
				}
			}
			next := i18n.Shared(tc.lang, "desktop.science.grid.record.loadNext")
			prev := i18n.Shared(tc.lang, "desktop.science.grid.record.loadPrevious")
			step(next, 4, 0)
			step(prev, 0, 3)
			step(next, 4, 0)
			for i := 1; i <= 3; i++ {
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.record.next"))
				if g.currentRow() != i || len(f.sent) != 0 {
					t.Fatal("local step issued a request")
				}
			}
			step(next, 8, 0)
			if g.canPageRecord(1) {
				t.Fatal("next record past result end")
			}
			step(prev, 4, 3)
			g.stepRecord(-1)
			g.closeDetail()
			if g.inspecting || g.active != 2 || g.currentRow() != 3 {
				t.Fatal("closing did not return to the new page entry")
			}
		})
	}
}

func TestScienceGridRecordPageGuard(t *testing.T) {
	for _, tc := range []string{"partial", "changed", "snapshot", "closed", "moved", "interrupted", "columns", "short", "remapped", "continuous"} {
		t.Run(tc, func(t *testing.T) {
			old := wideScrollPage(2, 4, 0, 4, 9, 4)
			next := wideScrollPage(0, 4, 0, 4, 9, 4)
			f := newAnalysisGrid(old, datasession.Request{Op: "table", Name: old.Name, Offset: 2, Limit: 4, ColumnLimit: 4, SortColumn: 1}, i18n.English, false)
			g := &f.tab.grid
			g.startCells(0, 2, true)
			g.showDetail()
			g.setContinuous(tc == "continuous")
			req, ok := g.recordPageRequest(-1, &f.app.project.science)
			if tc == "continuous" {
				if ok || g.catalog.token != 0 {
					t.Fatal("manual page requested while prefetching")
				}
				return
			}
			if !ok || req.Offset != 0 {
				t.Fatal("missing previous page")
			}
			r := datasession.Response{OK: true, Table: next}
			switch tc {
			case "snapshot":
				old.DrillToken, next.DrillToken = "snapshot A", "snapshot B"
			case "changed":
				next.Rows[2][2] = nil
			case "closed":
				g.closeDetail()
				g.showDetail()
			case "moved":
				g.stepRecord(1)
				g.stepRecord(-1)
			case "interrupted":
				r.Interrupted = true
			case "columns":
				next.Columns[0].Name = "new_id"
			case "short":
				next.Rows[1] = next.Rows[1][:1]
			case "remapped":
				next.RemappedColumns = []datasession.RemappedColumn{{Column: 1, To: 2, Name: "id"}}
			}
			f.app.receiveScienceFor(f.app.project, req, r, nil, f.tab)
			g.acceptArrivedPage(f.tab, i18n.English)
			if g.catalog.token != 0 || g.catalog.step != nil {
				t.Fatal("pending page retained")
			}
			if tc == "partial" {
				if g.page != next || g.currentRow() != 1 || g.canPageRecord(-1) || !g.stepRecord(-1) || g.canPageRecord(-1) {
					t.Fatal("jump skipped the immediate predecessor or crossed the start")
				}
				return
			}
			if g.page != old || f.tab.page != old {
				t.Fatal("invalid page replaced the original")
			}
			if tc == "closed" || tc == "moved" || tc == "interrupted" {
				if g.stale || g.detail.pageFailed != (tc == "interrupted") || !g.canPageRecord(-1) {
					t.Fatal("cancelled page cannot retry")
				}
			} else if !g.stale {
				t.Fatal("changed data accepted")
			}
		})
	}
}

func TestScienceGridRecordPageRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the row inspector across sorted R pages")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "record_pages <- data.frame(id=1:12, amount=101:112, row.names=paste0('记录-',1:12))"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "record_pages", Limit: 4, ColumnLimit: 2, SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 2, Op: "ge", Value: "104"}}})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 9 {
		t.Fatal("missing filtered R table")
	}
	g := &tab.grid
	g.startCells(3, 2, true)
	g.showDetail()
	g.detail.search.SetText("amount")
	h.frames()
	h.sendNamed(h.shared("desktop.science.grid.record.loadNext"))
	h.settleChain()
	if g.stale || g.page.Offset != 4 || !slices.Equal(g.page.SourceRows, []int{8, 7, 6, 5}) || g.currentRow() != 0 || g.active != 2 ||
		g.rowName(0) != "记录-8" || g.Cell(0, 2) != "108" || g.detail.search.Text() != "amount" {
		t.Fatal("wrong R record on the next page")
	}
	h.sendNamed(h.shared("desktop.science.grid.record.loadPrevious"))
	h.settleChain()
	if g.stale || g.page.Offset != 0 || g.currentRow() != 3 || g.active != 2 || g.rowName(3) != "记录-9" || g.Cell(3, 2) != "109" {
		t.Fatal("wrong R record on the previous page")
	}

	// In a narrow inspector the scroll table is not mounted. The same
	// buttons must extend the R buffer without switching to page mode.
	if err := h.driver.Resize(540, 640); err != nil {
		t.Fatal(err)
	}
	g.setContinuous(true)
	h.redraw()
	if g.viewport <= 0 || g.viewport >= gridDetailSplitWidth || !g.inspecting {
		t.Fatalf("inspector width %v, open %t", g.viewport, g.inspecting)
	}
	h.sendNamed(h.shared("desktop.science.grid.record.loadNext"))
	h.settleChain()
	if g.stale || !g.continuous || g.page.Offset != 0 || !slices.Equal(g.page.SourceRows, []int{12, 11, 10, 9, 8, 7, 6, 5}) || g.currentRow() != 4 ||
		g.active != 2 || g.rowName(4) != "记录-8" || g.Cell(4, 2) != "108" || g.detail.search.Text() != "amount" {
		t.Fatalf("inspector failed to extend the sorted R window at %d: %v", g.currentRow(), g.page.SourceRows)
	}
	page := g.page
	h.sendNamed(h.shared("desktop.science.grid.record.previous"))
	h.settleChain()
	if g.page != page || p.science.busy || g.currentRow() != 3 || g.rowName(3) != "记录-9" || g.Cell(3, 2) != "109" {
		t.Fatal("stepping back reread the source or lost the previous record")
	}
}

func TestScienceGridRecordPageExternal(t *testing.T) {
	f := recordReadFixture(i18n.English, false, false)
	g := &f.tab.grid
	g.page.Total = 9
	*g.page.SourceTotal = 9
	d := f.driver(t)
	selectRecordField(t, d, g, 65)
	req, ok := g.recordReadRequest(f.app.project.science.client)
	if !ok {
		t.Fatal("cannot read original field")
	}
	f.app.receiveScienceFor(f.app.project, req, recordReadReply(g, req, new("previous")), nil, f.tab)
	analysisPaint(t, d)
	if g.detail.read == nil || !g.detail.read.verified {
		t.Fatal("unverified old value")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.loadNext"))
	if len(f.sent) != 1 || f.sent[0].Offset != 8 || f.sent[0].ColumnOffset != 0 || f.sent[0].ColumnLimit != 6 {
		t.Fatal("requested an outside value")
	}
	next := *g.page
	next.Offset, next.Rows, next.RowNames, next.SourceRows = 8, next.Rows[:1], []string{"case-9"}, []int{9}
	f.app.receiveScienceFor(f.app.project, f.sent[0], datasession.Response{OK: true, Table: &next}, nil, f.tab)
	g.acceptArrivedPage(f.tab, i18n.English)
	analysisPaint(t, d)
	if g.page != &next || !g.detail.outside || g.detail.outsideNumber != 65 || g.detail.search.Text() != "#65" || g.detail.read != nil || len(f.sent) != 1 {
		t.Fatal("outside selection lost or old value reused")
	}
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("copied a value from the previous page")
	}
}

func TestScienceGridRecordPageProjected(t *testing.T) {
	for _, missing := range []bool{false, true} {
		f := projectedPinGrid(i18n.Chinese, true)
		f.app.project.science.provider = &integrations.SAS
		g := &f.tab.grid
		g.page.Total = 11
		g.request.Limit = 10
		g.startCells(9, 4, true)
		g.showDetail()
		req, ok := g.recordPageRequest(1, &f.app.project.science)
		if !ok {
			t.Fatal("no projected read")
		}
		g.addColumnPins(&req)
		if len(req.PinColumns) != 2 {
			t.Fatal("projections not forwarded")
		}
		next := *g.page
		next.Offset, next.Rows, next.RowNames = 10, next.Rows[:1], []string{"case-11"}
		next.PinColumns = []datasession.PinValues{g.page.PinColumns[1], g.page.PinColumns[0]}
		next.PinColumns[0].Values = []*string{new("new #32")}
		next.PinColumns[1].Values = []*string{new("new #34")}
		if missing {
			next.PinColumns = next.PinColumns[1:]
		}
		f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: &next}, nil, f.tab)
		g.acceptArrivedPage(f.tab, i18n.Chinese)
		if missing {
			if g.page == &next || !g.detail.pageFailed {
				t.Fatal("accepted a different projected field")
			}
		} else if value, ok := g.currentCell(); !ok || value != "new #32" || g.active != 3 || g.currentRow() != 0 {
			t.Fatalf("wrong projection %q, field %d", value, g.active)
		}
	}
}

func TestScienceGridRecordContinuousBoundary(t *testing.T) {
	for _, tc := range []struct {
		name string
		sas  bool
	}{{"R", false}, {"SAS", true}} {
		t.Run(tc.name, func(t *testing.T) {
			first := wideScrollPage(2, 4, 0, 4, 10, 4)
			query := datasession.Request{Op: "table", Name: first.Name, Offset: 2, Limit: 4, ColumnLimit: 4, SortColumn: 1}
			f := newAnalysisGrid(first, query, i18n.English, false)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.setContinuous(true)
			g.startCells(0, 2, true)
			g.showDetail()
			g.detail.search.SetText("#2")
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 320, Height: 480}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.loadPrevious"))
			if len(f.sent) != 1 {
				t.Fatalf("got %d requests", len(f.sent))
			}
			req := f.sent[0]
			limit := 2
			if tc.sas {
				limit = 4
			}
			if req.Offset != 0 || req.Limit != limit || req.CatalogToken == 0 || req.ScrollRows || !req.StableOnly || !req.Silent {
				t.Fatalf("unexpected prefix request: %+v", req)
			}
			next := wideScrollPage(0, limit, 0, 4, 10, 4)
			f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: next}, nil, f.tab)
			g.acceptArrivedPage(f.tab, g.language)
			analysisPaint(t, d)
			count := 6
			if tc.sas {
				count = 4
			}
			if g.stale || g.Len() != count || g.page.Offset != 0 || g.request.Limit != 4 || !g.inspecting || g.currentRow() != 1 || g.active != 2 ||
				g.Cell(1, 2) != wideScrollValue(1, 1) || g.detail.search.Text() != "#2" || g.catalog.token != 0 || g.catalog.step != nil || g.detail.step != nil || len(f.sent) != 1 {
				t.Fatalf("invalid window: rows %d, current %d, search %q", g.Len(), g.currentRow(), g.detail.search.Text())
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.next"))
			if len(f.sent) != 1 || g.currentRow() != 2 || g.Cell(2, 2) != wideScrollValue(2, 1) {
				t.Fatal("next record should remain local")
			}
			g.closeDetail()
			if g.inspecting || g.currentRow() != 1 || g.active != 2 || g.Cell(1, 2) != wideScrollValue(1, 1) {
				t.Fatal("closing lost the landing cell")
			}
		})
	}
}

func TestScienceGridRecordBufferGuard(t *testing.T) {
	for _, tc := range []string{"unmounted", "wide", "prefetch", "switched", "switchedBack", "closed", "interrupted", "source", "shape", "snapshot", "duplicate", "gap"} {
		t.Run(tc, func(t *testing.T) {
			old := wideScrollPage(0, 4, 0, 4, 10, 4)
			old.SourceRows = []int{10, 9, 8, 7}
			next := wideScrollPage(4, 4, 0, 4, 10, 4)
			next.SourceRows = []int{6, 5, 4, 3}
			f := newAnalysisGrid(old, datasession.Request{Op: "table", Name: old.Name, Limit: 4, ColumnLimit: 4, SortColumn: 1, Descending: true}, i18n.English, false)
			g := &f.tab.grid
			g.setContinuous(true)
			g.viewport = 300
			g.startCells(3, 2, true)
			g.showDetail()
			switch tc {
			case "unmounted":
				g.viewport = 0
			case "wide":
				g.viewport = gridDetailSplitWidth
			case "prefetch":
				g.pendingRows = &gridScrollRead{page: old}
			}
			req, ok := g.recordPageRequest(1, &f.app.project.science)
			if tc == "unmounted" || tc == "wide" || tc == "prefetch" {
				if ok || g.catalog.token != 0 {
					t.Fatal("contended with automatic scrolling")
				}
				return
			}
			if !ok || req.Offset != 4 || req.Limit != 4 || req.CatalogToken == 0 {
				t.Fatal("no adjacent block requested")
			}
			reply := datasession.Response{OK: true, Table: next}
			switch tc {
			case "switched", "switchedBack":
				g.setContinuous(false)
				if tc == "switchedBack" {
					g.setContinuous(true)
				}
			case "closed":
				g.closeDetail()
			case "interrupted":
				reply.Interrupted = true
			case "source":
				next.SourceRows[2] = 0
			case "shape":
				next.SourceRows = next.SourceRows[:3]
			case "snapshot":
				old.DrillToken, next.DrillToken = "a", "b"
			case "duplicate":
				next.SourceRows[0] = 10
			case "gap":
				req.Offset++
				next.Offset++
			}
			f.app.receiveScienceFor(f.app.project, req, reply, nil, f.tab)
			g.acceptArrivedPage(f.tab, g.language)
			if g.page != old || f.tab.page != old || g.catalog.step != nil || g.catalog.token != 0 || g.detail.step != nil {
				t.Fatal("invalid reply inserted records or blocked retries")
			}
			if tc == "closed" || tc == "switched" || tc == "switchedBack" || tc == "interrupted" {
				if g.stale || tc == "interrupted" && (!g.detail.pageFailed || !g.canPageRecord(1)) {
					t.Fatal("cancellation or retry changed table")
				}
			} else if !g.stale {
				t.Fatal("changed source not reported")
			}
		})
	}
}

func TestScienceGridRecordBufferLimit(t *testing.T) {
	page := func(offset, count int) *datasession.Table {
		p := wideScrollPage(offset, count, 0, 2, 3000, 2)
		p.SourceRows = make([]int, count)
		for i := range count {
			p.SourceRows[i] = offset + i + 1
		}
		return p
	}
	first := page(0, 500)
	f := newAnalysisGrid(first, datasession.Request{Op: "table", Name: first.Name, Limit: 500, ColumnLimit: 2}, i18n.English, false)
	g := &f.tab.grid
	g.setContinuous(true)
	g.viewport = 320
	g.startCells(499, 2, true)
	g.showDetail()
	step := func(delta, first, count, absolute int) {
		t.Helper()
		req, ok := g.recordPageRequest(delta, &f.app.project.science)
		if !ok {
			t.Fatal("no record request")
		}
		next := page(req.Offset, req.Limit)
		f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: next}, nil, f.tab)
		g.acceptArrivedPage(f.tab, g.language)
		if g.stale || g.Len() != count || g.page.Offset != first || g.currentRow()+first != absolute || g.active != 2 || !g.inspecting ||
			g.page.SourceRows[g.currentRow()] != absolute+1 || g.Cell(g.currentRow(), 2) != wideScrollValue(absolute, 1) ||
			g.request.Offset != first || g.request.Limit != 500 || g.page != f.tab.page || g.page.SourceRows[0] != first+1 || g.page.SourceRows[count-1] != first+count {
			t.Fatalf("bad record at window %d+%d, selected row %d", g.page.Offset, g.Len(), g.currentRow())
		}
	}
	step(1, 0, 1000, 500)
	g.startCells(999, 2, true)
	step(1, 0, 1500, 1000)
	g.startCells(1499, 2, true)
	step(1, 500, 1500, 1500)
	g.startCells(0, 2, true)
	step(-1, 0, 1500, 499)
}
