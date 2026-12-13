package workbench

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestScienceQueryPreservesAcceptedPage(t *testing.T) {
	page := &datasession.Table{
		Name: "records", PreviewID: "view", Offset: 250, ColumnOffset: 30, TotalColumns: 60,
		Columns: []datasession.Column{{Name: "key"}, {Name: "key"}, {Name: "value"}},
	}
	filters := []datasession.Filter{{Column: 2, Op: "present"}, {Column: 31, Op: "gt", Value: "5"}}
	keys := []datasession.SortKey{{Column: 5, Descending: true}, {Column: 32}}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Query: "north", Limit: 250, Filters: filters, SortColumn: 31, SortKeys: keys}, i18n.English)
	if g.columnFiltered(0) || !g.columnFiltered(1) || g.columnFiltered(2) {
		t.Fatal("wrong column filter markers")
	}
	g.openColumnQuery(1)
	q := &g.scienceQuery
	if len(q.filters) != 2 || !slices.Contains(q.columns, 2) || !slices.Contains(q.columns, 5) {
		t.Fatal("opening an existing condition lost offscreen rules or duplicated a filter")
	}
	g.openColumnQuery(2)
	if len(q.filters) != 3 || q.filters[2].Column != 32 || q.columnName(i18n.English, 31) == q.columnName(i18n.English, 32) {
		t.Fatal("the second duplicate name should target absolute column 32")
	}
	q.filters[1].Value = "10"
	q.filters[2].Op, q.filters[2].Value = "missing", "unused"
	q.filters = append(q.filters, datasession.Filter{Column: 31, Op: "le", Value: "20"})
	q.order[0], q.order[1] = q.order[1], q.order[0]
	q.order = append(q.order, datasession.SortKey{Column: q.nextSortColumn()})
	q.limit = 500
	if problem := q.problem(i18n.English); problem != "" {
		t.Fatal(problem)
	}
	next := q.applied(g.request)
	if next.Offset != 0 || next.ColumnOffset != 30 || next.Limit != 500 || next.PreviewID != "view" || next.Query != "north" || next.Refresh {
		t.Fatalf("changed the table or lost the search: %+v", next)
	}
	if next.SortColumn != 5 || !next.Descending || !slices.Equal(next.SortKeys, []datasession.SortKey{{Column: 31}, {Column: 32}, {Column: 33}}) {
		t.Fatalf("wrong priority or direction: %+v", next)
	}
	if len(next.Filters) != 4 || next.Filters[2].Value != "" || next.Filters[3].Column != 31 || q.filters[2].Value != "unused" {
		t.Fatalf("missing or range comparison serialized incorrectly: %+v", next.Filters)
	}
	next.Filters[1].Value = "changed"
	next.SortKeys[0].Column = 15
	if filters[1].Value != "5" || keys[0].Column != 5 || g.request.SortColumn != 31 || g.request.Offset != 250 || q.filters[1].Value != "10" || q.order[1].Column != 31 {
		t.Fatal("request, draft and accepted data share mutable state")
	}
}

func TestScienceQueryValidation(t *testing.T) {
	if !validQueryText(strings.Repeat("中", 512)) || !validQueryText(strings.Repeat("𐐀", 256)) {
		t.Fatal("valid boundary value rejected")
	}
	for _, value := range []string{strings.Repeat("𐐀", 256) + "a", strings.Repeat("中", 513), "\x7f", "x\u0081", "x\t", "\n", "\x00"} {
		if validQueryText(value) {
			t.Fatalf("invalid filter accepted (%d bytes)", len(value))
		}
	}
	q := scienceQuery{source: &datasession.Table{TotalColumns: 8}, order: []datasession.SortKey{{Column: 1}, {Column: 1, Descending: true}}}
	if q.problem(i18n.English) == "" {
		t.Fatal("duplicate sort column accepted")
	}
	q.order = nil
	for range queryMaxFilters {
		q.filters = append(q.filters, datasession.Filter{Column: 1, Op: "present"})
	}
	if q.problem(i18n.English) != "" {
		t.Fatal("multiple AND conditions are valid on the same column")
	}
	q.filters = append(q.filters, q.filters[0])
	if q.problem(i18n.English) == "" {
		t.Fatal("more than eight filters accepted")
	}
}

func TestScienceQueryDialog(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(&datasession.Table{Name: "survey", Columns: []datasession.Column{{Name: "city"}, {Name: "count"}}, TotalColumns: 2},
		datasession.Request{Query: "accepted", SortColumn: 2, Descending: true}, i18n.English)
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(r datasession.Request) { sent = append(sent, r) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 920, Height: 660}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	click := func(key string) {
		t.Helper()
		label := i18n.Shared(a.language(), key)
		hits := driver.Snapshot().Hits
		// For repeated actions choose the last condition or sort key.
		for i := len(hits) - 1; i >= 0; i-- {
			hit := hits[i]
			if hit.IsLabel || hit.Label != label {
				continue
			}
			p := center(hit.Bounds)
			if err := driver.Click(p.X, p.Y); err != nil {
				t.Fatal(err)
			}
			pump()
			return
		}
		t.Fatalf("missing query control %q", label)
	}
	pump()
	click("desktop.scienceQuery.title")
	click("ui.clear")
	click("ui.cancel")
	if g.scienceQuery.open || len(sent) != 0 || g.request.SortColumn != 2 {
		t.Fatal("cancel changed the active query")
	}
	click("desktop.scienceQuery.title")
	click("desktop.scienceQuery.addFilter")
	click("desktop.scienceQuery.value")
	if err := driver.Type("北京"); err != nil {
		t.Fatal(err)
	}
	pump()
	click("desktop.scienceQuery.addSort")
	click("desktop.scienceQuery.moveUp")
	click("desktop.scienceQuery.apply")
	if len(sent) != 1 || sent[0].Query != "accepted" || sent[0].SortColumn != 1 || !slices.Equal(sent[0].SortKeys, []datasession.SortKey{{Column: 2, Descending: true}}) ||
		!reflect.DeepEqual(sent[0].Filters, []datasession.Filter{{Column: 1, Op: "contains", Value: "北京"}}) {
		t.Fatalf("unexpected dialog request: %+v", sent)
	}
	if g.request.SortColumn != 2 || len(g.request.Filters) != 0 {
		t.Fatal("optimistic changes leaked before response")
	}
}

