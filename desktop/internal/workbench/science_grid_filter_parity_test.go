package workbench

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

// Use the same expected source IDs as the Windows SAS COM test. Exercise
// Apply on the already open tab, including transitions to and from no rows.
func TestScienceGridFilterParityRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the Ark grid and filter editor")
	}
	data, err := os.ReadFile("../../../integrations/testdata/grid-filter-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases struct {
		Notes json.RawMessage
		Steps []struct {
			Name    string
			Filters []datasession.Filter
			IDs     []int
		}
		Text []struct {
			Name   string
			Filter datasession.Filter
			IDs    []int
		}
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Steps) < 5 || len(cases.Text) < 13 {
		t.Fatal("incomplete filter fixture")
	}
	notes, err := json.Marshal(string(cases.Notes))
	if err != nil {
		t.Fatal(err)
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: fmt.Sprintf(`
notes <- jsonlite::fromJSON(%s)
gridcases <- data.frame(id=1:120,arm=rep(c("A","B","C"),40),
    note=c(notes,rep(NA_character_,120-length(notes))), stringsAsFactors=FALSE)
rstrings <- data.frame(id=1:8,note=c(""," ",NA_character_,"NA","a,b","O'Brien",'"quoted"',"中文"), stringsAsFactors=FALSE)`, notes)})
	open := func(name string, cols, rows int) {
		t.Helper()
		send(datasession.Request{Op: "table", Name: name, Limit: 250, SortColumn: 1, ColumnLimit: cols})
		tab := s.tables.recent
		if tab == nil || tab.page == nil || tab.page.Name != name || tab.page.Total != rows || len(tab.page.Rows) != rows {
			t.Fatalf("missing %s rows: %.500s", name, s.console)
		}
	}
	check := func(name string, filters []datasession.Filter, want []int) {
		t.Helper()
		tab := s.tables.recent
		g, page := &tab.grid, tab.page
		h.sendNamed(h.shared("desktop.scienceQuery.title"))
		h.settleChain()
		g.filters = cloneQueryFilters(filters)
		h.redraw()
		if reason := g.problem(a.language()); !g.open || reason != "" {
			t.Fatalf("%s: dialog not ready: %q", name, reason)
		}
		h.sendNamed(h.shared("desktop.scienceQuery.apply"))
		h.settleChain()
		got := tab.page
		if s.tables.recent != tab || got == nil || got == page || g.open || g.stale {
			t.Fatalf("%s: filter did not replace the open preview: %.500s", name, s.console)
		}
		if got.Total != len(want) || len(got.Rows) != len(want) || !slices.Equal(got.SourceRows, want) {
			t.Fatalf("%s: filtered %d source IDs %v, want %v", name, got.Total, got.SourceRows, want)
		}
		for row, id := range want {
			v := g.raw(row, 1)
			if v == nil || *v != strconv.Itoa(id) {
				t.Fatalf("%s row %d: id should match source %d", name, row, id)
			}
		}
	}
	open("gridcases", 3, 120)
	for _, c := range cases.Steps {
		check(c.Name, c.Filters, c.IDs)
	}
	for _, c := range cases.Text {
		check(c.Name, []datasession.Filter{c.Filter}, c.IDs)
	}

	// Character blanks collapse to missing in SAS. R can distinguish them.
	open("rstrings", 2, 8)
	for _, c := range []struct {
		name string
		rule datasession.Filter
		ids  []int
	}{
		{"empty", datasession.Filter{Column: 2, Op: "eq"}, []int{1}},
		{"one space", datasession.Filter{Column: 2, Op: "eq", Value: " "}, []int{2}},
		{"missing", datasession.Filter{Column: 2, Op: "missing"}, []int{3}},
		{"literal NA", datasession.Filter{Column: 2, Op: "eq", Value: "NA"}, []int{4}},
		{"text list", datasession.Filter{Column: 2, Op: "in", Values: []string{"", "a,b", "O'Brien", `"quoted"`, "中文"}}, []int{1, 5, 6, 7, 8}},
	} {
		check(c.name, []datasession.Filter{c.rule}, c.ids)
	}
}
