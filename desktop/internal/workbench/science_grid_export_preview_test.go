package workbench

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func previewGrid(page *datasession.Table) *scienceGrid {
	g := new(scienceGrid)
	g.accept(page, datasession.Request{Op: "table", Name: page.Name}, i18n.English)
	return g
}

func previewRecords(t *testing.T, text string, delimiter rune) [][]string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("preview %q: %v", text, err)
	}
	return rows
}

func TestScienceGridExportPreviewRange(t *testing.T) {
	empty := ""
	one, two, three := "1", "2", "3"
	score, later := "2008", "4"
	note := "上海"
	page := &datasession.Table{
		Name: "jb", QueryVersion: 1, Total: 8, TotalColumns: 65,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "score", Type: "numeric", Label: "评分"},
			{Name: "note", Type: "character", Label: "备注"},
		},
		RowNames: []string{"case-01", "case-02", "case-03"},
		Rows: [][]*string{
			{&one, &score, &empty},
			{&two, nil, &note},
			{&three, &later, nil},
		},
	}
	g := previewGrid(page)
	g.export.preview.scope = gridExportScopeLoaded
	loaded := g.exportPreviewPlan(true)
	if loaded.block != gridExportReady || loaded.remote || loaded.local == nil || loaded.rows != 3 || loaded.columns != 3 || loaded.kind != gridExportPreviewExact {
		t.Fatalf("loaded window: %+v", loaded)
	}
	loadedRows := previewRecords(t, loaded.preview, ',')
	if len(loadedRows) != 4 || loadedRows[0][0] != "id" || loadedRows[1][2] != "" || loadedRows[2][1] != "" || loadedRows[3][2] != "" {
		t.Fatalf("empty string and missing value were not both empty fields: %#v", loadedRows)
	}
	if strings.Contains(loaded.preview, "65008") {
		t.Fatal("loaded preview included a column that is not in the window")
	}

	g.export.includeRowNames = true
	named := g.exportPreviewPlan(true)
	if named.columns != 4 || !strings.HasPrefix(named.preview, "row.names,id,score,note\n") || !strings.Contains(named.preview, "case-02") {
		t.Fatalf("row names: columns %d preview %q", named.columns, named.preview)
	}
	g.export.includeRowNames = false
	g.export.preview.labels = true
	if labeled := g.exportPreviewPlan(true); !strings.HasPrefix(labeled.preview, "id,评分,备注\n") {
		t.Fatalf("labels: %q", labeled.preview)
	}
	g.export.preview.labels = false
	g.export.omitHeaders = true
	if bare := g.exportPreviewPlan(true); strings.Contains(bare.preview, "score") || !strings.HasPrefix(bare.preview, "1,2008,\n") {
		t.Fatalf("omitted headers: %q", bare.preview)
	}
	g.export.omitHeaders = false
	g.export.preview.tsv = true
	if tsv := g.exportPreviewPlan(true); !strings.HasPrefix(tsv.preview, "id\tscore\tnote\n") {
		t.Fatalf("tsv preview: %q", tsv.preview)
	}
	g.export.preview.tsv = false

	formula := "=1+1"
	page.Rows[0][2] = &formula
	safe := g.exportPreviewPlan(true)
	if !strings.Contains(safe.preview, "'=1+1") {
		t.Fatalf("formula text was not protected: %q", safe.preview)
	}
	g.export.raw = true
	if raw := g.exportPreviewPlan(true); strings.Contains(raw.preview, "'=1+1") || !strings.Contains(raw.preview, "=1+1") {
		t.Fatalf("raw preview: %q", raw.preview)
	}
	g.export.raw = false
	page.Rows[0][2] = &empty

	g.startCells(0, 2, false)
	g.extendCells(1, 3)
	g.export.preview.scope = gridExportScopeSelection
	sel := g.exportPreviewPlan(true)
	selRows := previewRecords(t, sel.preview, ',')
	if sel.rows != 2 || sel.columns != 2 || len(selRows) != 3 || selRows[0][0] != "score" || selRows[1][0] != "2008" || selRows[2][0] != "" || selRows[2][1] != note {
		t.Fatalf("selection: rows %d columns %d %#v", sel.rows, sel.columns, selRows)
	}
	if strings.Contains(sel.preview, "case-01") || strings.Contains(sel.preview, ",1,") {
		t.Fatal("selection preview included a row name or an unselected column")
	}

	g.cells = gridCells{}
	g.selected.Clear()
	g.selected.Add(0)
	g.selected.Add(2)
	g.export.preview.scope = gridExportScopeSelection
	gaps := g.exportPreviewPlan(true)
	if gaps.rows != 2 || strings.Contains(gaps.preview, "\n2,") {
		t.Fatalf("disjoint selection included the gap: rows %d %q", gaps.rows, gaps.preview)
	}

	g.export.preview.scope = gridExportScopeMatching
	match := g.exportPreviewPlan(true)
	if match.rows != 8 || match.columns != 65 || match.kind != gridExportPreviewUnavailable || !match.remote || match.local != nil || match.preview != "" || !match.checksPartial || match.block != gridExportReady {
		t.Fatalf("matching outside the loaded window: %+v", match)
	}
	if !g.exportPreviewNeedsSchema(match) {
		t.Fatal("full column order was treated as already checked")
	}
	g.export.preview.askedSchema = true
	if g.exportPreviewNeedsSchema(match) {
		t.Fatal("schema check would be requested again")
	}
	g.export.preview.askedSchema = false

	wide := make([]datasession.Column, 65)
	for i := range wide {
		wide[i] = datasession.Column{Name: "c" + strconv.Itoa(i+1), Type: "character"}
	}
	copy(wide, page.Columns)
	wide[64] = datasession.Column{Name: "score", Type: "numeric", Label: "随访"}
	g.catalog.columns = wide
	checked := g.exportPreviewPlan(true)
	if checked.checksPartial || len(checked.checks) != 2 || checked.checks[0].column != 2 || checked.checks[1].column != 65 || checked.checks[0].header != "score" || checked.checks[1].header != "score" {
		t.Fatalf("duplicate names: %+v partial %v", checked.checks, checked.checksPartial)
	}
	g.export.preview.labels = true
	if labeled := g.exportPreviewPlan(true); len(labeled.checks) != 0 {
		t.Fatalf("distinct labels were treated as one header: %+v", labeled.checks)
	}
	g.catalog.columns = nil
	g.export.preview.labels = false

	page.Total = 501
	refused := g.exportPreviewPlan(false)
	if refused.block != gridExportUnstable || refused.remote || refused.local != nil || g.exportPreviewNeedsSchema(refused) {
		t.Fatalf("SAS preview tried to assemble an unstable result: %+v", refused)
	}
}

