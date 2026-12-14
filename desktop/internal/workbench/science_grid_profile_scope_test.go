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

func netAmountColumn(n, columnOffset int) *datasession.Table {
	ten, thirty := "10", "30"
	pattern := []*string{&ten, nil, &thirty, &ten}
	rows := make([][]*string, n)
	for i := range rows {
		cell := pattern[i%4]
		if cell == nil {
			rows[i] = []*string{nil}
			continue
		}
		rows[i] = []*string{cell}
	}
	source := n
	return &datasession.Table{
		Name: "demo", Total: n, SourceTotal: &source, TotalColumns: 3, ColumnOffset: columnOffset,
		Columns: []datasession.Column{{Name: "净 额", Type: "numeric", Label: "Net amount"}},
		Rows:    rows,
	}
}

func wideValuePage(column int) *datasession.Table {
	rows := make([][]*string, 100)
	for i := range rows {
		value := strconv.Itoa(1000*column + i + 1)
		rows[i] = []*string{&value}
	}
	return &datasession.Table{
		Name: "wide", Total: 120, TotalColumns: 65, ColumnOffset: column - 1,
		Columns: []datasession.Column{{Name: "c" + strconv.Itoa(column), Type: "integer"}},
		Rows:    rows,
	}
}

func wantPageProfile(t *testing.T, p *gridProfileView, valid, missing int) {
	t.Helper()
	if p == nil || p.gridColumnProfile == nil || p.loading || p.failed || p.unavailable || p.scope != gridProfileScopeLoaded ||
		p.valid != valid || p.missing != missing || p.minimum != 10 || p.maximum != 30 || p.mean != 50.0/3 {
		t.Fatalf("page summary valid=%d missing=%d min=%v max=%v mean=%v scope=%d", p.valid, p.missing, p.minimum, p.maximum, p.mean, p.scope)
	}
}

