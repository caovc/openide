package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridFindData(n int) *datasession.Table {
	table := &datasession.Table{Name: "stations", Total: n, TotalColumns: 5,
		Columns: []datasession.Column{{Name: "station", Type: "integer"}, {Name: "city", Type: "character"}, {Name: "region", Type: "character"}, {Name: "temp_c", Type: "numeric"}, {Name: "status", Type: "character"}},
		Rows:    make([][]*string, n)}
	for i := range n {
		id, temp := strconv.Itoa(310+i), strconv.FormatFloat(18+float64(i%8)*.3, 'f', 1, 64)
		city := []string{"南京", "杭州", "北京", "深圳", "上海", "上海", "成都", "武汉"}[i%8]
		region := []string{"East", "East", "North", "South", "East", "East", "West", "Central"}[i%8]
		status := "Verified"
		if i == n-1 {
			status = "Pending"
		}
		table.Rows[i] = []*string{&id, &city, &region, &temp, &status}
	}
	return table
}

func TestScienceGridFindLoadedValues(t *testing.T) {
	tab := &scienceTableTab{page: gridFindData(8)}
	table, g := tab.page, &tab.grid
	table.Offset, table.ColumnOffset, table.Total, table.TotalColumns = 100, 5, 1800, 40
	g.accept(table, datasession.Request{Query: "East", SortColumn: 7}, i18n.English)
	g.filter.SetText("unsent")
	g.startCells(0, 1, false)
	g.extendCells(2, 3)
	g.setContinuous(true)
	g.toggleFind()
	find := func(query string) { g.find.field.SetText(query); g.updateFind() }
	find("上海")
	if !g.find.open || g.find.total != 2 || g.find.count != "1 / 2" || g.find.location != "Row 105 · Column 7" || g.currentRow() != 4 || g.active != 2 || !g.scrollBlocked() {
		t.Fatalf("first match %q, %q at %d,%d", g.find.count, g.find.location, g.currentRow(), g.active)
	}
	if matched, current := g.findHit(5, 2); !matched || current {
		t.Fatal("second match not highlighted independently")
	}
	g.moveFind(false)
	if matched, current := g.findHit(5, 2); !matched || !current || g.currentRow() != 5 {
		t.Fatal("next match did not move the cursor")
	}
	g.moveFind(false)
	if g.currentRow() != 4 {
		t.Fatal("next did not wrap")
	}
	g.moveFind(true)
	if g.currentRow() != 5 {
		t.Fatal("previous did not wrap")
	}
	if g.Len() != 8 || g.page != table || g.request.Query != "East" || g.request.Offset != 100 || g.request.SortColumn != 7 || g.filter.Text() != "unsent" {
		t.Fatal("find changed the accepted table, query, sort or draft filter")
	}
	find("")
	if g.find.total != 0 || !g.find.open || g.selected.Len() != 3 || g.currentRow() != 2 || g.active != 3 || g.cells.anchorColumn != 1 || g.cells.anchorRow != 0 {
		t.Fatal("clearing did not restore the cell rectangle")
	}
	find("verified")
	if g.find.total != 7 {
		t.Fatal("case insensitive search missed cells")
	}
	tab.markStale()
	if g.find.open || g.selected.Len() != 0 {
		t.Fatal("stale table retained find or its temporary selection")
	}
}

