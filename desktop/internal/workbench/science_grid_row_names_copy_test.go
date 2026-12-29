package workbench

import (
	"os"
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridCopySelectedRowNames(t *testing.T) {
	const key = "desktop.science.grid.context.copyRowNames"
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		page := gridFindData(8)
		page.RowNames = []string{"复查", "skip", "  ", "a\tb\n\"quoted\"", "=1+2", "复查", "@mail", "-12.5"}
		f := newAnalysisGrid(page, datasession.Request{}, lang, false)
		g := &f.tab.grid
		g.export.raw = true
		g.hideRowNames = lang == i18n.Chinese
		g.toggleFrozenRow(5)
		g.selectGridRow(2)
		included := []int{0, 2, 3, 4, 5, 6, 7}
		for _, row := range included {
			g.selected.Add(row)
		}
		g.syncGridSelection()
		d := f.driver(t)
		copied := queryPreviewClipboard(t)
		click := func(k string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, k)) }
		open := func(row int) {
			t.Helper()
			box, ok := g.cellRect(row, 0)
			if !ok {
				t.Fatal("row label was not visible")
			}
			pt := center(box)
			if err := d.ClickButton(pt.X, pt.Y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		const want = "复查\n\"  \"\n\"a\tb\n\"\"quoted\"\"\"\n'=1+2\n复查\n'@mail\n-12.5"
		for _, row := range []int{0, 5} {
			*copied = ""
			open(row)
			click(key)
			if *copied != want || !slices.Equal(included, g.selectedFields().rows) || g.active != 0 || !g.export.raw || g.export.includeRowNames || len(f.sent) != 0 {
				t.Fatalf("incorrect row names %q, selection %v", *copied, g.selectedFields().rows)
			}
			analysisPaint(t, d)
		}
		open(1)
		click("desktop.science.grid.context.copyRowName")
		if *copied != "skip" || !slices.Equal(g.selectedFields().rows, []int{1}) {
			t.Fatal("unselected row retained the previous selection")
		}
		g.startCells(2, 2, false)
		g.extendCells(5, 3)
		analysisPaint(t, d)
		click("desktop.scienceGrid.actions")
		click("desktop.science.grid.analysis.exportOptions")
		click(key)
		if *copied != "\"  \"\n\"a\tb\n\"\"quoted\"\"\"\n'=1+2\n复查" || g.cells.anchorColumn != 2 || g.active != 3 {
			t.Fatal("copying names changed the data rectangle")
		}
		open(3)
		click("desktop.science.grid.context.copyRowName")
		if *copied != "a\tb\n\"quoted\"" || g.cells.anchorColumn != 0 || g.selected.Len() != 1 {
			t.Fatal("a rectangle unexpectedly claimed its row labels")
		}
	}
}

func TestScienceGridCopySelectedRowNamesGuards(t *testing.T) {
	for _, tc := range []string{"automatic", "partial", "empty", "expired", "stale", "slice", "transpose", "nested", "index"} {
		t.Run(tc, func(t *testing.T) {
			p := gridFindData(2)
			p.RowNames = []string{"A", "B"}
			g := gridQualityGrid(p)
			g.selectGridRow(1)
			switch tc {
			case "automatic":
				p.RowNames = nil
			case "partial":
				p.RowNames = p.RowNames[:1]
			case "empty":
				g.selected.Clear()
			case "expired":
				p.Stale = true
			case "stale":
				g.stale = true
			case "slice":
				g.slice.on = true
			case "transpose":
				g.transpose.on = true
			case "nested":
				g.listDrill.on = true
			case "index":
				g.selected.Add(3)
			}
			if got, err := g.selectedRowNamesTSV(); err == nil || got != "" {
				t.Fatalf("copied stale labels %q", got)
			}
		})
	}
	p := &datasession.Table{Name: "zero", Rows: [][]*string{{}, {}}, Total: 2, RowNames: []string{"", "label"}}
	g := gridQualityGrid(p)
	g.selectGridRow(0)
	g.selected.Add(1)
	if got, err := g.selectedRowNamesTSV(); err != nil || got != "\"\"\nlabel" {
		t.Fatalf("zero-column labels %q %v", got, err)
	}
}

func TestScienceGridCopySelectedRowNamesRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 checks R row-name sources")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-Hans"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `
		m <- matrix(1:7,ncol=1,dimnames=list(c('', ' ', '患者', '患者', NA_character_, '-4', '@demo'),NULL))
		mixed <- matrix(1:5,ncol=1,dimnames=list(c('', '1', NA_character_, '3', '患者'),NULL))
		auto <- data.frame(id=1:2)
		compact <- data.frame(id=1:3,row.names=1:3)
		no_names <- matrix(1:3)`})
	h.settleChain()
	for _, tc := range []struct{ name, want string }{
		{"m", "'@demo\n-4\n\"\"\n患者\n患者\n\" \"\n\"\""},
		{"mixed", "患者\n3\n\"\"\n1\n\"\""},
		{"auto", ""}, {"compact", "3\n2\n1"}, {"no_names", ""},
	} {
		a.sendScience(p, datasession.Request{Op: "table", Name: tc.name, Limit: 10, ColumnLimit: 1, SortColumn: 1, Descending: true})
		h.settleChain()
		tab := p.science.tables.recent
		if tab == nil || tab.page == nil || tab.page.Name != tc.name || len(tab.page.Rows) < 2 {
			t.Fatalf("missing R table %s", tc.name)
		}
		g := &tab.grid
		g.startCells(0, 1, false)
		g.extendCells(g.Len()-1, 1)
		got, err := g.selectedRowNamesTSV()
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Fatalf("%s labels %q err=%v", tc.name, got, err)
		}
		if tc.name == "mixed" {
			if !slices.Equal(g.page.SourceRows, []int{5, 4, 3, 2, 1}) || g.rowTitle(4) != "5" {
				t.Fatal("missing label changed the source or view position")
			}
			g.toggleFind()
			g.find.options.rowNames = true
			for _, check := range []struct {
				text string
				row  int
			}{{"1", 3}, {"3", 1}} {
				g.find.field.SetText(check.text)
				g.updateFind()
				if g.find.total != 1 || g.currentRow() != check.row {
					t.Fatalf("matched a generated position for label %q", check.text)
				}
			}
			g.toggleFind()
		}
	}
}
