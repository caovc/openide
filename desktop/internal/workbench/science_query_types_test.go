package workbench

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceQueryOperatorsByColumn(t *testing.T) {
	q := scienceQuery{source: &datasession.Table{ColumnOffset: 30, Columns: []datasession.Column{
		{Type: "numeric"}, {Type: "Date"}, {Type: "hms"}, {Type: "POSIXct"}, {Type: "logical"},
		{Type: "character"}, {Type: "factor"}, {Type: "numeric", Format: "DATE9.", Length: 8},
	}}}
	for _, test := range []struct {
		column                         int
		op, value, available, excluded string
	}{
		{31, "eq", "", "between", "contains"},
		{32, "eq", "", "le", "starts"},
		{33, "eq", "", "gt", "ends"},
		{34, "eq", "", "in", "contains"},
		{35, "eq", "TRUE", "ne", "between"},
		{36, "contains", "", "starts", "between"},
		{37, "contains", "", "not_in", "gt"},
		{38, "eq", "", "between", "not_contains"},
	} {
		rule := q.newFilter(test.column)
		ops := q.operators(rule)
		if rule.Op != test.op || rule.Value != test.value || !slices.Contains(ops, test.available) || slices.Contains(ops, test.excluded) ||
			!slices.Contains(ops, "missing") || !slices.Contains(ops, "present") {
			t.Errorf("column %d got default %+v and operators %v", test.column, rule, ops)
		}
	}
	if !slices.Equal(queryOperators, []string{"contains", "eq", "ne", "gt", "ge", "lt", "le", "missing", "present"}) {
		t.Fatal("the standalone SAS task editor cannot represent range or list operands")
	}
}

func TestScienceQueryTypedValues(t *testing.T) {
	q := scienceQuery{source: &datasession.Table{Columns: []datasession.Column{
		{Type: "numeric"}, {Type: "Date"}, {Type: "hms"}, {Type: "POSIXct"}, {Type: "logical"}, {Type: "character"},
		{Type: "numeric", Format: "TIME8.", Length: 8},
	}}}
	for _, test := range []struct {
		column           int
		op, value, upper string
		ok               bool
	}{
		{1, "eq", "", "", false},
		{1, "ge", "  -2e-2 ", "", true},
		{1, "between", ".5", "+3.", true},
		{1, "between", "10", "2", false},
		{1, "between", "2", "10", true},
		{1, "between", "2", "2", true},
		{1, "between", "1", "", false},
		{1, "between", "1", "\n", false},
		{1, "between", "1", "NaN", false},
		{1, "eq", "+Inf", "", false},
		{1, "eq", "1e999", "", false},
		{1, "eq", "1_000", "", false},
		{1, "eq", "0x1p3", "", false},
		{1, "starts", "1", "", false},
		{2, "between", "2024-02-29", "2024-03-01", true},
		{2, "between", "2024-03-01", "2024-02-29", false},
		{2, "eq", "2025-02-29", "", false},
		{2, "ge", "2025-2-01", "", false},
		{3, "between", "00:00:00", "23:59:59", true},
		{3, "eq", "1:05:00", "", false},
		{3, "eq", "24:00:00", "", true},
		{3, "eq", "00:00:00.1", "", true},
		{3, "eq", "00:00:00.1234567890", "", false},
		{3, "eq", "-25:60:00", "", false},
		{3, "eq", "+01:00:60", "", false},
		{3, "eq", strings.Repeat("9", 307) + ":00:00", "", false},
		{3, "between", "24:00:00", "100:00:00", true},
		{3, "between", "2371:10:12.645053864", "2371:10:12.645053863", false},
		{3, "between", "2371:10:12.645053863", "2371:10:12.645053864", true},
		{3, "between", "-2371:10:12.645053863", "-2371:10:12.645053864", false},
		{3, "between", "-2371:10:12.645053864", "-2371:10:12.645053863", true},
		{3, "between", "10000:00:00.999999999", "10000:00:01", true},
		{3, "between", "10000:00:01", "10000:00:00.999999999", false},
		{3, "between", "24:00:00.100000000", "+24:00:00.1", true},
		{3, "between", "+00:00:00", "-00:00:00.000000001", false},
		{3, "between", "-101:00:00", "-24:00:00", true},
		{3, "between", "-00:00:00.1", "-00:00:00.2", false},
		{3, "between", "-00:00:00.000000001", "+00:00:00", true},
		{3, "between", "00:00:00.000000001", "-00:00:00", false},
		{4, "eq", "2025-01-02 03:04:05", "", true},
		{4, "eq", "2025-01-02T03:04:05Z", "", false},
		{5, "ne", "FALSE", "", true},
		{5, "eq", "true", "", false},
		{5, "missing", "", "", true},
		{6, "eq", "", "", true},
		{6, "ne", "", "", true},
		{6, "starts", "北京", "", true},
		{6, "ends", "Z", "", true},
		{6, "not_contains", "", "", false},
		{6, "not_contains", "A", "", true},
		{6, "between", "a", "b", false},
		{7, "between", "00:00:00", "23:59:59", true},
		{7, "eq", "24:00:00", "", false},
		{7, "eq", "-01:00:00", "", false},
		{7, "eq", "00:00:00.1", "", false},
	} {
		rule := datasession.Filter{Column: test.column, Op: test.op, Value: test.value, Upper: test.upper}
		q.filters = []datasession.Filter{{Column: 1, Op: "missing"}, rule}
		problem := q.problem(i18n.English)
		if (problem == "") != test.ok || problem != "" && !strings.Contains(problem, "2") {
			t.Errorf("condition %+v valid=%t, got %q", rule, test.ok, problem)
		}
	}
}

