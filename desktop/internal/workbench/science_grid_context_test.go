package workbench

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridContextValues(t *testing.T) {
	char := datasession.Column{Type: "character"}
	for _, tc := range []struct {
		column    datasession.Column
		value, op string
	}{
		{char, "NA", "eq"}, {char, "NaN", "eq"}, {char, "", "eq"}, {char, "a,b", "eq"},
		{char, strings.Repeat("界", 512), "eq"}, {char, strings.Repeat("界", 513), ""},
		{char, "line\nbreak", ""}, {datasession.Column{Type: "list", Nested: true}, "NULL", ""},
		{datasession.Column{Type: "numeric"}, "NaN", "missing"},
		{datasession.Column{Type: "ts", Storage: "double"}, "NaN", "missing"},
		{datasession.Column{Type: "numeric"}, "0.333333333333333", "in"},
		{datasession.Column{Type: "logical"}, "FALSE", "eq"},
		{datasession.Column{Type: "factor"}, "NA", "eq"},
		{datasession.Column{Type: "character", Length: 12}, "   ", "missing"},
		{datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, "730", "in"},
		{datasession.Column{Type: "numeric", Length: 8, Format: "DATE9."}, "1962-01-01", "eq"},
	} {
		g := &scienceGrid{}
		g.accept(&datasession.Table{Columns: []datasession.Column{tc.column}, Rows: [][]*string{{&tc.value}, {nil}, {}}}, datasession.Request{}, i18n.English)
		r, issue := g.gridValueRule(0, 1)
		if r.Op != tc.op || (issue != "") != (tc.op == "") || r.Op == "eq" && r.Value != tc.value ||
			r.Op == "in" && !slices.Equal(r.Values, []string{tc.value}) {
			t.Fatalf("cell %q (%+v) produced %+v, issue %q", tc.value, tc.column, r, issue)
		}
		if r, _ := g.gridValueRule(1, 1); !tc.column.Nested && r.Op != "missing" {
			t.Fatal("wire null was not treated as missing")
		}
		if _, issue := g.gridValueRule(2, 1); issue == "" {
			t.Fatal("short row was treated as a missing observation")
		}
	}
}

func TestScienceGridContextOrder(t *testing.T) {
	g := &scienceGrid{}
	page := scienceGridMenuPage()
	page.ColumnOffset, page.TotalColumns, page.Offset, page.Total = 30, 35, 100, 104
	keys := []datasession.SortKey{{Column: 31}, {Column: 32, Descending: true}, {Column: 33}}
	g.accept(page, datasession.Request{Query: "pine", SortColumn: 3, Descending: true, SortKeys: slices.Clone(keys)}, i18n.English)
	if _, ok := g.gridContextOrder(4, false, false); ok {
		t.Fatal("adding a fifth sort would silently discard the last priority")
	}
	order, ok := g.gridContextOrder(2, false, false)
	want := []datasession.SortKey{{Column: 3, Descending: true}, {Column: 31}, {Column: 33}}
	if !ok || order.SortColumn != 32 || order.Descending || !slices.Equal(order.SortKeys, want) ||
		order.Query != "pine" || order.Offset != 0 || order.ColumnOffset != 30 || !slices.Equal(g.request.SortKeys, keys) {
		t.Fatalf("wrong sort priorities or mutated page: %+v", order)
	}
	g.request = order
	order, ok = g.gridContextOrder(2, false, true)
	if !ok || order.SortColumn != 3 || !order.Descending || !slices.Equal(order.SortKeys, want[1:]) {
		t.Fatal("removing the primary sort lost the offscreen key")
	}
	g.request.FilterDraft = make([]datasession.Filter, queryMaxFilters)
	g.request.FilterDraft[0].Paused = true
	if _, issue := g.gridValueRule(0, 1); issue == "" {
		t.Fatal("paused condition must occupy a draft slot")
	}
	g.stale = true
	if _, ok := g.gridContextOrder(2, false, true); ok {
		t.Fatal("accepted a sort against an outdated page")
	}
}

