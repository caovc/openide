package workbench

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceImportSettingsAndSample(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	lang := h.app.language()
	for _, path := range []string{"/etc/data.csv", "../out.db", "a/../a.csv", "file://host/db.sqlite", "C:/data.xls", "macro.xlsm", "run.R", "data\n.csv"} {
		if scienceImportSource(path) != importUnsupported {
			t.Fatalf("unexpected data source %q", path)
		}
	}
	d := newScienceImportDraft(h.app.project, "files/input.TSV")
	d.header, d.markers, d.encoding = false, "", "latin1"
	d.edited()
	req := d.request(false)
	if req.Op != "importPreview" || req.Name != "input" || req.ImportOptions == nil || req.Header || req.NAStrings == nil || len(req.NAStrings) != 0 || req.Delimiter != "\t" || req.Encoding != "latin1" || req.SampleRows != 20 || req.Code != "" || d.request(true).Op != "" {
		t.Fatalf("unexpected TSV options: %+v", req)
	}
	sample := &datasession.ImportPreview{Code: "input <- utils::read.table(...)", Columns: []datasession.Column{{Name: "score", Type: "integer"}}}
	if !d.acceptPreview(sample, lang) || !d.ready() {
		t.Fatal("valid empty sample rejected")
	}
	d.classes[0], d.explicit = "numeric", true
	d.typeRevision++
	if d.ready() || d.request(true).Op != "" || !d.edited() || d.preview != nil || d.request(false).ColClasses[0] != "numeric" {
		t.Fatal("stale code after a type change")
	}
	d.delimiter = ";"
	d.edited()
	if d.request(false).ColClasses != nil || d.explicit {
		t.Fatal("old column positions reused after a new delimiter")
	}
	d.path = "book.xlsx"
	d.edited()
	d.markers, d.cellRange = "NA,", "A2:A8"
	d.edited()
	sample.Sheets, sample.Sheet = []string{"First", "Second"}, "First"
	if !d.acceptPreview(sample, lang) || d.classes[0] != "auto" || d.inferredType(0) != "numeric" || d.sheet != "First" {
		t.Fatal("Excel sheet or class mapping failed")
	}
	req = d.request(true)
	if req.Op != "importData" || req.Delimiter != "" || req.Encoding != "" || req.Range != "A2:A8" || req.Sheet != "First" || !slices.Equal(req.NAStrings, []string{"NA", ""}) || req.Replace {
		t.Fatalf("unexpected workbook options: %+v", req)
	}
	d.sheet = "Second"
	d.edited()
	if d.acceptPreview(sample, lang) || len(d.sheets) != 2 || len(d.columns) != 0 || d.ready() {
		t.Fatal("wrong sheet sample published")
	}
}

func TestScienceImportEmptySheetAndSkip(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := newScienceImportDraft(p, "workbook.xlsx")
	s.imports = d
	d.token, d.pending, d.sent = 12, "importPreview", d.scienceImportSettings
	req := d.request(false)
	req.ImportToken = 12
	failed := datasession.Response{Error: "Cannot read the Excel workbook", ExcelSheets: []string{"Cover", "Data"}}
	a.receiveScienceImport(p, req, failed, nil)
	if d.ready() || d.problem == "" || d.sheet != "Cover" || !slices.Equal(d.sheets, failed.ExcelSheets) || d.request(true).Op != "" {
		t.Fatal("failed cover sheet must expose the sheet picker but no executable code")
	}
	d.sheet, d.skipRows = "Data", "4"
	if !d.edited() || d.request(false).Skip != 4 || d.request(false).Sheet != "Data" {
		t.Fatal("could not retry after choosing a sheet and skipping its heading")
	}
	sample := &datasession.ImportPreview{Code: "readxl::read_excel(...)", Columns: []datasession.Column{{Name: "x", Type: "numeric"}}, Sheets: failed.ExcelSheets, Sheet: "Data"}
	if !d.acceptPreview(sample, a.language()) || d.request(true).Skip != 4 {
		t.Fatal("preview did not preserve row selection on commit")
	}
	d.setType(0, "text")
	d.skipRows = "1"
	if !d.edited() || d.ready() || d.explicit || len(d.columns) != 0 {
		t.Fatal("old type overrides survived moving the header")
	}
	d.cellRange = "A1:B3"
	if d.request(false).Op != "" {
		t.Fatal("Excel range and row skipping should be mutually exclusive")
	}
	d.path = "input.csv"
	d.edited()
	if d.skipRows != "" || d.request(false).Skip != 0 || len(d.sheets) != 0 {
		t.Fatal("row, sheet or range leaked across files")
	}
	for _, invalid := range []string{"-1", "3.5", "1048576", "one"} {
		d.skipRows = invalid
		if d.request(false).Op != "" {
			t.Fatalf("accepted invalid row count %q", invalid)
		}
	}
	d.skipRows = "3"
	if d.request(false).Skip != 3 {
		t.Fatal("CSV did not receive the requested skip count")
	}
}

func TestScienceImportEntryAndGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.openToolWindow(itemScienceVariables)
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.import.title"))
	h.settleChain()
	d := s.imports
	if d == nil || s.busy || s.client != nil || d.pending != "" || !h.controlNamed(h.shared("desktop.science.import.file")) {
		t.Fatal("the variables import button did not open an idle file picker")
	}
	if err := h.driver.QueueOpenFiles([]string{filepath.Join(t.TempDir(), "outside.csv")}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.preferences.browse"))
	h.settleChain()
	if d.problem == "" || s.client != nil || d.path != "" {
		t.Fatal("outside file reached R")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if s.imports != nil {
		t.Fatal("Escape left the import dialog open")
	}
	s.busy = true
	a.openScienceImport(p, "file.csv")
	s.busy = false
	s.provider = &integrations.SAS
	a.openScienceImport(p, "file.csv")
	s.provider = &integrations.R
	p.scienceAgent.pending = &scienceAgentCall{}
	a.openScienceImport(p, "file.csv")
	p.scienceAgent.pending = nil
	p.trust.codeAllowed.Store(false)
	a.openScienceImport(p, "file.csv")
	if s.client != nil || s.imports != nil || len(a.prompts.queue) != 1 {
		t.Fatal("an inactive or untrusted project could start the importer without permission")
	}
	a.answerPrompt(nil)
	p.trust.codeAllowed.Store(true)
}

func TestScienceImportRejectsStaleRepliesAndApprovals(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := newScienceImportDraft(h.app.project, "keep.csv")
	s.imports = d
	s.objects = []datasession.Object{{Name: "keep"}}
	d.token, d.pending, d.sent = 7, "importPreview", d.scienceImportSettings
	req := d.request(false)
	sample := &datasession.ImportPreview{Code: "keep <- utils::read.table(...)", Columns: []datasession.Column{{Name: "id", Type: "integer"}}}
	req.ImportToken = 6
	r := datasession.Response{OK: true, ImportPreview: sample, Objects: []datasession.Object{{Name: "unexpected"}}}
	if !a.receiveScienceImport(p, req, r, nil) || d.ready() || d.pending == "" {
		t.Fatal("an earlier request replaced the current one")
	}
	req.ImportToken = 7
	d.cancelling = true
	a.receiveScience(p, req, r, nil)
	if d.preview != nil || d.problem == "" || s.objects[0].Name != "keep" {
		t.Fatal("cancelled sample affected the workspace")
	}
	if !d.acceptPreview(sample, a.language()) {
		t.Fatal("sample not accepted")
	}
	for _, change := range []func(){
		func() { s.objects = slices.Clone(s.objects) },
		func() { d.name = "renamed" },
		func() { s.rGeneration++ },
		func() { p.trust.revision++ },
		func() { p.trust.codeAllowed.Store(false) },
	} {
		a.confirmScienceImport(p, d)
		if len(a.prompts.queue) != 1 {
			t.Fatal("missing name conflict prompt")
		}
		change()
		replace := 0
		a.answerPrompt(&replace)
		if s.busy || s.client != nil || d.pending != "" {
			t.Fatal("a stale replacement was sent")
		}
		d.name, d.generation, d.trustRevision = "keep", s.rGeneration, p.trust.revision
		p.trust.codeAllowed.Store(true)
	}
}

func TestScienceImportSQLiteReplyIdentity(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := newScienceImportDraft(p, "data.db")
	s.imports = d
	d.db = &datasession.Connection{ID: 2, Path: d.path, Tables: []datasession.ConnectionTable{
		{Name: "a", Columns: []datasession.Column{{Name: "x"}, {Name: "y"}}},
		{Name: "b", Columns: []datasession.Column{{Name: "z"}}},
	}}
	d.chooseTable(0)
	for i, want := range [][2]int{{0, -1}, {0, 0}, {0, 1}, {1, -1}} {
		table, col := d.catalogRow(i)
		if table != want[0] || col != want[1] {
			t.Fatalf("bad flattened row %d: %d %d", i, table, col)
		}
	}
	d.seen, d.sent = d.scienceImportSettings, d.scienceImportSettings
	sample := &datasession.ImportPreview{Code: "data <- local({...})", SQL: "SELECT x, y FROM a", Columns: d.db.Tables[0].Columns, Table: "a", Connection: 1}
	if d.acceptPreview(sample, a.language()) {
		t.Fatal("an expired connection repopulated a newer catalog")
	}
	sample.Connection, sample.Table = 2, "b"
	if d.acceptPreview(sample, a.language()) {
		t.Fatal("sample from another table was accepted")
	}
	sample.Table, sample.TextColumns = "a", []string{"x"}
	if !d.acceptPreview(sample, a.language()) || !strings.Contains(d.notice, "x") {
		t.Fatal("large integer conversion was not disclosed")
	}
	db := d.db
	d.token, d.pending = 11, "connectionImport"
	a.receiveScience(p, datasession.Request{Op: "connectionImport", Connection: 2, ImportToken: 11}, datasession.Response{ErrorCode: "connectionSchemaChanged"}, nil)
	if d.ready() || d.db != nil || d.notice != "" || d.problem != h.shared("desktop.science.import.schemaChanged") {
		t.Fatal("schema change left a stale sample or no recovery action")
	}
	d.db, d.table = db, "a"
	d.token, d.pending, d.closing = 12, "connectionClose", true
	a.receiveScience(p, datasession.Request{Op: "connectionClose", Connection: 2, ImportToken: 12}, datasession.Response{Error: "Unknown connection"}, nil)
	if s.imports != nil || d.db != nil || d.table != "" {
		t.Fatal("expired connection prevented closing the browser")
	}
}

func waitScienceImport(t *testing.T, h *harness) {
	t.Helper()
	s := &h.app.project.science
	h.awaitWithin(30*time.Second, "R data import", func() bool { return !s.busy && (s.imports == nil || !s.imports.browsing) })
	h.settleChain()
}

func TestScienceImportCSVSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises both entry points with Rscript")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "readings.tsv")
	if err := os.WriteFile(path, []byte("id\tscore\n1\tNA\n2\t8\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(dir)
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	a.openToolWindow(itemProject)
	h.redraw()
	h.settleChain()
	rightClickProjectTreePath(t, h, p, "readings.tsv")
	h.click(center(h.popupHit(h.shared("desktop.science.import.title"))))
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.preview.Sampled != 2 || d.preview.Rows[0][1] != nil || len(s.objects) != 0 {
		t.Fatalf("tree did not open an unassigned sample: %s %s", s.console, s.log)
	}
	client := s.client
	// A timer paint must update a text edit without requiring another click.
	h.clickLabeled(h.shared("desktop.science.import.markers"))
	h.typeText(",8")
	if d.ready() || d.preview != nil {
		t.Fatal("typing left the old code ready to copy")
	}
	if err := h.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	waitScienceImport(t, h)
	if !d.ready() || d.preview.Rows[1][1] != nil || !strings.Contains(d.preview.Code, `"8"`) {
		t.Fatalf("missing-value edit did not refresh preview and code: markers=%q pending=%q %s", d.markers, d.pending, d.problem)
	}
	var clip string
	previous := treeCopyText
	treeCopyText = func(code string) error { clip = code; return nil }
	t.Cleanup(func() { treeCopyText = previous })
	h.clickLabeled(h.shared("desktop.science.import.copy"))
	if clip != d.preview.Code || !strings.Contains(clip, "utils::read.table") || len(s.objects) > 0 || len(s.panels.history) > 0 {
		t.Fatal("copy did not return the exact expression without execution")
	}
	commit := func() {
		t.Helper()
		h.clickLabeled(h.shared("desktop.science.import.commit"))
		waitScienceImport(t, h)
	}
	commit()
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Name != "readings" || s.objects[0].Rows != 2 || s.client != client || len(s.panels.history) != 0 {
		t.Fatalf("assignment did not refresh the same session: %+v %s", s.objects, d.problem)
	}
	if err := os.WriteFile(path, []byte("id\tscore\n3\t42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.import.title"))
	if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickLabeled(h.shared("desktop.science.preferences.browse"))
	waitScienceImport(t, h)
	d = s.imports
	if d == nil || !d.ready() || d.preview.Sampled != 1 || d.name != "readings" {
		t.Fatal("variables picker did not open an updated sample")
	}
	commit()
	if len(a.prompts.queue) != 1 || h.focusedName() != h.shared("ui.cancel") || s.objects[0].Rows != 2 {
		t.Fatal("replacement did not default to Cancel")
	}
	h.key(gfx.KeyEnter)
	h.settleChain()
	if len(a.prompts.queue) != 0 || s.imports != d || !d.ready() || s.objects[0].Rows != 2 {
		t.Fatal("cancelling replacement lost the draft or original object")
	}
	commit()
	h.clickLabeled(h.shared("desktop.science.import.replace"))
	waitScienceImport(t, h)
	if s.client != client || s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 1 || len(s.panels.history) != 0 {
		t.Fatalf("confirmed replacement failed: %s", d.problem)
	}
}

func TestScienceImportDelimitedOptionsSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises delimiter detection and decimal commas")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	if err := os.WriteFile(filepath.Join(p.root, "euro.txt"), []byte("Title \"\nid;amount\n1;1,25\n2;2,5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openScienceImport(p, "euro.txt")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || d.ready() || d.problem == "" || d.delimiter != "auto" {
		t.Fatal("an unclosed quote in the preamble should require correction")
	}
	h.clickLabeled(h.shared("desktop.science.import.skip"))
	h.typeText("1")
	advanceImportSelection(t, h)
	if !d.ready() || d.delimiter != ";" || len(d.columns) != 2 || d.inferredType(1) != "character" {
		t.Fatalf("could not infer the delimiter after the skipped heading: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.decimal"))
	h.click(center(h.popupHit(h.shared("desktop.science.import.comma"))))
	advanceImportSelection(t, h)
	if !d.ready() || d.inferredType(1) != "numeric" || !strings.Contains(d.preview.Code, `dec = ","`) || !strings.Contains(d.preview.Code, "skip = 1") {
		t.Fatalf("decimal selection did not refresh the sample and code: %s", d.problem)
	}
	req := d.request(true)
	if req.Op != "importData" || req.Delimiter != ";" || req.Skip != 1 || req.Decimal != "," {
		t.Fatalf("commit did not freeze preview choices: %+v", req.ImportOptions)
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 2 || s.objects[0].Columns != 2 {
		t.Fatalf("unexpected data after import: %s", d.problem)
	}
}

func TestScienceImportSQLiteSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the SQLite table browser")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, "if (!requireNamespace('RSQLite',quietly=TRUE)) quit(status=42L); con <- DBI::dbConnect(RSQLite::SQLite(),'data.sqlite'); DBI::dbWriteTable(con,'alpha',data.frame(id=1:25)); DBI::dbWriteTable(con,'b marks',data.frame(score=2:4)); DBI::dbDisconnect(con)")
	a.openScienceImport(p, "data.sqlite")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.db == nil || d.table != "alpha" || d.preview.Sampled != 20 || !d.preview.Truncated || len(s.objects) > 0 {
		t.Fatalf("initial read-only preview failed: %s %s", s.console, s.log)
	}
	id := d.db.ID
	h.clickLabeled(h.shared("desktop.science.import.disconnect"))
	waitScienceImport(t, h)
	if d.db != nil || d.preview != nil || d.table != "" || d.code.source != "" {
		t.Fatal("disconnect retained connection data")
	}
	h.clickLabeled(h.shared("desktop.science.import.connect"))
	waitScienceImport(t, h)
	if !d.ready() || d.db.ID == id {
		t.Fatal("reconnection reused the old connection")
	}
	h.click(center(h.hit(d.catalog.RowID(2))))
	h.settleChain()
	waitScienceImport(t, h)
	if !d.ready() || d.table != "b marks" || d.preview.Sampled != 3 || !strings.Contains(d.preview.Code, "DBI::dbGetQuery") || strings.Contains(d.preview.Code, "LIMIT") {
		t.Fatalf("new table did not replace the sample: table=%q ready=%v preview=%+v %s", d.table, d.ready(), d.preview, d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || d.db != nil || len(s.objects) != 1 || s.objects[0].Rows != 3 || s.objects[0].Name != "data" {
		t.Fatalf("table assignment or connection cleanup failed: %+v %s", s.objects, d.problem)
	}
}

func scienceImportFixture(t *testing.T, root, script string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", "-e", script)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 42 {
			t.Skip("optional import package unavailable")
		}
		t.Fatalf("create import fixture: %v %s", err, output)
	}
}

func TestScienceImportExcelSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the Excel reader")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, "if (!requireNamespace('readxl',quietly=TRUE)) quit(status=42L); stopifnot(file.copy(readxl::readxl_example('datasets.xlsx'),'book.xlsx'))")
	a.openScienceImport(p, "book.xlsx")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.sheet != "mtcars" || !slices.Contains(d.sheets, "chickwts") || len(s.objects) != 0 {
		t.Fatal("workbook sheets were not loaded")
	}
	d.sheet, d.cellRange = "chickwts", "A1:B6"
	a.previewScienceImport(p, d)
	waitScienceImport(t, h)
	if !d.ready() || d.preview.Sampled != 5 || len(d.classes) != 2 || !strings.Contains(d.preview.Code, "chickwts") || !strings.Contains(d.preview.Code, "A1:B6") {
		t.Fatalf("sheet selection or range ignored: %s", d.problem)
	}
	d.classes[1], d.explicit = "numeric", true
	d.typeRevision++
	a.previewScienceImport(p, d)
	waitScienceImport(t, h)
	if d.problem == "" || d.ready() || d.sheet != "chickwts" || d.cellRange != "A1:B6" || d.classes[1] != "numeric" || len(s.objects) != 0 {
		t.Fatal("a failed conversion discarded options, assigned an object or left a stale preview")
	}
	h.clickLabeled(h.shared("desktop.science.import.reset"))
	waitScienceImport(t, h)
	if !d.ready() || d.explicit {
		t.Fatalf("cannot recover from invalid types: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || len(s.objects) != 1 || s.objects[0].Rows != 5 || s.objects[0].Columns != 2 {
		t.Fatalf("Excel range was not imported: %+v %s", s.objects, d.problem)
	}
}

func TestScienceImportInterruptSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises preview cancellation on Ark")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	if err := os.WriteFile(filepath.Join(p.root, "input.csv"), []byte("id,label\n1,sample\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// The delay is the computation we interrupt, not a barrier for the test.
	// Dispatching the button before Ark's ready frame exercises the early path.
	a.sendScience(p, datasession.Request{Op: "execute", Code: "keep <- 42L; invisible(suppressMessages(trace(utils::read.table, quote(Sys.sleep(20)), print=FALSE)))"})
	waitScienceImport(t, h)
	if s.client == nil || len(s.objects) != 1 {
		t.Fatalf("prepare reader: %s", s.console)
	}
	client := s.client
	a.openScienceImport(p, "input.csv")
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	d := s.imports
	if d == nil || d.pending != "importPreview" || s.interrupt == nil {
		t.Fatal("read-only preview has no interrupt handle")
	}
	h.sendClick(center(h.hitLabeled(h.shared("desktop.science.import.stop"))))
	h.await("R preview to stop", func() bool { return !s.busy })
	if s.client != client || s.interrupting || d.problem != h.shared("desktop.science.interrupted") || d.preview != nil || d.path != "input.csv" || len(s.objects) != 1 {
		t.Fatalf("interruption lost the draft or session: %s", d.problem)
	}
	a.closeScienceImport(p, d, true)
	a.sendScience(p, datasession.Request{Op: "execute", Code: "invisible(suppressMessages(untrace(utils::read.table))); stopifnot(keep==42L)"})
	waitScienceImport(t, h)
	a.openScienceImport(p, "input.csv")
	waitScienceImport(t, h)
	if s.client != client || s.imports == nil || !s.imports.ready() || s.imports.preview.Sampled != 1 {
		t.Fatal("a late interrupt affected the following preview")
	}
}
