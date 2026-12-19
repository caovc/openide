package workbench

import (
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// jb_wide from docs/development/openide-jetbrains-grid-demo.R. The
// dictionary spans both score columns but only the first is in the grid.
func gridCatalogFixture(lang i18n.Language) (*scienceTableTab, []datasession.Column) {
	columns := make([]datasession.Column, 65)
	for i := range columns {
		columns[i] = datasession.Column{Name: "v" + strconv.Itoa(i+1), Type: "integer"}
	}
	columns[1] = datasession.Column{Name: "score", Label: "基线分数", Type: "integer", Ambiguous: true}
	columns[64] = datasession.Column{Name: "score", Label: "随访分数", Type: "integer", Ambiguous: true}
	source := 8
	page := &datasession.Table{Name: "jb_wide", QueryVersion: 1, Total: 8, SourceTotal: &source, TotalColumns: 65, Columns: slices.Clone(columns[:6])}
	for n := 1; n <= page.Total; n++ {
		row := make([]*string, len(page.Columns))
		for i := range row {
			text := strconv.Itoa((i+1)*1000 + n)
			row[i] = &text
		}
		page.Rows = append(page.Rows, row)
	}
	tab := &scienceTableTab{}
	tab.receivePage(page, datasession.Request{Op: "table", Name: page.Name, ColumnLimit: len(page.Columns)})
	tab.grid.accept(tab.page, tab.request, lang)
	return tab, columns
}

func TestScienceGridCatalogOrdinal(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	g := &tab.grid
	cols[0].Label = "Batch #65"
	g.catalog.columns = cols
	o := &g.overview
	o.search.SetText("#66")
	o.filter(g, true)
	if len(o.matches) != 0 || o.filter(g, false) != -1 {
		t.Fatal("a missing ordinal must cache the empty result")
	}
	o.search.SetText("#65")
	if o.filter(g, false) != 0 || !slices.Equal(o.matches, []int{64}) {
		t.Fatal("a label intercepted a direct ordinal jump")
	}
}

func TestScienceGridCatalogSchema(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.Chinese)
	g, prev := &tab.grid, tab.page
	o := &g.overview
	o.search.SetText("score")
	o.filter(g, true)
	if !slices.Equal(o.matches, []int{1}) {
		t.Fatal("local search exposed an unloaded column")
	}
	req := g.catalogRequest()
	if req.Op != "schema" || !req.StableOnly || !req.Silent || req.Name != prev.Name || req.CatalogToken == 0 {
		t.Fatalf("unexpected schema request: %+v", req)
	}
	reply := datasession.Response{OK: true, Schema: cols}
	wrong := req
	wrong.PreviewID = "other"
	tab.receiveCatalog(wrong, reply)
	if g.catalog.columns != nil || g.catalog.token != req.CatalogToken {
		t.Fatal("another preview consumed the pending request")
	}
	tab.receiveCatalog(req, reply)
	if tab.page != prev || g.catalog.token != 0 || g.catalog.failed || g.stale || !slices.Equal(g.catalog.columns, cols) {
		t.Fatal("loading the schema changed the table or missed the reply")
	}
	for _, tc := range []struct {
		query string
		want  []int
	}{
		{"score", []int{1, 64}}, {"  SCORE ", []int{1, 64}},
		{"随访", []int{64}}, {"基线", []int{1}}, {"#65", []int{64}},
		{"#2", []int{1}}, {"#66", nil}, {"#0", nil},
	} {
		o.search.SetText(tc.query)
		o.filter(g, false)
		if !slices.Equal(o.matches, tc.want) || o.duplicates["score"] != 2 {
			t.Fatalf("search %q matched %v, want %v with duplicate markers", tc.query, o.matches, tc.want)
		}
	}
	if _, ok := g.catalogJump(65); ok {
		t.Fatal("accepted an out-of-range ordinal")
	}
	refreshed := *prev
	tab.receivePage(&refreshed, tab.request)
	g.accept(tab.page, tab.request, g.language)
	tab.receiveCatalog(req, reply)
	if g.catalog.columns != nil {
		t.Fatal("same-name refresh reused the previous dictionary")
	}
}