func TestScienceGridContextActions(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	data := scienceGridMenuPage()
	data.ColumnOffset, data.TotalColumns = 10, 15
	long := "café, " + strings.Repeat("杉", 280)
	data.Rows[0][1], data.Rows[2][1] = &long, nil
	active := datasession.Filter{Column: 12, Op: "ne", Value: "Other"}
	paused := datasession.Filter{Column: 2, Op: "in", Values: []string{"NA"}, Paused: true}
	g := &scienceGrid{}
	g.accept(data, datasession.Request{Query: "café", Filters: []datasession.Filter{active}, FilterDraft: []datasession.Filter{paused, active}}, a.language())
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(r datasession.Request) { sent = append(sent, r) })
	}})
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 1280, Height: 640}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	press := func(point gfx.Point, button gfx.PointerButton) {
		t.Helper()
		must(d.ClickButton(point.X, point.Y, button))
		must(d.Pump())
	}
	action := func(id string) {
		t.Helper()
		for _, hit := range d.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == i18n.Shared(g.language, id) {
				press(center(hit.Bounds), gfx.PointerButtonPrimary)
				return
			}
		}
		t.Fatalf("missing action %s", id)
	}
	cell := func(row, column int) gfx.Point {
		t.Helper()
		box, ok := g.state.CellRect(row, column)
		if !ok {
			t.Fatalf("missing cell %d,%d", row, column)
		}
		return center(box)
	}
	must(d.Pump())
	press(cell(1, 1), gfx.PointerButtonPrimary)
	press(cell(0, 2), gfx.PointerButtonSecondary)
	action("desktop.science.grid.context.only")
	if !g.open || len(sent) != 0 || len(g.filters) != 3 || g.filters[0].Column != 12 || g.filters[0].Op != "eq" ||
		g.filters[0].Value != long || !reflect.DeepEqual(g.filters[1:], g.request.FilterDraft) {
		t.Fatalf("draft lost the clicked value or existing rules: %+v", g.filters)
	}
	g.filters[1].Values[0] = "draft"
	action("ui.cancel")
	if g.open || len(sent) != 0 || g.request.FilterDraft[0].Values[0] != "NA" || g.active != 2 || g.currentRow() != 0 {
		t.Fatal("cancel changed the accepted query or selected the wrong cell")
	}
	press(cell(2, 2), gfx.PointerButtonSecondary)
	action("desktop.science.grid.context.present")
	action("desktop.scienceQuery.apply")
	if len(sent) != 1 || sent[0].Query != "café" || len(sent[0].Filters) != 2 || sent[0].Filters[0].Op != "present" ||
		sent[0].Filters[0].Column != 12 || !reflect.DeepEqual(sent[0].Filters[1], active) || len(sent[0].FilterDraft) != 3 || !sent[0].FilterDraft[1].Paused {
		t.Fatalf("wrong request after confirmation: %+v", sent)
	}
	press(center(g.headings[2].rect), gfx.PointerButtonSecondary)
	action("desktop.science.grid.context.sortDesc")
	if len(sent) != 2 || sent[1].SortColumn != 12 || !sent[1].Descending || g.request.SortColumn != 0 {
		t.Fatalf("header menu sorted the wrong column: %+v", sent)
	}
	blank := cell(1, 2)
	last := g.headings[len(g.headings)-1].rect
	blank.X = last.X + last.Width + 10
	if blank.X >= g.body.X+g.body.Width {
		t.Fatal("fixture needs empty space after the last data column")
	}
	press(blank, gfx.PointerButtonSecondary)
	if m := g.cells.menu; m != nil && m.open {
		t.Fatal("right-clicking empty space reused a cell")
	}
	press(cell(2, 0), gfx.PointerButtonSecondary)
	action("desktop.science.grid.context.selectRow")
	if g.active != 0 || g.currentRow() != 2 || g.selected.Len() != 1 {
		t.Fatal("row menu did not select the clicked row")
	}
}

func TestScienceGridContextKeys(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	p, data := h.app.project, scienceGridMenuPage()
	h.app.showScienceTable(p, nil, data, datasession.Request{Op: "table", Name: data.Name})
	h.redraw()
	h.settleChain()
	g := &p.science.tables.recent.grid
	rect, ok := g.state.CellRect(1, 2)
	if !ok {
		t.Fatal("no cell")
	}
	h.click(center(rect))
	key := func(key gfx.Key, mod gfx.Modifiers) {
		t.Helper()
		if err := h.driver.Key(key, mod); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
	}
	for _, tc := range []struct {
		mod   gfx.Modifiers
		label string
	}{
		{ui.Ctrl, "desktop.science.grid.context.copyColumn"},
		{ui.Alt, "desktop.science.grid.context.copyRow"},
		{0, "desktop.science.grid.context.only"},
	} {
		key(gfx.KeyF10, tc.mod|ui.Shift)
		h.pageHit(h.shared(tc.label))
		key(gfx.KeyEscape, 0)
		if h.app.root.Overlay() || g.open || g.active != 2 || g.currentRow() != 1 {
			t.Fatal("Escape did not return to the source cell")
		}
	}
	save, copied := treeCopyText, ""
	t.Cleanup(func() { treeCopyText = save })
	treeCopyText = func(value string) error { copied = value; return nil }
	key(gfx.KeyF10, ui.Shift)
	key(gfx.KeyDown, 0)
	key(gfx.KeyEnter, 0)
	if copied != "Maple" {
		t.Fatalf("expected full cell copy, got %q", copied)
	}
}
