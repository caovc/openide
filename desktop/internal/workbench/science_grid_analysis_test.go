package workbench

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The fake R session has no subprocess. Each test delivers the reply only
// after observing the request made by the real grid controls.
type analysisGrid struct {
	app  *App
	tab  *scienceTableTab
	page *ui.Page
	sent []datasession.Request
}

func newAnalysisGrid(table *datasession.Table, req datasession.Request, lang i18n.Language, dark bool) *analysisGrid {
	a, tab := openScoreGrid(table, req)
	if dark {
		a.theme, a.colors = darkLook()
	}
	a.systemLanguage = lang
	a.now = func() time.Time { return time.Unix(1, 0) }
	a.project.science.provider = &integrations.R
	a.project.science.client = new(datasession.Client)
	tab.grid.accept(tab.page, tab.request, lang)
	f := &analysisGrid{app: a, tab: tab}
	f.page = ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, &tab.grid, false, func(req datasession.Request) { f.sent = append(f.sent, req) })
	}})
	return f
}

func (f *analysisGrid) driver(t *testing.T) *app.Driver {
	t.Helper()
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 920, Height: 750}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	analysisPaint(t, d)
	return d
}

func analysisPaint(t *testing.T, d *app.Driver) {
	t.Helper()
	if err := d.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
}

func analysisClick(t *testing.T, d *app.Driver, label string) {
	t.Helper()
	hit := gridScrollHit(t, d, label)
	if hit.Disabled || hit.Bounds.Width <= 0 || hit.Bounds.Height <= 0 {
		t.Fatalf("inactive control %q", label)
	}
	at := center(hit.Bounds)
	if err := d.Click(at.X, at.Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
}

func (f *analysisGrid) inspectColumn(t *testing.T, d *app.Driver, name string) {
	t.Helper()
	lang := f.tab.grid.language
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.overview"))
	if err := d.Type(name); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.profile.open"))
}

func (f *analysisGrid) reply(t *testing.T, d *app.Driver, raw string) {
	t.Helper()
	var reply datasession.Response
	if err := json.Unmarshal([]byte(raw), &reply); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) == 0 {
		t.Fatal("no request to answer")
	}
	f.app.receiveScienceFor(f.app.project, f.sent[len(f.sent)-1], reply, nil, f.tab)
	analysisPaint(t, d)
}

