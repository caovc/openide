package workbench

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridPausedQuery(t *testing.T) {
	g := &scienceGrid{}
	p := scienceGridMenuPage()
	p.Total, p.SourceTotal = 30, new(120)
	r := datasession.Request{Query: "forest", SortColumn: 3, Descending: true, SortKeys: []datasession.SortKey{{Column: 1}},
		Filters: []datasession.Filter{{Column: 2, Op: "in", Values: []string{"secret"}}, {Column: 3, Op: "present"}}}
	g.accept(p, r, i18n.English)
	g.openColumnQuery(0)
	q := &g.scienceQuery
	q.filters[0].Paused = true
	q.query = ""
	req := q.applied(g.request)
	if len(req.Filters) != 1 || len(req.FilterDraft) != 2 || len(g.request.Filters) != 2 || req.Query != "" || g.request.Query != "forest" || !strings.Contains(g.summary.filters, "3 filters") {
		t.Fatalf("draft affected committed query: %+v / %+v", req, g.summary)
	}
	copy := *p
	g.accept(&copy, req, i18n.English)
	if g.columnFiltered(2) || !g.columnFiltered(3) || g.summary.filters != "1 filter · 1 paused" || g.summary.matches != "30 / 120  (25%)" {
		t.Fatalf("paused filter counted as active: %+v", g.summary)
	}
	off := copy
	off.ColumnOffset, off.Columns = 3, off.Columns[3:]
	g.accept(&off, req, i18n.English)
	if !strings.Contains(g.summary.order, "ht_m ↓") || !strings.Contains(g.summary.order, "id ↑") {
		t.Fatalf("lost offscreen sort information: %s", g.summary.order)
	}
	refresh := g.refreshRequest()
	data, err := json.Marshal(refresh)
	if err != nil || strings.Contains(string(data), "secret") || len(refresh.ColumnGuards) != 3 {
		t.Fatalf("unexpected refresh: %s %v", data, err)
	}
	for _, guard := range refresh.ColumnGuards {
		if guard.Paused != (guard.Column == 2) || guard.Name == "" {
			t.Fatalf("wrong guard: %+v", guard)
		}
	}
	g.openColumnQuery(0)
	q.filters[0].Paused = false
	if problem := q.problem(i18n.English); problem != "" {
		t.Fatal(problem)
	}
	resumed := q.applied(g.request)
	if len(resumed.Filters) != 2 || resumed.FilterDraft != nil || resumed.Filters[0].Values[0] != "secret" {
		t.Fatalf("resume lost operand: %+v", resumed)
	}
	resumed.Filters[0].Values[0] = "changed"
	if g.request.FilterDraft[0].Values[0] != "secret" || !g.request.FilterDraft[0].Paused {
		t.Fatal("editing mutated the previous request")
	}
	if clean := g.withoutFilters(); clean.FilterDraft != nil || len(clean.Filters) != 0 || clean.SortColumn != 3 || clean.ColumnOffset != 3 {
		t.Fatal("clearing filters changed sort or column page")
	}
	if clean := g.withoutSort(); clean.SortColumn != 0 || clean.Descending || len(clean.SortKeys) != 0 || len(clean.FilterDraft) != 2 || clean.ColumnOffset != 3 {
		t.Fatal("clearing order changed conditions")
	}
}

func TestScienceGridCountsAndEmpty(t *testing.T) {
	r := datasession.Request{Filters: []datasession.Filter{{Column: 1, Op: "present"}}}
	var g scienceGrid
	for _, tc := range []struct {
		source         *int
		total          int
		matches, label string
	}{
		{nil, 0, "source size unknown", "desktop.science.grid.noRowsUnknown"},
		{new(0), 0, "0 / 0", "desktop.scienceGrid.empty"},
		{new(120), 0, "0 / 120  (0%)", "desktop.science.grid.noRows"},
		{new(100000), 1, "(<0.1%)", "desktop.science.grid.emptyPage"},
		{new(100000), 99999, "(>99.9%)", "desktop.science.grid.emptyPage"},
	} {
		g.accept(&datasession.Table{Name: "empty", SourceTotal: tc.source, Total: tc.total}, r, i18n.English)
		if !strings.Contains(g.summary.matches, tc.matches) || g.emptyLabel(i18n.English) != i18n.Shared(i18n.English, tc.label) {
			t.Fatalf("count %+v label %q", g.summary, g.emptyLabel(i18n.English))
		}
	}
	g.accept(&datasession.Table{Name: "empty"}, datasession.Request{}, i18n.English)
	if g.summary != (gridQuerySummary{}) || g.emptyLabel(i18n.English) != i18n.Shared(i18n.English, "desktop.scienceGrid.empty") {
		t.Fatal("unfiltered empty source reported as no matches")
	}
	if got := gridShortLabel("北京站", 2); got != "北京…" {
		t.Fatal(got)
	}
}

func TestScienceGridExportSpan(t *testing.T) {
	p := scienceGridMenuPage()
	p.Offset, p.ColumnOffset = 100, 30
	s := gridSelection{page: p, rows: []int{1, 2}, first: 1, end: 3, includeRowNames: true}
	if got := s.rangeLabel(i18n.English); got != "Rows 102–103 · Columns 32–33" {
		t.Fatal(got)
	}
	s.first, s.end = 0, 0
	s.rows = []int{0, 3}
	if got := s.rangeLabel(i18n.English); got != "2 separate rows · Columns 31–35" {
		t.Fatal(got)
	}
}
