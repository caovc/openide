package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceTableEditorTab(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, doc := openSyncDocument(t, h, a.project.root, "notes.txt")
	group := p.docs.group
	a.openScienceTable(p)
	if p.scienceTableOpen() {
		t.Fatal("opened an empty table tab")
	}

	value := "23"
	page := &datasession.Table{
		Name: "samples", Total: 1, TotalColumns: 1,
		Columns: []datasession.Column{{Name: "age", Type: "integer"}},
		Rows:    [][]*string{{&value}},
	}
	a.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name, Query: value})
	tab := p.science.tables.recent
	a.openScienceTable(p)
	a.openScienceTable(p)
	a.invalidator.Invalidate()
	h.frames()

	tabs, current := a.groupTabs(group)
	if len(tabs) != 2 || current != tab.member || tab.grid.page != page {
		t.Fatalf("opened %d tabs, selected %q, rendered %p", len(tabs), current, tab.grid.page)
	}
	if title, _, ok := a.tabLook(current); !ok || title != page.Name {
		t.Fatalf("drag label = %q, visible = %v", title, ok)
	}
	tab.grid.selected.Add(0)
	h.press(h.tabHit(doc.name))
	if p.selectedDocument(group) != doc {
		t.Fatal("could not return to the document")
	}
	h.press(h.tabHit(page.Name))
	if p.selectedScienceTable(group) != tab || !tab.grid.selected.Has(0) {
		t.Fatal("switching tabs lost the selected row")
	}

	a.dropTab(tab.member, dropTarget{kind: dropSplit, group: group, edge: edgeRight})
	if editorGroups(p) != 2 || p.selectedDocument(group) != doc || p.selectedScienceTable(p.docs.group) != tab {
		t.Fatal("split did not put the selected table beside the document")
	}
	if saved, ok := captureEditorSession(p); !ok || len(saved.Groups) != 1 || len(saved.Groups[0].Files) != 1 || saved.Groups[0].Files[0].Path != doc.name {
		t.Fatal("the live table affected the saved file session")
	}
	if !runCommand(a, "tab.close") || p.scienceTableOpen() || editorGroups(p) != 1 || p.docs.group != group {
		t.Fatal("closing the table did not return to the original editor group")
	}
	a.openScienceTable(p)
	if p.selectedScienceTable(group) != tab || p.science.tables.recent.page != page || !tab.grid.selected.Has(0) || tab.grid.filter.Text() != value {
		t.Fatal("reopening lost the page, selection or filter")
	}
	a.closeScienceTable(p, tab)
	if p.scienceTableOpen() || p.selectedDocument(group) != doc {
		t.Fatal("session teardown left a table tab")
	}
}

func TestScienceTableOnlyEditorGroup(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	show := func(name string) *scienceTableTab {
		t.Helper()
		if !a.showScienceTable(p, nil, &datasession.Table{Name: name}, datasession.Request{Op: "table", Name: name}) {
			t.Fatal("could not open", name)
		}
		return p.science.tables.recent
	}
	first := show("first")
	group := p.docs.group
	second := show("second")
	if show("second") != second {
		t.Fatal("reopening the same table created another tab")
	}
	tabs, current := a.groupTabs(group)
	if len(tabs) != 2 || current != second.member || a.tabLabel(tabs[0]) != "first" || a.tabLabel(tabs[1]) != "second" {
		t.Fatal("expected two named tables")
	}
	if _, saved := captureEditorSession(p); saved {
		t.Fatal("table-only workspace stored a file session")
	}
	a.dropTab(second.member, dropTarget{kind: dropSplit, group: group, edge: edgeRight})
	h.frames()
	if p.selectedScienceTable(group) != first || p.selectedScienceTable(p.docs.group) != second || editorGroups(p) != 2 {
		t.Fatal("independent data tabs could not be compared")
	}
	a.receiveScienceFor(p, datasession.Request{Op: "table", Name: "first", Query: "a"}, datasession.Response{OK: true, Table: &datasession.Table{Name: "first", Total: 4}}, nil, first)
	if first.request.Query != "a" || second.request.Query != "" || p.selectedScienceTable(p.docs.group) != second {
		t.Fatal("paging a background table changed the focused view")
	}
	a.closeTab(tabs[0])
	a.receiveScienceFor(p, datasession.Request{Op: "table", Name: "first"}, datasession.Response{OK: true, Table: &datasession.Table{Name: "first", Total: 84}}, nil, first)
	if first.page.Total != 4 || len(p.science.tables.open) != 1 {
		t.Fatal("late reply resurrected a closed page")
	}
	a.closeTab(tabs[1])
	if p.scienceTableOpen() || p.terms.layout != nil || p.docs.group != "" {
		t.Fatal("closing the last table left an empty split")
	}
}