func TestScienceGridAnalysisOneRead(t *testing.T) {
	data := gridProfileFixture()
	data.Rows = data.Rows[:100]
	f := newAnalysisGrid(data, datasession.Request{Op: "table", Name: data.Name, Limit: 100, ColumnLimit: 30}, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "net")
	if len(f.sent) != 1 || f.sent[0].Op != "columnProfile" || f.sent[0].ProfileColumn != 3 || f.sent[0].Limit != 0 || f.sent[0].Offset != 0 || f.sent[0].Code != "" {
		t.Fatalf("the session accepts only one outstanding request: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":3,"rows":120,"mode":"numbers","valid":90,"missing":30,"excluded":0,"minimum":10,"maximum":30,"mean":16.6667,"histogram":[{"lower":10,"upper":14,"count":60},{"lower":14,"upper":18,"count":0},{"lower":18,"upper":22,"count":0},{"lower":22,"upper":26,"count":0},{"lower":26,"upper":30,"count":30}]}}`)
	wantPageProfile(t, g.overview.profile, 75, 25)
	for _, scope := range []gridProfileScope{gridProfileScopeMatches, gridProfileScopeSource} {
		analysisClick(t, d, gridProfileScopeLabel(g.language, scope))
		p := g.overview.profile
		if p.scope != scope || p.rows != 120 || p.valid != 90 || p.missing != 30 || p.mean != 16.6667 || len(p.bins) != 5 || p.bins[0].count != 60 || p.bins[4].count != 30 || p.bins[0].label != "[10, 14)" || p.bins[4].label != "[26, 30]" || len(f.sent) != 1 || g.page != data {
			t.Fatalf("scope %d estimated or reread the column: %+v requests %+v", scope, p.gridColumnProfile, f.sent)
		}
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeLoaded))
	wantPageProfile(t, g.overview.profile, 75, 25)
	if len(f.sent) != 1 {
		t.Fatal("returning to the page repeated the read")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.columnRange.open"))
	if len(f.sent) != 1 || !g.overview.profile.columnRange.hasEndpoints || g.overview.profile.columnRange.valid != 90 {
		t.Fatal("an unfiltered matching profile should also answer the source range request")
	}
}

const analysisScoreReply = `{"ok":true,"columnProfile":{"column":2,"rows":8,"mode":"numbers","valid":8,"missing":0,"excluded":0,"minimum":1,"maximum":100,"mean":16,"q1":2.75,"q3":6.25,"lowerFence":-2.5,"upperFence":11.5,"outside":1,"outsideRows":[19],"histogram":[{"lower":1,"upper":20.8,"count":7},{"lower":20.8,"upper":40.6,"count":0},{"lower":40.6,"upper":60.4,"count":0},{"lower":60.4,"upper":80.2,"count":0},{"lower":80.2,"upper":100,"count":1}]}}`

func scoreAnalysisGrid(lang i18n.Language, dark bool) *analysisGrid {
	table, req := scoreTable([]int{7, 4, 2}, 8, 20, []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}})
	*table.Rows[0][0] = "A"
	table.SourceRows = []int{19, 9, 4}
	req.SortColumn, req.Descending = 2, true
	return newAnalysisGrid(table, req, lang, dark)
}

func TestScienceGridAnalysisScopeOutliersAndHistogramFilter(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	if len(f.sent) != 1 || f.sent[0].ProfileColumn != 2 || f.sent[0].SortColumn != 0 || len(f.sent[0].Filters) != 1 {
		t.Fatalf("matches request %+v", f.sent)
	}
	f.reply(t, d, analysisScoreReply)
	if g.outlierCell(0, 2) {
		t.Fatal("a background reply changed the page markings")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if !g.outlierCell(0, 2) || g.outlierCell(1, 2) || g.outlierCell(0, 1) {
		t.Fatal("session source positions were not mapped to the visible score column")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	if len(f.sent) != 2 || f.sent[1].Op != "columnProfile" || f.sent[1].Query != "" || len(f.sent[1].Filters) != 0 || f.sent[1].SortColumn != 0 || f.sent[1].Limit != 0 || f.sent[0].ColumnToken == f.sent[1].ColumnToken || g.outlierCell(0, 2) {
		t.Fatalf("source read retained the old query or marks: %+v", f.sent)
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":20,"mode":"numbers","valid":20,"missing":0,"minimum":1,"maximum":100,"mean":8.8,"q1":4,"q3":4,"lowerFence":4,"upperFence":4,"outside":7,"outsideRows":[1,2,4,9,11,12,19]}}`)
	if g.overview.profile.rows != 8 || g.outlierCell(1, 2) {
		t.Fatal("a later source reply replaced the matching summary")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	if !g.outlierCell(1, 2) || !g.outlierCell(2, 2) || len(f.sent) != 2 {
		t.Fatal("the cached source marks did not follow the selected scope")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.filter"))
	q := &g.scienceQuery
	hasRule := func(op, value string) bool {
		return slices.ContainsFunc(q.filters, func(rule datasession.Filter) bool { return rule.Column == 2 && rule.Op == op && rule.Value == value })
	}
	if !q.open || g.overview.open || len(q.filters) != 3 || !hasRule("ge", "1") || !hasRule("lt", "20.8") || q.problem(g.language) != "" || len(g.request.Filters) != 1 || len(f.sent) != 2 {
		t.Fatalf("half-open bin was not staged in the existing filter dialog: %+v, requests %+v", q, f.sent)
	}
}

func TestScienceGridAnalysisNoGuessedMarksOrCounts(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.page.SourceRows = nil
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if g.outlierCell(0, 2) {
		t.Fatal("without a source position a displayed value must not be used as an outlier ID")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":100001,"truncated":true,"mode":"numbers","valid":8,"missing":0,"mean":44,"histogram":[{"lower":44,"upper":44,"count":8}]}}`)
	if p := g.overview.profile; p.mean != 0 || len(p.bins) > 0 || p.valid > 0 || g.outlierCell(0, 2) || len(f.sent) != 2 {
		t.Fatalf("stopped reply showed partial data: %+v", p.gridColumnProfile)
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	if len(f.sent) != 2 {
		t.Fatal("a stopped summary was requested again")
	}
}

func TestScienceGridAnalysisFrequencies(t *testing.T) {
	f := scoreAnalysisGrid(i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "group")
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":1,"rows":8,"mode":"values","valid":7,"missing":1,"distinct":6,"moreValues":true,"counts":[{"value":"A","count":2},{"value":"prefix","count":1,"truncated":true},{"value":"","count":1},{"value":"NA","count":1}]}}`)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	p := g.overview.profile
	if p.mode != gridProfileValues || p.distinct != 6 || len(p.bins) != 5 || p.bins[4].others != 2 || p.bins[4].count != 2 || p.armCategory(1) || p.armCategory(4) || !p.armCategory(2) {
		t.Fatalf("frequencies lost values or treated partial labels as filters: %+v", p.gridColumnProfile)
	}
	rule, ok := p.categoryRule()
	if !ok || !slices.Equal(rule.Values, []string{""}) {
		t.Fatalf("empty string became missing: %+v", rule)
	}
}

func TestScienceGridAnalysisSourcePositionsSurviveScroll(t *testing.T) {
	tab := newGridScrollTab(0)
	g := &tab.grid
	source := func(page *datasession.Table) {
		page.SourceRows = make([]int, len(page.Rows))
		for i := range page.SourceRows {
			page.SourceRows[i] = page.Total - page.Offset - i
		}
	}
	source(g.page)
	for _, offset := range []int{30, 60, 90, 0} {
		g.state.Scroll.Offset = float32(g.Len()-5) * g.rowHeight()
		if offset == 0 {
			g.state.Scroll.Offset = 0
		}
		r := requireGridScroll(t, g, offset)
		next := gridScrollRows(r.Offset, r.Limit)
		source(next)
		tab.receiveScrollRows(r, datasession.Response{OK: true, Table: next})
		if len(g.page.SourceRows) != g.Len() || g.page.Offset > offset || g.page.Offset+g.Len() <= offset {
			t.Fatalf("window %+v did not merge", r)
		}
		for i, id := range g.page.SourceRows {
			if id != g.page.Total-g.page.Offset-i {
				t.Fatalf("source position for row %d is %d", i, id)
			}
		}
	}
	old := g.page
	other := *old
	other.SourceRows = slices.Clone(old.SourceRows)
	other.SourceRows[0]--
	if scrollRowIdentity(old, &other, old.Offset) || sameGridOverlap(old, &other) || gridCatalogRowNames(old, &other) {
		t.Fatal("a changed source position was accepted")
	}
}

func TestScienceGridAnalysisDuplicateKeysAndSourceJump(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.request.Query = "East"
	g.request.Code = "do_not_send()"
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.duplicates.open"))
	if len(f.sent) != 1 || f.sent[0].Query != "" || len(f.sent[0].Filters) != 0 || !slices.Equal(f.sent[0].KeyColumns, []int{1, 2}) {
		t.Fatalf("unexpected default scan: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":true,"duplicateGroups":{"rows":20,"columns":2,"groups":1,"extra":1,"involved":2,"duplicates":[{"rows":[4,19]}]}}`)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if len(f.sent) != 2 || f.sent[1].Op != "duplicateGroups" || f.sent[1].Query != "East" || len(f.sent[1].Filters) != 1 || f.sent[1].Code != "" || f.sent[1].Limit != 0 || f.sent[1].SortColumn != 0 {
		t.Fatalf("matching scan: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":true,"duplicateGroups":{"rows":8,"columns":2,"groups":1,"extra":1,"involved":2,"duplicates":[{"rows":[4,19]}]}}`)
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.analysis.keys", map[string]string{"count": "2"}))
	analysisClick(t, d, i18n.Shared(g.language, "ui.clear"))
	analysisClick(t, d, "#1  group")
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.compare"))
	if len(f.sent) != 3 || !slices.Equal(f.sent[2].KeyColumns, []int{1}) || !slices.Equal(f.sent[0].KeyColumns, []int{1, 2}) || f.sent[2].Query != "East" {
		t.Fatalf("key editor changed the old request or lost the scope: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":true,"duplicateGroups":{"rows":8,"columns":1,"groups":1,"extra":2,"involved":3,"duplicates":[{"rows":[4,9,19]}]}}`)
	analysisClick(t, d, duplicateRowsLine(g.language, []int{4, 9, 19}))
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.analysis.locate", map[string]string{"row": "9"}))
	if g.overview.open || g.currentRow() != 1 || len(f.sent) != 3 || g.request.Query != "East" {
		t.Fatal("loaded source row was not selected in place")
	}
}

func TestScienceGridAnalysisLargeDuplicatePreview(t *testing.T) {
	rows := make([]int, 100000)
	for i := range rows {
		rows[i] = i + 1
	}
	line := duplicateRowsLine(i18n.English, rows)
	if len(line) > 120 || !strings.Contains(line, strconv.Itoa(len(rows))) {
		t.Fatalf("large duplicate group label size %d", len(line))
	}
}

func TestScienceGridAnalysisJumpOutsideWindow(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.request.Query = "North"
	g.request.Code = "do_not_run()"
	g.request.FilterDraft = append(cloneQueryFilters(g.request.Filters), datasession.Filter{Column: 2, Op: "missing", Paused: true})
	before := gridQuerySnapshot(g.request)
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.duplicates.open"))
	f.reply(t, d, `{"ok":true,"duplicateGroups":{"rows":20,"columns":2,"groups":1,"extra":1,"involved":2,"duplicates":[{"rows":[3,9]}]}}`)
	analysisClick(t, d, duplicateRowsLine(g.language, []int{3, 9}))
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.analysis.jumpSource", map[string]string{"row": "3"}))
	if len(f.sent) != 2 || !sameGridQuery(before, g.request) || g.page != f.tab.page || g.overview.open {
		t.Fatalf("source request changed the accepted page: %+v", f.sent)
	}
	req := f.sent[1]
	if req.Op != "table" || req.SourceRow != 3 || req.Offset != 2 || req.Limit != before.Limit || req.Code != "" || len(req.Filters) != 0 ||
		len(req.FilterDraft) != 0 || req.SortColumn != 0 || req.Query != "" || !req.StableOnly {
		t.Fatalf("source lookup leaked the filtered order or a script: %+v", req)
	}
	wire, err := json.Marshal(req)
	if err != nil || strings.Contains(strings.ToLower(string(wire)), "sourcerow") {
		t.Fatalf("source selection escaped to the interpreter: %s (%v)", wire, err)
	}
	reply, _ := scoreTable([]int{4, 7}, 20, 20, nil)
	reply.Offset, reply.SourceRows = 2, []int{3, 4}
	f.tab.receivePage(reply, req)
	g.acceptArrivedPage(f.tab, i18n.English)
	if g.currentRow() != 0 || !g.selected.Has(0) || g.request.SourceRow != 0 || f.tab.request.SourceRow != 0 {
		t.Fatal("a source jump did not select its first returned row exactly once")
	}
	undo, ok := g.undoFilterRequest()
	if !ok || !sameGridQuery(undo, before) || undo.Code != "" || undo.SourceRow != 0 {
		t.Fatalf("could not restore the paused rules, search, and sort: %+v", undo)
	}
}

func TestScienceGridAnalysisBinEdges(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	last := g.profileBinRules(4)
	if len(last) != 1 || last[0].Op != "between" || last[0].Value != "80.2" || last[0].Upper != "100" {
		t.Fatalf("closed final interval changed: %+v", last)
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":20,"mode":"numbers","valid":17,"missing":1,"excluded":2,"minimum":-4,"maximum":-4,"mean":-4,"histogram":[{"lower":-4,"upper":-4,"count":17}]}}`)
	constant := g.profileBinRules(0)
	if len(constant) != 1 || constant[0].Op != "eq" || constant[0].Value != "-4" || g.overview.profile.excluded != 2 {
		t.Fatalf("constant column was not an equality: %+v", constant)
	}
}

func TestScienceGridAnalysisNoIncompleteHistogram(t *testing.T) {
	for _, malformed := range [][]datasession.ProfileBin{
		{{Lower: 1, Upper: 3, Count: 1}, {Lower: 4, Upper: 8, Count: 7}},
		{{Lower: 1, Upper: 8, Count: 7}},
		{{Lower: 1, Upper: 8, Count: -1}},
		{{Lower: 2, Upper: 8, Count: 8}},
	} {
		var m gridMatchedProfile
		m.minimum, m.maximum, m.valid, m.hasRange = 1, 8, 8, true
		m.histogram(malformed)
		if len(m.bins) > 0 {
			t.Fatalf("partial histogram presented as complete: %+v", m.bins)
		}
	}
}

// Named rows, a descending result and a key outside the column window force
// all three session operations to agree on original source positions.
func TestScienceGridAnalysisRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs grid analysis against Rscript")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(tab *scienceTableTab, req datasession.Request) {
		t.Helper()
		a.sendScienceTo(p, req, tab)
		h.settleChain()
		if p.science.busy || p.science.client == nil || tab != nil && (tab.grid.stale || tab.page != tab.grid.page) {
			t.Fatalf("R %s did not settle: %s", req.Op, p.science.console)
		}
	}
	send(nil, datasession.Request{Op: "execute", Code: `jb_analysis <- data.frame(
  group = c("B", rep("A", 6), "B", "A", "A"),
  score = c(999, 1:6, -999, 7, 100),
  key = c("K", "K", "x", "y", "K", "z", "q", "r", "s", "K"),
  row.names = sprintf("case-%02d", 1:10))`})
	base := datasession.Request{Op: "table", Name: "jb_analysis", ColumnLimit: 2, Limit: 3, SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}}}
	send(nil, base)
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || !slices.Equal(tab.page.SourceRows, []int{10, 9, 7}) || !slices.Equal(tab.page.RowNames, []string{"case-10", "case-09", "case-07"}) {
		t.Fatalf("unexpected source positions for the sorted page: %s", p.science.console)
	}
	g := &tab.grid
	g.overview.open = true
	g.overview.showProfile(g, 1)
	view := g.overview.profile
	view.scope = gridProfileScopeMatches
	view.displaySessionProfile(g.sessionProfile(view.scope))
	req, ok := g.columnProfileRequest()
	if !ok {
		t.Fatal("could not open the matching profile")
	}
	a.postGridAnalysis(p, tab, req)
	h.settleChain()
	if view.loading || view.failed || view.rows != 8 || view.mean != 16 || len(view.bins) != 5 ||
		view.bins[0].count != 7 || view.bins[4].count != 1 || !g.outlierCell(0, 2) || g.outlierCell(1, 2) {
		t.Fatalf("unexpected matching R profile: %+v", view.gridColumnProfile)
	}
	send(tab, g.newColumnRangeRequest(&g.scaleRead, 2))
	if g.scale == nil || g.scale.minimum != -999 || g.scale.maximum != 999 || g.scale.valid != 10 || g.scale.rows != 10 {
		t.Fatalf("filtered rows moved the source scale: %+v", g.scale)
	}
	g.overview.showDuplicates(g)
	g.overview.compareDuplicates(g, gridProfileScopeMatches, []int{3})
	req, ok = g.duplicateGroupsRequest()
	if !ok {
		t.Fatal("could not start the matching duplicate scan")
	}
	a.postGridAnalysis(p, tab, req)
	h.settleChain()
	scan := g.overview.duplicateScan
	if scan == nil || scan.rows != 8 || scan.groups != 1 || len(scan.lists) != 1 || !slices.Equal(scan.lists[0], []int{2, 5, 10}) {
		t.Fatalf("wrong source positions for the matching business key: %+v", scan)
	}
	scan.expand(g.page, 0)
	req, ok = g.locateSourceRecord(scan.expanded, 1)
	if !ok || req.SourceRow != 5 {
		t.Fatal("source row 5 outside the visible window should trigger a read")
	}
	send(tab, req)
	if !slices.Equal(g.page.SourceRows, []int{5, 6, 7}) || g.currentRow() != 0 || !g.selected.Has(0) || g.Cell(0, 2) != "4" {
		t.Fatalf("source row 5 was not selected: %+v", g.page)
	}
	undo, ok := g.undoFilterRequest()
	if !ok || !sameGridQuery(undo, base) {
		t.Fatal("source jump lost the previous sort and filters")
	}
	send(tab, undo)
	if !slices.Equal(g.page.SourceRows, []int{10, 9, 7}) || !sameGridQuery(g.request, base) || g.scale == nil || g.scale.maximum != 999 {
		t.Fatal("undo did not restore the sorted, filtered page")
	}
}

