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
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scoreTable(indexes []int, total, source int, filters []datasession.Filter) (*datasession.Table, datasession.Request) {
	groups := []string{"A", "B", "A", "B", "A", "B", "A", "B"}
	scores := []string{"1", "2", "3", "4", "5", "6", "7", "100"}
	if indexes == nil {
		indexes = []int{0, 1, 2, 3, 4, 5, 6, 7}
	}
	if total == 0 {
		total = len(indexes)
	}
	if source == 0 {
		source = 8
	}
	rows := make([][]*string, len(indexes))
	for i, at := range indexes {
		group, score := groups[at], scores[at]
		rows[i] = []*string{&group, &score}
	}
	page := &datasession.Table{
		Name: "jb", QueryVersion: 1, Total: total, SourceTotal: &source, TotalColumns: 2,
		Columns: []datasession.Column{
			{Name: "group", Type: "factor"},
			{Name: "score", Type: "numeric", Label: "评分"},
		},
		Rows: rows,
	}
	return page, datasession.Request{Op: "table", Name: "jb", Limit: 100, ColumnLimit: 30, Filters: filters}
}

func scoreColumn(values []string, total, source int) *datasession.Table {
	rows := make([][]*string, len(values))
	for i, value := range values {
		value := value
		rows[i] = []*string{&value}
	}
	return &datasession.Table{
		Name: "jb", QueryVersion: 1, Total: total, SourceTotal: &source, TotalColumns: 2, ColumnOffset: 1,
		Columns: []datasession.Column{{Name: "score", Type: "numeric", Label: "评分"}},
		Rows:    rows,
	}
}

func openScoreGrid(page *datasession.Table, req datasession.Request) (*App, *scienceTableTab) {
	project := &project{}
	a := &App{project: project, systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	tab := &scienceTableTab{member: scienceTableMember + "1"}
	project.science.tables.open = map[string]*scienceTableTab{tab.member: tab}
	tab.receivePage(page, req)
	tab.grid.accept(tab.page, tab.request, i18n.English)
	return a, tab
}

func wantScoreProfile(t *testing.T, p *gridProfileView, rows int, mean float64) {
	t.Helper()
	if p == nil || p.gridColumnProfile == nil || p.loading || p.failed || p.unavailable || p.rows != rows || p.valid != rows || p.mean != mean {
		t.Fatalf("profile rows=%d valid=%d mean=%v loading=%v failed=%v unavailable=%v, want rows=%d mean=%v",
			p.rows, p.valid, p.mean, p.loading, p.failed, p.unavailable, rows, mean)
	}
}

func TestScienceGridProfileScopes(t *testing.T) {
	full, fullReq := scoreTable(nil, 0, 0, nil)
	a, tab := openScoreGrid(full, fullReq)
	g := &tab.grid
	g.overview.showProfile(g, 1)
	wantScoreProfile(t, g.overview.profile, 8, 16)
	if _, remote := g.chooseProfileScope(gridProfileScopeMatches, false); remote {
		t.Fatal("all matches requested a read of a complete page")
	}
	if _, remote := g.chooseProfileScope(gridProfileScopeSource, false); remote {
		t.Fatal("source requested a read of the unfiltered page")
	}
	wantScoreProfile(t, g.overview.profile, 8, 16)

	filtered, filteredReq := scoreTable([]int{0, 2, 4, 6}, 4, 8, []datasession.Filter{{Column: 1, Op: "in", Values: []string{"A"}}})
	tab.receivePage(filtered, filteredReq)
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 1)
	wantScoreProfile(t, g.overview.profile, 4, 4)
	if _, remote := g.chooseProfileScope(gridProfileScopeMatches, false); remote {
		t.Fatal("filtered page already holds every match")
	}
	wantScoreProfile(t, g.overview.profile, 4, 4)
	before := slices.Clone(g.request.Filters)
	sourceReq, remote := g.chooseProfileScope(gridProfileScopeSource, false)
	if !remote || !g.overview.profile.loading || sourceReq.ProfileToken == 0 || sourceReq.Query != "" || len(sourceReq.Filters) != 0 ||
		sourceReq.SortColumn != 0 || sourceReq.ColumnOffset != 1 || sourceReq.ColumnLimit != 1 || sourceReq.Limit != 8 || sourceReq.Offset != 0 ||
		!sourceReq.Silent || !sourceReq.StableOnly || sourceReq.Op != "table" || sourceReq.CatalogToken != 0 || sourceReq.ScrollRows {
		t.Fatalf("source read: %+v", sourceReq)
	}
	if !reflect.DeepEqual(g.request.Filters, before) || g.page != tab.page || len(g.page.Rows) != 4 {
		t.Fatal("preparing the source summary changed the filtered grid")
	}
	values := []string{"1", "2", "3", "4", "5", "6", "7", "100"}
	if reason := tab.receiveProfile(sourceReq, datasession.Response{OK: true, Table: scoreColumn(values, 8, 8), Output: "secret"}); reason != nil {
		t.Fatal(reason)
	}
	wantScoreProfile(t, g.overview.profile, 8, 16)
	if g.page != tab.page || len(g.page.Rows) != 4 || !reflect.DeepEqual(g.request.Filters, before) {
		t.Fatal("source summary replaced the filtered page")
	}

	late, remote := g.chooseProfileScope(gridProfileScopeSource, false)
	if !remote || late.ProfileToken == sourceReq.ProfileToken {
		t.Fatal("second source read reused the finished token")
	}
	if _, remote = g.chooseProfileScope(gridProfileScopeMatches, false); remote {
		t.Fatal("returning to matches issued a read")
	}
	wantScoreProfile(t, g.overview.profile, 4, 4)
	a.receiveScienceFor(a.project, late, datasession.Response{OK: true, Table: scoreColumn(values, 8, 8), Output: "secret"}, nil, tab)
	wantScoreProfile(t, g.overview.profile, 4, 4)
	if a.project.science.console != "" || a.project.science.log != "" || g.page != tab.page {
		t.Fatal("a late source summary was published")
	}

	again, remote := g.chooseProfileScope(gridProfileScopeSource, false)
	if !remote {
		t.Fatal("source became local without the unfiltered rows")
	}
	g.overview.showProfile(g, 0)
	group := g.overview.profile
	a.receiveScienceFor(a.project, again, datasession.Response{OK: true, Table: scoreColumn(values, 8, 8)}, nil, tab)
	if g.overview.profile != group || group.rows != 4 || group.mode != gridProfileValues || group.mean != 0 || len(group.bins) != 1 || group.bins[0].value != "A" {
		t.Fatalf("old score summary replaced the group column: %+v", group.gridColumnProfile)
	}
	if !group.armCategory(0) {
		t.Fatal("category A did not preview a condition")
	}
	rule, ok := group.categoryRule()
	if !ok || rule.Column != 1 || rule.Op != "in" || !slices.Equal(rule.Values, []string{"A"}) {
		t.Fatalf("condition: %+v", rule)
	}
	group.cancelCategoryPreview()
	if group.preview != -1 || !reflect.DeepEqual(g.request.Filters, before) || g.page != tab.page || g.selected.Len() != 0 {
		t.Fatal("cancel changed the grid")
	}
	if group.armCategory(1) || g.overview.profile.armCategory(-1) {
		t.Fatal("armed a category that is not in the frequency list")
	}

	g.overview.showProfile(g, 1)
	if g.overview.profile.armCategory(0) {
		t.Fatal("a numeric bin previewed a category condition")
	}
}