func TestScienceGridProfileWholeTable(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		heading, line := gridProfileWholeHeading(lang), gridProfileWholeLine(lang, gridProfileScopeSource, 120, 90, 30)
		if heading == "" || !strings.Contains(line, "120") {
			t.Fatalf("%v whole-table label heading %q line %q", lang, heading, line)
		}
	}

	page := gridProfileFixture()
	all := page.Rows
	page.Rows = all[:100]
	source := 120
	page.SourceTotal = &source
	a, tab := openScoreGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: 30})
	g := &tab.grid
	g.overview.showProfile(g, 2)
	wantPageProfile(t, g.overview.profile, 75, 25)
	failed, remote := g.prepareWholeProfile(false)
	if !remote || failed.Limit != 120 || failed.Offset != 0 || failed.ColumnOffset != 2 || failed.ColumnLimit != 1 ||
		failed.Query != "" || len(failed.Filters) != 0 || !failed.Silent || !failed.StableOnly || failed.ProfileToken == 0 {
		t.Fatalf("source read: %+v", failed)
	}
	g.armWholeProfile(failed)
	held := g.page
	a.receiveScienceFor(a.project, failed, datasession.Response{Error: "unavailable", Output: "secret"}, nil, tab)
	if !g.overview.profile.wholeFailed || g.overview.profile.whole != nil || g.overview.profile.loading || g.page != held || len(g.page.Rows) != 100 || a.project.science.console != "" {
		t.Fatal("failed source summary changed the page or the console")
	}
	wantPageProfile(t, g.overview.profile, 75, 25)

	again, remote := g.prepareWholeProfile(false)
	if !remote || again.ProfileToken == failed.ProfileToken {
		t.Fatal("retry reused the failed token")
	}
	g.armWholeProfile(again)
	g.overview.showProfile(g, 1)
	group := g.overview.profile
	a.receiveScienceFor(a.project, again, datasession.Response{OK: true, Table: netAmountColumn(120, 2), Output: "secret"}, nil, tab)
	if g.overview.profile != group || group.whole != nil || group.mode != gridProfileValues || group.valid != 100 || a.project.science.console != "" || g.page != held {
		t.Fatal("late source summary covered the new column")
	}

	g.overview.showProfile(g, 2)
	read, remote := g.prepareWholeProfile(false)
	if !remote {
		t.Fatal("source column was treated as already loaded")
	}
	g.armWholeProfile(read)
	if err := tab.receiveProfile(read, datasession.Response{OK: true, Table: netAmountColumn(2, 2)}); err != nil || !g.overview.profile.wholeUnavailable || g.overview.profile.whole != nil {
		t.Fatal("a short source page was used as the whole table")
	}
	wantPageProfile(t, g.overview.profile, 75, 25)

	g.overview.showProfile(g, 2)
	read, remote = g.prepareWholeProfile(false)
	g.armWholeProfile(read)
	if err := tab.receiveProfile(read, datasession.Response{OK: true, Table: netAmountColumn(120, 2)}); err != nil {
		t.Fatal(err)
	}
	whole := g.overview.profile.whole
	if whole == nil || whole.valid != 90 || whole.missing != 30 || whole.rows != 120 || g.overview.profile.wholeScope != gridProfileScopeSource || g.page != held || len(held.Rows) != 100 {
		t.Fatalf("first page whole table: %+v", whole)
	}
	wantPageProfile(t, g.overview.profile, 75, 25)
	if _, remote = g.chooseProfileScope(gridProfileScopeSource, false); remote || g.overview.profile.valid != 90 || g.overview.profile.missing != 30 || len(g.page.Rows) != 100 {
		t.Fatal("source scope read the column again or replaced the page")
	}
	if _, remote = g.chooseProfileScope(gridProfileScopeLoaded, false); remote {
		t.Fatal("loaded scope issued a read")
	}
	wantPageProfile(t, g.overview.profile, 75, 25)
	if g.overview.profile.whole == nil || g.overview.profile.whole.valid != 90 || g.overview.profile.whole.missing != 30 {
		t.Fatal("returning to the page dropped the source summary")
	}

	last := gridProfileFixture()
	last.Rows = all[100:]
	last.Offset = 100
	last.SourceTotal = &source
	tab.receivePage(last, datasession.Request{Op: "table", Name: last.Name, Limit: 100, Offset: 100, ColumnLimit: 30})
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 2)
	wantPageProfile(t, g.overview.profile, 15, 5)
	read, remote = g.prepareWholeProfile(false)
	if !remote || read.Offset != 0 || read.Limit != 120 || g.request.Offset != 100 {
		t.Fatalf("last page read: %+v request offset %d", read, g.request.Offset)
	}
	g.armWholeProfile(read)
	if err := tab.receiveProfile(read, datasession.Response{OK: true, Table: netAmountColumn(120, 2)}); err != nil {
		t.Fatal(err)
	}
	if g.overview.profile.whole == nil || g.overview.profile.whole.valid != 90 || g.overview.profile.whole.missing != 30 || len(g.page.Rows) != 20 || g.page.Offset != 100 {
		t.Fatalf("last page kept the source summary: %+v", g.overview.profile.whole)
	}
	wantPageProfile(t, g.overview.profile, 15, 5)

	full := gridProfileFixture()
	full.SourceTotal = &source
	tab.receivePage(full, datasession.Request{Op: "table", Name: full.Name, Limit: 250, ColumnLimit: 30})
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 2)
	wantPageProfile(t, g.overview.profile, 90, 30)
	if _, remote = g.prepareWholeProfile(false); remote || g.overview.profile.whole == nil || g.overview.profile.whole.valid != 90 || g.overview.profile.whole.missing != 30 {
		t.Fatal("a page that already holds the source table issued a read")
	}

	big := gridProfileFixture()
	big.Rows = all[:100]
	big.Total = 2000
	bigSource := 2000
	big.SourceTotal = &bigSource
	tab.receivePage(big, datasession.Request{Op: "table", Name: big.Name, Limit: 100, ColumnLimit: 30})
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 2)
	if _, remote = g.prepareWholeProfile(false); remote || !g.overview.profile.wholeUnavailable || g.overview.profile.whole != nil || g.overview.profile.valid != 75 {
		t.Fatal("a 2000-row source was estimated from the first page")
	}
	g.overview.showProfile(g, 2)
	if _, remote = g.prepareWholeProfile(true); remote || !g.overview.profile.wholeUnavailable {
		t.Fatal("SAS source above one read was requested")
	}
	sas := gridProfileFixture()
	sas.Rows = all[:100]
	sas.Total = 501
	sasSource := 501
	sas.SourceTotal = &sasSource
	tab.receivePage(sas, datasession.Request{Op: "table", Name: sas.Name, Limit: 100, ColumnLimit: 30})
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 2)
	if _, remote = g.prepareWholeProfile(true); remote || !g.overview.profile.wholeUnavailable || g.overview.profile.valid != 75 {
		t.Fatal("SAS source of 501 rows was requested")
	}

	filtered := gridProfileFixture()
	filtered.Rows = all[:100]
	tab.receivePage(filtered, datasession.Request{
		Op: "table", Name: filtered.Name, Limit: 100, ColumnLimit: 30,
		Filters: []datasession.Filter{{Column: 2, Op: "gte", Values: []string{"0"}}},
	})
	g.accept(tab.page, tab.request, i18n.English)
	g.overview.showProfile(g, 2)
	if _, remote = g.prepareWholeProfile(false); remote || g.overview.profile.whole != nil || g.overview.profile.wholeUnavailable || len(g.request.Filters) != 1 {
		t.Fatal("a filtered page opened a source-table summary")
	}
}