func TestScienceTableTabPreviewAndSessionReset(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	open := func(name, id string) bool {
		return a.showScienceTable(p, nil, &datasession.Table{Name: name, PreviewID: id}, datasession.Request{Op: "execute", Code: "View(x)"})
	}
	open("values", "")
	first := p.science.tables.recent
	open("values", "p1")
	preview := p.science.tables.recent
	open("values", "p2")
	second := p.science.tables.recent
	if len(p.science.tables.open) != 3 || preview == second || preview.page.PreviewID != "p1" || preview.request.Code != "" || first.page.Name != "values" {
		t.Fatal("temporary preview collided with named data or another preview")
	}
	if a.scienceTableTitle(first, "values") != "values" || a.scienceTableTitle(preview, "values") == a.scienceTableTitle(second, "values") {
		t.Fatal("duplicate preview titles were indistinguishable")
	}
	if !open("values", "p1") || p.science.tables.recent != preview || len(p.science.tables.open) != 3 {
		t.Fatal("a subsequent preview page opened another tab")
	}
	a.closeScienceTable(p, second)
	if !slices.Equal(p.science.tables.livePreviewIDs(), []string{"p1", "p2"}) {
		t.Fatal("closed preview was not kept for Reopen")
	}
	a.openScienceTable(p)
	if p.science.tables.recent != second || p.science.tables.open[second.member] != second {
		t.Fatal("Reopen did not restore the original preview")
	}
	for i := 3; i < scienceTableLimit; i++ {
		if !open(strconv.Itoa(i), "") {
			t.Fatal(i)
		}
	}
	if open("overflow", "") || !open("values", "") || len(p.science.tables.open) != scienceTableLimit {
		t.Fatal("wrong table budget")
	}
	a.closeScience(p)
	if p.scienceTableOpen() || p.terms.layout != nil || p.science.tables.recent != nil {
		t.Fatal("closed session retained data")
	}
}

// Exercise the live desktop wire path. A replacement may still have the
// expected label and offset while silently paging another preview's rows.
func TestScienceTableTabPreviewRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises concurrent View() previews in Ark")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	s := &p.science
	exec := func(code string) *scienceTableTab {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code})
		h.settleChain()
		if s.busy || s.tables.recent == nil || s.tables.recent.page == nil {
			t.Fatal("View() did not open a page")
		}
		return s.tables.recent
	}
	first := exec("x <- data.frame(v = 1:202); View(x * 10, 'x')")
	// Executing View() with a package selected immediately sends another
	// environment RPC. It must include the tab from the same reply.
	a.sendScience(p, datasession.Request{Op: "environment", Environment: "package:stats"})
	h.settleChain()
	second := exec("(function(x) View(x))(data.frame(v=301:502))")
	if objects := &s.panels.objects; objects.environment != "package:stats" || len(objects.packageObjects) == 0 {
		t.Fatal("package environment did not refresh after View()")
	}
	current := exec("View(x)")
	if first == second || second == current || len(s.tables.open) != 3 || first.page.PreviewID == "" ||
		second.page.PreviewID == "" || second.page.PreviewID == first.page.PreviewID || current.page.PreviewID != "" {
		t.Fatal("same-title previews collided with each other or the global object")
	}
	verify := func(tab *scienceTableTab, descending bool, want string) {
		t.Helper()
		req := tab.request
		req.Offset, req.Limit, req.SortColumn, req.Descending = 100, 1, 1, descending
		a.sendScienceTo(p, req, tab)
		h.settleChain()
		page := tab.page
		if s.busy || page == nil || len(page.Rows) != 1 || len(page.Rows[0]) != 1 ||
			page.Rows[0][0] == nil || *page.Rows[0][0] != want || tab.request.LivePreviewIDs != nil {
			t.Fatalf("paged preview %q did not return its own sorted value %q", req.PreviewID, want)
		}
	}
	verify(first, true, "1020")
	verify(second, false, "401")
	verify(current, false, "101")
	a.closeScienceTable(p, second)
	verify(first, false, "1010")
	a.openScienceTable(p)
	if s.tables.open[second.member] != second {
		t.Fatal("closed preview did not survive an unrelated page read")
	}
	verify(second, true, "402")
	a.closeScienceTable(p, first)
	a.closeScienceTable(p, second)
	if ids := s.tables.livePreviewIDs(); !slices.Equal(ids, []string{second.page.PreviewID}) {
		t.Fatalf("retained preview IDs %v after closing both editors", ids)
	}
	verify(current, true, "102")
}

