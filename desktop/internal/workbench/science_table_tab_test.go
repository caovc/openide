package workbench

import (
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
	p.science.table = page
	p.science.tableRequest = datasession.Request{Op: "table", Name: page.Name, Query: value}
	a.openScienceTable(p)
	a.openScienceTable(p)
	a.invalidator.Invalidate()
	h.frames()

	tabs, current := a.groupTabs(group)
	if len(tabs) != 2 || current != scienceTableMember || p.science.grid.page != page {
		t.Fatalf("opened %d tabs, selected %q, rendered %p", len(tabs), current, p.science.grid.page)
	}
	if title, _, ok := a.tabLook(current); !ok || title != page.Name {
		t.Fatalf("drag label = %q, visible = %v", title, ok)
	}
	p.science.grid.selected.Add(0)
	h.press(h.tabHit(doc.name))
	if p.selectedDocument(group) != doc {
		t.Fatal("could not return to the document")
	}
	h.press(h.tabHit(page.Name))
	if !p.selectedScienceTable(group) || !p.science.grid.selected.Has(0) {
		t.Fatal("switching tabs lost the selected row")
	}

	a.dropTab(scienceTableMember, dropTarget{kind: dropSplit, group: group, edge: edgeRight})
	if editorGroups(p) != 2 || p.selectedDocument(group) != doc || !p.selectedScienceTable(p.docs.group) {
		t.Fatal("split did not put the selected table beside the document")
	}
	if saved, ok := captureEditorSession(p); !ok || len(saved.Groups) != 1 || len(saved.Groups[0].Files) != 1 || saved.Groups[0].Files[0].Path != doc.name {
		t.Fatal("the live table affected the saved file session")
	}
	if !runCommand(a, "tab.close") || p.scienceTableOpen() || editorGroups(p) != 1 || p.docs.group != group {
		t.Fatal("closing the table did not return to the original editor group")
	}
	a.openScienceTable(p)
	if !p.selectedScienceTable(group) || p.science.table != page || !p.science.grid.selected.Has(0) || p.science.grid.filter.Text() != value {
		t.Fatal("reopening lost the page, selection or filter")
	}
	a.closeScienceTable(p)
	if p.scienceTableOpen() || p.selectedDocument(group) != doc {
		t.Fatal("session teardown left a table tab")
	}
}

func TestScienceTableOnlyEditorGroup(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.table = &datasession.Table{Name: "first"}
	a.openScienceTable(p)
	group := p.docs.group
	p.science.table = &datasession.Table{Name: "second"}
	a.openScienceTable(p)
	tabs, current := a.groupTabs(group)
	if len(tabs) != 1 || current != scienceTableMember || a.tabLabel(tabs[0]) != "second" {
		t.Fatal("new session data did not reuse and rename the table tab")
	}
	if _, saved := captureEditorSession(p); saved {
		t.Fatal("table-only workspace stored a file session")
	}
	a.closeTab(tabs[0])
	if p.scienceTableOpen() || p.terms.layout != nil || p.docs.group != "" {
		t.Fatal("closing the only table left an empty split")
	}
}
