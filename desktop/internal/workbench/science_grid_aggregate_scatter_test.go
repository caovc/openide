package workbench

import (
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

func gridScatterFixture(lang i18n.Language, dark, sas bool) *analysisGrid {
	columns := []datasession.Column{{Name: "site", Type: "character"}, {Name: "height", Type: "numeric"}, {Name: "weight", Type: "numeric"}}
	if sas {
		columns[1].Length, columns[2].Length = 8, 8
	}
	page := gridQualityPage(columns, [][]*string{
		{new("A"), new("0"), new("0")},
		{new("B"), new("2"), new("3")},
		{new("C"), nil, new("6")},
		{new("D"), new("10"), new("10")},
		{new("E"), new("4"), new("5")},
		{new("F"), new("Inf"), new("7")},
		{new("G"), new("2"), new("3")},
		{new("H"), new("8"), new("2")},
	})
	page.ColumnOffset, page.TotalColumns = 30, 33
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, ColumnOffset: 30, Query: "sites"}, lang, dark)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.toggleFrozenRow(1)
	g.startCells(0, 3, false)
	g.extendCells(g.Len()-1, 2)
	return f
}

func TestScienceGridScatterPairs(t *testing.T) {
	for _, sas := range []bool{false, true} {
		page := gridQualityPage([]datasession.Column{{Name: "n", Type: "numeric"}, {Name: "n", Type: "integer64"}}, [][]*string{
			{new("-1.7976931348623157e308"), new("1")},
			{new("0"), new("1")},
			{new("1.7976931348623157e308"), new("1")},
			{new("Inf"), nil},
			{nil},
			{new("1"), new("9007199254740993")},
			{new("NaN"), new("2")},
			{new("-Inf"), new("1")},
			{new("3"), new("invalid")},
		})
		g := &scienceGrid{}
		g.accept(page, datasession.Request{}, i18n.English)
		g.selectPage()
		s := &g.aggregate
		s.sas = sas
		if !s.sync(g) || !s.canScatter(g) || s.scatter != nil || s.names[0] == s.names[1] {
			t.Fatal("two numeric columns should offer a lazy plot with distinct axis labels")
		}
		d := s.scatterChart()
		missing := 2
		if sas {
			missing = 1
		}
		if len(d.points) != 3 || d.unavailable != 1 || d.missing != missing || d.invalid != 5-missing || !strings.Contains(d.breakdown, "Not returned 1") {
			t.Fatalf("wrong exclusion groups, SAS=%v: %+v", sas, d)
		}
		for i, p := range d.points {
			if p.row != i || p.at.X != float32(i)*.5 || p.at.Y != .5 {
				t.Fatalf("unbounded or constant axis misplaced point %d: %+v", i, p)
			}
		}
		if n := testing.AllocsPerRun(50, func() { s.sync(g); s.scatterChart(); d.move(0, false); d.move(2, true) }); n != 0 {
			t.Fatalf("cached keyboard selection allocated %.1f objects", n)
		}
		if d.count != 3 {
			t.Fatal("rectangle lost its boundary points")
		}
		g.startCells(3, 1, false)
		g.extendCells(8, 2)
		if !s.sync(g) || s.scatter != nil {
			t.Fatal("changed selection retained a plot")
		}
		empty := s.scatterChart()
		if len(empty.points) != 0 || empty.count != 0 || empty.pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary}) {
			t.Fatal("all-excluded selection has an interactive point")
		}
	}
}

func TestScienceGridScatterSelectionIdentity(t *testing.T) {
	f := gridScatterFixture(i18n.English, false, false)
	g := &f.tab.grid
	s := &g.aggregate
	if !s.sync(g) || !s.canScatter(g) {
		t.Fatal("missing numeric pair")
	}
	s.open, s.pane = true, gridSelectionScatter
	d := s.scatterChart()
	d.move(1, false)
	d.move(3, true)
	if d.count != 3 || !d.includes(1) || !d.includes(3) || !d.includes(4) {
		t.Fatal("points sharing coordinates were lost")
	}
	g.selected.Remove(7)
	if _, ok := g.commitScatter(d); ok || !s.open || g.selected.Len() != 7 {
		t.Fatal("old plot changed a new selection")
	}
	g.selected.Add(7)
	g.page.Stale = true
	if _, ok := g.commitScatter(d); ok {
		t.Fatal("stale plot changed selection")
	}
	g.page.Stale = false
	g.keptColumns = []int{31}
	g.suppressedConstants = []int{32}
	if row, ok := g.commitScatter(d); !ok || row != 1 || s.open || !g.columnShown(2) || !g.columnShown(3) || g.pendingColumn != 2 {
		t.Fatal("a hidden axis or incorrect row survived selection")
	}
	text, err := g.selectionTSV()
	if err != nil || text != "2\t3\n4\t5\n2\t3" || g.bodySelected.Len() != 2 || len(f.sent) != 0 {
		t.Fatalf("wrong copy or frozen row: %q (%v)", text, err)
	}
	g.startCells(0, 1, false)
	g.extendCells(3, 2)
	if !s.sync(g) || s.canScatter(g) {
		t.Fatal("text offered a numeric plot")
	}
	g.startCells(0, 2, false)
	if !s.sync(g) || s.canScatter(g) {
		t.Fatal("single column offered a paired plot")
	}
}

