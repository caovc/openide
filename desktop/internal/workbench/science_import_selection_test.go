package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceImportColumnOverrides(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	for _, path := range []string{"file.csv", "file.xlsx"} {
		d := newScienceImportDraft(h.app.project, path)
		sample := &datasession.ImportPreview{Code: "value <- read()", Columns: []datasession.Column{{Name: "sku", Type: "integer"}, {Name: "id", Type: "integer"}}}
		manual := "character"
		if strings.HasSuffix(path, "xlsx") {
			sample.Sheet, sample.Sheets = "Sheet", []string{"Sheet"}
			manual = "text"
		}
		if !d.acceptPreview(sample, h.app.language()) || d.explicit || d.request(false).ColClasses != nil {
			t.Fatal("automatic types must remain unset")
		}
		d.setType(0, manual)
		if d.ready() || !d.edited() || !slices.Equal(d.request(false).ColClasses, []string{manual, "auto"}) {
			t.Fatal("one change pinned the inferred type of another column")
		}
		sample.Columns[1].Type = "character"
		if !d.acceptPreview(sample, h.app.language()) || d.inferredType(1) != manual || d.classes[1] != "auto" || !d.explicit {
			t.Fatal("updated inference discarded an override")
		}
		d.setType(0, "auto")
		if d.ready() || !d.edited() || d.explicit || d.request(false).ColClasses != nil {
			t.Fatal("restoring the last automatic column kept an override")
		}
	}
}

func TestScienceImportSelectedColumnsRejectStalePreview(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := newScienceImportDraft(p, "source.db")
	s.imports = d
	cols := []datasession.Column{{Name: "one"}, {Name: "two"}, {Name: "ONE_more"}}
	d.db = &datasession.Connection{ID: 1, Path: d.path, Tables: []datasession.ConnectionTable{{Name: "sample", Columns: cols}}}
	d.chooseTable(0)
	d.edited()
	sample := &datasession.ImportPreview{Code: "data <- read()", SQL: "SELECT * FROM sample", Columns: cols, Table: d.table, Connection: 1}
	if !d.acceptPreview(sample, a.language()) {
		t.Fatal("valid projected sample rejected")
	}
	d.filterColumns("One")
	if !d.ready() || d.projection.visibleChecks() != 2 || !slices.Equal(d.projection.shown, []int{0, 2}) {
		t.Fatal("search changed the actual query")
	}
	if table, col := d.catalogRow(2); table != 0 || col != 2 {
		t.Fatalf("filtered catalog lost its original column index %d:%d", table, col)
	}
	d.showSQL = true
	a.confirmScienceImport(p, d)
	if len(a.prompts.queue) != 1 {
		t.Fatal("missing overwrite prompt")
	}
	d.checkShown(false)
	replace := 0
	a.answerPrompt(&replace)
	if s.client != nil || d.ready() || d.copyExpression() != "" || d.request(true).Op != "" || !d.edited() {
		t.Fatal("stale approval or query survived a changed projection")
	}
	names := d.request(false).SelectedColumns
	if d.projection.visibleChecks() != 0 || names == nil || !slices.Equal(*names, []string{"two"}) || d.acceptPreview(sample, a.language()) {
		t.Fatal("mismatched snapshot accepted")
	}
	d.checkShown(true)
	if !slices.Equal(*names, []string{"two"}) {
		t.Fatal("editing mutated an in-flight request")
	}
	d.filterColumns("")
	d.checkShown(false)
	if d.request(false).Op != "" || d.request(true).Op != "" {
		t.Fatal("empty selection can become a full-table read")
	}
}

func advanceImportSelection(t *testing.T, h *harness) {
	t.Helper()
	if err := h.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	waitScienceImport(t, h)
}

func TestScienceImportSQLiteSelectionSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises SQL selection in a real R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	scienceImportFixture(t, p.root, "if (!requireNamespace('RSQLite',quietly=TRUE)) quit(status=42L); con <- DBI::dbConnect(RSQLite::SQLite(),'weather.db'); DBI::dbWriteTable(con,'events',data.frame(id=1:25,zone='north',temp=11:35,max_temp=41:65,memo='note')); DBI::dbWriteTable(con,'zones',data.frame(code=2:4)); DBI::dbDisconnect(con)")
	a.openScienceImport(p, "weather.db")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.projection.count != 5 || d.projection.table != 0 {
		t.Fatalf("initial table missing: %s", s.console)
	}
	id := d.db.ID
	pickTemps := func() {
		t.Helper()
		h.click(center(h.popupHit(h.shared("ui.clear"))))
		if d.projection.count != 0 || d.ready() || d.request(false).Op != "" {
			t.Fatalf("clear selection left %d columns, ready=%t, request=%q", d.projection.count, d.ready(), d.request(false).Op)
		}
		h.clickLabeled(h.shared("desktop.science.import.searchColumns"))
		h.typeText("TEMP")
		if !slices.Equal(d.projection.shown, []int{2, 3}) {
			t.Fatalf("wrong matches: %q %v", d.projection.query, d.projection.shown)
		}
		h.clickLabeled(h.shared("desktop.science.import.pickMatches"))
		advanceImportSelection(t, h)
		if !d.ready() || len(d.preview.Columns) != 2 || d.preview.Columns[0].Name != "temp" || d.preview.Columns[1].Name != "max_temp" || d.preview.Sampled != 20 || !d.preview.Truncated {
			t.Fatalf("filtered preview missing: %+v %s", d.preview, d.problem)
		}
	}
	pickTemps()
	var copied string
	before := treeCopyText
	treeCopyText = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { treeCopyText = before })
	h.clickLabeled(h.shared("desktop.science.import.sql"))
	h.clickLabeled(h.shared("desktop.science.import.copySQL"))
	if copied != "SELECT `temp`, `max_temp` FROM `events`" || !d.showSQL || d.sql.source != copied || len(s.objects) != 0 || len(s.panels.history) != 0 {
		t.Fatalf("copied the wrong SQL: %s", copied)
	}
	name := i18n.SharedFormat(a.language(), "desktop.science.import.include", map[string]string{"name": "max_temp"})
	h.clickLabeled(name)
	if d.ready() || d.copyExpression() != "" {
		t.Fatal("stale SQL remained available")
	}
	advanceImportSelection(t, h)
	if !d.ready() || d.projection.count != 1 || !d.showSQL || d.preview.SQL != "SELECT `temp` FROM `events`" {
		t.Fatalf("checkbox did not update the projection: %+v", d.preview)
	}
	h.clickLabeled(h.shared("desktop.science.import.code"))
	h.clickLabeled(h.shared("desktop.science.import.copy"))
	if copied != d.preview.Code || !strings.Contains(copied, "SQLITE_RO") || strings.Contains(copied, "max_temp") {
		t.Fatalf("copied unselected fields: %s", copied)
	}
	h.click(center(h.hit(d.catalog.RowID(3))))
	waitScienceImport(t, h)
	if !d.ready() || d.table != "zones" || d.projection.query != "" || d.projection.count != 1 || d.preview.Columns[0].Name != "code" {
		t.Fatalf("table change retained stale columns or search: %+v", d.preview)
	}
	scienceImportFixture(t, p.root, "con <- DBI::dbConnect(RSQLite::SQLite(),'weather.db'); DBI::dbExecute(con,'ALTER TABLE zones ADD COLUMN name TEXT'); DBI::dbDisconnect(con)")
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if d.db != nil || d.ready() || d.projection.count != 0 || d.sql.source != "" || d.code.source != "" || len(s.objects) != 0 || d.problem != h.shared("desktop.science.import.schemaChanged") {
		t.Fatalf("schema change retained an actionable query: %s", d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.connect"))
	waitScienceImport(t, h)
	if !d.ready() || d.db.ID == id || d.projection.count != 5 {
		t.Fatal("stale projection survived reconnection")
	}
	pickTemps()
	h.clickLabeled(h.shared("desktop.science.import.commit"))
	waitScienceImport(t, h)
	if s.imports != nil || d.db != nil || len(s.objects) != 1 || s.objects[0].Columns != 2 || s.objects[0].Rows != 25 || d.sql.source != "" {
		t.Fatalf("projection or disconnect failed: %+v %s", s.objects, d.problem)
	}
}

func TestScienceImportCSVColumnPickerSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the column chooser in a real R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	if err := os.WriteFile(filepath.Join(p.root, "labels.csv"), []byte("sku,quantity\n001,2\n002,4\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.openScienceImport(p, "labels.csv")
	waitScienceImport(t, h)
	d := s.imports
	if d == nil || !d.ready() || d.explicit || d.inferredType(0) != "integer" || d.preview.Sampled != 2 {
		t.Fatal("missing automatic preview")
	}
	// The list item and its picker intentionally share the column name.
	var picker gfx.Hit
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCombobox && hit.Label == "sku" && !hit.IsLabel {
			picker = hit
			break
		}
	}
	if picker.Role != gfx.RoleCombobox {
		t.Fatal("missing column type picker")
	}
	h.click(center(picker.Bounds))
	h.click(center(h.popupHit("character")))
	advanceImportSelection(t, h)
	if !d.ready() || !slices.Equal(d.classes, []string{"character", "auto"}) || d.preview.Rows[0][0] == nil || *d.preview.Rows[0][0] != "001" || !strings.Contains(d.preview.Code, `colClasses = c("character", NA_character_)`) {
		t.Fatalf("column choice did not preserve the code and automatic neighbor: %+v %s", d.preview, d.problem)
	}
	h.clickLabeled(h.shared("desktop.science.import.reset"))
	waitScienceImport(t, h)
	if !d.ready() || d.explicit || d.inferredType(0) != "integer" || strings.Contains(d.preview.Code, "colClasses") || len(s.objects) != 0 {
		t.Fatal("reset left an explicit class or assigned the sample")
	}
}
