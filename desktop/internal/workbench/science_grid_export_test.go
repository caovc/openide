package workbench

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridSingleColumnEmptyRecords(t *testing.T) {
	empty, first, last := "", "first", "two,\tlines\nhere"
	selection := &gridSelection{
		page: &datasession.Table{
			Columns: []datasession.Column{{Name: ""}},
			Rows:    [][]*string{{nil}, {&first}, {&empty}, {nil}, {&last}, {&empty}},
		},
		rows: []int{0, 1, 2, 3, 4, 5},
	}
	for _, delimiter := range []rune{',', '\t'} {
		for _, headers := range []bool{true, false} {
			encoded, err := selection.encode(t.Context(), delimiter, headers, headers)
			if err != nil {
				t.Fatal(err)
			}
			reader := csv.NewReader(strings.NewReader(encoded))
			reader.Comma = delimiter
			rows, err := reader.ReadAll()
			want := []string{"", first, "", "", last, ""}
			if headers {
				want = append([]string{""}, want...)
			}
			if err != nil || len(rows) != len(want) {
				t.Fatalf("delimiter %q, headers %t: rows=%q, err=%v, encoded=%q", delimiter, headers, rows, err, encoded)
			}
			for i, row := range rows {
				if len(row) != 1 || row[0] != want[i] {
					t.Fatalf("row %d = %q, want %q", i, row, want[i])
				}
			}
		}
	}
}

func TestScienceGridExportDistinguishesEmptyString(t *testing.T) {
	en := i18n.Shared(i18n.English, "desktop.scienceGrid.distinguishEmpty")
	zh := i18n.Shared(i18n.Chinese, "desktop.scienceGrid.distinguishEmpty")
	hintEn := i18n.Shared(i18n.English, "desktop.scienceGrid.distinguishEmptyHint")
	hintZh := i18n.Shared(i18n.Chinese, "desktop.scienceGrid.distinguishEmptyHint")
	if en == "" || zh == "" || hintEn == "" || hintZh == "" || en == zh || hintEn == hintZh {
		t.Fatalf("empty-text export choice: %q %q hint %q %q", en, zh, hintEn, hintZh)
	}

	empty, kept, note := "", "1", "a,b"
	id := "2"
	sourceTotal := 80
	page := &datasession.Table{
		Name: "kept", QueryVersion: 1, Total: 120, SourceTotal: &sourceTotal, TotalColumns: 3,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "city", Type: "character"},
		},
		Rows: [][]*string{{&kept, &empty, &note}, {&id, nil, &note}},
	}
	req := datasession.Request{
		Op: "table", Name: "kept", Query: "kept-query",
		Filters:  []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}},
		SortKeys: []datasession.SortKey{{Column: 2, Descending: true}},
	}
	g := new(scienceGrid)
	g.accept(page, req, i18n.English)
	g.selected.Add(0)
	g.selected.Add(1)
	query, total, source := g.request.Query, g.page.Total, g.page.SourceTotal
	filter, sort := g.request.Filters[0], g.request.SortKeys[0]

	g.export.distinguishEmpty = false
	plainSel := g.selectedFields()
	plain, err := plainSel.encode(t.Context(), ',', true, true)
	if err != nil {
		t.Fatal(err)
	}
	g.export.distinguishEmpty = true
	distinct, err := g.selectedFields().encode(t.Context(), ',', true, true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := plainSel.encode(t.Context(), ',', true, true)
	if err != nil {
		t.Fatal(err)
	}
	const blank = "id,note,city\n1,,\"a,b\"\n2,,\"a,b\"\n"
	const quoted = "id,note,city\n1,\"\",\"a,b\"\n2,,\"a,b\"\n"
	if plain != blank || again != blank || distinct != quoted || plain == distinct {
		t.Fatalf("blank %q quoted %q again %q", plain, distinct, again)
	}
	tsv, err := g.selectedFields().encode(t.Context(), '\t', true, true)
	if err != nil || tsv != "id\tnote\tcity\n1\t\"\"\ta,b\n2\t\ta,b\n" {
		t.Fatalf("tsv %q (%v)", tsv, err)
	}
	if g.page != page || g.request.Query != query || g.page.Total != total || g.page.SourceTotal != source || source == nil || *source != 80 || total != 120 {
		t.Fatalf("export rewrote the loaded result: query %q total %d source %v", g.request.Query, g.page.Total, g.page.SourceTotal)
	}
	if len(g.request.Filters) != 1 || g.request.Filters[0].Column != filter.Column || g.request.Filters[0].Op != filter.Op || g.request.Filters[0].Value != filter.Value || len(g.request.SortKeys) != 1 || g.request.SortKeys[0] != sort {
		t.Fatalf("export rewrote filter %#v or sort %#v", g.request.Filters, g.request.SortKeys)
	}
	if page.Rows[0][1] == nil || *page.Rows[0][1] != "" || page.Rows[1][1] != nil {
		t.Fatal("export rewrote the loaded empty string or missing value")
	}
}

func TestScienceGridClipboardPreservesSingleMissingRow(t *testing.T) {
	g := scienceGrid{page: &datasession.Table{Columns: []datasession.Column{{Name: "value"}}, Rows: [][]*string{{nil}}}}
	g.selected.Add(0)
	if got, err := g.selectionTSV(); err != nil || got != "\"\"" {
		t.Fatalf("missing record copied as %q (%v)", got, err)
	}
}