func openGridScatter(t *testing.T, d *app.Driver, g *scienceGrid) *gridScatter {
	t.Helper()
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.aggregate.open"))
	if g.aggregate.scatter != nil {
		t.Fatal("opening metrics built a hidden plot")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.scatter.open"))
	chart := g.aggregate.scatter
	if chart == nil || chart.area.Width < 40 || chart.area.Height < 30 {
		t.Fatalf("missing or clipped plot: %+v", chart)
	}
	hit := gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.scatter.plot"))
	if hit.Role != gfx.RoleSlider || hit.Value != chart.describe(g) || hit.Description == "" || hit.ID != d.Snapshot().Focused {
		t.Fatalf("plot lost focus or accessible value: %+v; focus %v", hit, d.Snapshot().Focused)
	}
	return chart
}

func dragGridScatter(t *testing.T, d *app.Driver, chart *gridScatter, p, q gfx.Point) {
	t.Helper()
	start, end := chart.screen(p), chart.screen(q)
	if err := d.Press(start.X, start.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.Move(end.X, end.Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if !chart.dragging || !chart.brush {
		t.Fatal("no live brush while dragging")
	}
	if err := d.Release(end.X, end.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if chart.dragging || !chart.brush {
		t.Fatal("brush dropped on pointer release")
	}
}

func TestScienceGridScatterUI(t *testing.T) {
	for _, tc := range []struct {
		width         int
		lang          i18n.Language
		sas, keyboard bool
	}{
		{160, i18n.English, true, false}, {230, i18n.English, false, false}, {320, i18n.Chinese, true, true}, {960, i18n.English, true, false}, {840, i18n.Chinese, false, true},
	} {
		t.Run(strconv.Itoa(tc.width), func(t *testing.T) {
			f := gridScatterFixture(tc.lang, tc.width < 400, tc.sas)
			g := &f.tab.grid
			page, req := g.page, g.request
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 520}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			key := func(k gfx.Key, mods gfx.Modifiers) {
				t.Helper()
				if err := d.Key(k, mods); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			chart := openGridScatter(t, d, g)
			if len(chart.points) != 6 || chart.invalid != 1 || chart.missing != 1 || chart.unavailable != 0 {
				t.Fatalf("incorrect pairs: %+v", chart)
			}
			key(gfx.KeyEscape, 0)
			if g.aggregate.open || g.aggregate.scatter != nil || g.selected.Len() != 8 {
				t.Fatal("dismiss retained the plot or changed the table")
			}
			chart = openGridScatter(t, d, g)
			label := func(count int) string {
				if tc.width == 160 {
					return i18n.SharedFormat(tc.lang, "desktop.science.grid.scatter.selectShort", map[string]string{"count": strconv.Itoa(count)})
				}
				return i18n.SharedFormat(tc.lang, "desktop.science.grid.scatter.select", map[string]string{"count": strconv.Itoa(count)})
			}
			if tc.keyboard {
				key(gfx.KeyEnd, 0)
				if chart.cursor != 5 {
					t.Fatal("End did not reach the last pair")
				}
				key(gfx.KeyHome, 0)
				key(gfx.KeyRight, 0)
				if chart.cursor != 1 || chart.count != 1 {
					t.Fatal("arrows did not visit the next pair")
				}
				key(gfx.KeyDown, ui.Shift)
				key(gfx.KeyRight, ui.Shift)
			} else {
				dragGridScatter(t, d, chart, gfx.Point{X: .1, Y: .05}, gfx.Point{X: .3, Y: .2})
				if chart.count != 0 || !gridScrollHit(t, d, label(0)).Disabled {
					t.Fatal("empty rectangle offered selection")
				}
				key(gfx.KeyEnter, 0)
				if !g.aggregate.open {
					t.Fatal("empty selection dismissed plot")
				}
				dragGridScatter(t, d, chart, gfx.Point{X: .47, Y: .77}, gfx.Point{X: .11, Y: .42})
			}
			if chart.count != 3 || g.selected.Len() != 8 || g.active != 2 {
				t.Fatalf("premature grid change or wrong count: %+v", chart)
			}
			hit := gridScrollHit(t, d, label(3))
			if hit.Bounds.X < 0 || hit.Bounds.Bottom() > 520 || hit.Bounds.Right() > float32(tc.width) || hit.Bounds.Height < 18 || hit.Disabled {
				t.Fatalf("clipped or inactive selection action: %+v", hit)
			}
			if tc.keyboard {
				key(gfx.KeyEnter, 0)
			} else {
				analysisClick(t, d, label(3))
			}
			rows := g.selectedFields().rows
			if g.aggregate.open || g.aggregate.scatter != nil || !slices.Equal(rows, []int{1, 4, 6}) || g.currentRow() != 1 || g.active != 2 || d.Snapshot().Focused != g.frozenCells.At(2) {
				t.Fatalf("wrong rows %v at %d/%d, focus %v, want %v", rows, g.currentRow(), g.active, d.Snapshot().Focused, g.frozenCells.At(2))
			}
			if len(f.sent) != 0 || g.page != page || !sameGridQuery(g.request, req) {
				t.Fatal("chart changed the source or read the session")
			}
		})
	}
}

func TestScienceGridScatterRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 opens a paired selection in a live R table")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `pairs_view <- data.frame(x=c(0,NA,2,Inf,NaN,4), y=c(0,1,3,3,2,5)); View(pairs_view)`})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.grid.page == nil || tab.grid.Len() != 6 {
		t.Fatalf("missing R page: %.240s", p.science.console)
	}
	g := &tab.grid
	original, req := g.page, g.request
	from, ok := g.cellRect(0, 1)
	to, shown := g.cellRect(5, 2)
	if !ok || !shown {
		t.Fatal("missing drag endpoints")
	}
	start, end := center(from), center(to)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(h.driver.Press(start.X, start.Y, gfx.PointerButtonPrimary))
	must(h.driver.Move(end.X, end.Y))
	must(h.driver.Release(end.X, end.Y, gfx.PointerButtonPrimary))
	h.frames()
	chart := openGridScatter(t, h.driver, g)
	if len(chart.points) != 3 || chart.missing != 2 || chart.invalid != 1 {
		t.Fatalf("wrong R exclusion groups: %+v", chart)
	}
	point := chart.screen(chart.points[1].at)
	must(h.driver.Click(point.X, point.Y))
	h.frames()
	if chart.cursor != 1 || chart.brush || chart.count != 1 {
		t.Fatal("single click did not choose the nearest pair")
	}
	must(h.driver.Key(gfx.KeyEnter, 0))
	h.frames()
	if g.aggregate.open || g.selected.Len() != 1 || !g.selected.Has(2) || g.page != original || p.science.busy || !sameGridQuery(req, g.request) || h.driver.Snapshot().Focused != g.loadedRowFocus(2) {
		t.Fatalf("plot did not return to the same R table and source row: %v", g.selectedFields().rows)
	}
}

func BenchmarkScienceGridScatter(b *testing.B) {
	rows := make([][]*string, 1500)
	for r := range rows {
		rows[r] = []*string{new(strconv.Itoa(r)), new(strconv.Itoa(r % 17))}
	}
	g := &scienceGrid{}
	g.accept(gridQualityPage([]datasession.Column{{Name: "x", Type: "numeric"}, {Name: "y", Type: "numeric"}}, rows), datasession.Request{}, i18n.English)
	g.selectPage()
	s := &g.aggregate
	if !s.sync(g) || !s.canScatter(g) {
		b.Fatal("missing selection")
	}
	b.Run("open", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s.scatter = nil
			if len(s.scatterChart().points) != len(rows) {
				b.Fatal("lost points")
			}
		}
	})
	b.Run("drag", func(b *testing.B) {
		chart := s.scatterChart()
		chart.area = gfx.Rect{Width: 300, Height: 180}
		chart.pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary})
		move := gfx.PointerEvent{Kind: gfx.PointerMove, Y: 120}
		b.ReportAllocs()
		for b.Loop() {
			move.X = 240 - move.X
			if !chart.pointer(move) {
				b.Fatal("dropped drag")
			}
		}
	})
}