func TestScienceGridExportPreviewDuplicates(t *testing.T) {
	value := "1"
	page := &datasession.Table{
		Name: "jb_wide", QueryVersion: 1, Total: 1, TotalColumns: 65, ColumnOffset: 60,
		Columns: []datasession.Column{
			{Name: "score", Type: "numeric", Label: "评分"},
			{Name: "a", Type: "character"},
			{Name: "b", Type: "character"},
			{Name: "c", Type: "character"},
			{Name: "score", Type: "numeric", Label: "评分"},
		},
		Rows: [][]*string{{&value, &value, &value, &value, &value}},
	}
	g := previewGrid(page)
	g.export.preview.scope = gridExportScopeLoaded
	loaded := g.exportPreviewPlan(false)
	if len(loaded.checks) != 2 || loaded.checks[0].column != 61 || loaded.checks[1].column != 65 || loaded.columns != 5 {
		t.Fatalf("absolute order: %+v columns %d", loaded.checks, loaded.columns)
	}
	g.export.preview.labels = true
	if labeled := g.exportPreviewPlan(false); len(labeled.checks) != 2 || labeled.checks[0].header != "评分" || labeled.checks[1].column != 65 {
		t.Fatalf("duplicate labels: %+v", labeled.checks)
	}
	g.startCells(0, 1, false)
	g.export.preview.scope = gridExportScopeSelection
	g.export.preview.labels = false
	one := g.exportPreviewPlan(false)
	if one.columns != 1 || len(one.checks) != 0 || !strings.HasPrefix(one.preview, "score\n") {
		t.Fatalf("single duplicate column: columns %d checks %+v preview %q", one.columns, one.checks, one.preview)
	}

	texts := make([]string, 8)
	rows := make([][]*string, len(texts))
	for i := range texts {
		texts[i] = "row-" + strconv.Itoa(i+1)
		rows[i] = []*string{&texts[i]}
	}
	tall := &datasession.Table{
		Name: "jb", QueryVersion: 1, Total: 20, TotalColumns: 1, Offset: 0,
		Columns: []datasession.Column{{Name: "id", Type: "character"}},
		Rows:    rows,
	}
	tallGrid := previewGrid(tall)
	tallGrid.export.preview.scope = gridExportScopeMatching
	prefix := tallGrid.exportPreviewPlan(true)
	lines := strings.Split(strings.TrimSuffix(prefix.preview, "\n"), "\n")
	if prefix.rows != 20 || prefix.columns != 1 || prefix.kind != gridExportPreviewPrefix || !prefix.remote || prefix.local != nil || len(lines) != 6 || lines[5] != "row-5" || strings.Contains(prefix.preview, "row-6") {
		t.Fatalf("prefix lines %#v plan rows %d kind %d remote %v", lines, prefix.rows, prefix.kind, prefix.remote)
	}
	tall.Offset = 8
	shifted := tallGrid.exportPreviewPlan(true)
	if shifted.preview != "" || shifted.rows != 20 || shifted.kind != gridExportPreviewUnavailable {
		t.Fatalf("later page was previewed as the file start: %q rows %d", shifted.preview, shifted.rows)
	}

	held := make([][]*string, 501)
	cell := "1"
	for i := range held {
		held[i] = []*string{&cell}
	}
	complete := previewGrid(&datasession.Table{
		Name: "jb", QueryVersion: 1, Total: 501, TotalColumns: 1,
		Columns: []datasession.Column{{Name: "id", Type: "character"}},
		Rows:    held,
	})
	complete.export.preview.scope = gridExportScopeMatching
	snapshot := complete.exportPreviewPlan(false)
	if snapshot.block != gridExportReady || snapshot.remote || snapshot.local == nil || snapshot.rows != 501 {
		t.Fatalf("fully loaded SAS page was not kept as one snapshot: %+v", snapshot)
	}
}

