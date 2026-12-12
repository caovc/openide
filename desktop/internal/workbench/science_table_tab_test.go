package workbench

import (
	"strconv"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
	open("values[[1]]", "p2")
	if len(p.science.tables.open) != 2 || preview != p.science.tables.recent || preview.page.PreviewID != "p2" || preview.request.Code != "" || first.page.Name != "values" {
		t.Fatal("temporary preview collided with named data")
	}
	for i := 2; i < scienceTableLimit; i++ {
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
