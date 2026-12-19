package workbench

import (
	"slices"
	"strconv"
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

func queryValuesFixture(filters []datasession.Filter) (*App, *scienceTableTab) {
	p := &project{}
	a := &App{project: p, systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	tab := &scienceTableTab{
		member: scienceTableMember + "1",
		page: &datasession.Table{Name: "survey", PreviewID: "preview", TotalColumns: 32, ColumnOffset: 30, Offset: 500,
			Columns: []datasession.Column{{Name: "city", Type: "character"}, {Name: "city", Type: "character"}}},
		request: datasession.Request{Query: "accepted", Filters: filters, SortColumn: 2},
	}
	p.science.tables.open = map[string]*scienceTableTab{tab.member: tab}
	p.docs.group = "group"
	p.terms.bench.Groups = []core.EditorGroup{{ID: p.docs.group, Selected: tab.member, Members: []string{tab.member}}}
	tab.grid.accept(tab.page, tab.request, i18n.English)
	tab.grid.openColumnQuery(1)
	return a, tab
}

func TestScienceQueryValuesLookup(t *testing.T) {
	a, tab := queryValuesFixture([]datasession.Filter{
		{Column: 31, Op: "not_in", Values: []string{"A"}},
		{Column: 31, Op: "present"},
		{Column: 2, Op: "in", Values: []string{"original"}},
	})
	g := &tab.grid
	g.filters[2].Values[0] = "draft"
	g.openQueryValues(0)
	v := g.values
	v.search = " a "
	request, ok := g.queryValuesRequest()
	if !ok || request.Op != "columnValues" || request.ValueColumn != 31 || request.Name != tab.page.Name ||
		request.PreviewID != tab.page.PreviewID || request.Query != "accepted" || request.ValueSearch != v.search ||
		!request.Silent || request.ValueToken == 0 || request.Offset != 0 || request.ColumnOffset != 0 || request.SortColumn != 0 ||
		len(request.Filters) != 1 || request.Filters[0].Column != 2 || !slices.Equal(request.Filters[0].Values, []string{"original"}) {
		t.Fatalf("lookup used draft conditions, the current page or this column's predicates: %+v", request)
	}
	request.Filters[0].Values[0] = "mutated"
	if tab.request.Filters[2].Values[0] != "original" {
		t.Fatal("lookup retained a mutable part of the accepted request")
	}
	g.loadQueryValues(func(datasession.Request) { t.Fatal("issued a duplicate lookup") })
	v.search = "b"
	next, ok := g.queryValuesRequest()
	if !ok || next.ValueToken == request.ValueToken {
		t.Fatal("second lookup reused the pending token")
	}
	a.receiveScienceFor(a.project, request, datasession.Response{OK: true, Values: []string{"late"}}, nil, tab)
	if v.token != next.ValueToken || len(v.matches) != 0 {
		t.Fatal("stale reply updated a newer search")
	}
	full := strings.Repeat("图", 512)
	a.receiveScienceFor(a.project, next, datasession.Response{
		OK: true, Values: []string{"", "B", "B", " ", full, full + "x", "bad\nvalue"},
		Table: &datasession.Table{Name: "wrong"}, Output: "unexpected output",
	}, nil, tab)
	if v.token != 0 || !v.more || !slices.Equal(v.matches, []string{"", "B", " ", full}) || tab.page != g.page || a.project.science.console != "" {
		t.Fatal("lookup failed to preserve full strings, omit invalid entries or isolate the table")
	}
	v.selectShown()
	v.toggle("B")
	v.toggle("A")
	g.useQueryValues(v)
	if g.values != nil || g.filters[0].Op != "not_in" || !slices.Equal(g.filters[0].Values, []string{"", " ", full}) ||
		!slices.Equal(g.request.Filters[0].Values, []string{"A"}) {
		t.Fatal("confirmation should edit only the draft and keep the empty string distinct from a missing value")
	}
}

func TestScienceQueryValuesLimit(t *testing.T) {
	v := &scienceQueryValues{selected: []string{"prior"}}
	for i := range queryMaxValues {
		v.matches = append(v.matches, strconv.Itoa(i))
	}
	v.selectShown()
	v.toggle("99")
	if len(v.selected) != queryMaxValues || v.selected[0] != "prior" || slices.Contains(v.selected, "99") {
		t.Fatal("selecting shown values discarded a previous search or exceeded the cap")
	}
	v.toggle("prior")
	v.toggle("99")
	if !slices.Equal(v.selected, v.matches) {
		t.Fatal("removing a selection should free a slot")
	}
}

func TestScienceQueryValuesLateReply(t *testing.T) {
	a, tab := queryValuesFixture([]datasession.Filter{{Column: 31, Op: "in", Values: []string{"original"}}})
	g, p := &tab.grid, a.project
	g.openQueryValues(0)
	first, _ := g.queryValuesRequest()
	g.values = nil
	g.openQueryValues(0)
	current, _ := g.queryValuesRequest()
	reply := datasession.Response{OK: true, Values: []string{"late"}}
	a.receiveScienceFor(p, first, reply, nil, tab)
	if g.values.token != current.ValueToken || len(g.values.matches) != 0 {
		t.Fatal("a prior picker with the same search and column populated its successor")
	}
	a.receiveScienceFor(p, current, datasession.Response{Error: "unavailable"}, nil, tab)
	if !g.values.failed || p.science.console != "" || p.science.log != "" {
		t.Fatal("lookup errors should stay in the picker")
	}
	current, _ = g.queryValuesRequest()
	p.terms.bench.Groups[0].Selected = "other"
	a.receiveScienceFor(p, current, reply, nil, tab)
	if g.values != nil || !slices.Equal(g.filters[0].Values, []string{"original"}) {
		t.Fatal("leaving a table retained a stale picker or changed its filter")
	}
	p.terms.bench.Groups[0].Selected = tab.member
	g.openQueryValues(0)
	current, _ = g.queryValuesRequest()
	delete(p.science.tables.open, tab.member)
	a.receiveScienceFor(p, current, reply, nil, tab)
	if len(g.values.matches) != 0 || p.scienceTableOpen() {
		t.Fatal("lookup reached a closed table")
	}
}

func TestScienceQueryValuesDialog(t *testing.T) {
	a, tab := queryValuesFixture(nil)
	a.theme, a.colors = darkLook()
	g := &tab.grid
	g.filters[0].Op = "in"
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) {
			sent = append(sent, req)
			if req.Op == "columnValues" {
				reply := datasession.Response{OK: true, Values: []string{"", "London"}, MoreValues: true}
				if req.ValueSearch != "" {
					reply.Values, reply.MoreValues = []string{"北京"}, false
				}
				a.receiveScienceFor(a.project, req, reply, nil, tab)
			}
		})
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 520, Height: 536}), nil)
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
	click := func(label string) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; !hit.IsLabel && hit.Label == label && !hit.Disabled {
				point := center(hit.Bounds)
				must(driver.Click(point.X, point.Y))
				must(driver.Pump())
				return
			}
		}
		t.Fatalf("missing picker control %q", label)
	}
	must(driver.Pump())
	click(i18n.Shared(a.language(), "desktop.scienceQuery.pickValues"))
	must(driver.Pump())
	if len(sent) != 1 || sent[0].ValueColumn != 31 || g.values == nil || !g.values.more {
		t.Fatalf("opening the picker must load the column once: %+v", sent)
	}
	click(i18n.Shared(a.language(), "desktop.scienceQuery.values.selectAll"))
	click("London")
	if !slices.Equal(g.values.selected, []string{""}) {
		t.Fatalf("deselecting a row lost the empty string: %q", g.values.selected)
	}
	click(i18n.Shared(a.language(), "desktop.scienceQuery.values.find"))
	must(driver.Type("北"))
	must(driver.Pump())
	if len(sent) != 1 {
		t.Fatal("typing sent an unsubmitted search")
	}
	must(driver.Key(gfx.KeyEnter, 0))
	must(driver.Pump())
	if len(sent) != 2 || sent[1].ValueSearch != "北" {
		t.Fatalf("Enter did not submit the full-column search: %+v", sent)
	}
	click("北京")
	click(i18n.SharedFormat(a.language(), "desktop.scienceQuery.values.selected", map[string]string{"count": "2", "limit": "100"}))
	if !g.values.selectedOnly || !slices.Equal(g.values.selected, []string{"", "北京"}) {
		t.Fatal("changing the search lost earlier selections")
	}
	click(i18n.Shared(a.language(), "desktop.scienceQuery.values.use"))
	if len(sent) != 2 || !g.open || g.values != nil || len(g.request.Filters) != 0 {
		t.Fatal("picker confirmation applied or closed the parent query")
	}
	click(i18n.SharedFormat(a.language(), "desktop.scienceQuery.pickedValues", map[string]string{"count": "2"}))
	click(i18n.Shared(a.language(), "ui.clear"))
	if len(g.values.selected) != 0 {
		t.Fatal("clear retained selections")
	}
	click(i18n.Shared(a.language(), "ui.cancel"))
	click(i18n.Shared(a.language(), "desktop.scienceQuery.apply"))
	if len(sent) != 4 || sent[3].Op != "table" || len(sent[3].Filters) != 1 || !slices.Equal(sent[3].Filters[0].Values, []string{"", "北京"}) {
		t.Fatalf("canceling the second edit must preserve the first: %+v", sent)
	}
}