func TestScienceGridProfileScopeReads(t *testing.T) {
	partial, req := scoreTable([]int{0, 1}, 8, 8, nil)
	a, tab := openScoreGrid(partial, req)
	g := &tab.grid
	g.overview.showProfile(g, 1)
	wantScoreProfile(t, g.overview.profile, 2, 1.5)
	matches, remote := g.chooseProfileScope(gridProfileScopeMatches, false)
	if !remote || matches.Limit != 8 || len(matches.Filters) != 0 || matches.ColumnOffset != 1 || !g.overview.profile.loading {
		t.Fatalf("matches read: %+v", matches)
	}
	if _, remote = g.chooseProfileScope(gridProfileScopeLoaded, false); remote {
		t.Fatal("loaded scope issued a read")
	}
	wantScoreProfile(t, g.overview.profile, 2, 1.5)
	a.receiveScienceFor(a.project, matches, datasession.Response{OK: true, Table: scoreColumn([]string{"1", "2", "3", "4", "5", "6", "7", "100"}, 8, 8)}, nil, tab)
	wantScoreProfile(t, g.overview.profile, 2, 1.5)

	wide, wideReq := scoreTable([]int{0, 1}, 2000, 2000, nil)
	tab.receivePage(wide, wideReq)
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 1)
	if _, remote = g.chooseProfileScope(gridProfileScopeSource, false); remote || !g.overview.profile.unavailable || g.overview.profile.mean != 0 || len(g.page.Rows) != 2 {
		t.Fatal("a 2000-row source was estimated from the loaded window")
	}
	narrow, narrowReq := scoreTable([]int{0, 1}, 600, 600, nil)
	tab.receivePage(narrow, narrowReq)
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 1)
	if _, remote = g.chooseProfileScope(gridProfileScopeSource, true); remote || !g.overview.profile.unavailable {
		t.Fatal("SAS source above one read was requested")
	}
	g.overview.showProfile(g, 1)
	read, remote := g.chooseProfileScope(gridProfileScopeSource, false)
	if !remote || read.Limit != 600 {
		t.Fatalf("R source read: %+v", read)
	}
	held := g.page
	a.receiveScienceFor(a.project, read, datasession.Response{Error: "unavailable", Output: "secret"}, nil, tab)
	if !g.overview.profile.failed || g.overview.profile.loading || g.page != held || len(g.page.Rows) != 2 || a.project.science.console != "" {
		t.Fatal("failed summary changed the grid or the console")
	}
	read, _ = g.chooseProfileScope(gridProfileScopeSource, false)
	a.receiveScienceFor(a.project, read, datasession.Response{OK: true, Table: scoreColumn([]string{"1", "2"}, 2, 600)}, nil, tab)
	if !g.overview.profile.unavailable || g.overview.profile.mean != 0 || g.page != held {
		t.Fatal("a short source page was treated as the whole table")
	}
}

