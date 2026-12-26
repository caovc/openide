package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceGridRecordSearchCaseIndex(t *testing.T) {
	f := wideRecordFixture()
	g := &f.tab.grid
	g.showDetail()
	index := &g.detail.index
	if fields := g.matchRecordColumns("#4096"); len(fields) != 1 || fields[0].number != gridCatalogLimit || index.keys != nil {
		t.Fatal("number lookup scanned text")
	}
	if fields := g.matchRecordColumns("StUdY"); len(fields) != gridCatalogLimit || len(index.keys) != gridCatalogLimit {
		t.Fatal("case-insensitive name search omitted columns")
	}
	keys := &index.keys[0]
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"sCoRe", gridCatalogLimit - 1}, {" 末次追踪 ", 1}, {"#33", 1}, {"numeric", 0}, {"study", gridCatalogLimit},
	} {
		if fields := g.matchRecordColumns(tc.query); len(fields) != tc.want || &index.keys[0] != keys {
			t.Fatalf("query %q rebuilt search text or matched %d columns", tc.query, len(fields))
		}
	}
	replacement := slices.Clone(g.catalog.columns)
	replacement[87].Label = "末次追踪"
	replacement[len(replacement)-1].Label = "Baseline"
	g.catalog.columns = replacement
	if fields := g.matchRecordColumns("末次追踪"); len(fields) != 1 || fields[0].number != 88 || &index.keys[0] == keys || len(f.sent) > 0 {
		t.Fatal("new dictionary reused search text from a previous window or read a record")
	}
	if fields := g.matchRecordColumns(""); len(fields) != len(g.page.Columns) || index.keys != nil || index.schema != nil {
		t.Fatal("clearing the query retained a catalog index in local field search")
	}
}

func TestScienceGridRecordSearchTextBudget(t *testing.T) {
	cols := make([]datasession.Column, gridCatalogLimit)
	label := strings.Repeat("X", gridOverviewTextLimit/gridCatalogLimit)
	for i := range cols {
		cols[i].Label = label
	}
	cols[len(cols)-1].Label += "尾"
	g := &scienceGrid{page: &datasession.Table{Columns: cols[:1], TotalColumns: len(cols)}}
	g.catalog.columns = cols
	fields := g.matchRecordColumns("x尾")
	if len(fields) != 1 || fields[0].number != gridCatalogLimit || g.detail.index.keys != nil {
		t.Fatal("text budget truncated search or retained oversized labels")
	}
}