func demoGridMasks() (groupA, missing, idAtMost12 []bool) {
	const n = 120
	groupA = make([]bool, n)
	missing = make([]bool, n)
	idAtMost12 = make([]bool, n)
	for i := 0; i < n; i++ {
		groupA[i] = i%3 == 0
		missing[i] = i%4 == 1
		idAtMost12[i] = i < 12
	}
	return groupA, missing, idAtMost12
}

func TestScienceQueryOrGroupPreview(t *testing.T) {
	groupA, missing, idAtMost12 := demoGridMasks()
	q := scienceQuery{source: &datasession.Table{
		TotalColumns: 3,
		Columns: []datasession.Column{
			{Name: "id", Type: "integer"},
			{Name: "group", Type: "character"},
			{Name: "净 额", Type: "numeric"},
		},
	}, columns: []int{1, 2, 3}}
	q.filters = []datasession.Filter{
		{Column: 2, Op: "eq", Value: "A"},
		{Column: 3, Op: "missing"},
	}
	q.joinWithNext(0)
	if q.groupPreview != nil || q.filters[0].Group == 0 || q.filters[0].Group != q.filters[1].Group || !q.filters[1].Or {
		t.Fatalf("grouping did not parenthesize an OR: %+v", q.filters)
	}
	n, err := datasession.CountFilterMatches(q.filters, [][]bool{groupA, missing})
	if err != nil || n != 60 {
		t.Fatalf("(group = A OR net amount is missing) = %d (%v), want 60", n, err)
	}
	q.filters = append(q.filters, datasession.Filter{Column: 1, Op: "le", Value: "12"})
	if problem := q.problem(i18n.English); problem != "" {
		t.Fatal(problem)
	}
	masks := [][]bool{groupA, missing, idAtMost12}
	n, err = datasession.CountFilterMatches(q.filters, masks)
	if err != nil || n != 6 {
		t.Fatalf("id ≤ 12 on the whole group = %d (%v), want 6", n, err)
	}
	sent := q.applied(datasession.Request{})
	if len(sent.Filters) != 3 || sent.Filters[0].Group == 0 || !sent.Filters[1].Or || sent.Filters[2].Group != 0 || sent.Filters[2].Or {
		t.Fatalf("applied request dropped the group: %+v", sent.Filters)
	}
	current := cloneQueryFilters(q.filters)
	q.stageConnector(1)
	if !reflect.DeepEqual(q.filters, current) {
		t.Fatal("switching and/or changed the draft before confirmation")
	}
	switched := q.previewFilters()
	n, err = datasession.CountFilterMatches(switched, masks)
	if err != nil || n != 1 {
		t.Fatalf("preview of switching the group to and = %d (%v), want 1", n, err)
	}
	if !strings.Contains(q.filterFormula(i18n.English, q.filters), "(") {
		t.Fatalf("grouped formula has no parentheses: %s", q.filterFormula(i18n.English, q.filters))
	}
	q.groupPreview = nil
	q.stageRelease(q.filters[0].Group)
	if !reflect.DeepEqual(q.filters, current) {
		t.Fatal("removing the group changed the draft before confirmation")
	}
	released := q.previewFilters()
	if strings.Contains(q.filterFormula(i18n.English, released), "(") {
		t.Fatalf("removing parentheses still shows a group: %s", q.filterFormula(i18n.English, released))
	}
	n, err = datasession.CountFilterMatches(released, masks)
	if err != nil || n != 42 {
		t.Fatalf("preview without parentheses = %d (%v), want 42", n, err)
	}
	q.confirmGroupPreview()
	n, err = datasession.CountFilterMatches(q.filters, masks)
	if err != nil || n != 42 || q.groupPreview != nil {
		t.Fatalf("confirmed ungroup = %d (%v)", n, err)
	}
	q.filters = current
	q.filters[0].Paused = true
	active := q.applied(datasession.Request{})
	if active.Filters[0].Or || len(active.Filters) != 2 || len(active.FilterDraft) != 3 {
		t.Fatalf("pausing the first member kept an interior OR: %+v draft %+v", active.Filters, active.FilterDraft)
	}
	n, err = datasession.CountFilterMatches(active.Filters, [][]bool{missing, idAtMost12})
	if err != nil || n != 3 {
		t.Fatalf("paused partner = %d (%v), want 3", n, err)
	}
}
