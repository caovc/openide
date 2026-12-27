package workbench

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridQueryCodeErrors(t *testing.T) {
	copied := queryPreviewClipboard(t)
	*copied = "unchanged"
	for _, tc := range []struct {
		code   string
		column int
		en, zh string
	}{
		{"queryMatrixType", 0, "matrix", "矩阵"},
		{"queryFilterType", 501, "filter", "筛选"},
		{"querySortType", 501, "sort", "排序"},
		{"querySearchType", 501, "search", "搜索"},
		{"queryTimeZone", 501, "time zone", "时区"},
		{"queryTimeZone", 0, "", ""},
		{"queryFilterType", 502, "", ""},
		{"packageError", 501, "", ""},
	} {
		for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
			f := queryPreviewGrid(lang, lang == i18n.Chinese)
			a, g := f.app, &f.tab.grid
			g.page.TotalColumns = 501 // Refusal can concern a column outside the visible page.
			req, ok := g.queryCodeRequest(lang == i18n.Chinese)
			if !ok {
				t.Fatal("missing query request")
			}
			reply := datasession.Response{ErrorCode: tc.code, QueryColumn: tc.column, Error: "R error", QueryCode: "unsafe"}
			a.receiveScienceFor(a.project, req, reply, nil, f.tab)
			if len(a.notifications.list) != 1 || *copied != "unchanged" || g.queryPreview != nil || a.project.science.console != "" {
				t.Fatalf("%s failure published results or missed notification", tc.code)
			}
			got := a.notifications.list[0].text
			word, position := tc.en, "column 501"
			if lang == i18n.Chinese {
				word, position = tc.zh, "第 501 列"
			}
			if tc.code == "queryMatrixType" {
				position = ""
			}
			if word == "" {
				if got != reply.Error {
					t.Fatalf("overwrote R error %q", got)
				}
			} else if !strings.Contains(got, word) || !strings.Contains(got, position) {
				t.Fatalf("%s message omitted the action or column: %q", tc.code, got)
			}
		}
	}
}

func TestScienceGridQueryCodeErrorsRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R to exercise the R expression diagnostics")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-CN"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	copied := queryPreviewClipboard(t)
	send := func(req datasession.Request) {
		t.Helper()
		a.sendScience(p, req)
		h.settleChain()
	}
	send(datasession.Request{Op: "execute", Code: "events <- data.frame(id = 1:2, day = as.Date(c('2024-02-29','2024-03-01'))); events$items <- list(1, 2)"})
	send(datasession.Request{Op: "table", Name: "events", Limit: 10, ColumnLimit: 2,
		Filters: []datasession.Filter{{Column: 2, Op: "eq", Value: "2024-02-29"}}})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 1 || tab.page.TotalColumns != 3 {
		t.Fatalf("date filter did not select one row: %.500s", p.science.console)
	}
	h.clickLabeled(h.shared("desktop.science.objects.copyExpression"))
	h.settleChain()
	expr := *copied
	if !strings.Contains(expr, "2024-02-29") || !strings.Contains(expr, "base::as.character") {
		t.Fatalf("a list outside the query blocked the Date condition: %q", expr)
	}
	send(datasession.Request{Op: "table", Name: "events", Query: "2024", Limit: 10, ColumnLimit: 2})
	tab = p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 2 || len(tab.page.Columns) != 2 {
		t.Fatal("expected one offscreen list column")
	}
	before, page := p.science.console, tab.page
	h.clickLabeled(h.shared("desktop.science.grid.queryPreview.open"))
	h.settleChain()
	want := i18n.SharedFormat(a.language(), "desktop.science.grid.copyQuery.searchType", map[string]string{"column": "3"})
	if len(a.notifications.list) == 0 || a.notifications.list[0].text != want {
		t.Fatalf("missing offscreen column in diagnostic: %+v", a.notifications.list)
	}
	if *copied != expr || tab.grid.queryPreview != nil || tab.page != page || p.science.console != before {
		t.Fatal("unsupported row search altered the clipboard, preview, table or console")
	}
}