// Changing a selection in the value picker commits only the inner draft.
// Cancelling the rule editor must leave the accepted query and page intact.
func TestScienceQueryValuesCancelAfterSearch(t *testing.T) {
	a, tab := queryValuesFixture([]datasession.Filter{{Column: 31, Op: "in", Values: []string{"C"}}})
	g := &tab.grid
	page := *tab.page
	value, note := "C", "accepted"
	page.Total = page.Offset + 1
	page.Rows = [][]*string{{&value, &note}}
	tab.page = &page
	g.accept(tab.page, tab.request, a.language())
	g.openColumnQuery(1)
	before := gridQuerySnapshot(g.request)
	var searches []string
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) {
			if req.Op != "columnValues" || req.ValueColumn != 31 || len(req.Filters) != 0 || req.Query != before.Query {
				t.Fatalf("picker submitted a table query or reused its own filter: %+v", req)
			}
			searches = append(searches, req.ValueSearch)
			matches := []string{"A", "B", "C"}
			if req.ValueSearch == "B" {
				matches = []string{"B"}
			}
			a.receiveScienceFor(a.project, req, datasession.Response{OK: true, Values: matches}, nil, tab)
		})
	}})
	d, err := app.NewDriver(ui.Configure(view, app.Config{Width: 740, Height: 630}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	click := func(label string) { t.Helper(); analysisClick(t, d, label) }
	key := func(key gfx.Key) {
		t.Helper()
		if err := d.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	selected := func(want ...string) string {
		t.Helper()
		if g.values == nil || !slices.Equal(g.values.selected, want) {
			t.Fatalf("picker should retain %q, got %+v", want, g.values)
		}
		label := i18n.SharedFormat(a.language(), "desktop.scienceQuery.values.selected", map[string]string{
			"count": strconv.Itoa(len(want)), "limit": "100",
		})
		if gridScrollHit(t, d, label).Disabled {
			t.Fatalf("selected-only view is unavailable for %q", want)
		}
		return label
	}
	analysisPaint(t, d)
	click(strconv.Quote(value))
	click(i18n.Shared(a.language(), "ui.clear"))
	click("A")
	selected("A")
	search := i18n.Shared(a.language(), "desktop.scienceQuery.values.find")
	click(search)
	if err := d.Type("B"); err != nil {
		t.Fatal(err)
	}
	key(gfx.KeyEnter)
	click("B")
	click(selected("A", "B"))
	if !g.values.selectedOnly {
		t.Fatal("selected-only view did not open")
	}
	click("A")
	selected("B")
	click(search)
	key(gfx.KeyEnd)
	key(gfx.KeyBackspace)
	key(gfx.KeyEnter)
	selected("B")
	if !slices.Equal(searches, []string{"", "B", ""}) || g.values.selectedOnly || !slices.Equal(g.values.matches, []string{"A", "B", "C"}) {
		t.Fatalf("clearing the search failed to restore all candidates: %q %+v", searches, g.values)
	}
	click(i18n.Shared(a.language(), "desktop.scienceQuery.values.use"))
	if !g.open || g.values != nil || len(g.filters) != 1 || !slices.Equal(g.filters[0].Values, []string{"B"}) || !sameGridQuery(g.request, before) {
		t.Fatal("using the selected values changed the accepted rules or lost the draft")
	}
	click(i18n.Shared(a.language(), "ui.cancel"))
	if g.open || g.page != &page || g.request.Offset != 500 || g.request.ColumnOffset != 30 || !sameGridQuery(g.request, before) ||
		!sameGridFilters(tab.request.Filters, before.Filters) || !slices.Equal(searches, []string{"", "B", ""}) {
		t.Fatalf("outer cancel changed the page or filters: %+v, lookups %q", g.request, searches)
	}
}