func TestScienceGridCatalogRowNames(t *testing.T) {
	old := &datasession.Table{Offset: 2, Rows: make([][]*string, 3), RowNames: []string{"c", "d", "e"}}
	next := &datasession.Table{Offset: 3, Rows: make([][]*string, 3), RowNames: []string{"d", "e", "f"}}
	if !gridCatalogRowNames(old, next) {
		t.Fatal("matching overlap rejected")
	}
	for _, names := range [][]string{nil, {"d"}, {"e", "d", "f"}} {
		next.RowNames = names
		if gridCatalogRowNames(old, next) {
			t.Fatal("accepted a different row identity")
		}
	}
}

func TestScienceGridCatalogStale(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	req := tab.grid.catalogRequest()
	tab.markStale()
	tab.receiveCatalog(req, datasession.Response{OK: true, Schema: cols})
	if !tab.grid.stale || tab.grid.catalog.columns != nil {
		t.Fatal("an execution invalidated this pending schema")
	}
	tab, cols = gridCatalogFixture(i18n.English)
	cols[1].Label = "随访分数"
	tab.receiveCatalog(tab.grid.catalogRequest(), datasession.Response{OK: true, Schema: cols})
	if !tab.grid.stale {
		t.Fatal("an ordinal with a changed label retained the old table identity")
	}
	tooWide := make([]datasession.Column, gridCatalogLimit+1)
	if gridCatalogMatches(tooWide, &datasession.Table{TotalColumns: len(tooWide), Columns: tooWide[:1]}) {
		t.Fatal("accepted a dictionary larger than the column safety limit")
	}
	for _, tc := range []struct {
		name   string
		change func(*datasession.Table)
	}{
		{"label", func(p *datasession.Table) { p.Columns[0].Label = "基线分数" }},
		{"ordinal", func(p *datasession.Table) { p.ColumnOffset = 1; p.Columns[0].Label = "基线分数" }},
		{"old bridge", func(p *datasession.Table) { p.QueryVersion = 0 }},
		{"rejected rule", func(p *datasession.Table) { p.RejectedColumns = []int{1} }},
		{"source size", func(p *datasession.Table) { n := 9; p.SourceTotal = &n }},
		{"partial rows", func(p *datasession.Table) { p.Rows = p.Rows[:7] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab, cols := gridCatalogFixture(i18n.English)
			g, prev := &tab.grid, tab.page
			tab.receiveCatalog(g.catalogRequest(), datasession.Response{OK: true, Schema: cols})
			req, ok := g.catalogJump(64)
			if !ok {
				t.Fatal("target column missing")
			}
			next := *prev
			next.Columns, next.ColumnOffset = slices.Clone(cols[64:]), 64
			next.Rows = make([][]*string, prev.Total)
			for i := range next.Rows {
				text := strconv.Itoa(65001 + i)
				next.Rows[i] = []*string{&text}
			}
			tc.change(&next)
			tab.receiveCatalog(req, datasession.Response{OK: true, Table: &next})
			if !g.stale || tab.page != prev || g.catalog.columns != nil {
				t.Fatal("an inconsistent jump replaced or kept using the original records")
			}
		})
	}
}

func gridCatalogPage(tab *scienceTableTab, dark bool, width int, send func(datasession.Request)) app.Config {
	a := &App{systemLanguage: tab.grid.language}
	a.theme, a.colors = lightLook()
	if dark {
		a.theme, a.colors = darkLook()
	}
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, &tab.grid, false, send)
	}})
	return ui.Configure(page, app.Config{Width: width, Height: 510})
}