func TestScienceGridQueryCodeCopy(t *testing.T) {
	page := &datasession.Table{
		Name: "demo", Total: 30, SourceTotal: new(120), TotalColumns: 3,
		Columns: []datasession.Column{{Name: "id"}, {Name: "group"}, {Name: "净 额"}},
	}
	accepted := []datasession.Filter{{Column: 2, Op: "eq", Value: "A"}, {Column: 3, Op: "present"}}
	sortKeys := []datasession.SortKey{{Column: 1}}
	p := &project{}
	p.science.provider = &integrations.SAS
	a := &App{project: p, systemLanguage: i18n.English, now: func() time.Time { return time.Unix(0, 0).UTC() }}
	a.theme, a.colors = lightLook()
	tab := &scienceTableTab{member: "grid-query-code", page: page}
	p.science.tables.open = map[string]*scienceTableTab{tab.member: tab}
	g := &tab.grid
	g.accept(page, datasession.Request{
		Op: "table", Code: "print(1)", Name: "demo", Query: "", Offset: 40, Limit: 100,
		Environment: "package:datasets", ObjectPath: []int{2},
		Filters: accepted, SortColumn: 3, Descending: true, SortKeys: sortKeys,
		FilterDraft: []datasession.Filter{{Column: 2, Op: "eq", Value: "paused-secret", Paused: true}},
	}, i18n.English)
	g.filter.SetText("not-applied")
	g.filters = []datasession.Filter{{Column: 9, Op: "eq", Value: "draft-value"}}

	original := treeCopyText
	copied := ""
	t.Cleanup(func() { treeCopyText = original })
	treeCopyText = func(value string) error { copied = value; return nil }

	var sent []datasession.Request
	busy := false
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, busy, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 920, Height: 640}), nil)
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
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	label := i18n.Shared(a.language(), "desktop.science.objects.copyExpression")
	find := func() (gfx.Hit, bool) {
		t.Helper()
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			if hit := hits[i]; !hit.IsLabel && hit.Label == label && hit.Bounds.Width > 0 && hit.Bounds.Height > 0 {
				return hit, true
			}
		}
		return gfx.Hit{}, false
	}
	paint()
	if _, ok := find(); ok {
		t.Fatal("SAS grid offered an R query expression")
	}
	p.science.provider = &integrations.R
	busy = true
	paint()
	hit, ok := find()
	if !ok || !hit.Disabled {
		t.Fatal("copy control missing or enabled while the session is busy")
	}
	busy = false
	paint()
	hit, ok = find()
	if !ok || hit.Disabled {
		t.Fatal("R grid did not offer the copy control")
	}
	point := center(hit.Bounds)
	if err := driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	if len(sent) != 1 {
		t.Fatalf("copy sent %d requests", len(sent))
	}
	req := sent[0]
	wire, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	text := string(wire)
	if req.Op != "queryCode" || !req.Silent || req.Code != "" || req.Query != "" || req.Offset != 0 || req.Limit != 0 ||
		req.ColumnOffset != 0 || req.Refresh || req.QueryToken == 0 || req.Name != "demo" || req.PreviewID != "" ||
		req.Environment != "package:datasets" || len(req.ObjectPath) != 1 || req.ObjectPath[0] != 2 ||
		req.SortColumn != 3 || !req.Descending || len(req.SortKeys) != 1 || req.SortKeys[0].Column != 1 || req.SortKeys[0].Descending ||
		len(req.Filters) != 2 || req.Filters[0].Column != 2 || req.Filters[0].Op != "eq" || req.Filters[0].Value != "A" ||
		req.Filters[1].Column != 3 || req.Filters[1].Op != "present" || req.FilterDraft != nil ||
		!strings.Contains(text, `"op":"queryCode"`) || strings.Contains(text, `"code"`) || strings.Contains(text, "print(1)") ||
		strings.Contains(text, "queryToken") || strings.Contains(text, "paused-secret") || strings.Contains(text, "draft-value") ||
		strings.Contains(text, "not-applied") || strings.Contains(text, "execute") {
		t.Fatalf("query code request would run or include a draft: %s", text)
	}
	req.Filters[0].Value = "changed"
	req.ObjectPath[0] = 9
	req.SortKeys[0].Column = 8
	if accepted[0].Value != "A" || g.request.ObjectPath[0] != 2 || g.request.SortKeys[0].Column != 1 || g.request.Code != "print(1)" {
		t.Fatal("copy request shared mutable state with the accepted query")
	}

	expr := "base::local({\n  x <- demo\n  x[[\"group\"]] == \"A\" & !base::is.na(x[[\"净 额\"]])\n})"
	var reply datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"environment":"package:datasets","queryCode":"base::local({\n  x <- demo\n  x[[\"group\"]] == \"A\" & !base::is.na(x[[\"净 额\"]])\n})","output":"should-not-run","table":{"name":"标题","total":99}}`), &reply); err != nil {
		t.Fatal(err)
	}
	if reply.QueryCode != expr {
		t.Fatalf("wire queryCode = %q", reply.QueryCode)
	}
	a.receiveScienceFor(p, req, reply, nil, tab)
	if copied != expr || copied == page.Name || g.page != page || g.page.Total != 30 || g.request.SortColumn != 3 ||
		len(g.request.Filters) != 2 || p.science.console != "" || p.science.log != "" || len(a.notifications.list) != 0 {
		t.Fatalf("copy ran the expression or replaced the page: clipboard %q console %q", copied, p.science.console)
	}

	if err := driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	if len(sent) != 2 || sent[1].QueryToken == req.QueryToken {
		t.Fatal("second copy reused the first token")
	}
	stale := reply
	stale.QueryCode = "stale"
	a.receiveScienceFor(p, req, stale, nil, tab)
	if copied != expr {
		t.Fatalf("stale reply replaced the clipboard: %q", copied)
	}
	var unnamed datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":true,"environment":"package:datasets","queryUnnamed":true,"queryCode":"demo","output":"nope"}`), &unnamed); err != nil || !unnamed.QueryUnnamed {
		t.Fatal(err)
	}
	unnamedNotice := i18n.Shared(a.language(), "desktop.science.grid.copyQuery.unnamed")
	a.receiveScienceFor(p, sent[1], unnamed, nil, tab)
	if unnamedNotice == "" || copied != expr || len(a.notifications.list) != 1 || a.notifications.list[0].text != unnamedNotice {
		t.Fatalf("unnamed snapshot copied a title: %q notices %+v", copied, a.notifications.list)
	}

	if err := driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	delete(p.science.tables.open, tab.member)
	a.receiveScienceFor(p, sent[2], reply, nil, tab)
	if copied != expr || len(p.science.tables.open) != 0 {
		t.Fatal("closed table still copied an expression")
	}
	p.science.tables.open[tab.member] = tab
	if err := driver.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	pump()
	var failed datasession.Response
	if err := json.Unmarshal([]byte(`{"ok":false,"error":"Cannot copy this query","queryCode":"demo"}`), &failed); err != nil {
		t.Fatal(err)
	}
	a.receiveScienceFor(p, sent[len(sent)-1], failed, nil, tab)
	if copied != expr || p.science.console != "" || len(a.notifications.list) != 2 || a.notifications.list[0].text != failed.Error {
		t.Fatalf("failed copy changed the clipboard or the console: %q %+v", copied, a.notifications.list)
	}

	token := g.queryCodeToken
	g.stale = true
	if _, ok := g.queryCodeRequest(false); ok || g.queryCodeToken != token {
		t.Fatal("stale grid asked for a query expression")
	}
	g.stale = false
	g.queryCodeToken = 7
	other := *page
	other.Name = "other"
	g.accept(&other, g.request, i18n.English)
	if g.queryCodeToken != 0 {
		t.Fatal("switching tables kept a query-code reply")
	}
}