func TestScienceGridFindLiteralBitmap(t *testing.T) {
	table := gridFindData(100)
	x := strings.Repeat("样", 400) + "A+B a+b"
	table.Rows[0][0], table.Rows[12][3], table.Rows[99][4] = &x, &x, &x
	table.Rows[1][2] = nil
	table.RowNames = []string{"row-only"}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{}, i18n.English)
	g.selected.Add(1)
	g.selected.Add(8)
	g.state.Select(8)
	g.state.Scroll.ScrollTo(38)
	g.state.Scroll.ScrollToX(17)
	g.toggleFind()
	find := func(query string) { g.find.field.SetText(query); g.updateFind() }
	find("a+b")
	if strings.Contains(g.Cell(0, 1), "A+B") || g.find.total != 3 || len(g.find.matches) != 8 {
		t.Fatal("expected three literal raw-value hits, each cell counted once")
	}
	for _, cell := range []int{0, 63, 499, 0} {
		r, c := g.find.position()
		if matched, current := g.findHit(r, c); !matched || !current || g.find.cell != cell {
			t.Fatalf("forward bitmap index %d, expected %d", g.find.cell, cell)
		}
		g.moveFind(false)
	}
	for _, cell := range []int{0, 499, 63, 0} {
		g.moveFind(true)
		if g.find.cell != cell {
			t.Fatalf("backward bitmap index %d, expected %d", g.find.cell, cell)
		}
	}
	for _, query := range []string{"row-only", "temp_c", "a.b", g.missing} {
		find(query)
		if g.find.total != 0 {
			t.Fatalf("matched a label, missing value or expression %q", query)
		}
	}
	find("a+b")
	g.toggleFind()
	if g.find.open || g.currentRow() != 8 || g.selected.Len() != 2 || !g.selected.Has(1) || !g.selected.Has(8) || g.state.Scroll.Offset != 38 || g.state.Scroll.OffsetX != 17 {
		t.Fatal("closing did not restore disjoint rows and both scroll positions")
	}
	g.toggleFind()
	find("a+b")
	g.accept(gridFindData(8), datasession.Request{}, i18n.English)
	if g.find.open || g.find.gridFindSession != nil {
		t.Fatal("new page retained the previous search window")
	}
}

func TestScienceGridFindLongPrefix(t *testing.T) {
	text := strings.Repeat("a", 4<<20)
	query := strings.Repeat("a", 128) + "b"
	table := gridFindData(1)
	table.Rows[0][0] = &text
	g := &scienceGrid{}
	g.accept(table, datasession.Request{}, i18n.English)
	g.toggleFind()
	g.find.field.SetText(query)
	g.updateFind()
	if !g.find.pending || g.find.effect == nil {
		t.Fatal("large cell scan started in the paint path")
	}
	result, err := g.find.search(t.Context(), g.find.key)
	if err != nil {
		t.Fatal(err)
	}
	g.applyGridFind(result)
	if g.find.total != 0 {
		t.Fatal("matched a prefix missing the final character")
	}
	p := newGridFindPattern(query)
	if p.contains("b" + text) {
		t.Fatal("found a match with the final character in the wrong position")
	}
	if !p.contains(text + "B") {
		t.Fatal("lost an overlapping match at the end of a long cell")
	}
}

func TestScienceGridFindUnicode(t *testing.T) {
	for _, tc := range []struct {
		query, text string
		want        bool
	}{
		{"ΣΣΩ", "αΣςσω", true},
		{"中K.ſ+", "前中k.S+后", true},
		{"K.s+", "中K.ſ+文", true},
		{"sk", strings.Repeat("x", 4096) + "ſK", true},
		{"K.s+", "中Kxs+文", false},
		{"aAaB", "aAAAAab", true},
		{"straße", "STRASSE", false},
		{"汉字", "汉", false},
	} {
		p := newGridFindPattern(tc.query)
		if got := p.contains(tc.text); got != tc.want {
			t.Errorf("find %q in %q = %v, want %v", tc.query, tc.text, got, tc.want)
		}
	}
	p := newGridFindPattern("中文σK")
	if n := testing.AllocsPerRun(50, func() { p.contains("文中文中文ςk") }); n != 0 {
		t.Fatalf("scanning a cell allocated %v times", n)
	}
}

func BenchmarkScienceGridFindLongPrefix(b *testing.B) {
	text := strings.Repeat("a", 4<<20)
	p := newGridFindPattern(strings.Repeat("a", 128) + "b")
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		if p.contains(text) {
			b.Fatal("unexpected match")
		}
	}
}

func gridFindPage(t *testing.T, lang i18n.Language, dark bool, n, width int) (*scienceGrid, app.Config) {
	t.Helper()
	a := &App{systemLanguage: lang, project: &project{}, chrome: newChromeState()}
	if dark {
		a.theme, a.colors = darkLook()
	} else {
		a.theme, a.colors = lightLook()
	}
	tab := &scienceTableTab{member: "stations", page: gridFindData(n)}
	a.project.science.tables.open = map[string]*scienceTableTab{tab.member: tab}
	g := &tab.grid
	g.accept(tab.page, datasession.Request{}, lang)
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("find requested data from the session") })
	}})
	config := ui.Configure(page, app.Config{Width: width, Height: 420})
	route := func(next func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
		return func(event gfx.KeyEvent) gfx.EventResult {
			if result := a.scienceKey(event); result.Handled {
				return result
			}
			return next(event)
		}
	}
	config.OnShortcut, config.OnKey = route(config.OnShortcut), route(config.OnKey)
	return g, config
}

