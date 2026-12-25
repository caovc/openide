package workbench

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
)

func acceptedGridQuery() datasession.Request {
	return datasession.Request{
		Op: "table", Name: "demo", Limit: 5, ColumnLimit: 3,
		Filters:    []datasession.Filter{{Column: 2, Op: "eq", Value: "A"}, {Column: 3, Op: "present"}},
		SortColumn: 3, Descending: true, SortKeys: []datasession.SortKey{{Column: 1}},
	}
}

func queryPreviewGrid(lang i18n.Language, dark bool) *analysisGrid {
	table := &datasession.Table{
		Name: "demo", Total: 30, SourceTotal: new(120), TotalColumns: 3, QueryVersion: 1,
		Columns: []datasession.Column{{Name: "id", Type: "integer"}, {Name: "group", Type: "character"}, {Name: "净 额", Type: "numeric"}},
	}
	for _, id := range []string{"7", "19", "31", "43", "55"} {
		table.Rows = append(table.Rows, []*string{new(id), new("A"), new("30")})
	}
	return newAnalysisGrid(table, acceptedGridQuery(), lang, dark)
}

func queryPreviewClipboard(t *testing.T) *string {
	t.Helper()
	saved := treeCopyText
	t.Cleanup(func() { treeCopyText = saved })
	value := ""
	treeCopyText = func(text string) error { value = text; return nil }
	return &value
}

func TestScienceGridQueryPreview(t *testing.T) {
	const lang = i18n.English
	f := queryPreviewGrid(lang, false)
	a, g := f.app, &f.tab.grid
	g.startCells(1, 2, false)
	g.filter.SetText("draft")
	g.request.FilterDraft = []datasession.Filter{{Column: 2, Op: "eq", Value: "paused", Paused: true}}
	d := f.driver(t)
	open := i18n.Shared(lang, "desktop.science.grid.queryPreview.open")
	copyAll := i18n.Shared(lang, "desktop.science.grid.queryPreview.copy")
	copied := queryPreviewClipboard(t)
	a.project.science.provider = &integrations.SAS
	analysisPaint(t, d)
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == open {
			t.Fatal("R preview shown in a SAS table")
		}
	}
	a.project.science.provider = &integrations.R
	analysisPaint(t, d)
	analysisClick(t, d, open)
	if len(f.sent) != 1 {
		t.Fatalf("preview requests = %d", len(f.sent))
	}
	req := f.sent[0]
	if req.Op != "queryCode" || !req.Silent || req.Code != "" || req.Name != "demo" || req.Query != "" || req.QueryToken == 0 ||
		len(req.Filters) != 2 || req.FilterDraft != nil || req.SortColumn != 3 || !req.Descending || len(req.SortKeys) != 1 || req.SortKeys[0].Column != 1 || req.Limit != 0 {
		t.Fatalf("preview included a draft, page limit or runnable code: %+v", req)
	}
	expr := "base::local({\n  x <- demo\n  x[[\"净 额\"]] # O'Brien\n})"
	reply := datasession.Response{OK: true, QueryCode: expr, Output: "not console output", Table: &datasession.Table{Name: "replaced"}}
	a.receiveScienceFor(a.project, req, reply, nil, f.tab)
	analysisPaint(t, d)
	p := g.queryPreview
	if p == nil || !p.open || !g.scrollBlocked() || strings.Join(p.lines, "\n") != expr || *copied != "" || a.project.science.console != "" || g.page.Name != "demo" {
		t.Fatal("preview changed the page, executed code, copied it, or failed to show the full expression")
	}
	point, ok := p.view.PointOf(textview.Point{Line: 1, Byte: 2})
	if !ok {
		t.Fatal("source view does not show the assignment")
	}
	if err := d.Click(point.X, point.Y); err != nil {
		t.Fatal(err)
	}
	for _, key := range []rune{'a', 'c'} {
		if _, err := d.ShortcutChord(primaryModifier(), key); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	if *copied != expr {
		t.Fatalf("selection copied %q", *copied)
	}
	*copied = ""
	analysisClick(t, d, copyAll)
	if *copied != expr || len(f.sent) != 1 || p.code != expr {
		t.Fatal("full copy did not use the immutable response")
	}
	analysisClick(t, d, i18n.Shared(lang, "ui.close"))
	if g.queryPreview != nil || g.scrollBlocked() || g.currentRow() != 1 || g.active != 2 || g.filter.Text() != "draft" {
		t.Fatal("closing the preview changed the grid or retained code")
	}
	analysisClick(t, d, open)
	a.receiveScienceFor(a.project, f.sent[1], reply, nil, f.tab)
	analysisPaint(t, d)
	if err := d.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if g.queryPreview != nil || len(f.sent) != 2 {
		t.Fatal("Escape did not dismiss just the preview")
	}
}

