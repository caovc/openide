package workbench

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridKeepFixture(column datasession.Column, values ...*string) (*scienceGrid, *gridContext) {
	page := &datasession.Table{Name: "data", PreviewID: "view-2", QueryVersion: 1, ColumnOffset: 30, TotalColumns: 32,
		Columns: []datasession.Column{{Name: column.Name, Type: "character"}, column},
		Offset:  50, Total: 50 + len(values)}
	for _, value := range values {
		page.Rows = append(page.Rows, []*string{nil, value})
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{}, i18n.English)
	// Reverse selection and duplicate column names must not affect the
	// order of choices or the absolute column sent to the provider.
	g.startCells(len(values)-1, 2, false)
	g.extendCells(0, 2)
	m := &gridContext{source: page, row: 0, column: 2, open: true}
	g.cells.menu = m
	return g, m
}

func TestScienceGridKeepDraft(t *testing.T) {
	empty, literal, long := "", "NA", strings.Repeat("杉", 300)
	g, m := gridKeepFixture(datasession.Column{Name: "species", Type: "factor"}, &empty, &literal, &empty, &long)
	paused := datasession.Filter{Column: 2, Op: "in", Values: []string{"older"}, Paused: true}
	active := datasession.Filter{Column: 32, Op: "ne", Value: "cedar"}
	g.request.Query = "forest"
	g.request.SortColumn, g.request.Descending = 7, true
	g.request.SortKeys = []datasession.SortKey{{Column: 32}}
	g.request.Filters = []datasession.Filter{active}
	g.request.FilterDraft = []datasession.Filter{paused, active}
	m.keep = g.gridKeepRule(m, false)
	want := []string{"", "NA", long}
	if m.keep.issue != "" || m.keep.missing || !slices.Equal(m.keep.rule.Values, want) {
		t.Fatalf("wrong choices: %+v", m.keep)
	}
	g.openGridKeep(m, false)
	if !g.open || g.source != g.page || len(g.filters) != 3 || g.filters[0].Op != "in" || g.filters[0].Column != 32 ||
		!reflect.DeepEqual(g.filters[1:], g.request.FilterDraft) || g.problem(g.language) != "" {
		t.Fatalf("lost existing conditions or wrong column: %+v", g.scienceQuery)
	}
	g.filters[0].Values[0], g.filters[1].Values[0] = "draft", "changed"
	g.scienceQuery = scienceQuery{} // Cancel.
	if g.request.FilterDraft[0].Values[0] != "older" || m.keep.rule.Values[0] != "" {
		t.Fatal("a draft mutated the accepted request or selection")
	}
	g.openGridKeep(m, true)
	req := g.applied(g.request)
	if req.Offset != 0 || req.ColumnOffset != 30 || req.Name != "data" || req.PreviewID != "view-2" ||
		req.Query != "forest" || req.SortColumn != 7 || !req.Descending || !slices.Equal(req.SortKeys, g.request.SortKeys) ||
		len(req.Filters) != 2 || req.Filters[0].Op != "not_in" || !slices.Equal(req.Filters[0].Values, want) ||
		!reflect.DeepEqual(req.FilterDraft[1:], g.request.FilterDraft) {
		t.Fatalf("wrong prepared request: %+v", req)
	}
	g.filters = g.filters[1:]
	if restored := g.applied(g.request); !reflect.DeepEqual(restored.Filters, g.request.Filters) || !reflect.DeepEqual(restored.FilterDraft, g.request.FilterDraft) {
		t.Fatal("removing the addition lost previous active or paused conditions")
	}
}

