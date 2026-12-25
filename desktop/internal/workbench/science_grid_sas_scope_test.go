package workbench

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

const gridSASDemo = "WORK.DEMO"

func gridSASSelectedAlfred(t *testing.T, h *harness) *scienceGrid {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	s.provider = &integrations.SAS
	s.objects = []datasession.Object{{Name: gridSASDemo, Table: true, Rows: 19, Columns: 2}}
	page := &datasession.Table{
		Name: gridSASDemo, QueryVersion: 1, Total: 1, TotalColumns: 2,
		Columns: []datasession.Column{
			{Name: "Name", Type: "character", Length: 8},
			{Name: "Age", Type: "numeric", Length: 8},
		},
		Rows: [][]*string{{new("Alfred"), new("14")}},
	}
	req := datasession.Request{
		Op: "table", Name: gridSASDemo, Limit: 100, ColumnLimit: 30,
		Filters: []datasession.Filter{{Column: 1, Op: "eq", Value: "Alfred"}},
	}
	if !a.showScienceTable(p, nil, page, req) {
		t.Fatal("filtered SAS page unavailable")
	}
	h.redraw()
	h.settleChain()
	g := &s.tables.recent.grid
	h.sendNamed(h.shared("desktop.scienceGrid.actions"))
	h.sendNamed(h.shared("desktop.science.grid.selectPage"))
	if !g.selected.Has(0) || g.selected.Len() != 1 || g.page != page || s.client != nil {
		t.Fatal("expected one selected row in the local SAS grid")
	}
	return g
}

func chooseGridSASExportPath(t *testing.T, h *harness, file string) {
	t.Helper()
	if err := h.driver.QueueSaveFile(file, nil); err != nil {
		t.Fatal(err)
	}
	h.sendNamed(h.shared("desktop.sasTasks.browse"))
	h.settleChain()
	d := h.app.project.science.sasTaskView.task
	if d == nil || d.destination != file || d.browsing || d.confirmed || d.preview.source == "" {
		t.Fatalf("expected a fresh review for %q", file)
	}
}

func TestScienceGridSASExportScope(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-Hans"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	g := gridSASSelectedAlfred(t, h)
	before, first := g.request, g.page
	path := filepath.Join(t.TempDir(), "selected.csv")
	if err := h.driver.QueueSaveFile(path, nil); err != nil {
		t.Fatal(err)
	}
	h.sendNamed(h.shared("desktop.scienceGrid.actions"))
	h.sendNamed(h.shared("desktop.scienceGrid.exportCSV"))
	h.settleChain()
	save, ok := h.driver.LastSaveFileRequest()
	if !ok || !strings.Contains(save.Title, g.selection().rangeLabel(a.language())) || save.DefaultExtension != "csv" {
		t.Fatal("local save omitted the selected range")
	}
	got := readGridExport(t, path, ',')
	if len(got) != 2 || !slices.Equal(got[0], []string{"Name", "Age"}) || !slices.Equal(got[1], []string{"Alfred", "14"}) {
		t.Fatalf("local save exceeded the selection: %q", got)
	}

	// PROC EXPORT is a separate task over the original source. Review the
	// actual program and cancel before submitting it to a SAS workspace.
	a.openSASTask(p, gridSASDemo, "export")
	h.redraw()
	h.settleChain()
	chooseGridSASExportPath(t, h, "C:\\reports\\all.csv")
	d := s.sasTaskView.task
	const want = "proc export data=WORK.'DEMO'n\n    outfile='C:\\reports\\all.csv' dbms=csv replace;\n  putnames=yes;\nrun;\n"
	if d.preview.source != want || !h.showsWrapped(h.shared("desktop.sasTasks.exportScope")) ||
		!h.showsWrapped(h.shared("desktop.sasTasks.confirm")) || !h.pageHit(h.shared("workbench.run")).Disabled {
		t.Fatalf("task scope, overwrite warning or confirmation missing: %q", d.preview.source)
	}
	h.sendNamed(h.shared("desktop.sasTasks.confirm"))
	if !d.confirmed || h.pageHit(h.shared("workbench.run")).Disabled {
		t.Fatal("the reviewed export is not available")
	}
	chooseGridSASExportPath(t, h, "C:\\reports\\other.csv")
	if !h.pageHit(h.shared("workbench.run")).Disabled {
		t.Fatal("confirmation transferred to a different CSV")
	}
	h.sendNamed(h.shared("ui.cancel"))
	h.settleChain()
	if s.sasTaskView.task != nil || s.client != nil || s.busy || len(s.sasFlowView.steps) != 0 ||
		g.page != first || !sameGridQuery(before, g.request) || !g.selected.Has(0) || g.stale {
		t.Fatal("canceling the task submitted code, changed the grid query or lost the selection")
	}
}
