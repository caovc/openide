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
			req, ok := g.recordPageRequest(-1, f.app.project.science.client)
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
		req, ok := g.recordPageRequest(1, f.app.project.science.client)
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
