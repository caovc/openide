package workbench

import (
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func seedSASLibrary(s *scienceState) {
	s.provider = &integrations.SAS
	s.libraries = []datasession.Library{
		{Name: "WORK", Engine: "V9", Path: "C:/SAS/Work"},
		{Name: "REPORTS", Engine: "V9", Path: "D:/Reports"},
		{Name: "SASHELP", Engine: "V9", Path: "C:/SAS/SASFoundation"},
	}
	s.objects = []datasession.Object{
		{Name: "WORK.CLASS", Type: "DATA", Summary: "Student data", Table: true, Rows: 19, Columns: 5},
		{Name: "WORK.HEIGHTS", Type: "VIEW", Table: true, Rows: 19, Columns: 2},
		{Name: "SASHELP.CLASS", Type: "DATA", Table: true, Rows: 19, Columns: 5},
		{Name: "SASHELP.CARS", Type: "DATA", Table: true, Rows: 428, Columns: 15},
	}
	s.schemaName = "WORK.CLASS"
	s.schema = []datasession.Column{
		{Name: "Name", Type: "character", Label: "Student name", Length: 8, Format: "$8."},
		{Name: "Sex", Type: "character", Length: 1},
		{Name: "Age", Type: "numeric", Length: 8},
		{Name: "Height", Type: "numeric", Label: "Height (in)", Length: 8, Format: "5.1"},
		{Name: "Weight", Type: "numeric", Label: "Weight (lb)", Length: 8, Format: "5.1"},
	}
}

func TestScienceSASLibrarySelectionAndFiltering(t *testing.T) {
	s := &scienceState{}
	seedSASLibrary(s)
	v := &s.sasLibraryView
	refresh := func() { v.rebuild(s, "SAS") }
	refresh()
	if len(v.rows) != 6 || v.rows[1].size != 2 || v.rows[2].path.table != "WORK.CLASS" || v.rows[4].branch {
		t.Fatalf("initial library tree: %+v", v.rows)
	}
	v.choose(2)
	key := v.rows[2].key
	v.query = "  STUDENT "
	refresh()
	if len(v.rows) != 3 || v.index != 2 || v.rows[2].key != key {
		t.Fatalf("matching on a data set label lost selection: %+v", v.rows)
	}
	v.query = "class"
	refresh()
	if len(v.rows) != 5 || v.rows[4].path.table != "SASHELP.CLASS" || v.rows[4].key == key {
		t.Fatalf("same-named tables: %+v", v.rows)
	}
	v.toggle(v.rows[1], false)
	refresh()
	if v.index != -1 || len(v.rows) != 4 || v.rows[1].expanded {
		t.Fatal("manual collapse during search did not hide the selected table")
	}
	v.query = ""
	refresh()
	if len(v.rows) != 6 || v.index != 2 || !v.rows[1].expanded || v.rows[5].expanded {
		t.Fatal("clearing the search did not restore library expansion and selection")
	}
	s.objects = []datasession.Object{{Name: "WORK.PENDING", Table: false}, {Name: "TEMP.RESULT", Table: true}}
	refresh()
	if v.index != -1 || v.rows[1].size != 0 || v.rows[4].path.library != "TEMP" {
		t.Fatal("object refresh retained removed or non-table items")
	}
}

func TestScienceSASLibrarySchemaIsolation(t *testing.T) {
	s := &scienceState{}
	seedSASLibrary(s)
	v := &s.sasLibraryView
	refresh := func() { v.rebuild(s, "SAS") }
	v.query = "class"
	refresh()
	if v.toggle(v.rows[2], false) {
		t.Fatal("a cached schema should not start a request")
	}
	refresh()
	if len(v.rows) != 10 || v.rows[3].path.field != "Name" || v.rows[3].field.Format != "$8." {
		t.Fatalf("missing column properties: %+v", v.rows)
	}
	other := v.rows[9]
	if v.toggle(other, true) || v.expandedTable != "WORK.CLASS" {
		t.Fatal("busy session switched to a different schema")
	}
	if !v.toggle(other, false) {
		t.Fatal("expanding an uncached data set did not request schema")
	}
	refresh()
	if len(v.rows) != 5 || v.rows[4].expanded {
		t.Fatal("previous schema leaked under a different library")
	}
	s.schemaName = other.path.table
	s.schema = []datasession.Column{{Name: "Score", Type: "numeric", Length: 8}}
	refresh()
	if len(v.rows) != 6 || v.rows[5].name != "Score" || v.rows[5].path.table != "SASHELP.CLASS" {
		t.Fatal("new schema attached to the wrong data set")
	}
	s.schema = nil
	s.schemaName = ""
	refresh()
	if len(v.rows) != 5 || v.rows[4].expanded || v.expandedTable != "" {
		t.Fatal("a schema invalidated by a workspace refresh is still visible")
	}
}

func TestScienceSASLibraryNavigation(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	p := h.app.project
	p.trust.codeAllowed.Store(false)
	s := &p.science
	seedSASLibrary(s)
	h.app.openToolWindow(itemScienceVariables)
	h.settleChain()
	v := &s.sasLibraryView
	h.clickLabeled(h.shared("desktop.sasLibrary.search"))
	h.typeText("student")
	h.settleChain()
	if len(v.rows) != 3 || v.rows[2].path.table != "WORK.CLASS" {
		t.Fatalf("filtered rows: %+v", v.rows)
	}
	// The disclosure and the row share an accessible name. A row click
	// should only select, leaving the schema request for an explicit expand.
	h.click(center(h.hit(v.tree.RowID(2))))
	h.settleChain()
	if v.expandedTable != "" || v.selected.table != "WORK.CLASS" || !h.shows("Student data") || !h.controlNamed(h.shared("desktop.sasLibrary.query")) ||
		!h.controlNamed(h.shared("desktop.sasLibrary.summary")) {
		t.Fatal("selecting a table did not show its label and task actions")
	}
	h.clickLabeled(h.shared("desktop.sasLibrary.fields"))
	h.settleChain()
	if len(v.rows) != 3+len(s.schema) || v.rows[3].path.field != "Name" || s.client != nil {
		t.Fatalf("fields button did not expand cached schema: %+v", v.rows)
	}
	if h.labelBounds("Name").X <= h.labelBounds("CLASS").X {
		t.Fatal("fields should be indented under their parent table")
	}
	h.click(center(h.hit(v.tree.RowID(3))))
	h.settleChain()
	if v.selected.field != "Name" || !h.shows("$8.") || !h.shows("Student name") {
		t.Fatal("did not show the selected column's label and format")
	}
	h.clickLabeled(h.shared("desktop.science.panels.viewTable"))
	h.settleChain()
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settleChain()
	if s.client != nil {
		t.Fatal("declining the trust prompt started a SAS process")
	}
	h.click(center(h.hit(v.tree.DisclosureID(2))))
	h.settleChain()
	if len(v.rows) != 3 || v.expandedTable != "" {
		t.Fatalf("table disclosure did not collapse the fields: %+v", v.rows)
	}
	h.clickLabeled(h.shared("desktop.sasLibrary.collapseAll"))
	h.settleChain()
	if len(v.rows) != 2 || v.rows[1].expanded || v.expandedTable != "" {
		t.Fatalf("collapse all: %+v", v.rows)
	}
}
