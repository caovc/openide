package workbench

import (
	"encoding/csv"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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

func TestScienceGridClipboardPreservesSingleMissingRow(t *testing.T) {
	g := scienceGrid{page: &datasession.Table{Columns: []datasession.Column{{Name: "value"}}, Rows: [][]*string{{nil}}}}
	g.selected.Add(0)
	if got, err := g.selectionTSV(); err != nil || got != "\"\"" {
		t.Fatalf("missing record copied as %q (%v)", got, err)
	}
}