func TestScienceGridProfileWideMinimum(t *testing.T) {
	g := &scienceGrid{}
	for _, column := range []int{1, 31, 1} {
		page := wideValuePage(column)
		g.accept(page, datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: 30, ColumnOffset: page.ColumnOffset}, i18n.English)
		g.overview.showProfile(g, 0)
		want := float64(1000*column + 1)
		if g.overview.profile == nil || g.overview.profile.minimum != want || g.overview.profile.valid != 100 || g.overview.profile.missing != 0 {
			t.Fatalf("column %d minimum %v valid %d missing %d", column, g.overview.profile.minimum, g.overview.profile.valid, g.overview.profile.missing)
		}
	}
}

func TestScienceGridProfileWholeView(t *testing.T) {
	page := gridProfileFixture()
	page.Rows = page.Rows[:100]
	a, tab := openScoreGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: 30})
	a.project.science.client = new(datasession.Client)
	g := &tab.grid
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 760, Height: 548}), nil)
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
	click(i18n.Shared(i18n.English, "desktop.science.grid.overview"))
	must(driver.Type("net"))
	must(driver.Pump())
	click(i18n.Shared(i18n.English, "desktop.science.grid.profile.open"))
	var source datasession.Request
	profiles := 0
	for _, req := range sent {
		switch req.Op {
		case "table":
			source = req
		case "columnProfile":
			profiles++
			if req.Code != "" || req.ProfileColumn != 3 || req.Limit != 0 || req.Offset != 0 {
				t.Fatalf("column profile request: %+v", req)
			}
		default:
			t.Fatalf("unexpected profile request %s", req.Op)
		}
	}
	if profiles != 1 || source.Op != "table" || source.Limit != 120 || source.ColumnOffset != 2 || source.ColumnLimit != 1 || !source.Silent || len(g.page.Rows) != 100 {
		t.Fatalf("source read from the first page: %+v rows %d", sent, len(g.page.Rows))
	}
	pageNote := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.scope", map[string]string{"rows": "100"})
	if !strings.Contains(rendered(), pageNote) || !strings.Contains(rendered(), profileShare(25, 100)) || !strings.Contains(rendered(), "16.6667") {
		t.Fatalf("page statistics hidden while the source table loads:\n%s", rendered())
	}
	if err := tab.receiveProfile(source, datasession.Response{OK: true, Table: netAmountColumn(120, 2)}); err != nil {
		t.Fatal(err)
	}
	must(driver.Paint())
	line := gridProfileWholeLine(i18n.English, gridProfileScopeSource, 120, 90, 30)
	flat := strings.Join(strings.Fields(rendered()), " ")
	if g.overview.profile.whole == nil || g.overview.profile.valid != 75 || g.overview.profile.missing != 25 ||
		g.overview.profile.whole.valid != 90 || g.overview.profile.whole.missing != 30 || len(g.page.Rows) != 100 ||
		!strings.Contains(rendered(), gridProfileWholeHeading(i18n.English)) || !strings.Contains(flat, strings.Join(strings.Fields(line), " ")) ||
		!strings.Contains(rendered(), profileShare(30, 120)) || !strings.Contains(rendered(), profileShare(25, 100)) ||
		!strings.Contains(rendered(), pageNote) {
		t.Fatalf("first page did not show the source table apart from the page:\n%s", rendered())
	}
}