func TestScienceGridAnalysisOutlierRecords(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(2)
	g.frozenRow = 1
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, analysisScoreReply)
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if !g.outlierCell(0, 2) || g.outlierCell(0, 0) || g.frozenLocal() != 0 || !g.columnFrozen(2) {
		t.Fatal("pinning the source row and its score changed the outlier mark")
	}
	open := i18n.Shared(g.language, "desktop.science.grid.analysis.showOutlier")
	analysisClick(t, d, open)
	p := g.overview.profile
	if p.outliers == nil || !slices.Equal(p.outliers.rows, []int{19}) {
		t.Fatal("missing matching outlier positions")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.backToProfile"))
	if p.outliers != nil || !g.outlierCell(0, 2) || len(f.sent) != 1 {
		t.Fatal("closing row details changed or repeated the analysis")
	}
	analysisClick(t, d, open)
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.analysis.locate", map[string]string{"row": "19"}))
	if g.overview.open || g.active != 2 || g.currentRow() != 0 || !g.selected.Has(0) || len(f.sent) != 1 || g.request.SortColumn != 2 {
		t.Fatal("a loaded outlier was not selected in place")
	}
}

func TestScienceGridAnalysisOutlierJumpAndIdentity(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	start := g.page
	before := gridQuerySnapshot(g.request)
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	f.reply(t, d, strings.Replace(analysisScoreReply, `"outsideRows":[19]`, `"outsideRows":[3]`, 1))
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.analysis.showOutlier"))
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.analysis.jumpSource", map[string]string{"row": "3"}))
	if len(f.sent) != 2 || f.sent[1].SourceRow != 3 || f.sent[1].SourceColumn != 2 || g.page != start || !sameGridQuery(g.request, before) {
		t.Fatalf("bad source jump: %+v", f.sent)
	}
	req := f.sent[1]
	wire, err := json.Marshal(req)
	if err != nil || strings.Contains(strings.ToLower(string(wire)), "sourcecolumn") {
		t.Fatalf("the focus target reached the session: %s (%v)", wire, err)
	}
	reply, _ := scoreTable([]int{7, 4}, 20, 20, nil)
	reply.Offset, reply.SourceRows = 2, []int{3, 4}
	f.tab.receivePage(reply, req)
	g.acceptArrivedPage(f.tab, i18n.English)
	if g.active != 2 || g.currentRow() != 0 || !g.selected.Has(0) || g.request.SourceColumn != 0 || f.tab.request.SourceColumn != 0 || g.Cell(0, 2) != "100" {
		t.Fatal("outlier jump did not land on the requested score cell")
	}
	other := scoreAnalysisGrid(i18n.English, false)
	old := other.tab.page
	changed := *reply
	changed.SourceRows = []int{11, 4}
	other.tab.receivePage(&changed, req)
	other.tab.grid.acceptArrivedPage(other.tab, i18n.English)
	if other.tab.page != old || other.tab.grid.page != old || !other.tab.grid.stale || !sameGridQuery(other.tab.request, before) {
		t.Fatal("a shifted position replaced the accepted page")
	}
	replaced := scoreAnalysisGrid(i18n.English, false)
	snapshot := replaced.tab.page
	changed = *reply
	snapshot.DrillToken, changed.DrillToken = "source A", "source B"
	replaced.tab.receivePage(&changed, req)
	replaced.tab.grid.acceptArrivedPage(replaced.tab, i18n.English)
	if replaced.tab.page != snapshot || !replaced.tab.grid.stale {
		t.Fatal("a matching position in a different snapshot was accepted")
	}
}