func gridFindClick(t *testing.T, d *app.Driver, label string) {
	t.Helper()
	for _, h := range d.Snapshot().Hits {
		if !h.IsLabel && !h.Disabled && h.Label == label {
			point := center(h.Bounds)
			if err := d.Click(point.X, point.Y); err != nil {
				t.Fatal(err)
			}
			if err := d.Pump(); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("no enabled grid control %q", label)
}

func TestScienceGridFindNavigation(t *testing.T) {
	for _, width := range []int{260, 430, 840} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			const lang = i18n.English
			g, config := gridFindPage(t, lang, true, 96, width)
			d, err := app.NewDriver(config, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			click := func(key string) { t.Helper(); gridFindClick(t, d, i18n.Shared(lang, key)) }
			must(d.Pump())
			rect, ok := g.state.CellRect(1, 1)
			if !ok {
				t.Fatal("missing table body")
			}
			at := center(rect)
			must(d.Click(at.X, at.Y))
			must(d.Pump())
			_, err = d.ShortcutChord(primaryModifier(), 'f')
			must(err)
			must(d.Pump())
			if !g.find.open {
				t.Fatal("table shortcut did not open find")
			}
			must(d.Type("pending"))
			must(d.Pump())
			target, ok := g.state.CellRect(95, 5)
			if !ok || g.find.total != 1 || g.currentRow() != 95 || g.active != 5 || target.X < g.body.X+g.columns[0].Width-1 || target.Right() > g.body.Right()+1 {
				t.Fatalf("match not revealed on both axes: %+v in %+v", target, g.body)
			}
			click("desktop.science.grid.find.clear")
			if !g.find.open || g.currentRow() != 1 || g.active != 1 || g.state.Scroll.Offset != 0 || g.state.Scroll.OffsetX != 0 {
				t.Fatal("clear did not restore original cursor")
			}
			must(d.Type("上海"))
			must(d.Pump())
			must(d.Key(gfx.KeyEnter, 0))
			must(d.Pump())
			if g.currentRow() != 5 {
				t.Fatal("Enter missed next cell")
			}
			must(d.Key(gfx.KeyEnter, gfx.ModifierShift))
			must(d.Pump())
			if g.currentRow() != 4 {
				t.Fatal("Shift+Enter missed previous cell")
			}
			click("desktop.science.grid.find.next")
			click("desktop.science.grid.find.previous")
			must(d.Key(gfx.KeyEscape, 0))
			must(d.Pump())
			if g.find.open || g.currentRow() != 1 || g.active != 1 || g.selected.Len() != 1 || !g.selected.Has(1) {
				t.Fatal("Escape did not restore original selection")
			}
			click("desktop.science.grid.find.toggle")
			click("desktop.science.grid.find.close")
			if g.find.open {
				t.Fatal("close button left search open")
			}
		})
	}
}

func TestScienceGridFindRestoreAfterLayout(t *testing.T) {
	g := &scienceGrid{}
	g.accept(gridFindData(100), datasession.Request{}, i18n.English)
	g.actionsOpen = true
	g.toggleFind()
	if g.find.open {
		t.Fatal("an open grid menu did not keep the search shortcut out")
	}
	g.actionsOpen = false
	g.startCells(10, 1, false)
	g.extendCells(12, 4)
	g.state.Scroll.Viewport = 8 * g.rowHeight()
	g.state.Scroll.ScrollTo(8.5 * g.rowHeight())
	g.toggleFind()
	g.find.field.SetText("pending")
	g.updateFind()
	if g.currentRow() != 99 {
		t.Fatal("search did not reach the end of the loaded rows")
	}
	g.wideRows = true
	g.selectGridRow(35)
	g.toggleFind()
	if g.currentRow() != 12 || g.state.Selected() != 10 || g.active != 4 || g.cells.anchorColumn != 1 || g.selected.Len() != 3 ||
		!g.selected.Has(10) || !g.selected.Has(11) || !g.selected.Has(12) || g.state.Scroll.Offset != 8.5*g.rowHeight() || !g.find.restoreFocus {
		t.Fatal("row spacing and a temporary selection changed the original rectangle, caret or viewport")
	}
}