func TestScienceGridClipboardDistinguishesEmptyString(t *testing.T) {
	// Copy reads the accepted page. This test has no session callback.
	empty, kept, note := "", "1", "a,b"
	id := "2"
	sourceTotal := 80
	page := &datasession.Table{
		Name: "kept", QueryVersion: 1, Total: 120, SourceTotal: &sourceTotal, TotalColumns: 3,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "city", Type: "character"},
		},
		Rows: [][]*string{{&kept, &empty, &note}, {&id, nil, &note}},
	}
	req := datasession.Request{
		Op: "table", Name: "kept", Query: "kept-query",
		Filters:  []datasession.Filter{{Column: 1, Op: "eq", Value: "A"}},
		SortKeys: []datasession.SortKey{{Column: 2, Descending: true}},
	}
	g := new(scienceGrid)
	g.accept(page, req, i18n.English)
	g.selected.Add(0)
	g.selected.Add(1)
	if g.export.distinguishEmpty {
		t.Fatal("clipboard started with the file option on")
	}

	copied, err := g.selectionTSV()
	const clip = "1\t\"\"\ta,b\n2\t\ta,b"
	if err != nil || copied != clip {
		t.Fatalf("clipboard = %q (%v)", copied, err)
	}
	rowsCopied, err := g.selection().tsv()
	if err != nil || rowsCopied != clip {
		t.Fatalf("row clipboard = %q (%v)", rowsCopied, err)
	}
	file, err := g.selectedFields().encode(t.Context(), '\t', false, false)
	const blankTSV = "1\t\ta,b\n2\t\ta,b\n"
	if err != nil || file != blankTSV {
		t.Fatalf("default tsv export = %q (%v)", file, err)
	}
	csvFile, err := g.selectedFields().encode(t.Context(), ',', false, false)
	const blankCSV = "1,,\"a,b\"\n2,,\"a,b\"\n"
	if err != nil || csvFile != blankCSV {
		t.Fatalf("default csv export = %q (%v)", csvFile, err)
	}
	reader := csv.NewReader(strings.NewReader(copied))
	reader.Comma = '\t'
	parsed, err := reader.ReadAll()
	if err != nil || len(parsed) != 2 || len(parsed[0]) != 3 || len(parsed[1]) != 3 || parsed[0][1] != "" || parsed[1][1] != "" {
		t.Fatalf("reader split the quoted empty field from the blank field: %#v (%v)", parsed, err)
	}
	if g.page != page || g.request.Query != "kept-query" || g.page.Total != 120 || g.page.SourceTotal == nil || *g.page.SourceTotal != 80 || g.export.distinguishEmpty {
		t.Fatal("clipboard rewrote the loaded result or turned on the file option")
	}
	if len(g.request.Filters) != 1 || g.request.Filters[0].Column != 1 || g.request.Filters[0].Op != "eq" || g.request.Filters[0].Value != "A" || len(g.request.SortKeys) != 1 || g.request.SortKeys[0].Column != 2 || !g.request.SortKeys[0].Descending {
		t.Fatalf("clipboard rewrote filter %#v or sort %#v", g.request.Filters, g.request.SortKeys)
	}
	if page.Rows[0][1] == nil || *page.Rows[0][1] != "" || page.Rows[1][1] != nil {
		t.Fatal("clipboard rewrote the loaded empty string or missing value")
	}

	keptNote := "keep"
	one := new(scienceGrid)
	one.accept(&datasession.Table{
		Columns: []datasession.Column{{Name: "note"}},
		Rows:    [][]*string{{nil}, {&keptNote}, {&empty}},
	}, datasession.Request{}, i18n.English)
	one.selected.Add(0)
	one.selected.Add(1)
	one.selected.Add(2)
	oneClip, err := one.selectionTSV()
	if err != nil || oneClip != "\"\"\nkeep\n\"\"" {
		t.Fatalf("one-column clipboard = %q (%v)", oneClip, err)
	}
	oneReader := csv.NewReader(strings.NewReader(oneClip))
	oneRows, err := oneReader.ReadAll()
	if err != nil || len(oneRows) != 3 || oneRows[0][0] != "" || oneRows[1][0] != "keep" || oneRows[2][0] != "" {
		t.Fatalf("one-column clipboard dropped a row: %q %#v (%v)", oneClip, oneRows, err)
	}

	g.transpose = gridTranspose{
		on:       true,
		headers:  []string{"case-01", "case-02"},
		lines:    []gridTransposeLine{{title: "note", values: []string{"", ""}, missing: []bool{false, true}}},
		rowFirst: 1, rowLast: 2, colFirst: 2, colLast: 2,
	}
	swapped, err := g.selectionTSV()
	rangeLine := i18n.SharedFormat(i18n.English, "desktop.science.grid.transpose.range", map[string]string{
		"rows": "1–2", "columns": "2",
	})
	wantSwap := rangeLine + "\n\tcase-01\tcase-02\nnote\t\"\"\t"
	if err != nil || swapped != wantSwap || g.page != page || g.export.distinguishEmpty || page.Rows[1][1] != nil {
		t.Fatalf("swapped clipboard = %q (%v)", swapped, err)
	}
}