func TestScienceGridKeepMissing(t *testing.T) {
	empty, spaces, nan, literal := "", "   ", "NaN", "NA"
	for _, tc := range []struct {
		col   datasession.Column
		sas   bool
		blank *string
	}{
		{datasession.Column{Type: "numeric"}, false, &nan},
		{datasession.Column{Type: "character", Length: 12}, true, &spaces},
		{datasession.Column{Type: "character"}, true, &empty},
		{datasession.Column{Type: "character"}, false, nil},
	} {
		g, m := gridKeepFixture(tc.col, nil, tc.blank)
		m.keep = g.gridKeepRule(m, tc.sas)
		if m.keep.issue != "" || !m.keep.missing || m.keep.rule.Op != "missing" || m.keep.rule.Values != nil {
			t.Fatalf("unexpected missing rule for %+v: %+v", tc, m.keep)
		}
		g.openGridKeep(m, true)
		if !g.open || g.filters[0].Op != "present" {
			t.Fatal("missing-only selection did not offer present")
		}
	}
	shanghai := "上海"
	g, m := gridKeepFixture(datasession.Column{Name: "note", Type: "character"}, nil, &shanghai, &literal)
	outside := datasession.Filter{Column: 31, Op: "eq", Value: "A", Group: 1}
	g.request.Filters = []datasession.Filter{outside}
	g.request.FilterDraft = slices.Clone(g.request.Filters)
	m.keep = g.gridKeepRule(m, false)
	if m.keep.issue != "" || !m.keep.missing || !slices.Equal(m.keep.rule.Values, []string{"上海", "NA"}) {
		t.Fatalf("mixed note selection: %+v", m.keep)
	}
	g.openGridKeep(m, false)
	if !g.open || g.problem(g.language) != "" || len(g.filters) != 3 ||
		g.filters[0].Column != 32 || g.filters[0].Op != "in" || g.filters[0].Group != 2 || g.filters[0].Or ||
		!slices.Equal(g.filters[0].Values, []string{"上海", "NA"}) ||
		g.filters[1].Column != 32 || g.filters[1].Op != "missing" || g.filters[1].Group != 2 || !g.filters[1].Or || g.filters[1].GroupOr ||
		!reflect.DeepEqual(g.filters[2], outside) {
		t.Fatalf("mixed keep draft: %+v", g.filters)
	}
	formula := g.filterFormula(i18n.English, g.filters)
	const wantFormula = `(32  note Is one of "上海", "NA" Or 32  note Is missing) And (31  note Equals "A")`
	if formula != wantFormula {
		t.Fatalf("formula %q", formula)
	}
	// Rows: missing and A, 上海 and A, 上海 without A. The OR keeps the first
	// two; the later AND drops the third. The same leaves without parentheses
	// keep nobody, because a cell cannot be both listed and missing.
	inSet := []bool{false, true, true}
	missing := []bool{true, false, false}
	groupA := []bool{true, true, false}
	if n, err := datasession.CountFilterMatches(g.filters, [][]bool{inSet, missing, groupA}); err != nil || n != 2 {
		t.Fatalf("grouped mix kept %d (%v), want 2", n, err)
	}
	flat := cloneQueryFilters(g.filters)
	flat[0].Group, flat[1].Group, flat[1].Or = 0, 0, false
	if n, err := datasession.CountFilterMatches(flat, [][]bool{inSet, missing, groupA}); err != nil || n != 0 {
		t.Fatalf("unparenthesized mix kept %d (%v), want 0", n, err)
	}
	if !reflect.DeepEqual(g.request.Filters, []datasession.Filter{outside}) {
		t.Fatal("opening the draft changed the accepted filters")
	}
	g.scienceQuery = scienceQuery{}
	g.request.FilterDraft = make([]datasession.Filter, queryMaxFilters-1)
	for i := range g.request.FilterDraft {
		g.request.FilterDraft[i] = datasession.Filter{Column: 31, Op: "present"}
	}
	g.openGridKeep(m, false)
	if g.open {
		t.Fatal("two new conditions would exceed the filter limit")
	}
	g.request.FilterDraft = nil
	g.openGridKeep(m, true)
	if !g.open || len(g.filters) != 2 || g.filters[0].Op != "not_in" || g.filters[0].Group != 0 ||
		!slices.Equal(g.filters[0].Values, []string{"上海", "NA"}) || !reflect.DeepEqual(g.filters[1], outside) {
		t.Fatalf("exclude still adds one not_in: %+v", g.filters)
	}
	g.scienceQuery = scienceQuery{}
	g.request.Filters, g.request.FilterDraft = nil, nil
	g, m = gridKeepFixture(datasession.Column{Type: "character"}, &nan, nil, &literal, &empty, &spaces)
	m.keep = g.gridKeepRule(m, false)
	g.openGridKeep(m, false)
	if !g.open || len(g.filters) != 2 || g.filters[0].Op != "in" || g.filters[0].Group == 0 || !g.filters[1].Or ||
		!slices.Equal(g.filters[0].Values, []string{"NaN", "NA", "", "   "}) || g.filters[1].Op != "missing" {
		t.Fatalf("character mix: %+v", g.filters)
	}
	g.scienceQuery = scienceQuery{}
	g.openGridKeep(m, true)
	if !g.open || g.filters[0].Op != "not_in" || g.filters[0].Group != 0 || !slices.Equal(g.filters[0].Values, []string{"NaN", "NA", "", "   "}) {
		t.Fatalf("lost literals in mixed selection: %+v", g.filters)
	}
}

