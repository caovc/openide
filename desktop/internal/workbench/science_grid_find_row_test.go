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
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func namedFindPage() *datasession.Table {
	p := findPageAt(0)
	p.RowNames = []string{"患者-甲", "病例-01", "患者-乙", "病例-02", "患者-丙", "患者-甲", "病例-03", "患者-甲"}
	p.Rows[1][2] = new("患者-甲")
	return p
}

func rowFindFixture(lang i18n.Language) *analysisGrid {
	p := namedFindPage()
	f := newAnalysisGrid(p, datasession.Request{Op: "table", Name: p.Name, Limit: 8, ColumnOffset: 30, ColumnLimit: 5, SortColumn: 31, Descending: true}, lang, false)
	g := &f.tab.grid
	g.toggleFrozenRow(5)
	g.startCells(2, 2, false)
	g.extendCells(5, 3)
	return f
}

func TestScienceGridFindRowNames(t *testing.T) {
	for _, width := range []int{160, 270, 550, 880} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			lang := i18n.English
			if width == 270 || width == 880 {
				lang = i18n.Chinese
			}
			f := rowFindFixture(lang)
			g := &f.tab.grid
			g.hideRowNames = width == 270
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: width, Height: 510}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			click := func(id string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, id)) }
			click("desktop.science.grid.find.toggle")
			toggle := i18n.Shared(lang, "desktop.science.grid.find.rowNames")
			if hit := gridScrollHit(t, d, toggle); hit.Disabled || hit.Checked || hit.Bounds.Width < 22 || hit.Bounds.X < 0 || hit.Bounds.Right() > float32(width) {
				t.Fatalf("inaccessible label scope: %+v", hit)
			}
			click("desktop.science.grid.find.startOnly")
			if err := d.Type("患者-甲"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 1 || g.currentRow() != 1 || g.active != 3 {
				t.Fatal("column search included row labels")
			}
			analysisClick(t, d, toggle)
			awaitGridFind(t, d, g)
			if !g.find.key.rowNames || g.find.key.columnOnly || !gridScrollHit(t, d, toggle).Checked || g.find.total != 3 || g.currentRow() != 0 || g.active != 0 || !strings.Contains(g.find.location, "患者-甲") {
				t.Fatalf("wrong label scope %d %q", g.find.total, g.find.location)
			}
			start := i18n.Shared(lang, "desktop.science.grid.find.startOnly")
			if hit := gridScrollHit(t, d, start); hit.Checked || hit.Disabled || !strings.Contains(hit.Hint, "33") || !strings.Contains(hit.Hint, "region") {
				t.Fatalf("missing shortcut to starting column: %+v", hit)
			}
			markVisible := func() bool {
				for _, text := range d.Snapshot().Texts {
					if text.Value == "#33" {
						return true
					}
				}
				return false
			}
			if markVisible() {
				t.Fatal("showed a column number as a row name scope")
			}
			if found, current := g.findHit(0, 0); !found || !current {
				t.Fatal("active label not highlighted")
			}
			if found, _ := g.findHit(1, 3); found {
				t.Fatal("matched a data cell")
			}
			if err := d.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if found, current := g.findHit(5, 0); !found || !current || g.currentRow() != 5 || g.frozenLocal() != 5 {
				t.Fatal("skipped duplicate on frozen row")
			}
			click("desktop.science.grid.find.startOnly")
			awaitGridFind(t, d, g)
			if g.find.key.rowNames || !g.find.key.columnOnly || g.find.total != 1 || g.active != 3 || !markVisible() {
				t.Fatal("did not switch to the original field")
			}
			analysisClick(t, d, toggle)
			awaitGridFind(t, d, g)
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.find.open || g.selected.Len() != 4 || g.currentRow() != 5 || g.active != 3 || g.cells.anchorColumn != 2 || g.hideRowNames != (width == 270) {
				t.Fatal("close lost the original selection or row-name preference")
			}
			click("desktop.science.grid.find.toggle")
			if g.find.options.rowNames {
				t.Fatal("reopened in label-only mode")
			}
			analysisClick(t, d, toggle)
			click("desktop.editorFind.regex")
			click("desktop.science.grid.find.namesWhole")
			if err := d.Type("患者-(甲|乙)"); err != nil {
				t.Fatal(err)
			}
			awaitGridFind(t, d, g)
			if g.find.total != 4 {
				t.Fatal("wrong regex result")
			}
			if err := d.Key(gfx.KeyEnter, ui.Alt); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.find.open || g.cells.anchorColumn != 0 || !slices.Equal(g.selectedFields().rows, []int{0, 2, 5, 7}) || g.bodySelected.Len() != 3 || len(f.sent) != 0 {
				t.Fatal("did not select whole matching rows")
			}
		})
	}
}

