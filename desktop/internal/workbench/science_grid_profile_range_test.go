package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// Move a real handle to an edge on the measured track. This also checks
// that its accessible label and hit area remain available on small windows.
func dragProfileEdge(t *testing.T, d *app.Driver, p *gridProfileView, upper bool, edge int) {
	t.Helper()
	if p == nil || p.span == nil {
		t.Fatal("missing numeric range")
	}
	s := &p.span.slider
	label := s.LowLabel
	if upper {
		label = s.HighLabel
	}
	thumb := gridScrollHit(t, d, label)
	at := center(thumb.Bounds)
	track := s.Track()
	x := track.X + track.Width*float32(edge)/float32(len(p.bins))
	if thumb.Disabled || track.Width <= 0 || thumb.Bounds.Height <= 0 {
		t.Fatalf("inactive %q at %+v on %+v", label, thumb.Bounds, track)
	}
	if err := d.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.Move(x, at.Y); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(x, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
}

func TestScienceGridProfileRangeControls(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	p := g.overview.profile
	press := func(k gfx.Key) {
		t.Helper()
		if err := d.Key(k, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	check := func(first, end int, interval string, n int) {
		t.Helper()
		if p.span == nil || p.span.first != first || p.span.end != end || p.span.interval != interval ||
			!strings.Contains(p.span.summary, profileShare(n, 8)) || !strings.Contains(p.span.summary, gridProfileScopeLabel(g.language, p.scope)) {
			t.Fatalf("expected %d..%d %q (%d valid), got %+v", first, end, interval, n, p.span)
		}
		if len(f.sent) != 1 || len(g.request.Filters) != 1 || g.request.SortColumn != 2 || !g.request.Descending || !g.overview.open || g.open {
			t.Fatal("changing a handle changed accepted conditions or requested data")
		}
	}
	check(0, 1, "[1, 20.8)", 7)
	dragProfileEdge(t, d, p, true, 4)
	check(0, 4, "[1, 80.2)", 7)
	press(gfx.KeyRight)
	check(0, 5, "[1, 100]", 8)
	if p.span.slider.HighLabel != i18n.Shared(g.language, "desktop.science.grid.profileRange.last") || p.span.slider.HighValueText != "100" {
		t.Fatal("upper handle still announces an excluded edge")
	}
	dragProfileEdge(t, d, p, false, 2)
	check(2, 5, "[40.6, 100]", 1)
	press(gfx.KeyEnd)
	check(4, 5, "[80.2, 100]", 1)
	press(gfx.KeyLeft)
	check(3, 5, "[60.4, 100]", 1)
	press(gfx.KeyTab)
	press(gfx.KeyHome)
	check(3, 4, "[60.4, 80.2)", 0)
	dragProfileEdge(t, d, p, false, 1)
	check(1, 4, "[20.8, 80.2)", 0)
	analysisClick(t, d, p.bars.Label(0))
	check(0, 1, "[1, 20.8)", 7)
	dragProfileEdge(t, d, p, true, 3)
	check(0, 3, "[1, 60.4)", 7)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.filter"))
	if !g.open || g.overview.open || len(g.filters) != 3 || g.filters[0].Column != 2 || g.filters[0].Op != "ge" || g.filters[0].Value != "1" ||
		g.filters[1].Column != 2 || g.filters[1].Op != "lt" || g.filters[1].Value != "60.4" || g.filters[2].Column != 1 || g.filters[2].Value != "A" || g.problem(g.language) != "" {
		t.Fatalf("wrong half-open draft %+v", g.filters)
	}
	analysisClick(t, d, i18n.Shared(g.language, "ui.cancel"))
	if g.open || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" || len(f.sent) != 1 || g.page.Total != 8 {
		t.Fatal("cancel changed the query")
	}
}

func TestScienceGridProfileRangeScopeAndIdentity(t *testing.T) {
	f := scoreAnalysisGrid(i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	p := g.overview.profile
	dragProfileEdge(t, d, p, true, 4)
	before := p.span
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	if p.span != nil || !p.loading || len(f.sent) != 2 {
		t.Fatal("previous handles survived a scope change")
	}
	f.reply(t, d, "{\"ok\":true,\"columnProfile\":{\"column\":2,\"rows\":20,\"mode\":\"numbers\",\"valid\":17,\"missing\":2,\"excluded\":1,\"minimum\":-1,\"maximum\":1.0000000000000002,\"mean\":0,\"histogram\":[{\"lower\":-1,\"upper\":0,\"count\":5},{\"lower\":0,\"upper\":1,\"count\":7},{\"lower\":1,\"upper\":1.0000000000000002,\"count\":5}]}}")
	if p.span == nil || before == p.span || p.span.end != 1 || p.missing != 2 || p.excluded != 1 {
		t.Fatal("scope did not reset to the first bin")
	}
	dragProfileEdge(t, d, p, true, 3)
	dragProfileEdge(t, d, p, false, 1)
	if p.span.interval != "[0, 1.0000000000000002]" || !strings.Contains(p.span.summary, profileShare(12, 17)) || !strings.Contains(p.span.summary, gridProfileScopeLabel(g.language, gridProfileScopeSource)) {
		t.Fatalf("wrong scope, count or rounded edge: %s %s", p.span.interval, p.span.summary)
	}
	rules := g.profileRangeRules(1, 3)
	if len(rules) != 1 || rules[0].Column != 2 || rules[0].Op != "between" || rules[0].Value != "0" || rules[0].Upper != "1.0000000000000002" {
		t.Fatalf("incorrect stored edges %+v", rules)
	}
	for _, pair := range [][2]int{{-1, 1}, {1, 1}, {1, 0}, {2, 4}} {
		if g.profileRangeRules(pair[0], pair[1]) != nil {
			t.Fatalf("accepted invalid span %v", pair)
		}
	}
	field := g.page.Columns[1]
	for _, changed := range []datasession.Column{{Name: field.Name, Label: field.Label, Type: "character"}, {Name: "replacement", Label: field.Label, Type: field.Type}} {
		g.page.Columns[1] = changed
		if g.profileRangeRules(1, 3) != nil {
			t.Fatal("stale range applied to a replaced column")
		}
	}
	g.page.Columns[1] = field
	g.page.ColumnOffset++
	if g.profileRangeRules(1, 3) != nil {
		t.Fatal("range followed a different field with the same title")
	}
	g.page.ColumnOffset--
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeLoaded))
	if p.span == nil || p.span.end != 1 || g.profileRangeRules(0, len(p.bins)) != nil {
		t.Fatal("returned cell labels supplied stored filter endpoints")
	}
}

func TestScienceGridProfileRangeSAS(t *testing.T) {
	table, req := scoreTable(nil, 0, 0, nil)
	table.Columns[1].Length, table.Columns[1].Format = 8, "BEST12."
	table.Rows[0][1] = nil
	f := newAnalysisGrid(table, req, i18n.Chinese, true)
	f.app.project.science.provider = &integrations.SAS
	d := f.driver(t)
	g := &f.tab.grid
	f.inspectColumn(t, d, "score")
	for _, scope := range []gridProfileScope{gridProfileScopeLoaded, gridProfileScopeMatches, gridProfileScopeSource} {
		if scope != gridProfileScopeLoaded {
			analysisClick(t, d, gridProfileScopeLabel(g.language, scope))
		}
		p := g.overview.profile
		if p.span == nil || p.span.end != 1 || p.valid != 7 || p.missing != 1 || p.remote != nil {
			t.Fatal("missing or stale numeric SAS range")
		}
		dragProfileEdge(t, d, p, true, len(p.bins))
		if p.span.interval != "[2, 100]" || !strings.Contains(p.span.summary, profileShare(7, 7)) || g.profileRangeRules(0, len(p.bins)) != nil || len(f.sent) != 0 {
			t.Fatal("SAS preview read other data or inferred a stored predicate")
		}
	}
	table.Columns[1].Format = "DATE9."
	g.overview.showProfile(g, 1)
	analysisPaint(t, d)
	if g.overview.profile.span != nil {
		t.Fatal("date serials treated as a numeric range")
	}
}

func TestScienceGridProfileRangeRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises range filtering against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "grid_amounts <- data.frame(id=1:120,'净 额'=rep(c(10,NA,30,10),30),check.names=FALSE)"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "grid_amounts", Limit: 5, ColumnLimit: 2, SortColumn: 1, Descending: true})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 120 {
		t.Fatalf("missing table %s", p.science.console)
	}
	g := &tab.grid
	for _, tc := range []struct {
		lower, total int
		lo           string
	}{{0, 90, "10"}, {3, 30, "22"}} {
		page := g.page
		h.clickLabeled(h.shared("desktop.science.grid.overview"))
		h.typeText("净 额")
		h.clickLabeled(h.shared("desktop.science.grid.profile.open"))
		h.settleChain()
		h.clickLabeled(gridProfileScopeLabel(g.language, gridProfileScopeMatches))
		h.settleChain()
		view := g.overview.profile
		if view == nil || len(view.bins) != 5 || view.valid != 90 || view.missing != page.Total-90 || view.absolute != 2 {
			t.Fatalf("invalid matched distribution, console %s", p.science.console)
		}
		dragProfileEdge(t, h.driver, view, true, 5)
		if tc.lower > 0 {
			dragProfileEdge(t, h.driver, view, false, tc.lower)
		}
		if !strings.Contains(view.span.summary, profileShare(tc.total, 90)) || p.science.busy || g.page != page {
			t.Fatal("drag changed the accepted page or counted missing rows")
		}
		h.clickLabeled(h.shared("desktop.science.grid.analysis.filter"))
		if !g.open || g.page != page || len(g.filters) == 0 || g.filters[0].Column != 2 || g.filters[0].Op != "between" || g.filters[0].Value != tc.lo || g.filters[0].Upper != "30" {
			t.Fatalf("range was not staged with exact endpoints: %+v", g.filters)
		}
		h.clickLabeled(h.shared("desktop.scienceQuery.apply"))
		h.settleChain()
		if g.page == page || g.page.Total != tc.total || g.request.SortColumn != 1 || !g.request.Descending || g.page.Columns[1].Name != "净 额" || gridKindOf(g.page.Columns[1]) != gridNumber || g.page.Columns[1].Type != page.Columns[1].Type || len(g.page.Rows) != min(g.request.Limit, tc.total) || g.raw(0, 1) == nil || *g.raw(0, 1) != map[int]string{0: "120", 3: "119"}[tc.lower] {
			t.Fatalf("wrong applied range: %d rows, loaded %d, columns %+v, first ID %s, request %+v", g.page.Total, len(g.page.Rows), g.page.Columns, g.Cell(0, 1), g.request)
		}
		for _, row := range g.page.Rows {
			if row[1] == nil || tc.lower > 0 && *row[1] != "30" {
				t.Fatal("range included a missing or excluded amount")
			}
		}
	}
}