func TestScienceTableTabPreviewAfterEditorSwitch(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "report.qmd", scienceRAllReport)
	v := &scienceRChunks{path: d.path, token: 1, revision: d.view.Revision(), generation: p.science.rGeneration}
	req := datasession.Request{Op: "execute", Code: "View(head(iris))", ChunkToken: v.token, ChunkDocument: d.id}
	v.run = &scienceRChunkRun{op: req.Op, generation: v.generation, snapshot: d.view.TextSnapshot(),
		chunks: []datasession.RChunk{{Code: req.Code}}, span: rChunksAll}
	d.rChunks = v
	_, other := openSyncDocument(t, h, p.root, "notes.txt")
	page := &datasession.Table{Name: "head(iris)", PreviewID: "p1"}
	if a.showScienceReplyTable(p, nil, page, req) || p.scienceTableOpen() || a.selectedEditorDocument() != other {
		t.Fatal("late View() reply changed the selected editor")
	}
	tables := &p.science.tables
	if !slices.Equal(tables.livePreviewIDs(), []string{"p1"}) {
		t.Fatal("background View() was lost before Reopen")
	}
	a.openScienceTable(p)
	tab := tables.recent
	if tables.open[tab.member] != tab || tab.page != page || tab.request.Code != "" {
		t.Fatal("Reopen did not restore the background snapshot")
	}
	a.selectDocument(p, d.id)
	late := &datasession.Table{Name: page.Name, PreviewID: "p2"}
	v.token++
	if a.showScienceReplyTable(p, nil, late, req) || tables.recent != tab || a.selectedEditorDocument() != d {
		t.Fatal("obsolete chunk reply replaced the current table")
	}
	v.token--
	v.revision++
	if a.showScienceReplyTable(p, nil, late, req) || tables.recent != tab || a.selectedEditorDocument() != d {
		t.Fatal("a revised document accepted an old snapshot")
	}
}

func TestScienceTableTabPreviewRunAll(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises report previews and chained reads in Ark")
	}
	const report = "# Batch\n" +
		"```{r setup}\nView(data.frame(v=1:201), 'same')\n```\n" +
		"```{r results}\nView(data.frame(v=301:501), 'same')\n```\n" +
		"```{r finish}\nprint(42L)\n```\n"
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "tables.Rmd", report)
	t.Cleanup(func() { a.closeScience(p) })
	d.view.SetSelection(0, 0)
	h.redraw()
	h.clickLabeled(h.shared("desktop.science.chunkAll.run"))
	h.awaitWithin(45*time.Second, "three blocks with independent previews", func() bool {
		v := d.rChunks
		return v != nil && v.token > 0 && v.run == nil && !a.scienceRDocumentBusy(p, d)
	})
	if v := d.rChunks; len(v.history.items) != 3 || !strings.Contains(v.result, "[1] 42") || a.selectedEditorDocument() != d || d.dirty() {
		t.Fatalf("View() interrupted the report or stole its editor: %d completed, %q", len(v.history.items), v.result)
	}
	var values []string
	for _, tab := range p.science.tables.open {
		req := tab.request
		req.Offset, req.Limit = 100, 1
		a.sendScienceTo(p, req, tab)
		h.settleChain()
		page := tab.page
		if page.Name != "same" || page.PreviewID == "" || len(page.Rows) != 1 || len(page.Rows[0]) != 1 || page.Rows[0][0] == nil {
			t.Fatal("a later report block released a previous preview")
		}
		values = append(values, *page.Rows[0][0])
	}
	slices.Sort(values)
	if !slices.Equal(values, []string{"101", "401"}) {
		t.Fatalf("unexpected preview rows %q", values)
	}
}

func TestScienceTableTabPreviewRunBelow(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises View from the last chunk below the caret")
	}
	const report = "```{r setup}\nstop('current chunk ran')\n```\n" +
		"```{r result}\nView(data.frame(score=71:75), 'below')\n```"
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a := h.app
	p, d := openSyncDocumentText(t, h, a.project.root, "tables.Rmd", report)
	t.Cleanup(func() { a.closeScience(p) })
	at := strings.Index(report, "stop(")
	focusRScript(t, h, d, at)
	h.clickLabeled(h.shared("desktop.science.chunkBelow.run"))
	h.awaitWithin(45*time.Second, "a terminal View in Run Below", func() bool {
		v := d.rChunks
		return v != nil && v.token > 0 && v.run == nil && !a.scienceRDocumentBusy(p, d)
	})
	v := d.rChunks
	if v.errorLine != 0 || len(v.history.items) != 1 || v.history.items[0].line != 4 || a.selectedEditorDocument() != d || d.dirty() || len(p.science.tables.open) != 1 {
		t.Fatalf("last View stole the editor, ran the current chunk or did not open a table: %q", v.result)
	}
	for _, tab := range p.science.tables.open {
		page := tab.page
		if page == nil || page.Name != "below" || page.PreviewID == "" || len(page.Rows) != 5 || len(page.Rows[0]) != 1 || page.Rows[0][0] == nil || *page.Rows[0][0] != "71" {
			t.Fatal("missing preview of the selected block")
		}
	}
}
