package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceImportFileFieldPositions(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	lang := h.app.language()
	fields := []datasession.Column{
		{Name: "编号", Type: "integer"}, {Name: "温度", Type: "numeric"},
		{Name: "温度", Type: "integer"}, {Name: "", Type: "character"},
	}
	d := newScienceImportDraft(h.app.project, "observations.csv")
	original := &datasession.ImportPreview{Code: "data <- read()", Columns: fields}
	if !d.acceptPreview(original, lang) || d.projection.count != 4 || d.request(true).Fields != nil {
		t.Fatal("an unfiltered import must keep the original reader")
	}
	d.checkShown(false)
	d.edited()
	if d.ready() || !d.emptySelection() || d.request(false).Op != "" || d.request(true).Op != "" {
		t.Fatal("clearing every field made a request for all columns")
	}
	d.filterColumns("温")
	d.checkShown(true)
	d.checkColumn(1, false)
	d.edited()
	req := d.request(false)
	if !slices.Equal(d.projection.shown, []int{1, 2}) || len(req.Fields) != 4 ||
		req.Fields[1].Keep || !req.Fields[2].Keep || req.Fields[2].Name != "温度" ||
		req.Fields[3].Name != "" || req.Fields[3].Keep {
		t.Fatalf("duplicate names lost their positions: %+v", req.ImportOptions)
	}
	if d.acceptPreview(original, lang) {
		t.Fatal("an earlier sample for the entire file replaced the user's subset")
	}
	sample := &datasession.ImportPreview{Code: "data <- filtered()", Columns: fields[2:3], SourceColumns: fields}
	if !d.acceptPreview(sample, lang) || !d.ready() || len(d.classes) != 4 || d.inferredType(2) != "integer" {
		t.Fatal("the original type list disappeared after selecting one field")
	}
	d.filterColumns("")
	if !d.ready() || !slices.Equal(d.projection.shown, []int{0, 1, 2, 3}) {
		t.Fatal("changing the filter invalidated the selected sample")
	}
	d.checkColumn(3, true)
	d.edited()
	if req.Fields[3].Keep || d.acceptPreview(sample, lang) || d.request(true).Op != "" {
		t.Fatal("a new selection mutated the previous request or reused old code")
	}
	d.header = false
	d.edited()
	if len(d.columns) != 0 || len(d.projection.checked) != 0 || d.request(false).Fields != nil {
		t.Fatal("changing the header retained a positional selection")
	}
}

func TestScienceImportCSVFieldSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises CSV column selection and a changed header")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	path := filepath.Join(p.root, "measurements.csv")
	if err := os.WriteFile(path, []byte("id,mass,mass,site\n1,10,20,A\n2,30,40,B\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openScienceImport(p, "measurements.csv")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.projection.count != 4 {
		t.Fatal("CSV did not start with all four fields checked")
	}
	h.click(center(h.popupHit(h.shared("ui.clear"))))
	if d.ready() || !d.emptySelection() || d.request(false).Op != "" {
		t.Fatal("an empty selection left a runnable expression")
	}
	h.clickLabeled(h.shared("desktop.science.import.searchColumns"))
	h.typeText("MASS")
	h.clickLabeled(h.shared("desktop.science.import.pickMatches"))
	advanceImportSelection(t, h)
	if !d.ready() || len(d.preview.Columns) != 2 || d.preview.Columns[0].Name != "mass" || d.preview.Columns[1].Name != "mass" {
		t.Fatalf("filtered duplicate columns were lost: %s", d.problem)
	}
	first := i18n.SharedFormat(a.language(), "desktop.science.import.field", map[string]string{"name": "mass", "index": "2"})
	h.clickLabeled(first)
	if d.ready() || d.copyExpression() != "" {
		t.Fatal("changing one check left the previous expression available")
	}
	advanceImportSelection(t, h)
	if !d.ready() || len(d.preview.Columns) != 1 || len(d.columns) != 4 || d.preview.Rows[0][0] == nil ||
		*d.preview.Rows[0][0] != "20" || !strings.Contains(d.preview.Code, "keep <- c(3)") {
		t.Fatalf("the second mass column lost its original position: %s", d.problem)
	}
	if err := os.WriteFile(path, []byte("id,site,mass,mass\n1,A,10,20\n2,B,30,40\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if d.ready() || d.problem != h.shared("desktop.science.import.fieldsChanged") ||
		d.copyExpression() != "" || len(s.objects) != 0 || len(d.projection.checked) != 0 {
		t.Fatalf("a changed file header was applied to stale fields: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.preview"))
	waitScienceImport(t, h)
	if !d.ready() || len(d.columns) != 4 || d.columns[1].Name != "site" || d.projection.count != 4 {
		t.Fatal("could not recover the new field order")
	}
}

func TestScienceImportExcelFieldSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises single-column Excel imports")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, "if (!requireNamespace('readxl',quietly=TRUE)) quit(status=42L); stopifnot(file.copy(readxl::readxl_example('datasets.xlsx'),'book.xlsx'))")
	a.openScienceImport(p, "book.xlsx")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.sheet != "mtcars" {
		t.Fatal("missing workbook selection")
	}
	h.click(center(h.popupHit(h.shared("ui.clear"))))
	h.clickLabeled(h.shared("desktop.science.import.searchColumns"))
	h.typeText("mpg")
	h.clickLabeled(h.shared("desktop.science.import.pickMatches"))
	advanceImportSelection(t, h)
	if !d.ready() || d.projection.count != 1 || len(d.preview.Columns) != 1 || d.preview.Columns[0].Name != "mpg" {
		t.Fatalf("could not preview the selected Excel column: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 32 || s.objects[0].Columns != 1 {
		t.Fatalf("Excel did not import a one-column data frame: %s", d.problem)
	}
}
