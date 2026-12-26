package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func recordReadFixture(lang i18n.Language, dark, sas bool) *analysisGrid {
	tab, cols := gridCatalogFixture(lang)
	page := tab.page
	if sas {
		page.PinVersion = 1
		cols[64].Name, cols[64].Ambiguous = "followup", false
	} else {
		page.SourceRows = []int{8, 7, 6, 5, 4, 3, 2, 1}
		page.RowNames = []string{"case-8", "case-7", "case-6", "case-5", "case-4", "case-3", "case-2", "case-1"}
	}
	req := tab.request
	req.Limit = 8
	req.SortColumn, req.Descending = 1, true
	req.SortKeys = []datasession.SortKey{{Column: 4}}
	req.Filters = []datasession.Filter{{Column: 3, Op: "ge", Value: "3001"}}
	f := newAnalysisGrid(page, req, lang, dark)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.catalog.columns = cols
	g.startCells(7, 2, false)
	g.showDetail()
	return f
}

func selectRecordField(t *testing.T, d *app.Driver, g *scienceGrid, number int) {
	t.Helper()
	g.detail.search.SetText("#" + strconv.Itoa(number))
	analysisPaint(t, d)
	id := g.detail.fields.RowID(0)
	for _, hit := range d.Snapshot().Hits {
		if hit.ID == id && !hit.IsLabel && !hit.Disabled {
			at := center(hit.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			return
		}
	}
	t.Fatalf("missing record field #%d", number)
}

func recordReadReply(g *scienceGrid, req datasession.Request, value *string) datasession.Response {
	page := *g.page
	row := req.Offset - page.Offset
	page.Offset, page.ColumnOffset = req.Offset, req.ColumnOffset
	page.Columns = slices.Clone(g.catalog.columns[req.ColumnOffset : req.ColumnOffset+req.ColumnLimit])
	if len(req.PinColumns) > 0 {
		pin := req.PinColumns[0]
		page.Rows = [][]*string{slices.Clone(g.page.Rows[row])}
		page.PinColumns = []datasession.PinValues{{Column: pin.Column, Field: pin.Field, Values: []*string{value}}}
	} else {
		page.Rows = [][]*string{{value}}
	}
	if len(page.SourceRows) > 0 {
		page.SourceRows = []int{page.SourceRows[row]}
	}
	if len(page.RowNames) > 0 {
		page.RowNames = []string{page.RowNames[row]}
	}
	return datasession.Response{OK: true, Table: &page}
}

func TestScienceGridRecordRead(t *testing.T) {
	for _, sas := range []bool{false, true} {
		name := "R"
		if sas {
			name = "SAS"
		}
		t.Run(name, func(t *testing.T) {
			f := recordReadFixture(i18n.English, false, sas)
			g := &f.tab.grid
			d := f.driver(t)
			copied := queryPreviewClipboard(t)
			origin, req0 := g.page, g.request
			selectRecordField(t, d, g, 65)
			if !g.detail.outside || len(f.sent) != 0 || g.detail.read != nil {
				t.Fatal("selection should leave the off-window value unread")
			}
			if sas {
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			} else {
				analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.recordRead.load"))
			}
			if len(f.sent) != 1 {
				t.Fatalf("got %d record lookups", len(f.sent))
			}
			req := f.sent[0]
			g.addColumnPins(&req)
			if req.Op != "table" || req.CatalogToken == 0 || req.Offset != 7 || req.Limit != 1 || !req.Silent || !req.StableOnly || req.Code != "" ||
				req.Name != origin.Name || len(req.Filters) != 1 || req.SortColumn != 1 || !req.Descending || len(req.SortKeys) != 1 || len(req.ColumnGuards) != 3 ||
				sas && (len(req.PinColumns) != 1 || req.PinColumns[0].Column != 65 || req.ColumnLimit != len(origin.Columns)) ||
				!sas && (len(req.PinColumns) != 0 || req.ColumnOffset != 64 || req.ColumnLimit != 1) {
				t.Fatalf("wrong row, field, identity or accepted ordering: %+v", req)
			}
			value := strings.Repeat("记录🌱", 2200) + "65008"
			f.app.receiveScienceFor(f.app.project, req, recordReadReply(g, req, &value), nil, f.tab)
			analysisPaint(t, d)
			r := g.detail.read
			if r == nil || !r.verified || r.value == nil || *r.value != value || r.end >= len(value) || g.catalog.token != 0 || g.catalog.record != nil ||
				*copied != "" || g.currentRow() != 7 || g.active != 2 || g.page != origin || !sameGridQuery(req0, g.request) || g.Cell(7, 2) != "2008" {
				t.Fatal("lookup changed the accepted grid, copied text, or failed to show its result")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.nextPart"))
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.copyCell"))
			if *copied != value || len(f.sent) != 1 {
				t.Fatal("copy was limited to the visible part or requested data again")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.record.previous"))
			if g.currentRow() != 6 || g.detail.read != nil || !g.detail.outside || len(f.sent) != 1 {
				t.Fatal("another record inherited a result")
			}
			analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.close"))
			if g.currentRow() != 7 || g.active != 2 || g.inspecting || g.page != origin {
				t.Fatal("close lost origin")
			}
		})
	}
}

func TestScienceGridRecordReadIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sas    bool
		change func(*scienceGrid, *datasession.Table)
	}{
		{"source row", false, func(_ *scienceGrid, p *datasession.Table) { p.SourceRows[0]++ }},
		{"row name", false, func(_ *scienceGrid, p *datasession.Table) { p.RowNames[0] = "other" }},
		{"row offset", false, func(_ *scienceGrid, p *datasession.Table) { p.Offset-- }},
		{"field label", false, func(_ *scienceGrid, p *datasession.Table) { p.Columns[0].Label = "other" }},
		{"filter", false, func(_ *scienceGrid, p *datasession.Table) { p.RejectedColumns = []int{1} }},
		{"closed", false, func(g *scienceGrid, _ *datasession.Table) { g.closeDetail() }},
		{"moved", false, func(g *scienceGrid, _ *datasession.Table) { g.stepRecord(-1) }},
		{"edit", false, func(g *scienceGrid, _ *datasession.Table) { g.detail.search.SetText("edited") }},
		{"unverified", true, func(_ *scienceGrid, p *datasession.Table) { p.Rows[0][0] = new("other") }},
		{"pin removed", true, func(_ *scienceGrid, p *datasession.Table) { p.PinColumns = nil }},
		{"pin changed", true, func(_ *scienceGrid, p *datasession.Table) { p.PinColumns[0].Field.Type = "character" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(i18n.English, false, tc.sas)
			g := &f.tab.grid
			page := g.page
			g.detail.outside, g.detail.outsideNumber = true, 65
			req, ok := g.recordReadRequest(f.app.project.science.client)
			if !ok {
				t.Fatal("no read")
			}
			reply := recordReadReply(g, req, new("wrong"))
			tc.change(g, reply.Table)
			f.tab.receiveCatalog(req, reply)
			if g.catalog.token != 0 || g.catalog.record != nil || g.detail.read != nil && (g.detail.read.verified || g.detail.read.value != nil) || g.page != page || f.tab.page != page || g.stale {
				t.Fatal("rejected reply changed the active table or exposed another record")
			}
		})
	}
}

func TestScienceGridRecordReadNoIdentity(t *testing.T) {
	for _, change := range []func(*datasession.Table){
		func(p *datasession.Table) { p.PinVersion = 0 },
		func(p *datasession.Table) { p.Total++ },
		func(p *datasession.Table) { p.Rows[0] = p.Rows[7] },
	} {
		f := recordReadFixture(i18n.English, false, true)
		g := &f.tab.grid
		change(g.page)
		g.detail.outside, g.detail.outsideNumber = true, 65
		if _, ok := g.recordReadRequest(f.app.project.science.client); ok || g.catalog.token != 0 || g.detail.read == nil || g.detail.read.verified {
			t.Fatal("unidentified record was read")
		}
	}
}

func TestScienceGridRecordReadRowNames(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  func(*datasession.Table)
		allowed bool
	}{
		{"complete", func(*datasession.Table) {}, true},
		{"more rows", func(p *datasession.Table) { p.Total++; *p.SourceTotal = p.Total }, false},
		{"nonzero offset", func(p *datasession.Table) { p.Offset++ }, false},
		{"duplicate", func(p *datasession.Table) { p.RowNames[0] = p.RowNames[7] }, false},
		{"blank", func(p *datasession.Table) { p.RowNames[7] = "" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(i18n.English, false, false)
			g := &f.tab.grid
			g.page.SourceRows = nil
			tc.change(g.page)
			g.detail.outside, g.detail.outsideNumber = true, 65
			req, ok := g.recordReadRequest(f.app.project.science.client)
			if ok != tc.allowed || (g.catalog.token != 0) != tc.allowed || (g.catalog.record != nil) != tc.allowed {
				t.Fatalf("read = %v, want %v, pending = %d", ok, tc.allowed, g.catalog.token)
			}
			if ok {
				f.tab.receiveCatalog(req, recordReadReply(g, req, new("65008")))
				if read := g.detail.read; read == nil || !read.verified || read.value == nil || *read.value != "65008" {
					t.Fatal("unique label in a complete result did not identify its record")
				}
			}
		})
	}
}

func TestScienceGridRecordReadRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises off-window records against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "wide_records <- as.data.frame(lapply(1:65, function(i) i * 1000L + 1:8)); names(wide_records)[c(2,65)] <- 'score'; row.names(wide_records) <- sprintf('case-%d',1:8)"})
	h.settleChain()
	initial := datasession.Request{Op: "table", Name: "wide_records", Offset: 1, Limit: 4, ColumnLimit: 5, SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "3003"}}}
	a.sendScience(p, initial)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page.Total != 6 || len(tab.page.Rows) != 4 {
		t.Fatalf("missing R grid: %s", p.science.console)
	}
	g := &tab.grid
	orig, console := g.page, p.science.console
	g.startCells(1, 2, false)
	g.showDetail()
	analysisPaint(t, h.driver)
	enterRecordSearch(t, h.driver, g, "#65")
	h.clickLabeled(i18n.SharedFormat(g.language, "desktop.science.grid.catalog.load", map[string]string{"total": "65"}))
	h.settleChain()
	if len(g.catalog.columns) != 65 || !g.catalog.columns[64].Ambiguous || g.detail.read != nil || g.detail.search.Text() != "#65" {
		t.Fatal("loading the dictionary did not preserve the record search")
	}
	h.clickLabeled(h.shared("desktop.science.grid.record.search"))
	recordSearchKey(t, h.driver, gfx.KeyEnter)
	if !g.detail.outside || g.detail.outsideNumber != 65 || g.detail.read != nil {
		t.Fatal("selecting the off-window field should leave its value unread")
	}
	h.clickLabeled(h.shared("desktop.science.grid.recordRead.load"))
	h.settleChain()
	r := g.detail.read
	if r == nil || !r.verified || r.value == nil || *r.value != "65006" || g.active != 2 || g.currentRow() != 1 || g.rowName(1) != "case-6" ||
		g.Cell(1, 2) != "2006" || g.page != orig || tab.page != orig || !sameGridQuery(g.request, initial) || p.science.console != console || g.catalog.token != 0 {
		t.Fatalf("off-window R value did not preserve filtered, sorted row identity: %+v, %s", r, p.science.console)
	}
}