func TestScienceQueryOffscreenColumnMetadata(t *testing.T) {
	g := &scienceGrid{}
	left := &datasession.Table{Name: "events", TotalColumns: 90, Columns: []datasession.Column{
		{Name: "day", Type: "Date"}, {Name: "ok", Type: "logical"}, {Name: "elapsed", Type: "hms"},
		{Name: "id", Type: "numeric"}, {Name: "other", Type: "character"},
	}}
	req := datasession.Request{Filters: []datasession.Filter{
		{Column: 1, Op: "between", Value: "2024-01-01", Upper: "2024-01-05"},
		{Column: 2, Op: "eq", Value: "TRUE"},
	}, SortColumn: 3, SortKeys: []datasession.SortKey{{Column: 4}}}
	g.accept(left, req, i18n.English)
	for _, offset := range []int{30, 60} {
		g.accept(&datasession.Table{Name: left.Name, TotalColumns: 90, ColumnOffset: offset, Columns: []datasession.Column{{Name: "other", Type: "character"}}}, req, i18n.English)
	}
	g.openColumnQuery(0)
	q := &g.scienceQuery
	if len(g.queryMetadata) != 4 || q.columnName(i18n.English, 1) != "1  day" || q.columnName(i18n.English, 4) != "4  id" ||
		q.kind(3) != gridTime || q.kind(4) != gridNumber || q.kind(61) != gridTextual || q.problem(i18n.English) != "" {
		t.Fatalf("lost filtered or sorted column metadata on a second page change, got %+v", g.queryMetadata)
	}
	if slices.Contains(q.operators(q.filters[1]), "between") || q.newFilter(2).Value != "TRUE" {
		t.Fatal("offscreen logical condition offered ordered comparisons")
	}
	for _, upper := range []string{"2024-02-30", "2023-12-31"} {
		q.filters[0].Upper = upper
		if q.problem(i18n.English) == "" {
			t.Errorf("accepted offscreen date range ending %q", upper)
		}
	}
	q.filters = []datasession.Filter{{Column: 3, Op: "between", Value: "-50:00:00.1", Upper: "100:00:00"}}
	if problem := q.problem(i18n.English); problem != "" {
		t.Fatal(problem)
	}
	delete(q.metadata, 1)
	g.openColumnQuery(0)
	if q.kind(1) != gridDate || q.filters[0].Upper != "2024-01-05" {
		t.Fatal("a discarded draft changed accepted conditions")
	}
	// Fresh metadata wins over the previous page, and removed rules lose their slots.
	req = datasession.Request{Filters: []datasession.Filter{{Column: 1, Op: "contains", Value: "new"}}}
	g.accept(&datasession.Table{Name: left.Name, TotalColumns: 90, Columns: []datasession.Column{{Name: "event", Type: "character"}}}, req, i18n.English)
	if len(g.queryMetadata) != 1 || g.queryMetadata[1].Name != "event" {
		t.Fatalf("stale columns retained %+v", g.queryMetadata)
	}
	g.accept(&datasession.Table{Name: left.Name, PreviewID: "new", TotalColumns: 90, ColumnOffset: 30}, req, i18n.English)
	if len(g.queryMetadata) != 0 {
		t.Fatal("a different preview inherited another table's metadata")
	}
}

