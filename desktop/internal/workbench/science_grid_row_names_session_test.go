package workbench

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

// Column names and labels can be identical, even within one matrix.
// Match the button by its accessible description, which includes the ordinal.
func openGridAxisFilter(t *testing.T, h *harness, g *scienceGrid, col int) {
	t.Helper()
	label := h.shared("desktop.scienceGrid.columnFilter")
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleButton && hit.Label == label && hit.Description == g.headings[col].metadata {
			h.sendClick(center(hit.Bounds))
			if !g.open || len(g.filters) != 1 || g.filters[0].Column != g.page.ColumnOffset+col {
				t.Fatalf("filter did not target field %d", col)
			}
			return
		}
	}
	t.Fatalf("missing filter for %s", g.headings[col].metadata)
}

func TestScienceGridRowNamesRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises automatic and named source rows in R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	pick := func(key string) { t.Helper(); h.sendNamed(h.shared(key)) }
	a.sendScience(p, datasession.Request{Op: "execute", Code: "automatic <- data.frame(id=1:120, group=rep(c('B','A'),60)); named <- automatic; rownames(named) <- sprintf('r%03d', named$id)"})
	h.settleChain()
	for _, name := range []string{"automatic", "named"} {
		a.sendScience(p, datasession.Request{Op: "table", Name: name, Limit: 100, ColumnLimit: 30, SortColumn: 1, Descending: true})
		h.settleChain()
		tab := p.science.tables.recent
		if tab == nil || tab.page == nil || tab.page.Name != name {
			t.Fatalf("missing %s rows: %.400s", name, p.science.console)
		}
		g := &tab.grid
		check := func(offset, step int, hidden bool) {
			t.Helper()
			page := g.page
			total := 120 / step
			n := min(100, total-offset)
			if page == nil || page.Offset != offset || page.Total != total || g.Len() != n || len(page.SourceRows) != n ||
				g.request.SortColumn != 1 || !g.request.Descending || g.hideRowNames != hidden ||
				name == "automatic" && len(page.RowNames) != 0 || name == "named" && len(page.RowNames) != n {
				t.Fatalf("%s: wrong page or sort at offset %d, step %d, hidden %v", name, offset, step, hidden)
			}
			for i, source := range page.SourceRows {
				id := 120 - (offset+i)*step
				value := g.raw(i, 1)
				if value == nil || *value != strconv.Itoa(id) || source != id {
					t.Fatalf("%s: result %d did not come from source %d", name, offset+i+1, id)
				}
				if step == 2 {
					if group := g.raw(i, 2); group == nil || *group != "A" {
						t.Fatalf("%s: row %d was not in group A", name, id)
					}
				}
				want := strconv.Itoa(offset + i + 1)
				if name == "named" {
					label := fmt.Sprintf("r%03d", id)
					if page.RowNames[i] != label {
						t.Fatalf("source %d has row name %q", id, page.RowNames[i])
					}
					if !hidden {
						want += "  " + label
					}
				}
				if got := g.Cell(i, 0); got != want {
					t.Fatalf("%s: source %d title %q, want %q", name, id, got, want)
				}
			}
		}
		inspect := func(offset, step int) {
			t.Helper()
			check(offset, step, false)
			if name == "automatic" {
				return
			}
			before := g.page
			pick("desktop.scienceGrid.actions")
			pick("desktop.science.grid.showRowNames")
			check(offset, step, true)
			pick("desktop.science.grid.showRowNames")
			h.key(gfx.KeyEscape)
			check(offset, step, false)
			if g.page != before || p.science.busy || g.actionsOpen {
				t.Fatal("showing or hiding row names requested data or left the menu open")
			}
		}
		inspect(0, 1)
		pick("desktop.scienceGrid.nextRows")
		h.settleChain()
		inspect(100, 1)
		openGridAxisFilter(t, h, g, 2)
		pick("desktop.scienceQuery.operator")
		pick("desktop.scienceQuery.eq")
		pick("desktop.scienceQuery.value")
		h.typeText("A")
		pick("desktop.scienceQuery.apply")
		h.settleChain()
		inspect(0, 2)
	}
}