// Exercise the native search field and the real keyboard navigation.
// Numbers and labels must distinguish identical display names at both widths.
func gridCatalogSelectFollowup(t *testing.T, d *app.Driver, g *scienceGrid, width int) string {
	t.Helper()
	if err := d.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
	o := &g.overview
	if !o.open || !slices.Equal(o.matches, []int{1, 64}) || o.fields.Selected() != 1 {
		t.Fatalf("expected the second score, got matches %v and selection %d", o.matches, o.fields.Selected())
	}
	duplicate := i18n.Shared(g.language, "desktop.science.grid.catalog.duplicate")
	count := 0
	for _, txt := range d.Snapshot().Texts {
		if txt.Value == duplicate {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("expected both duplicate markers, got %d", count)
	}
	label := i18n.SharedFormat(g.language, "desktop.science.grid.catalog.jump", map[string]string{"column": "65"})
	hit := gridScrollHit(t, d, label)
	r := hit.Bounds
	if hit.Disabled || r.X < 0 || r.Y < 0 || r.Width <= 0 || r.Height <= 0 || r.Right() > float32(width) || r.Y+r.Height > 510 {
		t.Fatalf("unreachable column jump: %+v", hit)
	}
	return label
}

func TestScienceGridCatalogRetry(t *testing.T) {
	const lang = i18n.English
	tab, cols := gridCatalogFixture(lang)
	g, prev := &tab.grid, tab.page
	var sent []datasession.Request
	cfg := gridCatalogPage(tab, false, 760, func(r datasession.Request) { sent = append(sent, r) })
	d, err := app.NewDriver(cfg, nil)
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
	must(d.Pump())
	gridFindClick(t, d, i18n.Shared(lang, "desktop.science.grid.overview"))
	must(d.Type("score"))
	must(d.Pump())
	if len(sent) != 0 {
		t.Fatal("typing requested session data")
	}
	load := i18n.SharedFormat(lang, "desktop.science.grid.catalog.load", map[string]string{"total": "65"})
	gridFindClick(t, d, load)
	if len(sent) != 1 || sent[0].Op != "schema" {
		t.Fatalf("schema requests: %+v", sent)
	}
	tab.receiveCatalog(sent[0], datasession.Response{Error: "offline"})
	must(d.Paint())
	if !g.catalog.failed || g.stale || tab.page != prev || g.overview.search.Text() != "score" {
		t.Fatal("a failed lookup replaced the original data or search")
	}
	gridFindClick(t, d, load)
	if len(sent) != 2 || sent[1].CatalogToken == sent[0].CatalogToken {
		t.Fatal("missing fresh retry token")
	}
	ok := datasession.Response{OK: true, Schema: cols}
	tab.receiveCatalog(sent[0], ok)
	if g.catalog.columns != nil || g.catalog.token != sent[1].CatalogToken {
		t.Fatal("late result consumed a retry")
	}
	tab.receiveCatalog(sent[1], ok)
	must(d.Paint())
	label := gridCatalogSelectFollowup(t, d, g, 760)
	must(d.Key(gfx.KeyEnter, 0))
	must(d.Pump())
	if len(sent) != 3 || sent[2].Op != "table" || sent[2].ColumnOffset != 64 || !sent[2].StableOnly || !sent[2].Silent {
		t.Fatalf("Enter did not target the follow-up score: %+v", sent)
	}
	tab.receiveCatalog(sent[2], datasession.Response{Interrupted: true})
	must(d.Paint())
	if !g.catalog.failed || g.stale || !slices.Equal(g.catalog.columns, cols) {
		t.Fatal("jump interruption dropped the dictionary")
	}
	gridFindClick(t, d, label)
	if len(sent) != 4 || sent[3].CatalogToken == sent[2].CatalogToken || sent[3].ColumnOffset != 64 || tab.page != prev {
		t.Fatalf("jump retry did not preserve the target: %+v", sent)
	}
}

func TestScienceGridCatalogContinuous(t *testing.T) {
	tab, cols := gridCatalogFixture(i18n.English)
	g := &tab.grid
	tab.receiveCatalog(g.catalogRequest(), datasession.Response{OK: true, Schema: cols})
	g.setContinuous(true)
	g.state.Scroll.Offset = 3 * g.rowHeight()
	req, ok := g.catalogJump(64)
	if !ok || req.Offset != 3 || req.ColumnOffset != 64 || req.ScrollRows {
		t.Fatalf("lost viewport anchor: %+v", req)
	}
	next := *tab.page
	next.Offset, next.ColumnOffset, next.Columns = 3, 64, cols[64:]
	next.Rows = nil
	for i := next.Offset; i < next.Total; i++ {
		text := strconv.Itoa(65001 + i)
		next.Rows = append(next.Rows, []*string{&text})
	}
	tab.receiveCatalog(req, datasession.Response{OK: true, Table: &next})
	g.accept(tab.page, tab.request, g.language)
	if g.page != &next || !g.continuous || g.active != 1 || g.currentRow() != 0 || g.scrollTopRow() != 3 || g.Cell(0, 1) != "65004" {
		t.Fatal("column jump lost the first visible record in continuous mode")
	}
}

func TestScienceGridCatalogRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the wide-table catalog with Rscript")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(tab *scienceTableTab, req datasession.Request) {
		t.Helper()
		a.sendScienceTo(p, req, tab)
		h.settleChain()
		if s.busy || s.client == nil || tab != nil && (tab.grid.catalog.failed || tab.grid.catalog.token != 0 || tab.grid.stale || tab.grid.page != tab.page) {
			t.Fatalf("R %s failed to settle for %q: %s", req.Op, req.Name, s.console)
		}
	}
	// Match jb_wide and add explicit row names to verify record identity.
	send(nil, datasession.Request{Op: "execute", Code: `jb_wide <- as.data.frame(lapply(1:65, function(i) i * 1000L + 1:8))
names(jb_wide) <- paste0("v", 1:65)
names(jb_wide)[c(2, 65)] <- "score"
attr(jb_wide[[2]], "label") <- "基线分数"
attr(jb_wide[[65]], "label") <- "随访分数"
row.names(jb_wide) <- sprintf("case-%02d", 1:8)`})
	rule := datasession.Filter{Column: 3, Op: "ge", Value: "3003"}
	first := datasession.Request{Op: "table", Name: "jb_wide", Offset: 1, Limit: 4, ColumnLimit: 5, Query: "00",
		SortColumn: 1, Descending: true, SortKeys: []datasession.SortKey{{Column: 4}},
		Filters: []datasession.Filter{rule}, FilterDraft: []datasession.Filter{rule, {Column: 5, Op: "missing", Paused: true}}}
	send(nil, first)
	tab := s.tables.recent
	wantRows := []string{"case-07", "case-06", "case-05", "case-04"}
	if tab == nil || tab.grid.page != tab.page || tab.page.Total != 6 || !slices.Equal(tab.page.RowNames, wantRows) || tab.grid.Cell(0, 2) != "2007" {
		t.Fatalf("initial filtered R records missing: %s", s.console)
	}
	g := &tab.grid
	send(tab, g.catalogRequest())
	cols := g.catalog.columns
	if len(cols) != 65 || !cols[1].Ambiguous || !cols[64].Ambiguous || cols[1].Name != "score" || cols[64].Name != "score" || cols[1].Label != "基线分数" || cols[64].Label != "随访分数" {
		t.Fatalf("R lost duplicate column identities: %+v", cols)
	}
	// A pin on the second score must not attach to a same-named field
	// in the other window. Return to an overlapping but shifted window.
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	for _, column := range []int{65, 2} {
		req, ok := g.catalogJump(column - 1)
		if !ok || len(req.ColumnGuards) != 4 {
			t.Fatalf("missing off-page rule guards for #%d: %+v", column, req.ColumnGuards)
		}
		send(tab, req)
		if column == 65 {
			if !slices.Equal(g.pinLocals, []int{2, 3}) || len(g.pins) != 2 || len(g.page.Columns) != 1 || len(g.page.PinColumns) != 2 || g.Cell(0, 2) != "4007" || g.Cell(0, 3) != "2007" || gridFieldNumber(g.page, 3) != 2 || g.pinWarning != "" {
				t.Fatalf("cross-window pins lost source identity: %v / %v, page %+v", g.pinLocals, g.pins, g.page)
			}
		} else if !slices.Equal(g.pinLocals, []int{3, 1}) || g.Cell(0, 3) != "4007" || g.Cell(0, 1) != "2007" {
			t.Fatalf("shifted R pin ordinals: %v, %q, %q", g.pinLocals, g.Cell(0, 3), g.Cell(0, 1))
		}
		r := g.request
		if g.page.ColumnOffset != column-1 || g.active != 1 || g.page.Columns[0] != cols[column-1] || !slices.Equal(g.catalog.columns, cols) ||
			!slices.Equal(g.page.SourceRows, []int{7, 6, 5, 4}) ||
			g.page.Total != 6 || !slices.Equal(g.page.RowNames, wantRows) || g.page.Offset != 1 || r.Query != first.Query ||
			!reflect.DeepEqual(r.Filters, first.Filters) || !reflect.DeepEqual(r.FilterDraft, first.FilterDraft) ||
			r.SortColumn != 1 || !r.Descending || !slices.Equal(r.SortKeys, first.SortKeys) || r.CatalogToken != 0 || r.Silent || len(r.ColumnGuards) != 0 {
			t.Fatalf("jump to #%d changed the query or records: %+v, rows %v", column, r, g.page.RowNames)
		}
		for i := range wantRows {
			if got := g.Cell(i, 1); got != strconv.Itoa(1000*column+7-i) {
				t.Fatalf("wrong score for %s in #%d: %s", wantRows[i], column, got)
			}
		}
		for _, mode := range []gridHeaderMode{gridHeaderLabels, gridHeaderNames, gridHeaderBoth} {
			g.setHeaderMode(mode)
			if r := g.sorted(1); r.SortColumn != column {
				t.Fatalf("header mode %d targeted #%d, want #%d", mode, r.SortColumn, column)
			}
		}
	}

	// The title deliberately collides with the global name. After replacing
	// that binding, both the dictionary and the page must use the pinned value.
	send(nil, datasession.Request{Op: "execute", Code: `View(identity(jb_wide), "jb_wide")`})
	frozen := s.tables.recent
	if frozen == nil || frozen == tab || frozen.page.PreviewID == "" || frozen.grid.page != frozen.page || frozen.grid.Cell(7, 2) != "2008" {
		t.Fatalf("missing frozen View(): %s", s.console)
	}
	id := frozen.page.PreviewID
	send(nil, datasession.Request{Op: "execute", Code: `jb_wide <- data.frame(changed = 99L)`})
	if !tab.grid.stale || tab.grid.catalog.columns != nil || frozen.grid.stale {
		t.Fatal("global and pinned dictionaries were invalidated together")
	}
	send(frozen, frozen.grid.catalogRequest())
	jump, ok := frozen.grid.catalogJump(64)
	if !ok || jump.PreviewID != id || len(jump.ColumnGuards) != 0 {
		t.Fatalf("preview jump lost identity: %+v", jump)
	}
	send(frozen, jump)
	if frozen.page.PreviewID != id || frozen.page.ColumnOffset != 64 || frozen.grid.Len() != 8 || frozen.grid.Cell(7, 1) != "65008" ||
		!slices.Equal(frozen.grid.catalog.columns, cols) {
		t.Fatal("jump read the changed global in place of the pinned view")
	}
}