func TestScienceQuerySavedOperands(t *testing.T) {
	g := &scienceGrid{}
	original := []datasession.Filter{
		{Column: 1, Op: "in", Values: []string{"", "London"}},
		{Column: 2, Op: "between", Value: "2", Upper: "10"},
		{Column: 31, Op: "contains", Value: "."},
	}
	g.accept(&datasession.Table{Name: "sample", ColumnOffset: 30, TotalColumns: 31, Columns: []datasession.Column{{Type: "numeric"}}},
		datasession.Request{Filters: original}, i18n.English)
	g.openColumnQuery(0)
	q := &g.scienceQuery
	if problem := q.problem(i18n.English); problem != "" || !slices.Contains(q.operators(q.filters[2]), "contains") ||
		slices.Contains(q.operators(q.newFilter(31)), "contains") {
		t.Fatalf("legacy and offscreen operators were lost or offered on a new numeric rule, problem %q", problem)
	}
	q.filters[0].Values[1] = "Paris"
	if original[0].Values[1] != "London" {
		t.Fatal("editing a draft mutated the accepted values")
	}
	g.openColumnQuery(0)
	if !reflect.DeepEqual(q.filters, original) {
		t.Fatal("reopening a draft retained discarded changes")
	}
	q.filters[0].Op, q.filters[0].Value, q.filters[0].Upper = "not_in", "stale", "stale"
	q.filters[1].Values = []string{"stale"}
	q.filters[2] = datasession.Filter{Column: 31, Op: "missing", Values: []string{"stale"}, Value: "stale", Upper: "stale"}
	next := q.applied(g.request)
	want := []datasession.Filter{
		{Column: 1, Op: "not_in", Values: []string{"", "London"}},
		{Column: 2, Op: "between", Value: "2", Upper: "10"},
		{Column: 31, Op: "missing"},
	}
	if !reflect.DeepEqual(next.Filters, want) {
		t.Fatalf("unexpected operands %+v", next.Filters)
	}
	next.Filters[0].Values[0] = "changed"
	if original[0].Values[0] != "" || q.filters[0].Values[0] != "" || q.filters[1].Values[0] != "stale" {
		t.Fatal("sending a request changed the draft or accepted values")
	}
}

func TestScienceQueryMembershipValidation(t *testing.T) {
	q := scienceQuery{source: &datasession.Table{Columns: []datasession.Column{{Type: "numeric"}}}}
	values := []string{"", "Inf"}
	for i := len(values); i <= queryMaxValues; i++ {
		values = append(values, strconv.Itoa(i))
	}
	for _, op := range []string{"in", "not_in"} {
		rule := datasession.Filter{Column: 1, Op: op, Values: values[:queryMaxValues]}
		if problem := q.filterProblem(i18n.English, rule); problem != "" {
			t.Fatalf("valid display values rejected, %s", problem)
		}
		for _, bad := range [][]string{nil, values, {"same", "same"}, {"\n"}, {strings.Repeat("𐐀", 257)}} {
			rule.Values = bad
			if q.filterProblem(i18n.English, rule) == "" {
				t.Errorf("accepted invalid list of %d values", len(bad))
			}
		}
	}
}