func TestScienceGridKeepLimits(t *testing.T) {
	values := make([]*string, queryMaxValues+1)
	for i := range values {
		v := strconv.Itoa(i)
		values[i] = &v
	}
	col := datasession.Column{Type: "integer"}
	g, m := gridKeepFixture(col, values...)
	if k := g.gridKeepRule(m, false); k.issue == "" || len(k.rule.Values) != 0 {
		t.Fatal("oversized selection was silently truncated")
	}
	values[queryMaxValues] = values[0]
	g, m = gridKeepFixture(col, values...)
	if k := g.gridKeepRule(m, false); k.issue != "" || len(k.rule.Values) != queryMaxValues {
		t.Fatal("the limit applies to distinct values")
	}
	one, two := "one", "two"
	for _, tc := range []struct {
		name   string
		change func(*scienceGrid)
	}{
		{"outdated", func(g *scienceGrid) { g.stale = true }},
		{"old session", func(g *scienceGrid) { g.page.QueryVersion = 0 }},
		{"different preview", func(g *scienceGrid) { g.request.PreviewID = "other" }},
		{"another offset", func(g *scienceGrid) { g.request.Offset = 0 }},
		{"whole rows", func(g *scienceGrid) { g.cells.anchorColumn = 0 }},
		{"two columns", func(g *scienceGrid) { g.cells.anchorColumn = 1 }},
		{"extra row", func(g *scienceGrid) { g.selected.Add(99) }},
		{"short row", func(g *scienceGrid) { g.page.Rows[1] = nil }},
		{"nested", func(g *scienceGrid) { g.page.Columns[1].Nested = true }},
		{"boolean", func(g *scienceGrid) { g.page.Columns[1].Type = "logical" }},
		{"full draft", func(g *scienceGrid) { g.request.FilterDraft = make([]datasession.Filter, queryMaxFilters) }},
		{"line break", func(g *scienceGrid) { v := "a\nb"; g.page.Rows[1][1] = &v }},
		{"oversize", func(g *scienceGrid) { v := strings.Repeat("🌱", 257); g.page.Rows[1][1] = &v }},
	} {
		g, m := gridKeepFixture(datasession.Column{Type: "character"}, &one, &two)
		tc.change(g)
		m.keep = g.gridKeepRule(m, false)
		g.openGridKeep(m, true)
		if m.keep.issue == "" || g.open {
			t.Errorf("accepted %s", tc.name)
		}
	}
	g, m = gridKeepFixture(col, values[:3]...)
	m.keep = g.gridKeepRule(m, false)
	replacement := *g.page
	g.accept(&replacement, datasession.Request{}, g.language)
	g.openGridKeep(m, false)
	if g.open || g.cells.menu != nil || g.gridKeepRule(m, false).issue == "" {
		t.Fatal("old selection survived a page replacement")
	}
}

func TestScienceGridKeepSAS(t *testing.T) {
	day, serial, bad := "1962-01-01", "730.25", "not a number"
	col := datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}
	g, m := gridKeepFixture(col, &day, &serial, &day)
	m.keep = g.gridKeepRule(m, true)
	g.openGridKeep(m, false)
	if !g.open || g.filters[0].Op != "in" || !slices.Equal(g.filters[0].Values, []string{day, serial}) {
		t.Fatalf("lost SAS temporal choices: %+v", m.keep)
	}
	g, m = gridKeepFixture(col, &day, &bad)
	if g.gridKeepRule(m, true).issue == "" {
		t.Fatal("accepted an invalid SAS number")
	}
}

func TestScienceGridKeepKeys(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, data := h.app.project, scienceGridMenuPage()
	data.QueryVersion = 1
	h.app.showScienceTable(p, nil, data, datasession.Request{Op: "table", Name: data.Name})
	h.redraw()
	h.settleChain()
	g := &p.science.tables.recent.grid
	rect, ok := g.state.CellRect(0, 2)
	if !ok {
		t.Fatal("no first cell")
	}
	h.click(center(rect))
	key := func(key gfx.Key, mods gfx.Modifiers) {
		t.Helper()
		if err := h.driver.Key(key, mods); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
	}
	key(gfx.KeyDown, ui.Shift)
	key(gfx.KeyF10, ui.Shift)
	only := h.shared("desktop.science.grid.keep.only")
	h.pageHit(h.shared("desktop.science.grid.context.only"))
	h.clickNamed(only)
	if !g.open || len(g.filters) != 1 || !slices.Equal(g.filters[0].Values, []string{"Aspen", "Maple"}) || p.science.client != nil {
		t.Fatalf("expected a preview only: %+v", g.filters)
	}
	h.clickNamed(h.shared("ui.cancel"))
	h.settleChain()
	if g.open || len(g.request.Filters) != 0 || g.selected.Len() != 2 || p.science.client != nil {
		t.Fatal("cancel modified the result or selection")
	}
	key(gfx.KeyRight, ui.Shift)
	key(gfx.KeyF10, ui.Shift)
	if !h.pageHit(only).Disabled || !h.shows(h.shared("desktop.science.grid.keep.column")) {
		t.Fatal("cross-column selection must explain why it cannot be used")
	}
	key(gfx.KeyEscape, 0)
}