func TestScienceGridCatalogOrder(t *testing.T) {
	if gridOverviewOrderLabel(i18n.English, gridOverviewSchema) != "Position" ||
		gridOverviewOrderLabel(i18n.English, gridOverviewName) != "Name" ||
		gridOverviewOrderLabel(i18n.English, gridOverviewType) != "Type" ||
		gridOverviewOrderLabel(i18n.Chinese, gridOverviewSchema) != "原顺序" ||
		gridOverviewOrderLabel(i18n.Chinese, gridOverviewName) != "名称" ||
		gridOverviewOrderLabel(i18n.Chinese, gridOverviewType) != "类型" {
		t.Fatal("catalog order labels")
	}
	id, left, amount, right := "7", "A", "10", "B"
	page := &datasession.Table{
		Name: "wide", Total: 1, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "integer"},
			{Name: "group", Type: "character", Label: "组别"},
			{Name: "净 额", Type: "character"},
			{Name: "group", Type: "factor", Label: "随访"},
		},
		Rows: [][]*string{{&id, &left, &amount, &right}},
	}
	tab := &scienceTableTab{}
	tab.receivePage(page, datasession.Request{
		Op: "table", Name: page.Name, SortColumn: 1, Descending: true, ColumnLimit: 4,
		Filters: []datasession.Filter{{Column: 3, Op: "ge", Value: "3003"}},
	})
	tab.grid.accept(tab.page, tab.request, i18n.Chinese)
	tab.grid.active = 3
	var sent []datasession.Request
	d, err := app.NewDriver(gridCatalogPage(tab, false, 760, func(r datasession.Request) { sent = append(sent, r) }), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if err := d.Pump(); err != nil {
		t.Fatal(err)
	}
	g := &tab.grid
	gridFindClick(t, d, i18n.Shared(i18n.Chinese, "desktop.science.grid.overview"))
	catalogOrderExpect(t, g, 2, []int{1, 2, 3, 4})
	gridFindClick(t, d, gridOverviewOrderLabel(i18n.Chinese, gridOverviewName))
	catalogOrderExpect(t, g, 3, []int{2, 4, 1, 3})
	gridFindClick(t, d, gridOverviewOrderLabel(i18n.Chinese, gridOverviewType))
	catalogOrderExpect(t, g, 1, []int{2, 3, 4, 1})
	gridFindClick(t, d, gridOverviewOrderLabel(i18n.Chinese, gridOverviewSchema))
	catalogOrderExpect(t, g, 2, []int{1, 2, 3, 4})
	g.overview.search.SetText("group")
	if g.overview.filter(g, false) != 0 || !slices.Equal(g.overview.matches, []int{1, 3}) || !slices.Equal(catalogColumns(g.overview.display()), []int{2, 4}) {
		t.Fatalf("duplicate group columns collapsed: matches %v display %v", g.overview.matches, catalogColumns(g.overview.display()))
	}
	if len(sent) != 0 {
		t.Fatalf("reordering the list requested %+v", sent)
	}
	if g.page.Columns[1].Label != "组别" || g.page.Columns[3].Label != "随访" || g.page.Columns[2].Name != "净 额" {
		t.Fatal("list order rewrote the table columns")
	}
	if g.request.SortColumn != 1 || !g.request.Descending || len(g.request.Filters) != 1 ||
		g.request.Filters[0].Column != 3 || g.request.Filters[0].Op != "ge" || g.request.Filters[0].Value != "3003" {
		t.Fatalf("list order rewrote the accepted query: %+v", g.request)
	}
}

func catalogOrderExpect(t *testing.T, g *scienceGrid, row int, columns []int) {
	t.Helper()
	rows := g.overview.display()
	sel := g.overview.fields.Selected()
	if sel != row || sel < 0 || sel >= len(rows) || rows[sel] != 2 || !slices.Equal(catalogColumns(rows), columns) || !slices.Equal(g.overview.matches, []int{0, 1, 2, 3}) {
		t.Fatalf("净 额 selection row %d display %v matches %v, want row %d display %v", sel, catalogColumns(rows), g.overview.matches, row, columns)
	}
}

func catalogColumns(indexes []int) []int {
	numbers := make([]int, len(indexes))
	for i, index := range indexes {
		numbers[i] = index + 1
	}
	return numbers
}
