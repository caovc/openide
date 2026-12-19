package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

const scienceHavenFixture = `
if (!requireNamespace("haven", quietly=TRUE) || !"write_sas" %in% getNamespaceExports("haven")) quit(status=42L)
v <- data.frame(subject=101:130, site=rep(c("杭州","南京","成都"),10),
                visit=as.Date("2025-03-01")+0:29, score=seq(63,92))
attr(v$subject,"label") <- "Participant code"
attr(v$site,"label") <- "研究中心"
attr(v$visit,"label") <- "Assessment date"
attr(v$score,"label") <- "Overall score"
suppressWarnings(haven::write_sas(v, "subjects.sas7bdat"))
haven::write_xpt(v, "visits.xpt", version=8)
`

func TestScienceImportHavenSettings(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	d := newScienceImportDraft(h.app.project, "old.csv")
	d.explicit, d.classes = true, []string{"integer"}
	for _, path := range []string{"samples/a.SAS7BDAT", "data.xpt", "test.sav", "data.zsav", "survey.dta"} {
		d.path = path
		d.edited()
		if scienceImportSource(path) != importHaven || d.encoding != "" || d.explicit || d.markers != "" {
			t.Fatalf("inherited text options for %s", path)
		}
		d.encoding = "UTF-8"
		d.edited()
		req := d.request(false)
		if req.Op != "importPreview" || req.Delimiter != "" || len(req.NAStrings) != 0 || req.ColClasses != nil ||
			(req.Encoding == "") != strings.HasSuffix(path, ".xpt") || d.request(true).Op != "" {
			t.Fatalf("unexpected statistical data options: %+v", req.ImportOptions)
		}
	}
}

func TestScienceImportSASCatalogGuards(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	d := newScienceImportDraft(h.app.project, "nested/study.SAS7BDAT")
	for _, invalid := range []string{"../formats.sas7bcat", "/tmp/labels.sas7bcat", "x/../formats.sas7bcat", "ftp://other/formats.sas7bcat", "data.sas7bdat", "formats.sas7bcat.txt"} {
		d.catalogFile = invalid
		if d.request(false).Op != "" {
			t.Fatalf("accepted invalid catalog %q", invalid)
		}
	}
	d.catalogFile, d.catalogEncoding = "nested/格式.SAS7BCAT", " latin1 "
	d.edited()
	req := d.request(false)
	if req.Op != "importPreview" || req.CatalogFile != d.catalogFile || req.CatalogEncoding != "latin1" || req.Encoding != "" {
		t.Fatalf("incorrect catalog options: %+v", req.ImportOptions)
	}
	d.path = "nested/formats.sas7bcat"
	d.edited()
	if d.catalogFile != "" || d.catalogEncoding != "" || d.request(false).Op != "" {
		t.Fatal("standalone catalogs should never act as a data source")
	}
	for _, path := range []string{"study.xpt", "study.sav", "study.dta", "study.csv", "study.xlsx"} {
		d.path = path
		d.edited()
		if d.acceptsSASCatalog("formats.sas7bcat") {
			t.Fatalf("accepted a SAS format catalog on %q", path)
		}
	}
}

func scienceSASCatalogFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "integrations", "r", "session", "testdata", "sas-catalog.R"))
	if err != nil {
		t.Fatal(err)
	}
	return `if (!requireNamespace("haven", quietly=TRUE) || !"write_sas" %in% getNamespaceExports("haven")) quit(status=42L)
` + string(data)
}

func chooseScienceSASCatalog(t *testing.T, h *harness, path string) {
	t.Helper()
	if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.sasCatalog.choose"))
	waitScienceImport(t, h)
}

func TestScienceImportSASCatalogSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises an explicit SAS format catalog")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, scienceSASCatalogFixture(t))
	a.openScienceImport(p, "answers.sas7bdat")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.catalogFile != "" || d.preview.CatalogColumns != 0 || strings.Contains(d.preview.Code, "catalog_file") {
		t.Fatal("a nearby catalog was used without being selected")
	}
	chooseScienceSASCatalog(t, h, filepath.Join(t.TempDir(), "outside.sas7bcat"))
	if d.ready() || d.catalogFile != "" || d.problem != h.shared("desktop.science.sasCatalog.invalid") {
		t.Fatal("outside catalog reached the preview")
	}
	catalog := filepath.Join(p.root, "formats.sas7bcat")
	chooseScienceSASCatalog(t, h, catalog)
	if !d.ready() || d.preview.CatalogColumns != 1 || !strings.Contains(d.notice, "1") ||
		d.columns[0].Type != "haven_labelled" || !strings.Contains(d.preview.Code, `catalog_file = "./formats.sas7bcat"`) {
		t.Fatalf("catalog did not resolve value labels: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.sasCatalog.encoding"))
	h.typeText("UTF-8")
	if d.ready() || d.preview != nil || d.notice != "" {
		t.Fatal("old labels remained available after a catalog encoding change")
	}
	advanceImportSelection(t, h)
	if !d.ready() || d.request(true).CatalogEncoding != "UTF-8" || !strings.Contains(d.preview.Code, `catalog_encoding = "UTF-8"`) {
		t.Fatalf("catalog encoding not applied: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.sasCatalog.remove"))
	waitScienceImport(t, h)
	if !d.ready() || d.notice != "" || d.catalogEncoding != "" || d.preview.CatalogColumns != 0 || strings.Contains(d.preview.Code, "catalog_") {
		t.Fatal("removing the catalog retained labels, options or stale code")
	}
	chooseScienceSASCatalog(t, h, catalog)
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 3 {
		t.Fatalf("paired import failed: %s", d.problem)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: `stopifnot(identical(attr(answers$answer, "labels"), c(Yes=1,No=2))); cat("catalog-ok")`})
	h.settleChain()
	if !strings.HasSuffix(strings.TrimSpace(s.console), "catalog-ok") {
		t.Fatalf("catalog labels missing after import: %s", s.console)
	}
}

func TestScienceImportHavenSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs SAS and XPT imports with haven")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, scienceHavenFixture)
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.import.title"))
	if err := h.driver.QueueOpenFiles([]string{filepath.Join(p.root, "subjects.sas7bdat")}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.preferences.browse"))
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || !d.preview.Truncated || d.preview.Sampled != 20 || len(d.columns) != 4 ||
		d.columns[0].Label != "Participant code" || d.columns[1].Label != "研究中心" ||
		d.columns[2].Type != "Date" || d.columns[2].Format != "DATE" || len(s.objects) != 0 {
		t.Fatalf("missing SAS sample or metadata: %+v", d)
	}
	h.clickLabeled(h.shared("desktop.science.import.encoding"))
	h.typeText("UTF-8")
	if d.ready() {
		t.Fatal("editing the encoding left stale code available")
	}
	advanceImportSelection(t, h)
	if !d.ready() || !strings.Contains(d.preview.Code, "haven::read_sas(") || !strings.Contains(d.preview.Code, "UTF-8") {
		t.Fatalf("SAS encoding not applied: %s", d.problem)
	}
	var copied string
	previous := treeCopyText
	treeCopyText = func(code string) error { copied = code; return nil }
	t.Cleanup(func() { treeCopyText = previous })
	h.clickLabeled(h.shared("desktop.science.import.copy"))
	if copied != d.preview.Code || len(s.objects) != 0 {
		t.Fatal("copy changed the session")
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 30 {
		t.Fatalf("SAS assignment failed: %s", d.problem)
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "before <- subjects\n" + copied + `
stopifnot(identical(before,subjects), identical(subjects$site[[1L]],"杭州"),inherits(subjects$visit,"Date"),attr(subjects$site,"label")=="研究中心")
cat("haven-ok")`})
	h.settleChain()
	if !strings.HasSuffix(strings.TrimSpace(s.console), "haven-ok") {
		t.Fatalf("copy lost metadata: %s", s.console)
	}
	a.openScienceImport(p, "visits.xpt")
	waitScienceImport(t, h)
	d = s.imports
	if d == nil || !d.ready() || !strings.Contains(d.preview.Code, "haven::read_xpt(") ||
		strings.Contains(d.preview.Code, "encoding") || h.controlNamed(h.shared("desktop.science.import.encoding")) {
		t.Fatal("XPT exposed an unsupported encoding option")
	}
}