// A complete window can still contain rounded cells. The explicit matching
// scope uses the session's stored values even when both labels are identical.
func TestScienceGridAnalysisCompletePageUsesStoredValues(t *testing.T) {
	table, req := scoreTable([]int{0, 0}, 2, 2, nil)
	f := newAnalysisGrid(table, req, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	if len(f.sent) > 0 || len(g.overview.profile.bins) != 1 {
		t.Fatal("opening a complete window should keep the local summary")
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeMatches))
	if len(f.sent) != 1 || f.sent[0].Op != "columnProfile" {
		t.Fatalf("full matching read: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":true,"columnProfile":{"column":2,"rows":2,"mode":"numbers","valid":2,"missing":0,"minimum":1,"maximum":1.0000000000000002,"mean":1,"histogram":[{"lower":1,"upper":1.0000000000000002,"count":2}]}}`)
	rules := g.profileBinRules(0)
	if len(rules) != 1 || rules[0].Op != "between" || rules[0].Upper != "1.0000000000000002" {
		t.Fatalf("distinct stored endpoints collapsed to the displayed values: %+v", rules)
	}
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeLoaded))
	if g.overview.profile.maximum != 1 || len(f.sent) != 1 {
		t.Fatal("the stored-value summary replaced the local one")
	}
}

func TestScienceGridAnalysisDeferredScopeRead(t *testing.T) {
	f := scoreAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	f.inspectColumn(t, d, "score")
	analysisClick(t, d, gridProfileScopeLabel(g.language, gridProfileScopeSource))
	if len(f.sent) != 1 || !g.overview.profile.loading {
		t.Fatal("scope change sent a second request while the matching summary was pending")
	}
	f.reply(t, d, analysisScoreReply)
	if len(f.sent) != 2 || len(f.sent[1].Filters) != 0 || !g.overview.profile.loading || g.outlierCell(0, 2) {
		t.Fatal("the queued source summary was dropped or replaced by the matching summary")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.back"))
	f.reply(t, d, analysisScoreReply)
	if g.overview.profile != nil || len(f.sent) != 2 || g.outlierCell(0, 2) {
		t.Fatal("a late result reopened statistics or left stale marks")
	}
}

func TestScienceGridAnalysisRareCounts(t *testing.T) {
	for n, want := range map[int]string{0: "0%", 1: "<0.1%", 50000: "50%", 99999: ">99.9%", 100000: "100%"} {
		if got := gridProfilePercent(n, 100000); got != want {
			t.Errorf("%d of 100000 was reported as %s, want %s", n, got, want)
		}
	}
}

func TestScienceGridAnalysisFrequencyRanks(t *testing.T) {
	page := &datasession.Table{Columns: []datasession.Column{{Type: "character"}}}
	for _, value := range []string{"z", "y", "x", "w", "v", "u", "t", "v", "u", "t", "v", "u", "t", "t", "w", "x"} {
		page.Rows = append(page.Rows, []*string{&value})
	}
	p := profileGridColumn(page, 0, gridProfileValues)
	if p.distinct != 7 || len(p.bins) != 5 || p.bins[4].others != 3 || p.bins[4].count != 4 {
		t.Fatalf("omitted categories were not counted: %+v", p.bins)
	}
	for i, want := range []string{"t", "v", "u", "x"} {
		if p.bins[i].value != want || p.bins[i].count != []int{4, 3, 3, 2}[i] {
			t.Fatalf("frequency ties did not preserve first occurrence: %+v", p.bins)
		}
	}
}

// The interval 1.5 * IQR overflows, but the lower fence of the first
// column and the upper fence of its mirror still lie inside binary64.
func TestScienceGridAnalysisExtremeFences(t *testing.T) {
	for _, sign := range []float64{1, -1} {
		page := &datasession.Table{Columns: []datasession.Column{{Type: "numeric"}}}
		for _, fraction := range []float64{-1, .2, .2, .2, .7, .95, .95, .95, 1} {
			text := profileNumberText(sign * fraction * math.MaxFloat64)
			page.Rows = append(page.Rows, []*string{&text})
		}
		p := profileGridColumn(page, 0, gridProfileNumbers)
		bound := p.lowerFence
		if sign < 0 {
			bound = -p.upperFence
		}
		if !p.fences || len(p.outside) != 1 || len(p.marked) != len(page.Rows) || !p.marked[0] ||
			math.IsInf(p.upperFence, 0) || math.IsInf(p.lowerFence, 0) || math.Abs(bound/math.MaxFloat64+0.925) > 1e-14 {
			t.Fatalf("extreme column lost its first outlier: %+v", p)
		}
	}
}

func TestScienceGridAnalysisHistogramAcrossZero(t *testing.T) {
	// R uses low + span * (1:4 / 5) for finite spans, with an inclusive
	// upper endpoint only on the last interval.
	var p gridColumnProfile
	p.summarizeNumbers([]float64{-3, -2, -1, 0, 1, 2})
	if len(p.bins) != 5 {
		t.Fatalf("got %d bins", len(p.bins))
	}
	for i, count := range []int{1, 1, 1, 1, 2} {
		bin := p.bins[i]
		if bin.lower != float64(i-3) || bin.upper != float64(i-2) || bin.count != count {
			t.Fatalf("interval %d = %+v, want %d…%d with %d rows", i, bin, i-3, i-2, count)
		}
	}
}
