package workbench

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridFindColumnFixture(lang i18n.Language, sas bool) *analysisGrid {
	page := gridFindData(8)
	page.ColumnOffset, page.TotalColumns = 30, 35
	page.Columns[1].Name = page.Columns[2].Name
	page.Rows[0][1], page.Rows[2][1] = new("East"), new("East Bay")
	f := newAnalysisGrid(page, datasession.Request{ColumnOffset: 30, Query: "stations", SortColumn: 31}, lang, sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.toggleFrozenRow(5)
	g.startCells(2, 2, false)
	g.extendCells(5, 3)
	return f
}

func TestScienceGridFindStartingColumn(t *testing.T) {
	for _, tc := range []struct {
		width int
		lang  i18n.Language
		sas   bool
	}{{160, i18n.English, false}, {260, i18n.Chinese, true}, {520, i18n.English, true}, {840, i18n.Chinese, false}} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := gridFindColumnFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			source, request := g.page, g.request
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 520}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			label := func(id string) string { return i18n.Shared(tc.lang, id) }
			toggle := label("desktop.science.grid.find.startOnly")
			analysisClick(t, d, label("desktop.science.grid.find.toggle"))
			hit := gridScrollHit(t, d, toggle)
			if hit.Disabled || hit.Checked || hit.Bounds.Width < 22 || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(tc.width) || !strings.Contains(hit.Hint, "33") || !strings.Contains(hit.Hint, "region") {
				t.Fatalf("wrong field or clipped toggle: %+v", hit)
			}
			if err := d.Type("east"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 6 || g.active != 2 {
				t.Fatal("unrestricted search did not reach the earlier field")
			}
			analysisClick(t, d, toggle)
			awaitGridFind(t, d, g)
			if g.find.total != 4 || g.active != 3 || g.find.startColumn != 3 || !gridScrollHit(t, d, toggle).Checked || !strings.Contains(g.find.location, "33") {
				t.Fatalf("wrong restricted matches: %v at %v", g.find.total, g.find.location)
			}
			if hit, _ := g.findHit(0, 2); hit {
				t.Fatal("matched an identical name outside the original field")
			}
			if hit, current := g.findHit(0, 3); !hit || !current {
				t.Fatal("active match was not shown")
			}
			if err := d.Key(gfx.KeyEnter, ui.Shift); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.currentRow() != 5 || g.find.current != 4 {
				t.Fatal("previous match did not wrap within the starting column")
			}
			analysisClick(t, d, toggle)
			awaitGridFind(t, d, g)
			if g.find.total != 6 || g.active != 2 {
				t.Fatal("scope toggle did not restore all loaded fields")
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.find.open || g.active != 3 || g.currentRow() != 5 || g.cells.anchorColumn != 2 || g.selected.Len() != 4 {
				t.Fatal("dismiss changed the original rectangle")
			}
			analysisClick(t, d, label("desktop.science.grid.find.toggle"))
			analysisClick(t, d, toggle)
			analysisClick(t, d, label("desktop.editorFind.regex"))
			if err := d.Type("^e.st$"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 4 || !g.find.key.columnOnly {
				t.Fatal("regular expression dropped its scope")
			}
			analysisClick(t, d, label("desktop.science.grid.find.selectColumn"))
			if g.find.open || !slices.Equal(g.selectedFields().rows, []int{0, 1, 4, 5}) || g.active != 3 || g.bodySelected.Len() != 3 || g.page != source || !sameGridQuery(g.request, request) || len(f.sent) != 0 {
				t.Fatalf("wrong cells or changed query: %v", g.selectedFields().rows)
			}
		})
	}
}

