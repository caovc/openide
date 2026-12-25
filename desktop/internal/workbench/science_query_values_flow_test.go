package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func queryValuesFlow(lang i18n.Language, sas bool) *analysisGrid {
	page := &datasession.Table{Name: "groups", QueryVersion: 1, Total: 1, TotalColumns: 3, SourceTotal: new(120),
		Columns: []datasession.Column{{Name: "id", Type: "integer"}, {Name: "group", Type: "character"}, {Name: "site", Type: "character"}},
		Rows:    [][]*string{{new("1"), new("A"), new("East")}}}
	if sas {
		page.SourceTotal = nil
		page.Columns[0].Type, page.Columns[0].Length = "numeric", 8
		page.Columns[1].Length, page.Columns[2].Length = 8, 16
	}
	req := datasession.Request{Op: "table", Name: page.Name, Query: "East", Limit: 50, ColumnLimit: 3, Filters: []datasession.Filter{
		{Column: 2, Op: "in", Values: []string{"A"}}, {Column: 1, Op: "between", Value: "1", Upper: "2"},
	}}
	f := newAnalysisGrid(page, req, lang, sas)
	p := f.app.project
	p.docs.group = "grid"
	p.terms.bench.Groups = []core.EditorGroup{{ID: p.docs.group, Selected: f.tab.member, Members: []string{f.tab.member}}}
	if sas {
		p.science.provider = &integrations.SAS
	}
	f.tab.grid.openColumnQuery(0)
	return f
}

