package workbench

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

// Exercise the shared desktop with the actual SAS provider selection and
// the unfiltered page Session returns after COM blank normalization. No R
// row names or synthetic empty strings.
func TestScienceGridMissingExportSASDialog(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-Hans"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	s.provider = &integrations.SAS
	page := &datasession.Table{
		Name: "WORK.VISITS", QueryVersion: 1, Total: 3, SourceTotal: new(3), TotalColumns: 2,
		Columns: []datasession.Column{
			{Name: "VISIT", Type: "numeric", Length: 8, Label: "访视"},
			{Name: "NOTE", Type: "character", Length: 64, Label: "备注"},
		},
		Rows: [][]*string{{new("1"), nil}, {nil, new("复核,\tA")}, {new("3"), new("NA")}},
	}
	if !a.showScienceTable(p, nil, page, datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnLimit: 25}) {
		t.Fatal("SAS table unavailable")
	}
	h.redraw()
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || s.active() != &integrations.SAS {
		t.Fatal("not the SAS provider")
	}
	g := &tab.grid
	pick := func(id string) { t.Helper(); h.sendNamed(h.shared(id)) }
	for i, format := range []string{"csv", "tsv"} {
		pick("desktop.scienceGrid.actions")
		pick("desktop.science.grid.exportPreview.open")
		if i == 0 {
			pick("desktop.science.grid.headerLabels")
			pick("desktop.science.grid.missing.option")
		} else {
			pick("desktop.science.grid.exportPreview.tsv")
		}
		if !g.export.preview.open || g.export.preview.scope != gridExportScopeLoaded || !g.export.markMissing || g.includeRowNames() {
			t.Fatal("wrong SAS preview scope or missing marker")
		}
		path := filepath.Join(t.TempDir(), "visits."+format)
		if err := h.driver.QueueSaveFile(path, nil); err != nil {
			t.Fatal(err)
		}
		sep := ','
		if i == 1 {
			sep = '\t'
			pick("desktop.scienceGrid.exportTSV")
		} else {
			pick("desktop.scienceGrid.exportCSV")
		}
		h.settleChain()
		save, ok := h.driver.LastSaveFileRequest()
		if !ok || save.DefaultExtension != format || g.export.pending != nil || g.page != page || s.busy || s.client != nil {
			t.Fatalf("unexpected %s save state", format)
		}
		want := [][]string{{"访视", "备注"}, {"1", "<NA>"}, {"<NA>", "复核,\tA"}, {"3", "NA"}}
		rows := readGridExport(t, path, sep)
		if !slices.EqualFunc(rows, want, func(a, b []string) bool { return slices.Equal(a, b) }) {
			t.Fatalf("%s rows: %q", format, rows)
		}
	}
}

// NaN remains an explicit numeric token even though quality summaries
// count it as missing. File markers replace only actual null cells.
func TestScienceGridMissingExportNaN(t *testing.T) {
	s := gridSelection{markMissing: true, rows: []int{0, 1, 2}, page: &datasession.Table{
		Columns: []datasession.Column{{Name: "amount", Type: "numeric"}},
		Rows:    [][]*string{{nil}, {new("NaN")}, {new("-Inf")}},
	}}
	data, err := s.encode(t.Context(), ',', true, true)
	if err != nil || data != "amount\n<NA>\nNaN\n-Inf\n" {
		t.Fatalf("numeric tokens: %q, %v", data, err)
	}
}
