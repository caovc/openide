package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridCellRange(t *testing.T) {
	a := &App{systemLanguage: i18n.English, chrome: newChromeState()}
	a.theme, a.colors = lightLook()
	tab := &scienceTableTab{member: "observations"}
	a.project = &project{}
	a.project.science.tables.open = map[string]*scienceTableTab{tab.member: tab}
	g := &tab.grid
	name, a1, b1, a2, b2, b3 := "id", "one", "1", "two", "2", "3"
	data := &datasession.Table{
		Name: "observations", Offset: 20, Total: 23, ColumnOffset: 10, TotalColumns: 13,
		Columns: []datasession.Column{{Name: "id"}, {Name: "value"}, {Name: "value", Type: "integer", Label: "Count", Length: 8, Format: "8."}},
		Rows:    [][]*string{{&name, &a1, &b1}, {&name, &a2, &b2}, {&name, nil, &b3}},
	}
	tab.page = data
	g.accept(data, datasession.Request{}, a.language())
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("selection requested data") })
	}})
	// Match the workbench's routing of key events before ui.Table.
	config := ui.Configure(page, app.Config{Width: 660, Height: 470})
	route := func(next func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
		return func(event gfx.KeyEvent) gfx.EventResult {
			if result := a.scienceKey(event); result.Handled {
				return result
			}
			return next(event)
		}
	}
	config.OnShortcut, config.OnKey = route(config.OnShortcut), route(config.OnKey)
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
	must(d.Pump())
	cell := func(row, column int) gfx.Point {
		t.Helper()
		r, ok := g.state.CellRect(row, column)
		if !ok {
			t.Fatalf("missing cell %d,%d", row, column)
		}
		return center(r)
	}
	click := func(p gfx.Point) { t.Helper(); must(d.Click(p.X, p.Y)); must(d.Pump()) }
	action := func(label string) {
		t.Helper()
		for _, hit := range d.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == label {
				click(center(hit.Bounds))
				return
			}
		}
		t.Fatalf("missing action %q", label)
	}
	shortcut := func(key rune) {
		t.Helper()
		_, err := d.ShortcutChord(primaryModifier(), key)
		must(err)
		must(d.Pump())
	}
	original := treeCopyText
	t.Cleanup(func() { treeCopyText = original })
	copied := ""
	treeCopyText = func(value string) error { copied = value; return nil }
	check := func(want string) {
		t.Helper()
		copied = "no copy"
		shortcut('c')
		if copied != want {
			t.Fatalf("got %q, want %q (cells=%+v, active=%d, selected=%d, rows=%d)", copied, want, g.cells, g.active, g.state.Selected(), g.selected.Len())
		}
	}
	click(cell(1, 3))
	check("2")
	click(cell(0, 3))
	for range 2 {
		must(d.Key(gfx.KeyEnd, ui.Shift))
		check("1\n2\n3")
	}
	click(cell(1, 3))
	must(d.Key(gfx.KeyDown, ui.Primary))
	check("2")
	if g.state.Selected() != 2 || g.selectedFields().first != 2 || g.selectedFields().end != 3 {
		t.Fatal("moving the cursor outside one cell changed the export columns or failed to move focus")
	}
	must(d.Key(gfx.KeyUp, ui.Primary))
	check("2")
	must(d.Key(gfx.KeyUp, ui.Shift))
	check("1\n2")
	must(d.Key(gfx.KeyLeft, ui.Shift))
	check("one\t1\ntwo\t2")
	must(d.Key(gfx.KeyEnd, ui.Primary))
	check("one\t1\ntwo\t2")
	must(d.Key(gfx.KeyHome, ui.Primary))
	check("one\t1\ntwo\t2")
	must(d.Key(gfx.KeyDown, ui.Shift))
	check("two\t2")
	must(d.Key(gfx.KeyDown, 0))
	check(g.missing)
	must(d.Key(gfx.KeyRight, 0))
	check("3")
	must(d.KeyDown(gfx.KeyShiftLeft, ""))
	click(cell(1, 2))
	must(d.KeyUp(gfx.KeyShiftLeft, ""))
	check("two\t2\n\t3")
	shortcut('a')
	check("id\tone\t1\nid\ttwo\t2\nid\t\t3")
	start, end := cell(0, 2), cell(1, 3)
	must(d.Press(start.X, start.Y, gfx.PointerButtonPrimary))
	must(d.Move(end.X, end.Y))
	must(d.Release(end.X, end.Y, gfx.PointerButtonPrimary))
	must(d.Pump())
	check("one\t1\ntwo\t2")
	must(d.Key(gfx.KeyDown, ui.Shift))
	check("one\t1\ntwo\t2\n\t3")
	action(i18n.Shared(a.language(), "desktop.scienceGrid.actions"))
	action(i18n.Shared(a.language(), "desktop.scienceGrid.copy"))
	if copied != "id\tone\t1\nid\ttwo\t2\nid\t\t3" {
		t.Fatalf("copy full rows returned %q", copied)
	}
	action(i18n.Shared(a.language(), "desktop.science.grid.overview"))
	action(i18n.Shared(a.language(), "desktop.science.grid.selectColumn"))
	check("1\n2\n3")
	must(d.Key(gfx.KeyDown, ui.Shift))
	check("2\n3")
	must(d.Key(gfx.KeyDown, ui.Shift))
	check("3")
	must(d.Key(gfx.KeyHome, ui.Shift))
	check("1\n2\n3")
	shortcut('a')
	check("id\tone\t1\nid\ttwo\t2\nid\t\t3")
	next := *data
	next.Rows = data.Rows[:1]
	tab.page = &next
	g.accept(&next, datasession.Request{}, a.language())
	must(d.Paint())
	click(cell(0, 2))
	check("one")
	must(d.Key(gfx.KeyDown, 0))
	check("one")
	shortcut('a')
	check("id\tone\t1")
}

func TestScienceGridRangeRetainsOriginalFields(t *testing.T) {
	g := &scienceGrid{}
	large, quoted, excluded := strings.Repeat("样", 300), "a\tb\nc", "extra"
	g.accept(&datasession.Table{
		Name: "notes", Columns: []datasession.Column{{Name: "first"}, {Name: "duplicate"}, {Name: "duplicate"}, {Name: "final"}},
		Rows: [][]*string{{&excluded, &large, &quoted, &excluded}, {&excluded, nil, nil, nil}},
	}, datasession.Request{}, i18n.English)
	g.startCells(1, 3, false)
	g.extendCells(0, 2)
	if got, err := g.selectionTSV(); err != nil || got != large+"\t\"a\tb\nc\"\n\t" {
		t.Fatalf("range copied as %q (%v)", got, err)
	}
	if got, err := g.selection().tsv(); err != nil || got != "extra\t"+large+"\t\"a\tb\nc\"\textra\nextra\t\t\t" {
		t.Fatalf("full rows copied as %q (%v)", got, err)
	}
	// A short result row has unreturned fields, not missing values. Neither
	// the rectangle nor whole-row copy may manufacture blank fields for it.
	short := *g.page
	short.Rows = [][]*string{g.page.Rows[0], {&excluded}}
	for _, sel := range []*gridSelection{g.selectedFields(), g.selection()} {
		sel.page = &short
		if got, err := sel.tsv(); err != errScienceResultChanged || got != "" {
			t.Fatalf("incomplete row copied as %q (%v)", got, err)
		}
	}
	g.accept(nil, datasession.Request{}, i18n.English)
	if g.selected.Len() != 0 || g.cells.anchorColumn != 0 {
		t.Fatal("clearing table left a range selected")
	}
}