func TestScienceQueryNarrowRangeAndBoolean(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(&datasession.Table{Name: "samples", TotalColumns: 2, Columns: []datasession.Column{
		{Name: "height", Type: "numeric"}, {Name: "flag", Type: "logical"},
	}}, datasession.Request{}, i18n.English)
	g.openColumnQuery(1)
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(r datasession.Request) { sent = append(sent, r) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 500, Height: 620}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) gfx.Hit {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; !hit.IsLabel && hit.Label == label {
				return hit
			}
		}
		t.Fatalf("missing query control %q", label)
		return gfx.Hit{}
	}
	click := func(label string) {
		t.Helper()
		point := center(find(label).Bounds)
		must(driver.Click(point.X, point.Y))
		must(driver.Pump())
	}
	shared := func(key string) string { return i18n.Shared(a.language(), key) }
	must(driver.Pump())
	click(shared("desktop.scienceQuery.operator"))
	click(shared("desktop.scienceQuery.between"))
	lower, upper := shared("desktop.scienceQuery.lower"), shared("desktop.scienceQuery.upper")
	apply := shared("desktop.scienceQuery.apply")
	if find(lower).Bounds.Y >= find(upper).Bounds.Y || !find(apply).Disabled {
		t.Fatal("the narrow dialog needs separate bounds and must block an incomplete condition")
	}
	click(lower)
	must(driver.Type("1"))
	must(driver.Key(gfx.KeyEnter, 0))
	must(driver.Pump())
	if !g.open || len(sent) != 0 || !find(apply).Disabled {
		t.Fatal("Enter submitted a range without an upper bound")
	}
	click(upper)
	must(driver.Type("20"))
	must(driver.Pump())
	if find(apply).Disabled || g.filters[0].Value != "1" || g.filters[0].Upper != "20" {
		t.Fatalf("separate bounds not captured, %+v", g.filters)
	}
	click(shared("desktop.scienceQuery.column"))
	click(g.columnName(i18n.English, 2))
	value := shared("desktop.scienceQuery.value")
	if hit := find(value); hit.Role != gfx.RoleCombobox || hit.Value != "TRUE" || g.filters[0].Upper != "" {
		t.Fatalf("switch to a logical column kept the old operands, %+v", g.filters)
	}
	click(value)
	click("FALSE")
	click(apply)
	if len(sent) != 1 || !reflect.DeepEqual(sent[0].Filters, []datasession.Filter{{Column: 2, Op: "eq", Value: "FALSE"}}) {
		t.Fatalf("wrong logical request %+v", sent)
	}
}

func TestScienceQueryResizeKeepsConditionAndSortDraft(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := queryValuesFlow(lang, lang == i18n.Chinese)
		q := &f.tab.grid.scienceQuery
		q.query, q.filters = "", q.filters[:1]
		d := f.driver(t)
		label := func(key string) string { return i18n.Shared(lang, "desktop.scienceQuery."+key) }
		resize := func(width int) {
			t.Helper()
			if err := d.Resize(width, 620); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		resize(320)
		analysisClick(t, d, label("addSort"))
		analysisClick(t, d, label("direction"))
		analysisClick(t, d, label("descending"))
		for _, width := range []int{320, 920, 340} {
			resize(width)
			var fields []gfx.Rect
			for _, hit := range d.Snapshot().Hits {
				if !hit.IsLabel && hit.Label == label("column") {
					fields = append(fields, hit.Bounds)
				}
			}
			if len(fields) != 2 {
				t.Fatalf("%d points: missing filter or sort field, %v", width, fields)
			}
			for i, key := range []string{"operator", "direction"} {
				field, action := fields[i], gridScrollHit(t, d, label(key)).Bounds
				if field.Width < 120 || action.Width < 110 || action.Right() > float32(width) ||
					(width < 400 && field.Bottom() > action.Y) || (width > 800 && field.Right() > action.X) {
					t.Fatalf("%d points: field %+v overlaps or crowds %s %+v", width, field, key, action)
				}
			}
			if len(f.sent) != 0 || len(q.order) != 1 || !q.order[0].Descending || len(q.filters) != 1 ||
				!slices.Equal(q.filters[0].Values, []string{"A"}) {
				t.Fatalf("%d points: resize changed the draft", width)
			}
		}
		analysisClick(t, d, label("apply"))
		if len(f.sent) != 1 || f.sent[0].SortColumn != 1 || !f.sent[0].Descending ||
			len(f.sent[0].Filters) != 1 || !slices.Equal(f.sent[0].Filters[0].Values, []string{"A"}) {
			t.Fatalf("compact apply lost filter or order: %+v", f.sent)
		}
	}
}