func TestScienceGridExportPreviewCancel(t *testing.T) {
	value := "2008"
	page := &datasession.Table{
		Name: "jb", QueryVersion: 1, Total: 1, TotalColumns: 2,
		Columns: []datasession.Column{{Name: "score", Type: "numeric"}, {Name: "note", Type: "character"}},
		Rows:    [][]*string{{&value, &value}},
	}
	g := previewGrid(page)
	g.export.preview.open = true
	g.export.preview.page = g.page
	g.export.invalidate()
	if g.export.preview.open || g.export.preview.page != nil {
		t.Fatal("invalidate left the export preview open")
	}
	g.export.preview.open = true
	g.export.preview.page = g.page
	next := *page
	next.PreviewID = "next"
	g.accept(&next, datasession.Request{Op: "table", Name: next.Name}, i18n.English)
	if g.keepExportPreview() {
		t.Fatal("a replaced table kept the previous export preview")
	}

	path := filepath.Join(t.TempDir(), "keep.csv")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := g.loadedExportSelection(false, false).save(ctx, path, ',', true, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled save: %v", err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "keep" {
		t.Fatalf("cancelled export published %q (%v)", got, err)
	}

	g = previewGrid(page)
	g.export.preview.scope = gridExportScopeLoaded
	plan := g.exportPreviewPlan(true)
	saved := filepath.Join(t.TempDir(), "loaded.csv")
	if err := plan.local.save(t.Context(), saved, ',', true, true); err != nil {
		t.Fatal(err)
	}
	rows := readGridExport(t, saved, ',')
	if len(rows) != 2 || len(rows[0]) != 2 || rows[1][0] != "2008" {
		t.Fatalf("loaded file %#v", rows)
	}
}

func TestScienceGridExportPreviewLabels(t *testing.T) {
	value := "2008"
	source := &datasession.Table{
		QueryVersion: 1, Name: "jb", Total: 1, TotalColumns: 1,
		Columns: []datasession.Column{{Name: "score", Label: "评分", Type: "numeric"}},
		Rows:    [][]*string{{&value}},
	}
	req := datasession.Request{Op: "table", StableOnly: true, Name: "jb", Limit: 1, ColumnLimit: 1}
	calls := 0
	fetch := func(q datasession.Request) (*datasession.Table, error) {
		calls++
		if calls != 1 || q.Offset != 0 || q.ColumnOffset != 0 || q.ColumnLimit != 1 {
			t.Fatalf("label export read #%d: %+v", calls, q)
		}
		copy := *source
		copy.ExportRevision = "r1"
		return &copy, nil
	}
	path := filepath.Join(t.TempDir(), "labels.csv")
	if err := exportScienceResultWithOptions(t.Context(), path, source, req, ',', gridFileOptions{headers: true, safe: true, labels: true}, fetch, nil); err != nil {
		t.Fatal(err)
	}
	rows := readGridExport(t, path, ',')
	if calls != 1 || len(rows) != 2 || rows[0][0] != "评分" || rows[1][0] != "2008" {
		t.Fatalf("calls %d rows %#v", calls, rows)
	}
	calls = 0
	if err := exportScienceResultWithOptions(t.Context(), path, source, req, ',', gridFileOptions{headers: true, safe: true}, fetch, nil); err != nil {
		t.Fatal(err)
	}
	rows = readGridExport(t, path, ',')
	if rows[0][0] != "score" {
		t.Fatalf("names became %q", rows[0][0])
	}
	missing := filepath.Join(t.TempDir(), "partial.csv")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := exportScienceResultWithOptions(ctx, missing, source, req, ',', gridFileOptions{headers: true, safe: true, labels: true}, fetch, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("cancelled full export published a file: %v", err)
	}
}