func queryValuesKey(t *testing.T, d *app.Driver, key gfx.Key) {
	t.Helper()
	if err := d.Key(key, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
}

func queryValuesStatus(t *testing.T, d *app.Driver, label string) {
	t.Helper()
	h := gridScrollHit(t, d, label)
	if h.Role != gfx.RoleStatus || h.Focusable || h.Live != gfx.LivePolite {
		t.Fatalf("missing accessible picker status %q", label)
	}
}

func answerQueryValues(t *testing.T, f *analysisGrid, d *app.Driver, request datasession.Request, reply datasession.Response) {
	t.Helper()
	f.app.receiveScienceValues(f.app.project, f.tab, request, reply)
	analysisPaint(t, d)
}

func TestScienceQueryValuesAcceptedRules(t *testing.T) {
	for _, provider := range []string{"R", "SAS"} {
		t.Run(provider, func(t *testing.T) {
			f := queryValuesFlow(i18n.English, provider == "SAS")
			g := &f.tab.grid
			d := f.driver(t)
			click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(g.language, key)) }
			click("desktop.scienceQuery.upper")
			queryValuesKey(t, d, gfx.KeyEnd)
			queryValuesKey(t, d, gfx.KeyBackspace)
			if err := d.Type("3"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.filters[1].Upper != "3" || g.request.Filters[1].Upper != "2" {
				t.Fatal("editing a bound changed the accepted query")
			}
			lookup := func(n int) {
				t.Helper()
				analysisClick(t, d, strconv.Quote("A"))
				analysisPaint(t, d)
				if len(f.sent) != n {
					t.Fatalf("expected exactly %d requests, got %d", n, len(f.sent))
				}
				req := f.sent[n-1]
				if req.Op != "columnValues" || req.ValueColumn != 2 || req.Query != "East" || len(req.Filters) != 1 || req.Filters[0].Column != 1 || req.Filters[0].Upper != "2" || req.Offset != 0 || req.Limit != 0 {
					t.Fatalf("used draft filters or omitted accepted restrictions: %+v", req)
				}
				answerQueryValues(t, f, d, req, datasession.Response{OK: true, Values: []string{"A", "B"}})
				analysisClick(t, d, "B")
				queryValuesKey(t, d, gfx.KeyEscape)
				if !g.open || g.values != nil || !slices.Equal(g.filters[0].Values, []string{"A"}) {
					t.Fatal("Escape should cancel just the inner selection")
				}
			}
			lookup(1)
			if g.filters[1].Upper != "3" {
				t.Fatal("picker dismissal discarded the uncommitted upper bound")
			}
			var drop gfx.Hit
			for _, h := range d.Snapshot().Hits {
				if !h.IsLabel && h.Label == i18n.Shared(g.language, "desktop.scienceQuery.dropFilter") && h.Bounds.Y > drop.Bounds.Y {
					drop = h
				}
			}
			if drop.Bounds.Height == 0 {
				t.Fatal("missing second rule removal")
			}
			at := center(drop.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if len(g.filters) != 1 || g.filters[0].Column != 2 {
				t.Fatal("did not remove only the second rule")
			}
			lookup(2)
			click("ui.cancel")
			if g.open || len(f.sent) != 2 || len(g.request.Filters) != 2 || g.request.Filters[1].Upper != "2" {
				t.Fatal("cancel submitted or changed accepted conditions")
			}
		})
	}
}

func TestScienceQueryValuesLimitFlow(t *testing.T) {
	const lang = i18n.Chinese
	f := queryValuesFlow(lang, true)
	g := &f.tab.grid
	g.filters = []datasession.Filter{{Column: 1, Op: "in", Values: []string{"1"}}}
	d := f.driver(t)
	click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, key)) }
	analysisClick(t, d, strconv.Quote("1"))
	candidates := make([]string, queryMaxValues)
	for i := range candidates {
		candidates[i] = strconv.Itoa(i + 1)
	}
	if len(f.sent) != 1 {
		t.Fatalf("picker dispatched %d requests", len(f.sent))
	}
	answerQueryValues(t, f, d, f.sent[0], datasession.Response{OK: true, Values: candidates, MoreValues: true})
	click("desktop.scienceQuery.values.selectAll")
	v := g.values
	if !slices.Equal(v.selected, candidates) {
		t.Fatalf("did not keep and deduplicate the original selection: %v", v.selected)
	}
	queryValuesStatus(t, d, i18n.SharedFormat(lang, "desktop.scienceQuery.values.full", map[string]string{"limit": "100"}))
	click("desktop.scienceQuery.values.find")
	if err := d.Type("120"); err != nil {
		t.Fatal(err)
	}
	queryValuesKey(t, d, gfx.KeyEnter)
	if len(f.sent) != 2 || f.sent[1].ValueSearch != "120" {
		t.Fatal("failed to search beyond the first 100 values")
	}
	answerQueryValues(t, f, d, f.sent[1], datasession.Response{OK: true, Values: []string{"120"}})
	var blocked bool
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == "120" && hit.Disabled {
			blocked = true
		}
	}
	if !blocked || !gridScrollHit(t, d, i18n.Shared(lang, "desktop.scienceQuery.values.selectAll")).Disabled {
		t.Fatal("allowed a 101st selection")
	}
	only := func(n string) {
		t.Helper()
		analysisClick(t, d, i18n.SharedFormat(lang, "desktop.scienceQuery.values.selected", map[string]string{"count": n, "limit": "100"}))
	}
	// The table's first row and the picker both expose "1". Target the
	// checkbox inside the dialog, independently of the drawing order.
	pick := func(label string, checked bool) {
		t.Helper()
		for _, hit := range d.Snapshot().Hits {
			if hit.Role == gfx.RoleCheckbox && !hit.IsLabel && hit.Label == label {
				if hit.Disabled || hit.Checked != checked {
					t.Fatalf("unexpected state for %q: disabled=%v checked=%v", label, hit.Disabled, hit.Checked)
				}
				at := center(hit.Bounds)
				if err := d.Click(at.X, at.Y); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				return
			}
		}
		t.Fatalf("missing value checkbox %q", label)
	}
	only("100")
	pick("1", true)
	if len(v.selected) != 99 || slices.Contains(v.selected, "1") {
		t.Fatal("could not remove a checked value at the cap")
	}
	only("99")
	pick("120", false)
	if len(v.selected) != 100 || v.selected[99] != "120" || v.selected[0] != "2" {
		t.Fatal("new value did not replace the released slot")
	}
	click("desktop.scienceQuery.values.use")
	if g.values != nil || len(g.filters[0].Values) != 100 || g.filters[0].Values[99] != "120" || len(f.sent) != 2 {
		t.Fatal("confirmation must only update the condition draft")
	}
	analysisClick(t, d, i18n.SharedFormat(lang, "desktop.scienceQuery.pickedValues", map[string]string{"count": "100"}))
	click("ui.clear")
	if g.values == nil || len(g.values.selected) != 0 || !gridScrollHit(t, d, i18n.Shared(lang, "desktop.scienceQuery.values.use")).Disabled {
		t.Fatal("empty IN condition can be confirmed")
	}
	click("ui.cancel")
	if len(g.filters[0].Values) != 100 || len(f.sent) != 3 {
		t.Fatal("cancel after clearing lost confirmed choices")
	}
}