func TestScienceGridScatterProjectedAxes(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	source := g.page
	source.PinVersion = 1
	g.toggleFrozenColumn(5)
	page := *source
	page.ColumnOffset = 60
	page.Columns = []datasession.Column{source.Columns[2]}
	page.PinColumns = []datasession.PinValues{{Column: 35, Field: source.Columns[4]}}
	page.Rows = make([][]*string, len(source.Rows))
	for r, row := range source.Rows {
		page.Rows[r] = []*string{row[2]}
		page.PinColumns[0].Values = append(page.PinColumns[0].Values, row[4])
	}
	req := g.request
	req.ColumnOffset, req.ColumnLimit = 60, 1
	f.tab.receivePage(&page, req)
	g.acceptArrivedPage(f.tab, i18n.English)
	g.export.includeRowNames = true
	d := f.driver(t)
	g.startCells(0, 2, false)
	g.extendCells(5, 1)
	analysisPaint(t, d)
	s := &g.aggregate
	if !s.sync(g) || !s.canScatter(g) || !slices.Equal(s.columns, []int{2, 1}) || !slices.Equal(s.names, []string{"#35  score", "#61  year"}) {
		t.Fatalf("wrong projected axes: %v %v %v", g.display, s.columns, s.names)
	}
	s.open, s.pane = true, gridSelectionScatter
	chart := s.scatterChart()
	chart.move(2, false)
	if _, ok := g.commitScatter(chart); !ok {
		t.Fatal("cannot select a loaded pinned value")
	}
	text, err := g.selectionTSV()
	if err != nil || text != "case-3\t78\t2018" || len(f.sent) != 0 {
		t.Fatalf("lost pin identity: %q (%v)", text, err)
	}
}