func TestScienceGridExportPreviewDialog(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := previewGrid(scienceGridMenuPage())
	g.export.preview.scope = gridExportScopeLoaded
	g.export.preview.page = g.page
	g.export.preview.open = true
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("export preview requested data") })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 800, Height: 720}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	const header = "id,species,ht_m,age,active"
	snap := driver.Snapshot()
	for _, label := range snap.Labels {
		if strings.Contains(label.Value, header) {
			return
		}
	}
	for _, hit := range snap.Hits {
		if strings.Contains(hit.Label, header) {
			return
		}
	}
	var shown strings.Builder
	for i, label := range snap.Labels {
		if i == 40 {
			break
		}
		shown.WriteString(label.Value)
		shown.WriteByte('\n')
	}
	t.Fatalf("export preview did not show %q\n%s", header, shown.String())
}

func TestScienceGridExportPreviewEncoding(t *testing.T) {
	empty, first, last := "", "A", "B"
	g := previewGrid(&datasession.Table{
		Name: "example", Total: 2, TotalColumns: 2, QueryVersion: 1,
		Columns:  []datasession.Column{{Name: "id", Type: "character"}, {Name: "note", Type: "character"}},
		Rows:     [][]*string{{&first, &empty}, {&last, nil}},
		RowNames: []string{"r1", "r2"},
	})
	g.startCells(0, 2, false)
	g.extendCells(1, 2)
	g.export.omitHeaders = true
	check := func(columns int, key, csv string) {
		t.Helper()
		plan := g.exportPreviewPlan(true)
		want := csv
		if g.export.preview.tsv {
			want = strings.ReplaceAll(csv, ",", "\t")
		}
		if plan.columns != columns || plan.preview != want || plan.block != gridExportReady {
			t.Fatalf("expected %d fields and %q, got %+v", columns, want, plan)
		}
		for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
			want := i18n.Shared(lang, key)
			if got := plan.encodingHint(lang, g.export.distinguishEmpty); got != want || got == "" {
				t.Fatalf("encoding note = %q, want %q", got, want)
			}
		}
	}
	const single = "desktop.science.grid.exportPreview.encodingSingle"
	const same = "desktop.science.grid.exportPreview.encoding"
	const separate = "desktop.scienceGrid.distinguishEmptyHint"
	for _, tsv := range []bool{false, true} {
		g.export.preview.tsv = tsv
		g.export.preview.scope = gridExportScopeSelection
		g.export.includeRowNames = false
		g.export.distinguishEmpty = false
		check(1, single, "\"\"\n\"\"\n")
		g.export.distinguishEmpty = true
		check(1, single, "\"\"\n\"\"\n")
		g.export.includeRowNames = true
		check(2, separate, "r1,\"\"\nr2,\n")
		g.export.distinguishEmpty = false
		check(2, same, "r1,\nr2,\n")
		g.export.includeRowNames = false
		g.export.preview.scope = gridExportScopeLoaded
		check(2, same, "A,\nB,\n")
		g.export.preview.scope = gridExportScopeMatching
		g.export.distinguishEmpty = true
		check(2, separate, "A,\"\"\nB,\n")
	}
}