func TestScienceQueryValuesReplyFlow(t *testing.T) {
	const lang = i18n.English
	f := queryValuesFlow(lang, false)
	a, p, g := f.app, f.app.project, &f.tab.grid
	g.page.PreviewID = "v1"
	d := f.driver(t)
	click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, key)) }
	answer := func(req datasession.Request, r datasession.Response) { t.Helper(); answerQueryValues(t, f, d, req, r) }
	status := func(key string) { t.Helper(); queryValuesStatus(t, d, i18n.Shared(lang, key)) }
	open := func(count int) datasession.Request {
		t.Helper()
		analysisClick(t, d, strconv.Quote("A"))
		status("native.loading")
		analysisPaint(t, d)
		if len(f.sent) != count || f.sent[count-1].PreviewID != g.page.PreviewID || g.values.token == 0 {
			t.Fatal("missing or repeated preview lookup")
		}
		return f.sent[count-1]
	}
	first := open(1)
	click("ui.cancel")
	second := open(2)
	old := datasession.Response{OK: true, Values: []string{"stale"}}
	answer(first, old)
	for _, change := range []func(*datasession.Request){
		func(r *datasession.Request) { r.PreviewID = "v0" },
		func(r *datasession.Request) { r.ValueColumn = 1 },
		func(r *datasession.Request) { r.ValueSearch = "other" },
		func(r *datasession.Request) { r.Name = "other" },
		func(r *datasession.Request) { r.Op = "table" },
	} {
		wrong := second
		change(&wrong)
		answer(wrong, old)
	}
	prior := datasession.New(t.Context(), &integrations.R, t.TempDir())
	t.Cleanup(prior.Close)
	a.deliverScienceResult(p, prior, second, old, nil, f.tab)
	if g.values == nil || g.values.token != second.ValueToken || len(g.values.matches) != 0 {
		t.Fatal("a superseded picker, source or session populated the current list")
	}
	click("desktop.scienceQuery.values.find")
	queryValuesKey(t, d, gfx.KeyEnter)
	if len(f.sent) != 2 {
		t.Fatal("Enter repeated an in-flight request")
	}
	if err := d.Type("B"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	status("desktop.scienceQuery.values.pending")
	queryValuesKey(t, d, gfx.KeyEnter)
	if len(f.sent) != 3 || f.sent[2].ValueSearch != "B" {
		t.Fatal("new search was not submitted")
	}
	answer(second, old)
	status("native.loading")
	answer(f.sent[2], datasession.Response{OK: true, Interrupted: true, Values: []string{"unexpected"}})
	status("desktop.scienceQuery.values.failed")
	click("desktop.scienceQuery.values.search")
	if len(f.sent) != 4 || f.sent[3].ValueToken == f.sent[2].ValueToken || f.sent[3].ValueSearch != "B" {
		t.Fatal("retry did not reuse the text with a fresh token")
	}
	answer(f.sent[3], datasession.Response{OK: true})
	status("native.noMatches")
	click("desktop.scienceQuery.values.search")
	if len(f.sent) != 5 {
		t.Fatal("missing refreshed search")
	}
	p.terms.bench.Groups[0].Selected = "other"
	answer(f.sent[4], old)
	p.terms.bench.Groups[0].Selected = f.tab.member
	if g.values != nil || !g.open || !slices.Equal(g.filters[0].Values, []string{"A"}) {
		t.Fatal("lookup after switching tabs should leave the original draft")
	}
	req := open(6)
	next := *f.tab.page
	next.PreviewID = "v2"
	f.tab.receivePage(&next, f.tab.request)
	g.acceptArrivedPage(f.tab, lang)
	g.openColumnQuery(0)
	analysisPaint(t, d)
	current := open(7)
	answer(req, old)
	if g.values == nil || g.values.token != current.ValueToken || len(g.values.matches) != 0 {
		t.Fatal("old preview populated a replacement page")
	}
	answer(current, datasession.Response{OK: true, Values: []string{"A", "B"}})
	if !slices.Equal(g.values.matches, []string{"A", "B"}) || len(f.sent) != 7 || p.science.console != "" {
		t.Fatal("current reply failed or repaint sent extra lookups")
	}
}