func TestScienceGridScatterBoundaries(t *testing.T) {
	low, high := gridScatterLabels(1.23451, 1.23452)
	if low != "1.23451" || high != "1.23452" {
		t.Fatalf("distinct endpoints rounded together: %q %q", low, high)
	}
	f := gridScatterFixture(i18n.English, false, false)
	g := &f.tab.grid
	s := &g.aggregate
	if !s.sync(g) || !s.canScatter(g) {
		t.Fatal("missing selection")
	}
	chart := s.scatterChart()
	chart.area = gfx.Rect{X: 571, Y: 155, Width: 227, Height: 137}
	for _, ends := range [][2]int{{1, 3}, {3, 1}} {
		for step, index := range ends {
			at := chart.screen(chart.points[index].at)
			kind := gfx.PointerDown
			if step == 1 {
				kind = gfx.PointerUp
			}
			if !chart.pointer(gfx.PointerEvent{X: at.X, Y: at.Y, Kind: kind, Button: gfx.PointerButtonPrimary}) {
				t.Fatal("lost drag")
			}
		}
		if chart.count != 3 || !chart.includes(1) || !chart.includes(3) || !chart.includes(4) {
			t.Fatal("projecting rectangle edges dropped a point at the cursor")
		}
	}
	chart.area = gfx.Rect{Width: 85, Height: 54}
	if !chart.includes(1) || !chart.includes(3) || !chart.includes(4) {
		t.Fatal("resize changed the brush")
	}
}

func TestScienceGridScatterKeyboardPrecision(t *testing.T) {
	for _, swap := range []bool{false, true} {
		rows := [][]*string{{new("1"), new("1")}, {new("2"), new("2")}, {new("1.5"), new("3")}, {new("4"), new("1e8")}, {new("2.0"), new("2.0")}, {new("1.5"), new("1.5")}}
		if swap {
			for _, r := range rows {
				r[0], r[1] = r[1], r[0]
				// Collapse the first three X coordinates by putting the
				// outlier on the lower end of the horizontal axis.
				x, _ := strconv.ParseFloat(*r[0], 64)
				r[0] = new(profileNumberText(-x))
			}
		}
		page := gridQualityPage([]datasession.Column{{Name: "x", Type: "numeric"}, {Name: "y", Type: "numeric"}}, rows)
		f := newAnalysisGrid(page, datasession.Request{}, i18n.English, false)
		g := &f.tab.grid
		g.selectPage()
		d := f.driver(t)
		chart := openGridScatter(t, d, g)
		key := func(k gfx.Key, mods gfx.Modifiers) {
			t.Helper()
			if err := d.Key(k, mods); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
		}
		check := func() {
			t.Helper()
			if !chart.brush || chart.count != 4 || chart.includes(2) || chart.includes(3) || !chart.includes(4) || !chart.includes(5) {
				t.Fatalf("incorrect closed interval on raw axes: %+v", chart)
			}
		}
		key(gfx.KeyRight, ui.Shift)
		check()
		key(gfx.KeyHome, 0)
		key(gfx.KeyRight, 0)
		key(gfx.KeyLeft, ui.Shift)
		check()
		key(gfx.KeyEnter, 0)
		if !slices.Equal(g.selectedFields().rows, []int{0, 1, 4, 5}) || len(f.sent) != 0 {
			t.Fatalf("returned wrong rows: %v", g.selectedFields().rows)
		}
	}
}