func TestScienceGridQueryPreviewParts(t *testing.T) {
	const lang = i18n.Chinese
	f := queryPreviewGrid(lang, true)
	g := &f.tab.grid
	d := f.driver(t)
	if err := d.Resize(320, 440); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	copied := queryPreviewClipboard(t)
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.queryPreview.open"))
	expr := "base::local({\n" + strings.Repeat("  净额 <- \"单价🌱\"\n", 1100) + "})"
	f.app.receiveScienceFor(f.app.project, f.sent[0], datasession.Response{OK: true, QueryCode: expr}, nil, f.tab)
	analysisPaint(t, d)
	p := g.queryPreview
	if p == nil || p.end >= len(expr) || p.highlight != nil {
		t.Fatal("oversized expression laid out or highlighted in full")
	}
	first := strings.Join(p.lines, "\n")
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.nextPart"))
	second := strings.Join(p.lines, "\n")
	if !utf8.ValidString(first) || !utf8.ValidString(second) || first+second != expr || *copied != "" {
		t.Fatal("paging changed text, split a code point, or copied it")
	}
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.queryPreview.copy"))
	if *copied != expr || len(f.sent) != 1 {
		t.Fatal("only the visible part was copied")
	}
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.previousPart"))
	if p.start != 0 || strings.Join(p.lines, "\n") != first {
		t.Fatal("could not return to first part")
	}
	f.tab.markStale()
	analysisPaint(t, d)
	if g.queryPreview != nil {
		t.Fatal("stale page retained the expression")
	}
}

func TestScienceGridQueryPreviewGuards(t *testing.T) {
	f := queryPreviewGrid(i18n.English, false)
	a, g := f.app, &f.tab.grid
	copied := queryPreviewClipboard(t)
	deliver := func(req datasession.Request, reply datasession.Response) {
		t.Helper()
		a.receiveScienceFor(a.project, req, reply, nil, f.tab)
		if *copied != "" || g.queryPreview != nil {
			t.Fatal("rejected expression published")
		}
	}
	for _, reply := range []datasession.Response{
		{OK: true, QueryUnnamed: true, QueryCode: "unsafe title"},
		{OK: false, Error: "unsupported", QueryCode: "unsafe"},
		{OK: true, Interrupted: true, QueryCode: "interrupted"},
		{OK: true},
	} {
		req, ok := g.queryCodeRequest(true)
		if !ok {
			t.Fatal("no query request")
		}
		deliver(req, reply)
	}
	valid := datasession.Response{OK: true, QueryCode: "demo"}
	copyReq, _ := g.queryCodeRequest(false)
	previewReq, _ := g.queryCodeRequest(true)
	deliver(copyReq, valid)
	page := *g.page
	f.tab.receivePage(&page, g.request)
	deliver(previewReq, valid)
	g.acceptArrivedPage(f.tab, g.language)
	deliver(previewReq, valid)
	previewReq, _ = g.queryCodeRequest(true)
	delete(a.project.science.tables.open, f.tab.member)
	deliver(previewReq, valid)
}

func TestScienceGridQueryPreviewRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the expression preview against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	copied := queryPreviewClipboard(t)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "demo <- data.frame(id=1:120, group=rep(c('A','B','C'),40), '净 额'=rep(c(10,NA,30,10),30), check.names=FALSE, stringsAsFactors=FALSE)"})
	h.settleChain()
	a.sendScience(p, acceptedGridQuery())
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page.Total != 30 || len(tab.page.Rows) != 5 || *tab.page.Rows[0][0] != "7" || *tab.page.Rows[0][2] != "30" {
		t.Fatalf("missing filtered R table: %s", s.console)
	}
	g := &tab.grid
	before, page := s.console, tab.page
	h.clickLabeled(h.shared("desktop.science.grid.queryPreview.open"))
	h.settleChain()
	if g.queryPreview == nil || *copied != "" || s.console != before || s.busy || tab.page != page {
		t.Fatal("inspection changed the session, published a table or copied the expression")
	}
	code := g.queryPreview.code
	for _, part := range []string{"x <- demo", "x[[\"净 额\"]]", "x[[\"group\"]]", "== \"A\"", "base::order(", "decreasing = base::c(TRUE, FALSE)", "drop = FALSE"} {
		if !strings.Contains(code, part) {
			t.Fatalf("missing %q in %q", part, code)
		}
	}
	h.clickLabeled(h.shared("desktop.science.grid.queryPreview.copy"))
	if *copied != code {
		t.Fatal("preview copy differed from the R response")
	}
	h.key(gfx.KeyEscape)
	*copied = ""
	h.clickLabeled(h.shared("desktop.science.objects.copyExpression"))
	h.settleChain()
	if *copied != code || g.queryPreview != nil || s.console != before {
		t.Fatal("direct copy and preview diverged")
	}
}