func TestScienceGridFindStartingColumnBitmap(t *testing.T) {
	page := gridFindData(130)
	for _, r := range []int{0, 63, 64, 129} {
		page.Rows[r][2] = new("needle")
	}
	page.Rows[33][1], page.Rows[64][1] = new("needle"), new("needle")
	g := gridQualityGrid(page)
	g.startCells(1, 3, false)
	g.toggleFind()
	g.find.options.columnOnly = true
	g.find.field.SetText("needle")
	g.updateFind()
	if g.find.total != 4 || len(g.find.matches) != 3 {
		t.Fatalf("expected one bit per row: %v", g.find.matches)
	}
	for _, want := range []int{0, 63, 64, 129, 0} {
		if row, col := g.find.position(); row != want || col != 3 {
			t.Fatalf("wrong match %d/%d", row, col)
		}
		g.moveFind(false)
	}
	for _, want := range []int{0, 129, 64, 63, 0} {
		g.moveFind(true)
		if row, col := g.find.position(); row != want || col != 3 {
			t.Fatalf("wrong reverse match %d/%d", row, col)
		}
	}
	g.find.options.columnOnly = false
	if g.selectFindColumn() {
		t.Fatal("accepted a result from the earlier scope")
	}
	g.updateFind()
	if g.find.total != 6 || len(g.find.matches) != 11 {
		t.Fatal("returning to all fields reused the restricted bitmap")
	}
	g.find.options.columnOnly = true
	g.updateFind()
	if !g.selectFindColumn() || !slices.Equal(g.selectedFields().rows, []int{0, 63, 64, 129}) {
		t.Fatal("wrong row boundary selection")
	}
}

func TestScienceGridFindStartingColumnPin(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.page.Rows[0][0] = new("confirmed")
	g.startCells(0, 3, false)
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.find.toggle"))
	action := i18n.Shared(g.language, "desktop.science.grid.find.startOnly")
	if !strings.Contains(gridScrollHit(t, d, action).Hint, "#34") {
		t.Fatal("wrong absolute pin ordinal")
	}
	analysisClick(t, d, action)
	if err := d.Type("confirmed"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	if g.find.total != 1 || g.active != 3 || g.currentRow() != 0 {
		t.Fatal("searched an unrelated field")
	}
	g.toggleFrozenColumn(3)
	analysisPaint(t, d)
	if g.find.open || g.find.gridFindSession != nil || g.active != 0 || len(f.sent) != 0 {
		t.Fatal("unpin retained search results")
	}
}

func TestScienceGridFindStartingColumnRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 limits Find to one R column")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `scope_df <- data.frame(a=c("East", "North", "East"), b=c(NA_character_, "East", "East")); names(scope_df) <- c("site", "site"); View(scope_df)`})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.grid.Len() != 3 {
		t.Fatalf("missing R page: %.200s", p.science.console)
	}
	g := &tab.grid
	original, req := g.page, g.request
	g.startCells(0, 2, false)
	h.frames()
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.toggle"))
	if err := h.driver.Type("East"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, h.driver, g)
	if g.find.total != 4 || g.active != 1 {
		t.Fatal("expected four unscoped matches")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.startOnly"))
	awaitGridFind(t, h.driver, g)
	if g.find.total != 2 || g.active != 2 {
		t.Fatal("did not return to the starting field")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.selectColumn"))
	if !slices.Equal(g.selectedFields().rows, []int{1, 2}) || g.find.open || g.page != original || !sameGridQuery(g.request, req) || p.science.busy {
		t.Fatal("column search changed source or selected unrelated cells")
	}
}

func BenchmarkScienceGridFindStartingColumn(b *testing.B) {
	const width = 30
	page := gridQualityPage(make([]datasession.Column, width), make([][]*string, 1500))
	for i := range page.Rows {
		page.Rows[i] = make([]*string, width)
		for j := range page.Rows[i] {
			page.Rows[i][j] = new("reference value")
		}
		if i%10 == 0 {
			page.Rows[i][18] = new("site")
		}
	}
	source := gridFindSource{page: page, startColumn: 19}
	for _, only := range []bool{false, true} {
		b.Run("column-only-"+strconv.FormatBool(only), func(b *testing.B) {
			key := gridFindKey{query: "site", gridFindOptions: gridFindOptions{columnOnly: only}}
			b.ReportAllocs()
			for b.Loop() {
				if got := source.scan(context.Background(), key, nil); got.total != 150 {
					b.Fatal(got.total)
				}
			}
		})
	}
}