func TestScienceGridRecordReadSessionGuard(t *testing.T) {
	for _, replaceClient := range []bool{false, true} {
		f := recordReadFixture(i18n.English, false, false)
		p, g := f.app.project, &f.tab.grid
		g.detail.outside, g.detail.outsideNumber = true, 65
		req, ok := g.recordReadRequest(p.science.client)
		if !ok || !g.scrollBlocked() {
			t.Fatal("record read must hold its originating table while pending")
		}
		original := g.detail.read
		other := recordReadFixture(i18n.English, false, false).tab
		if replaceClient {
			p.science.client = new(datasession.Client)
		} else {
			p.science.tables.open[f.tab.member] = other
		}
		f.app.sendGridRecord(p, f.tab, req)
		f.tab.receiveCatalog(req, recordReadReply(g, req, new("wrong")))
		if p.science.busy || g.catalog.token != 0 || g.catalog.record != nil || original.verified || original.value != nil || !original.failed || other.grid.detail.read != nil {
			t.Fatal("queued lookup crossed sessions or remained pending")
		}
	}
}

func TestScienceGridRecordReadRetry(t *testing.T) {
	for _, value := range []*string{nil, new("")} {
		f := recordReadFixture(i18n.Chinese, true, true)
		g := &f.tab.grid
		d := f.driver(t)
		selectRecordField(t, d, g, 65)
		label := i18n.Shared(g.language, "desktop.science.grid.recordRead.load")
		analysisClick(t, d, label)
		if len(f.sent) != 1 {
			t.Fatal("expected one explicit read")
		}
		f.tab.receiveCatalog(f.sent[0], datasession.Response{Interrupted: true})
		analysisPaint(t, d)
		analysisClick(t, d, label)
		if len(f.sent) != 2 || f.sent[0].CatalogToken == f.sent[1].CatalogToken {
			t.Fatal("retry reused the previous read")
		}
		f.tab.receiveCatalog(f.sent[0], recordReadReply(g, f.sent[0], new("stale")))
		if g.catalog.token != f.sent[1].CatalogToken || g.detail.read.verified {
			t.Fatal("late response replaced a retry")
		}
		f.tab.receiveCatalog(f.sent[1], recordReadReply(g, f.sent[1], value))
		analysisPaint(t, d)
		if r := g.detail.read; r == nil || !r.verified || !gridResultCellEqual(r.value, value) || g.catalog.token != 0 {
			t.Fatal("retry lost a missing value or empty string")
		}
	}
}
