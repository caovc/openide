package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

const nestedRecordStructure = "list [3]\n  visit = data.frame [120 × 2]\n  visit = data.frame [3 × 2]"

func nestedRecordFixture(lang i18n.Language, dark bool) *analysisGrid {
	f := recordReadFixture(lang, dark, false)
	// The loaded score and the nested score have the same name, but
	// different absolute positions and types.
	col := &f.tab.grid.catalog.columns[64]
	col.Type, col.Nested = "AsIs", true
	return f
}

func nestedRecordRequest(t *testing.T, f *analysisGrid, d *app.Driver) datasession.Request {
	t.Helper()
	g := &f.tab.grid
	selectRecordField(t, d, g, 65)
	if !g.detail.outside || len(f.sent) != 0 || g.detail.read != nil {
		t.Fatal("selection should not fetch a nested cell")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.recordRead.loadSummary"))
	if len(f.sent) != 1 {
		t.Fatal("missing single-cell request")
	}
	req := f.sent[0]
	want := g.request
	want.Limit = 1
	if req.Op != "table" || req.Code != "" || !req.Silent || !req.StableOnly || req.Offset != 7 || req.Limit != 1 ||
		req.ColumnOffset != 64 || req.ColumnLimit != 1 || len(req.PinColumns) != 0 || !sameGridQuery(want, req) {
		t.Fatalf("nested read did not preserve query: %+v", req)
	}
	return req
}

func nestedRecordReply(g *scienceGrid, req datasession.Request) datasession.Response {
	reply := recordReadReply(g, req, new("list [3]"))
	reply.Table.DrillToken = "separate-record"
	reply.Table.CellDetails = []datasession.CellDetail{{Row: 1, Column: 1, Text: nestedRecordStructure, DrillKind: "list"}}
	return reply
}

func TestScienceGridRecordNested(t *testing.T) {
	f := nestedRecordFixture(i18n.English, false)
	d := f.driver(t)
	g := &f.tab.grid
	page, query, copied := g.page, gridQuerySnapshot(g.request), queryPreviewClipboard(t)
	req := nestedRecordRequest(t, f, d)
	f.app.receiveScienceFor(f.app.project, req, nestedRecordReply(g, req), nil, f.tab)
	analysisPaint(t, d)
	r := g.detail.read
	if r == nil || !r.verified || r.value == nil || *r.value != "list [3]" || strings.Join(r.lines, "\n") != nestedRecordStructure {
		t.Fatal("record did not preserve both the summary and structure")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.copyStructure"))
	if *copied != nestedRecordStructure || len(f.sent) != 1 {
		t.Fatal("copy used the active scalar or requested data again")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.drill.open"))
	if len(f.sent) != 2 {
		t.Fatal("nested source was not opened")
	}
	drill := f.sent[1]
	want := []datasession.DrillStep{{Row: 1, Column: 65}}
	if drill.Op != "tableDrill" || drill.DrillToken != "separate-record" || drill.Code != "" || !drill.Silent ||
		!drill.StableOnly || !slices.Equal(drill.DrillPath, want) || page.DrillToken != "" {
		t.Fatalf("wrong parent or source location: %+v", drill)
	}
	data := gridDrillDirectory()
	data.Token, data.Path = drill.DrillToken, drill.DrillPath
	f.app.receiveScienceFor(f.app.project, drill, datasession.Response{OK: true, Drill: data}, nil, f.tab)
	analysisPaint(t, d)
	if g.drill == nil || g.drill.answer == nil || g.drill.answer.Total != 3 {
		t.Fatal("nested directory was not shown")
	}
	analysisClick(t, d, i18n.Shared(g.language, "ui.close"))
	if g.drill != nil || g.detail.read != r || g.currentRow() != 7 || g.active != 2 || g.page != page || !sameGridQuery(query, g.request) {
		t.Fatal("closing a nested view changed the underlying grid")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.drill.open"))
	if len(f.sent) != 3 {
		t.Fatal("missing second drill")
	}
	g.stepRecord(-1)
	f.app.receiveScienceFor(f.app.project, f.sent[2], datasession.Response{OK: true, Drill: data}, nil, f.tab)
	if g.drill != nil && g.drill.answer != nil {
		t.Fatal("an old record's nested reply was accepted")
	}
	analysisPaint(t, d)
	if g.drill != nil || g.detail.read != nil {
		t.Fatal("moving to another record retained a nested value")
	}
}

func TestScienceGridRecordNestedSummary(t *testing.T) {
	f := nestedRecordFixture(i18n.Chinese, true)
	d := f.driver(t)
	g := &f.tab.grid
	copied := queryPreviewClipboard(t)
	req := nestedRecordRequest(t, f, d)
	f.tab.receiveCatalog(req, recordReadReply(g, req, new("list [3]")))
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.preview.copySummary"))
	if *copied != "list [3]" || len(f.sent) != 1 {
		t.Fatal("nested summary was not copied")
	}
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == i18n.Shared(g.language, "desktop.science.grid.drill.open") {
			t.Fatal("inferred a source path from a summary")
		}
	}
}

func TestScienceGridRecordNestedIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*scienceGrid, *datasession.Table)
	}{
		{"token", func(g *scienceGrid, _ *datasession.Table) { g.page.DrillToken = "previous" }},
		{"source", func(_ *scienceGrid, r *datasession.Table) { r.SourceRows[0] = 2 }},
		{"absent source", func(_ *scienceGrid, r *datasession.Table) { r.SourceRows = nil }},
		{"coordinates", func(_ *scienceGrid, r *datasession.Table) { r.CellDetails[0].Column = 65 }},
		{"duplicate", func(_ *scienceGrid, r *datasession.Table) { r.CellDetails = append(r.CellDetails, r.CellDetails[0]) }},
		{"missing with child", func(_ *scienceGrid, r *datasession.Table) { r.Rows[0][0] = nil }},
		{"other field", func(g *scienceGrid, _ *datasession.Table) { g.catalog.columns[64].Nested = false }},
		{"closed", func(g *scienceGrid, _ *datasession.Table) { g.closeDetail() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := nestedRecordFixture(i18n.English, false)
			g := &f.tab.grid
			g.detail.outside, g.detail.outsideNumber = true, 65
			req, ok := g.recordReadRequest(f.app.project.science.client)
			if !ok {
				t.Fatal("no record read")
			}
			read := g.detail.read
			reply := nestedRecordReply(g, req)
			tc.change(g, reply.Table)
			f.tab.receiveCatalog(req, reply)
			if read.verified || read.value != nil || read.structure != "" || read.drillToken != "" || g.catalog.token != 0 {
				t.Fatal("unverified nested value escaped the one-cell reply")
			}
		})
	}
	for _, sas := range []bool{false, true} {
		f := nestedRecordFixture(i18n.English, false)
		g := &f.tab.grid
		if sas {
			f.app.project.science.provider = &integrations.SAS
		} else {
			g.page.SourceRows = nil
		}
		d := f.driver(t)
		selectRecordField(t, d, g, 65)
		if err := d.Key(gfx.KeyEnter, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if len(f.sent) != 0 || g.detail.read != nil {
			t.Fatal("SAS or row names alone enabled an R list lookup")
		}
	}
}

func TestScienceGridRecordNestedRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises a nested field outside the R grid")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `wide_lists <- as.data.frame(lapply(1:64, function(i) i * 1000L + 1:8))
wide_lists$visits <- I(lapply(1:8, function(i) data.frame(source = i, score = i * 100L)))
names(wide_lists)[c(2,65)] <- "score"
row.names(wide_lists) <- sprintf("case-%d",1:8)`})
	h.settleChain()
	initial := datasession.Request{Op: "table", Name: "wide_lists", Offset: 1, Limit: 4, ColumnLimit: 5, SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "3003"}}}
	a.sendScience(p, initial)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 4 {
		t.Fatalf("missing R grid: %s", p.science.console)
	}
	g := &tab.grid
	a.sendScienceTo(p, g.catalogRequest(), tab)
	h.settleChain()
	if len(g.catalog.columns) != 65 || !g.catalog.columns[64].Nested || !g.catalog.columns[64].Ambiguous || g.page.DrillToken != "" {
		t.Fatal("loaded scalar window must not carry a source token for the off-window list")
	}
	orig, console := g.page, p.science.console
	g.startCells(1, 2, false)
	g.showDetail()
	selectRecordField(t, h.driver, g, 65)
	h.clickLabeled(h.shared("desktop.science.grid.recordRead.loadSummary"))
	h.settleChain()
	r := g.detail.read
	if r == nil || !r.verified || r.value == nil || r.drillKind != "data.frame" || r.sourceRow != 6 || r.drillToken == "" {
		t.Fatalf("nested R record was not verified: %+v, %s", r, p.science.console)
	}
	h.clickLabeled(h.shared("desktop.science.grid.drill.open"))
	h.settleChain()
	if g.drill == nil || g.drill.answer == nil || g.drill.answer.Table == nil {
		t.Fatalf("nested R source not opened: %+v", g.drill)
	}
	child := g.drill.answer.Table
	if len(child.Rows) != 1 || len(child.Rows[0]) != 2 || child.Rows[0][0] == nil || child.Rows[0][1] == nil || *child.Rows[0][0] != "6" || *child.Rows[0][1] != "600" ||
		g.currentRow() != 1 || g.active != 2 || g.rowName(1) != "case-6" || g.page != orig || tab.page != orig || g.page.DrillToken != "" || !sameGridQuery(initial, g.request) || p.science.console != console {
		t.Fatal("nested R source did not preserve the original record, ordering and filter")
	}
}

func TestScienceGridRecordNestedNA(t *testing.T) {
	f := nestedRecordFixture(i18n.English, false)
	d := f.driver(t)
	g := &f.tab.grid
	copied := queryPreviewClipboard(t)
	req := nestedRecordRequest(t, f, d)
	reply := recordReadReply(g, req, nil)
	const detail = "integer [1]\n  NA"
	reply.Table.CellDetails = []datasession.CellDetail{{Row: 1, Column: 1, Text: detail}}
	reply.Table.DrillToken = "table-token"
	f.app.receiveScienceFor(f.app.project, req, reply, nil, f.tab)
	analysisPaint(t, d)
	r := g.detail.read
	if r == nil || !r.verified || r.value != nil || r.structure != detail || r.drillToken != "" || r.drillKind != "" {
		t.Fatal("typed NA was rejected or had children")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.copyStructure"))
	if *copied != detail || len(f.sent) != 1 {
		t.Fatal("did not copy the typed NA structure")
	}
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == i18n.Shared(g.language, "desktop.science.grid.drill.open") {
			t.Fatal("offered a child for a missing scalar")
		}
	}
}

func TestScienceGridRecordNestedNARSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises typed NA values in a wide R list")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `typed_list <- as.data.frame(lapply(1:64, function(i) i * 1000L + 1:6))
typed_list$visits <- I(list(NA_integer_, NA_character_, NaN, NULL, "", list(a=7L)))`})
	h.settleChain()
	initial := datasession.Request{Op: "table", Name: "typed_list", Limit: 6, ColumnLimit: 5}
	a.sendScience(p, initial)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 6 {
		t.Fatal("missing R list fixture")
	}
	g := &tab.grid
	parent := g.page
	a.sendScienceTo(p, g.catalogRequest(), tab)
	h.settleChain()
	if len(g.catalog.columns) != 65 || !g.catalog.columns[64].Nested {
		t.Fatal("list column not found")
	}
	g.startCells(0, 2, false)
	g.showDetail()
	selectRecordField(t, h.driver, g, 65)
	for i, want := range []struct {
		summary   *string
		structure string
	}{
		{nil, "integer [1]\n  NA"},
		{nil, "character [1]\n  NA"},
		{new("NaN"), "numeric [1]\n  NaN"},
		{new("NULL"), ""},
		{new(`""`), "character [1]\n  \"\""},
	} {
		if i > 0 {
			h.clickLabeled(h.shared("desktop.science.grid.record.next"))
			h.frames()
		}
		h.clickLabeled(h.shared("desktop.science.grid.recordRead.loadSummary"))
		h.settleChain()
		r := g.detail.read
		if r == nil || !r.verified || !gridResultCellEqual(r.value, want.summary) || r.structure != want.structure ||
			r.sourceRow != i+1 || r.drillKind != "" || r.drillToken != "" || g.page != parent || g.active != 2 || !sameGridQuery(initial, g.request) {
			t.Fatalf("unexpected typed list cell at source row %d: %+v", i+1, r)
		}
	}
}