func TestScienceGridProfileScopeView(t *testing.T) {
	full, fullReq := scoreTable(nil, 0, 0, nil)
	a, tab := openScoreGrid(full, fullReq)
	g := &tab.grid
	var sent []datasession.Request
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 760, Height: 548}), nil)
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
	rendered := func() string {
		t.Helper()
		var buf strings.Builder
		for _, line := range driver.Snapshot().Texts {
			buf.WriteString(line.Value)
			buf.WriteByte('\n')
		}
		return buf.String()
	}
	click := func(label string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				must(driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2))
				must(driver.Pump())
				return
			}
		}
		t.Fatalf("missing control %q\n%s", label, rendered())
	}
	must(driver.Pump())
	g.overview.open = true
	g.overview.showProfile(g, 1)
	// Pump leaves an idle window on the previous frame. The profile was
	// opened from the test, so paint it before reading the snapshot.
	must(driver.Paint())
	if !strings.Contains(rendered(), "16") {
		t.Fatalf("full score mean missing:\n%s", rendered())
	}
	click(gridProfileScopeLabel(i18n.English, gridProfileScopeSource))
	if len(sent) != 0 || g.overview.profile.mean != 16 || !strings.Contains(rendered(), "16") {
		t.Fatalf("source table mean missing from the snapshot:\n%s", rendered())
	}
	filtered, filteredReq := scoreTable([]int{0, 2, 4, 6}, 4, 8, []datasession.Filter{{Column: 1, Op: "in", Values: []string{"A"}}})
	tab.receivePage(filtered, filteredReq)
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.open = true
	g.overview.showProfile(g, 1)
	must(driver.Paint())
	if g.overview.profile.mean != 4 || strings.Contains(rendered(), "16") {
		t.Fatalf("filtered score mean:\n%s", rendered())
	}
	click(gridProfileScopeLabel(i18n.English, gridProfileScopeSource))
	if len(sent) != 1 || sent[0].ProfileToken == 0 || len(sent[0].Filters) != 0 || len(g.page.Rows) != 4 {
		t.Fatalf("source click: sent=%d page=%d", len(sent), len(g.page.Rows))
	}
	click(gridProfileScopeLabel(i18n.English, gridProfileScopeLoaded))
	wantScoreProfile(t, g.overview.profile, 4, 4)
	a.receiveScienceFor(a.project, sent[0], datasession.Response{OK: true, Table: scoreColumn([]string{"1", "2", "3", "4", "5", "6", "7", "100"}, 8, 8)}, nil, tab)
	must(driver.Paint())
	wantScoreProfile(t, g.overview.profile, 4, 4)
	if strings.Contains(rendered(), "16") || len(g.page.Rows) != 4 || len(g.request.Filters) != 1 {
		t.Fatal("late source response replaced the loaded summary")
	}

	tab.receivePage(full, fullReq)
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.open = true
	g.overview.showProfile(g, 0)
	must(driver.Paint())
	filters := append([]datasession.Filter(nil), g.request.Filters...)
	held := g.page
	must(driver.Key(gfx.KeyDown, 0))
	must(driver.Pump())
	rule, ok := g.overview.profile.categoryRule()
	if !ok || !reflect.DeepEqual(rule.Values, []string{"B"}) || len(sent) != 1 || !reflect.DeepEqual(g.request.Filters, filters) || g.page != held {
		t.Fatalf("selecting a category changed the grid or skipped the preview: %+v", rule)
	}
	click(i18n.Shared(i18n.English, "ui.cancel"))
	if g.overview.profile.preview != -1 || !reflect.DeepEqual(g.request.Filters, filters) || g.page != held || len(sent) != 1 {
		t.Fatal("cancel changed the grid")
	}
}
