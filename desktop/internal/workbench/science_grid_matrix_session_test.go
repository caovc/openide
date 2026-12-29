package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridMatrixRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises matrix axes and source rows in R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	pick := func(key string) { t.Helper(); h.sendNamed(h.shared(key)) }
	copied := queryPreviewClipboard(t)
	send(datasession.Request{Op: "execute", Code: `duplicates <- matrix(c(20L,10L,40L,30L,4L,2L,3L,1L), nrow=4L,
  dimnames=list(c("repeat","repeat","C","D"), c("x","x")))
bare <- matrix(c(30L,10L,20L,3L,1L,2L), ncol=2L)
one_row <- matrix(c(7L,9L), nrow=1L, dimnames=list("single", c("left","right")))
one_col <- matrix(c(3L,NA_integer_,5L), ncol=1L, dimnames=list(c("same","same","last"), "score"))
zero_rows <- matrix(integer(), nrow=0L, ncol=2L, dimnames=list(NULL,c("x","y")))
zero_cols <- matrix(integer(), nrow=2L, ncol=0L, dimnames=list(c("r1","r2"),NULL))
zero_both <- matrix(integer(), nrow=0L, ncol=0L)`})
	open := func(name string, rows int, columns ...string) *scienceGrid {
		t.Helper()
		send(datasession.Request{Op: "table", Name: name, Limit: 100, ColumnLimit: 30})
		tab := s.tables.recent
		if tab == nil || tab.page == nil || tab.page.Name != name || tab.grid.page != tab.page ||
			tab.page.Total != rows || len(tab.page.Rows) != rows || tab.page.TotalColumns != len(columns) || len(tab.page.Columns) != len(columns) {
			t.Fatalf("expected a %d by %d matrix for %s: %.400s", rows, len(columns), name, s.console)
		}
		g := &tab.grid
		for i, want := range columns {
			if g.page.Columns[i].Name != want || g.titles[i+1] != want || g.headings[i+1].rect.Width <= 0 {
				t.Fatalf("%s: missing column %d (%s)", name, i+1, want)
			}
		}
		for i, fields := range tab.page.Rows {
			if len(fields) != len(columns) {
				t.Fatalf("%s row %d changed rank", name, i+1)
			}
		}
		return g
	}
	checkRows := func(g *scienceGrid, original []int, labels ...string) {
		t.Helper()
		if !slices.Equal(g.page.SourceRows, original) || !slices.Equal(g.page.RowNames, labels) {
			t.Fatalf("%s: source rows %v, row names %v", g.page.Name, g.page.SourceRows, g.page.RowNames)
		}
		for i := range original {
			want := strconv.Itoa(i + 1)
			if len(labels) > 0 {
				want += "  " + labels[i]
			}
			if text := g.Cell(i, 0); text != want {
				t.Fatalf("%s: row title %q, want %q", g.page.Name, text, want)
			}
		}
	}
	copyAll := func(g *scienceGrid, names bool, want string) {
		t.Helper()
		const menu = "desktop.scienceGrid.actions"
		pick(menu)
		if g.continuous {
			pick("desktop.science.grid.scroll.selectAll")
		} else {
			pick("desktop.science.grid.selectPage")
		}
		pick(menu)
		if g.includeRowNames() != names {
			pick("desktop.science.grid.analysis.exportOptions")
			pick("desktop.science.grid.includeRowNames")
			h.key(gfx.KeyLeft)
		}
		*copied = ""
		pick("desktop.science.grid.copySelection")
		if *copied != want {
			t.Fatalf("%s copied %q, want %q", g.page.Name, *copied, want)
		}
	}
	sortBy := func(g *scienceGrid, column int) {
		t.Helper()
		previous := g.page
		clickGridHeaderWith(t, h.driver, g, column, 0)
		h.settleChain()
		if g.page == previous || g.request.SortColumn != column || g.request.Descending {
			t.Fatalf("%s did not sort ascending on column %d", g.page.Name, column)
		}
	}

	g := open("duplicates", 4, "x", "x")
	checkRows(g, []int{1, 2, 3, 4}, "repeat", "repeat", "C", "D")
	if !g.page.Columns[0].Ambiguous || !g.page.Columns[1].Ambiguous {
		t.Fatal("duplicate matrix headers must not identify unique fields")
	}
	sortBy(g, 2)
	checkRows(g, []int{4, 2, 3, 1}, "D", "repeat", "C", "repeat")
	if g.includeRowNames() {
		t.Fatal("matrix row names must be omitted from the clipboard by default")
	}
	copyAll(g, false, "30\t1\n10\t2\n40\t3\n20\t4")
	copyAll(g, true, "D\t30\t1\nrepeat\t10\t2\nC\t40\t3\nrepeat\t20\t4")
	// Target the first x, keeping the second x as the active sort key.
	openGridAxisFilter(t, h, g, 1)
	pick("desktop.scienceQuery.operator")
	pick("desktop.scienceQuery.le")
	pick("desktop.scienceQuery.value")
	h.typeText("20")
	pick("desktop.scienceQuery.apply")
	h.settleChain()
	if g.request.SortColumn != 2 || len(g.request.Filters) != 1 || g.request.Filters[0].Column != 1 || g.page.Total != 2 {
		t.Fatalf("filter or sort lost its positional identity: %.300s", s.console)
	}
	checkRows(g, []int{2, 1}, "repeat", "repeat")
	copyAll(g, true, "repeat\t10\t2\nrepeat\t20\t4")

	g = open("bare", 3, "V1", "V2")
	sortBy(g, 1)
	checkRows(g, []int{2, 3, 1})
	copyAll(g, false, "10\t1\n20\t2\n30\t3")
	g = open("one_row", 1, "left", "right")
	checkRows(g, []int{1}, "single")
	copyAll(g, true, "single\t7\t9")
	g = open("one_col", 3, "score")
	checkRows(g, []int{1, 2, 3}, "same", "same", "last")
	if g.Cell(1, 1) != g.missing {
		t.Fatal("missing value disappeared from a one-column matrix")
	}
	copyAll(g, false, "3\n\"\"\n5")

	empty := func(g *scienceGrid) {
		t.Helper()
		want := h.shared("desktop.scienceGrid.empty")
		for _, item := range h.driver.Snapshot().Texts {
			if item.Value == want {
				return
			}
		}
		t.Fatalf("%s: missing empty-source explanation", g.page.Name)
	}
	empty(open("zero_rows", 0, "x", "y"))
	g = open("zero_cols", 2)
	checkRows(g, []int{1, 2}, "r1", "r2")
	if len(g.columns) != 1 || len(g.headings) != 1 || !gridScrollHit(t, h.driver, h.shared("desktop.scienceGrid.details")).Disabled {
		t.Fatal("row-only matrix exposed a nonexistent data column")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.toggle"))
	if err := h.driver.Type("r"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, h.driver, g)
	if !g.find.key.rowNames || g.find.total != 2 {
		t.Fatal("zero-column matrix did not search its row names by default")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.selectRows"))
	if got, err := g.selectedRowNamesTSV(); g.find.open || g.active != 0 || got != "r1\nr2" || err != nil {
		t.Fatalf("row-only matrix did not retain selected names: %q %v", got, err)
	}
	empty(open("zero_both", 0))
}