func TestScienceGridExportPreviewWrittenHeaders(t *testing.T) {
	value := "a"
	cols := []datasession.Column{
		{Name: "row.names", Label: " First "},
		{Name: "=1", Label: "  @x,\"y\"  "},
		{Name: "'=1", Label: "'@x,\"y\""},
		{Name: "-12", Label: " row.names "},
		{Name: "'-12"},
	}
	page := &datasession.Table{
		Name: "headers", Total: 1, TotalColumns: 34, ColumnOffset: 29, Columns: cols,
		Rows: [][]*string{{&value, &value, &value, &value, &value}}, RowNames: []string{"r1"},
	}
	g := previewGrid(page)
	for _, tsv := range []bool{false, true} {
		g.export.preview = gridExportPreview{scope: gridExportScopeLoaded, tsv: tsv}
		g.export.includeRowNames, g.export.raw, g.export.omitHeaders = true, false, false
		check := func(want []string, duplicates ...gridExportCheck) {
			t.Helper()
			plan := g.exportPreviewPlan(true)
			if plan.block != gridExportReady || plan.local == nil || plan.checksPartial || !slices.Equal(plan.checks, duplicates) {
				t.Fatalf("duplicate checks = %+v, want %+v", plan.checks, duplicates)
			}
			delimiter := g.export.preview.delimiter()
			file, err := plan.local.encode(t.Context(), delimiter, !g.export.omitHeaders, !g.export.raw)
			if err != nil || file != plan.preview {
				t.Fatalf("preview %q differs from output %q: %v", plan.preview, file, err)
			}
			rows := previewRecords(t, file, delimiter)
			if len(rows) == 0 || !slices.Equal(rows[0], want) {
				t.Fatalf("first file record = %q, want %q", rows, want)
			}
		}
		check([]string{"row.names", "row.names", "'=1", "'=1", "-12", "'-12"},
			gridExportCheck{0, "row.names"}, gridExportCheck{30, "row.names"}, gridExportCheck{31, "'=1"}, gridExportCheck{32, "'=1"})
		g.export.raw = true
		check([]string{"row.names", "row.names", "=1", "'=1", "-12", "'-12"},
			gridExportCheck{0, "row.names"}, gridExportCheck{30, "row.names"})
		g.export.raw, g.export.preview.labels = false, true
		check([]string{"row.names", "First", "'@x,\"y\"", "'@x,\"y\"", "row.names", "'-12"},
			gridExportCheck{0, "row.names"}, gridExportCheck{31, "'@x,\"y\""}, gridExportCheck{32, "'@x,\"y\""}, gridExportCheck{33, "row.names"})
		g.export.preview.scope = gridExportScopeSelection
		g.startCells(0, 4, false)
		check([]string{"row.names", "row.names"}, gridExportCheck{0, "row.names"}, gridExportCheck{33, "row.names"})
		g.export.includeRowNames = false
		check([]string{"row.names"})
		g.startCells(0, 3, false)
		check([]string{"'@x,\"y\""})
		g.extendCells(0, 2)
		check([]string{"'@x,\"y\"", "'@x,\"y\""}, gridExportCheck{31, "'@x,\"y\""}, gridExportCheck{32, "'@x,\"y\""})
		g.export.omitHeaders = true
		check([]string{"a", "a"})
	}
}

func TestScienceGridExportPreviewHeaderSchema(t *testing.T) {
	value := "a"
	cols := []datasession.Column{
		{Name: "first", Label: "row.names", Type: "character"},
		{Name: "middle", Label: "=1", Type: "character"},
		{Name: "last", Label: "'=1", Type: "character"},
	}
	page := &datasession.Table{
		Name: "wide", QueryVersion: 1, Total: 2, TotalColumns: 3, ColumnOffset: 1, Columns: cols[1:2],
		Rows: [][]*string{{&value}}, RowNames: []string{"r1"},
	}
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, ColumnOffset: 1, ColumnLimit: 1}, i18n.English, false)
	g := &f.tab.grid
	g.export.preview = gridExportPreview{open: true, page: g.page, scope: gridExportScopeMatching, labels: true}
	g.export.omitHeaders, g.export.includeRowNames = true, true
	d := f.driver(t)
	visible := func(text string) bool {
		for _, row := range d.Snapshot().Texts {
			if row.Value == text {
				return true
			}
		}
		return false
	}
	duplicates := i18n.Shared(g.language, "desktop.science.grid.exportPreview.duplicates")
	unique := i18n.Shared(g.language, "desktop.science.grid.exportPreview.unique")
	toggle := i18n.Shared(g.language, "desktop.scienceGrid.omitHeaders")
	if p := g.exportPreviewPlan(true); p.checksPartial || len(f.sent) != 0 || visible(unique) || visible(duplicates) {
		t.Fatal("a headerless export checked or fetched column names")
	}
	analysisClick(t, d, toggle)
	if len(f.sent) != 1 || f.sent[0].Op != "schema" || f.sent[0].CatalogToken == 0 || !g.exportPreviewPlan(true).checksPartial {
		t.Fatalf("expected one schema request for the missing headers, got %+v", f.sent)
	}
	f.tab.receiveCatalog(f.sent[0], datasession.Response{OK: true, Schema: cols})
	analysisPaint(t, d)
	want := []gridExportCheck{{0, "row.names"}, {1, "row.names"}, {2, "'=1"}, {3, "'=1"}}
	plan := g.exportPreviewPlan(true)
	if plan.checksPartial || !slices.Equal(plan.checks, want) || !visible(duplicates) || visible(unique) {
		t.Fatalf("all matching did not check the complete output headers: %+v", plan.checks)
	}
	if label := want[0].label(g.language); !strings.Contains(label, i18n.Shared(g.language, "desktop.science.grid.rowNames")) || !visible(label) {
		t.Fatalf("generated header lacked its own row-name label: %q", label)
	}
	analysisClick(t, d, toggle)
	if p := g.exportPreviewPlan(true); len(p.checks) != 0 || visible(duplicates) || visible(unique) {
		t.Fatal("omitting headers retained a header warning")
	}
	analysisClick(t, d, toggle)
	if len(f.sent) != 1 || !visible(duplicates) {
		t.Fatal("restoring headers did not reuse the accepted schema")
	}
}