func TestScienceGridFindRowNameBounds(t *testing.T) {
	p := gridFindData(130)
	p.RowNames = make([]string, 130)
	for _, i := range []int{0, 63, 64, 129} {
		p.RowNames[i] = "Ångström"
	}
	p.Rows[1][0] = new("Ångström")
	g := gridQualityGrid(p)
	g.toggleFind()
	g.find.options.rowNames = true
	g.find.field.SetText("ångström")
	g.updateFind()
	if g.find.total != 4 || len(g.find.matches) != 3 {
		t.Fatal("label hits are not indexed by row")
	}
	for _, want := range []int{0, 129, 64, 63, 0} {
		if r, c := g.find.position(); r != want || c != 0 {
			t.Fatalf("expected label %d, got %d,%d", want, r, c)
		}
		g.moveFind(true)
	}
	g.find.options.matchCase = true
	g.updateFind()
	if g.find.total != 0 {
		t.Fatal("ignored match case")
	}
	g.find.field.SetText("1")
	g.updateFind()
	if g.find.total != 0 {
		t.Fatal("matched generated row numbers")
	}
	g.toggleFind()
	p.RowNames[3] = strings.Repeat("测", gridFindLiveBytes) + "target"
	s := newGridFindSource(g)
	if s.smallNames {
		t.Fatal("long labels scanned on the UI thread")
	}
	key := gridFindKey{query: "target", gridFindOptions: gridFindOptions{rowNames: true}}
	if result := s.scan(context.Background(), key, nil); result.total != 1 {
		t.Fatal("truncated search to the visible label")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := s.scan(ctx, key, nil); result.total != 0 || result.matches != nil {
		t.Fatal("returned canceled label matches")
	}
	p.RowNames = p.RowNames[:3]
	p.Rows[0][0] = new("target")
	if result := s.scan(context.Background(), key, nil); result.total != 0 || result.matches != nil {
		t.Fatal("mismatched labels broadened the search")
	}
}

func TestScienceGridFindRowNamesAcrossColumns(t *testing.T) {
	for _, continuous := range []bool{false, true} {
		p := namedFindPage()
		f := newAnalysisGrid(p, datasession.Request{Op: "table", Name: p.Name, Limit: 8, ColumnOffset: 30, ColumnLimit: 5, SortColumn: 31, Descending: true}, i18n.English, false)
		g := &f.tab.grid
		g.setContinuous(continuous)
		g.startCells(2, 3, false)
		g.toggleFind()
		g.find.options.rowNames = true
		g.find.field.SetText("患者-甲")
		g.updateFind()
		for _, offset := range []int{25, 30} {
			req := g.pagingRequest()
			req.ColumnPage, req.ColumnOffset, req.GridFindToken = !continuous, offset, g.findTurnToken(offset, true)
			next := namedFindPage()
			next.ColumnOffset = offset
			f.tab.receivePage(next, req)
			g.acceptArrivedPage(f.tab, g.language)
			g.updateFind()
			if !g.find.open || !g.find.key.rowNames || g.find.total != 3 || g.currentRow() != 0 || g.active != 0 || (g.find.outside != nil) != (offset == 25) {
				t.Fatal("lost row-name scope on horizontal paging")
			}
		}
		g.toggleFind()
		if g.currentRow() >= 0 || g.selected.Len() != 0 {
			t.Fatal("reinstated an earlier page selection")
		}
	}
}

func TestScienceGridFindRowNamesRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 checks repeated R matrix row names")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "m <- matrix(1:3, ncol=1, dimnames=list(c('患者-甲', '患者-乙', '患者-甲'), 'id'))"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "m", Limit: 3, ColumnLimit: 1})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.RowNames) != 3 {
		t.Fatal("matrix row names were lost")
	}
	g := &tab.grid
	page, req := g.page, g.request
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.toggle"))
	if err := h.driver.Type("患者-甲"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, h.driver, g)
	if g.find.total != 0 {
		t.Fatal("default search unexpectedly used labels")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.rowNames"))
	awaitGridFind(t, h.driver, g)
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.selectRows"))
	if g.find.open || g.page != page || !sameGridQuery(req, g.request) || p.science.busy || !slices.Equal(g.selectedFields().rows, []int{0, 2}) {
		t.Fatal("duplicate R labels did not select both records locally")
	}
	if got, err := g.selectedFields().tsv(); err != nil || got != "1\n3" {
		t.Fatalf("wrong source rows: %q %v", got, err)
	}
}

func TestScienceGridFindRowNamesWithoutColumns(t *testing.T) {
	page := &datasession.Table{Name: "m", Total: 3, Rows: make([][]*string, 3), SourceRows: []int{1, 2, 3}}
	for _, names := range [][]string{nil, {"incomplete"}, {"样本", "其他", "样本"}} {
		p := *page
		p.RowNames = names
		f := newAnalysisGrid(&p, datasession.Request{Op: "table", Name: p.Name, Limit: 3, ColumnLimit: 30}, i18n.Chinese, false)
		g := &f.tab.grid
		g.hideRowNames = true
		d := f.driver(t)
		toggle := i18n.Shared(g.language, "desktop.science.grid.find.toggle")
		if len(names) != len(p.Rows) {
			if !gridScrollHit(t, d, toggle).Disabled {
				t.Fatal("a nameless or incomplete zero-column page allowed Find")
			}
			continue
		}
		g.selectGridRow(1)
		analysisClick(t, d, toggle)
		hit := gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.find.rowNames"))
		if !hit.Checked || !hit.Disabled || !g.find.options.rowNames {
			t.Fatal("the only searchable scope was not fixed to row names")
		}
		if err := d.Type("样本"); err != nil {
			t.Fatal(err)
		}
		awaitGridFind(t, d, g)
		if g.find.total != 2 || g.currentRow() != 0 || g.active != 0 || !g.hideRowNames {
			t.Fatal("failed to find hidden names on a row-only page")
		}
		if err := d.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		if g.find.open || g.currentRow() != 1 || !slices.Equal(g.selectedFields().rows, []int{1}) || len(f.sent) != 0 {
			t.Fatal("closing row search did not restore the original selection locally")
		}
	}
}