func TestScienceGridExportPreviewSchemaRetry(t *testing.T) {
	value := "1"
	page := &datasession.Table{
		Name: "wide", QueryVersion: 1, Total: 2, TotalColumns: 2, ColumnOffset: 1,
		Columns: []datasession.Column{{Name: "value", Type: "numeric"}}, Rows: [][]*string{{&value}},
	}
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, ColumnOffset: 1, ColumnLimit: 1}, i18n.English, false)
	a, tab := f.app, f.tab
	p, g := a.project, &tab.grid
	p.science.busy = true
	// Exercise the real UI queue. The session goes away before any read
	// can start, so no subprocess, timers or background work are needed.
	p.science.client = nil
	g.export.preview = gridExportPreview{open: true, page: g.page, scope: gridExportScopeMatching}
	f.page = ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) { a.drawScienceGrid(c, p, tab) }})
	d := f.driver(t)
	pending := func() bool { return g.exportPreviewSchemaPending(g.exportPreviewPlan(true)) }
	if g.catalog.token != 0 || !pending() {
		t.Fatal("a busy session issued the read or prematurely unlocked the export")
	}
	p.science.busy = false
	analysisPaint(t, d)
	first := g.catalog.token
	if first == 0 || !pending() {
		t.Fatal("passive paint lost the schema read")
	}
	p.science.busy = true
	a.drain()
	if g.catalog.token != 0 || !pending() || g.catalog.failed {
		t.Fatal("a competing operation consumed the only attempt")
	}
	p.science.busy = false
	analysisPaint(t, d)
	if g.catalog.token == 0 || g.catalog.token == first {
		t.Fatal("the idle session did not retry once")
	}
	g.export.omitHeaders = true
	a.drain()
	if g.catalog.token != 0 || pending() || g.catalog.failed {
		t.Fatal("an obsolete read locked the headerless export")
	}
	g.export.omitHeaders = false
	analysisPaint(t, d)
	if g.catalog.token == 0 {
		t.Fatal("restoring the header did not request the schema")
	}
	a.drain()
	analysisPaint(t, d)
	if g.catalog.token != 0 || pending() || !g.catalog.failed || !g.exportPreviewPlan(true).checksPartial {
		t.Fatal("lost session should leave an explicit partial check and stop retrying")
	}

	g.catalog = gridCatalog{}
	g.export.preview.askedSchema = false
	page.TotalColumns = gridCatalogLimit + 1
	analysisPaint(t, d)
	if g.catalog.token != 0 || pending() || !g.exportPreviewPlan(true).checksPartial {
		t.Fatal("a table beyond the schema limit cannot wait for a full schema")
	}
	page.TotalColumns = 2
	analysisPaint(t, d)
	if g.catalog.token == 0 {
		t.Fatal("no queued request to invalidate")
	}
	page.Stale = true
	a.drain()
	if g.catalog.token != 0 || g.catalog.failed || g.keepExportPreview() {
		t.Fatal("an expired page kept its preview or applied an obsolete result")
	}
}
