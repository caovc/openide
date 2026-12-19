package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scienceGridMenuPage() *datasession.Table {
	one, two, three, four := "001", "002", "003", "004"
	name1, name2, name3, name4 := "Aspen", "Maple", "Birch", "Cedar"
	height1, height2, height3, height4 := "7.1", "5.4", "6.2", "8.0"
	age, active := "12", "TRUE"
	return &datasession.Table{
		Name: "trees", Total: 4, TotalColumns: 5,
		RowNames: []string{"Plot A", "Plot B", "Plot C", "Plot D"},
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "species", Type: "factor", Label: "Common name"},
			{Name: "ht_m", Type: "numeric", Label: "Tree height (m)", Length: 8, Format: "8.1"},
			{Name: "age", Type: "integer", Label: "Tree age (years)"},
			{Name: "active", Type: "logical"},
		},
		Rows: [][]*string{
			{&one, &name1, &height1, &age, &active},
			{&two, &name2, &height2, &age, &active},
			{&three, &name3, &height3, &age, &active},
			{&four, &name4, &height4, &age, &active},
		},
	}
}

func TestScienceGridMenu(t *testing.T) {
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(scienceGridMenuPage(), datasession.Request{}, a.language())
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(datasession.Request) { t.Fatal("local display action requested data") })
	}})
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 760, Height: 500}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pump := func() { t.Helper(); must(driver.Pump()) }
	hit := func(key string) gfx.Hit {
		t.Helper()
		label := i18n.Shared(a.language(), key)
		for _, h := range driver.Snapshot().Hits {
			if !h.IsLabel && h.Label == label {
				return h
			}
		}
		t.Fatalf("missing action %q", label)
		return gfx.Hit{}
	}
	click := func(key string) {
		t.Helper()
		point := center(hit(key).Bounds)
		must(driver.Click(point.X, point.Y))
		pump()
	}
	key := func(k gfx.Key) { t.Helper(); must(driver.Key(k, 0)); pump() }
	const actions = "desktop.scienceGrid.actions"
	const overview = "desktop.science.grid.overview"
	const options = "desktop.science.grid.analysis.exportOptions"
	const csv, tsv = "desktop.scienceGrid.exportCSV", "desktop.scienceGrid.exportTSV"
	visible := func(name string, width, height float32, disabled bool) {
		t.Helper()
		h := hit(name)
		r := h.Bounds
		if h.Role != gfx.RoleMenuItem || h.Disabled != disabled || r.X < 0 || r.Y < 0 || r.Height < 18 || r.Width <= 0 || r.X+r.Width > width || r.Y+r.Height > height {
			t.Fatalf("expected menu item %s (disabled=%v) visible at %gx%g, got %+v", name, disabled, width, height, h)
		}
	}
	pump()
	click(actions)
	for _, name := range []string{"desktop.science.grid.copySelection", "desktop.scienceGrid.copyCell", "desktop.scienceGrid.copy", csv, tsv, "desktop.science.result.export"} {
		visible(name, 760, 500, true)
	}
	if !hit("desktop.science.grid.showRowNames").Checked {
		t.Fatal("row names should be visible by default")
	}
	click(options)
	if hit("desktop.science.grid.includeRowNames").Checked {
		t.Fatal("row names should be omitted from exports by default")
	}
	click("desktop.science.grid.includeRowNames")
	if !g.includeRowNames() || g.hideRowNames {
		t.Fatal("exporting row names changed their display")
	}
	click("desktop.scienceGrid.omitHeaders")
	key(gfx.KeyLeft)
	click("desktop.science.grid.showRowNames")
	if !g.hideRowNames || !g.includeRowNames() {
		t.Fatal("hiding row names changed their export")
	}
	click("desktop.scienceGrid.spacious")
	if !g.actionsOpen || !g.export.omitHeaders || !g.wideRows || !hit("desktop.scienceGrid.spacious").Checked {
		t.Fatal("toggling a display or export option dismissed the menu or lost its check mark")
	}
	click("desktop.science.grid.headers")
	if !hit("desktop.science.grid.headerBoth").Selected {
		t.Fatal("labeled columns should show names and labels by default")
	}
	click("desktop.science.grid.headerLabels")
	if g.actionsOpen || g.headerMode() != gridHeaderLabels {
		t.Fatal("the column label mode was not selected")
	}
	click(overview)
	must(driver.Type("HT_M"))
	pump()
	if got := g.overview.matches; len(got) != 1 || got[0] != 2 {
		t.Fatalf("column name search in label mode: %v", got)
	}
	key(gfx.KeyEnter)
	if g.overview.open || g.active != 3 || g.selected.Len() != g.Len() {
		t.Fatal("Enter did not select the filtered column")
	}
	click(actions)
	click("desktop.science.grid.headers")
	click("desktop.science.grid.headerNames")
	if g.headerMode() != gridHeaderNames {
		t.Fatal("name-only mode was not selected")
	}
	click(overview)
	must(driver.Type("TREE"))
	pump()
	if got := g.overview.matches; len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("column label search in name mode: %v", got)
	}
	key(gfx.KeyDown)
	key(gfx.KeyEnter)
	if g.active != 4 || g.selected.Len() != 4 {
		t.Fatalf("filtered row index was mistaken for column index: active=%d", g.active)
	}
	// A grid without a project exercises the real menu actions but cannot open
	// a system save dialog. Both commands should be usable without scrolling.
	for _, name := range []string{csv, tsv} {
		click(actions)
		visible(name, 760, 500, false)
		click(name)
		if g.actionsOpen || g.selected.Len() != 4 {
			t.Fatalf("clicking %s did not close the menu and preserve the selection", name)
		}
	}
	// At very short heights the menu scrolls independently of the table.
	must(driver.Resize(760, 320))
	pump()
	for _, name := range []string{csv, tsv} {
		click(actions)
		if name == csv {
			point := center(hit("desktop.science.grid.copySelection").Bounds)
			must(driver.Scroll(gfx.ScrollEvent{X: point.X, Y: point.Y, DeltaY: 500, Precise: true}))
			pump()
		} else {
			key(gfx.KeyDown)
			key(gfx.KeyEnd)
		}
		visible(name, 760, 320, false)
		click(name)
		if g.actionsOpen || g.selected.Len() != 4 {
			t.Fatalf("could not activate %s after scrolling", name)
		}
	}
	g.export.pending = g.selection()
	must(driver.Resize(280, 500))
	pump()
	click(actions)
	for _, name := range []string{csv, tsv} {
		visible(name, 280, 500, true)
	}
	click(options)
	for _, name := range []string{"desktop.scienceGrid.raw", "desktop.scienceGrid.omitHeaders"} {
		visible(name, 280, 500, true)
	}
	key(gfx.KeyEscape)
	if g.actionsOpen {
		t.Fatal("Escape left the action menu open")
	}
	g.export.pending = nil
	plain := scienceGridMenuPage()
	plain.RowNames = nil
	for i := range plain.Columns {
		plain.Columns[i].Label = ""
	}
	g.accept(plain, datasession.Request{}, a.language())
	must(driver.Paint())
	click(actions)
	click(options)
	for _, name := range []string{"desktop.science.grid.headers", "desktop.science.grid.showRowNames", "desktop.science.grid.includeRowNames"} {
		for _, row := range driver.Snapshot().Hits {
			if row.Label == i18n.Shared(a.language(), name) {
				t.Fatalf("offered %s on a page without names or labels", name)
			}
		}
	}
}

func TestScienceGridMenuRowNames(t *testing.T) {
	table := scienceGridMenuPage()
	table.Offset, table.Total = 20, 24
	table.RowNames = []string{"A", "=1+2", "田,三", "D"}
	g := &scienceGrid{}
	g.accept(table, datasession.Request{}, i18n.English)
	g.startCells(1, 2, false)
	g.extendCells(2, 3)
	if got, err := g.selectionTSV(); err != nil || got != "Maple\t5.4\nBirch\t6.2" {
		t.Fatalf("default clipboard unexpectedly included row names: %q, %v", got, err)
	}
	g.export.includeRowNames = true
	if got, err := g.selectionTSV(); err != nil || got != "=1+2\tMaple\t5.4\n田,三\tBirch\t6.2" {
		t.Fatalf("named rectangular clipboard: %q, %v", got, err)
	}
	selection := g.selection()
	g.export.includeRowNames = false
	got, err := selection.encode(t.Context(), ',', true, true)
	want := "row.names,id,species,ht_m,age,active\n'=1+2,002,Maple,5.4,12,TRUE\n\"田,三\",003,Birch,6.2,12,TRUE\n"
	if err != nil || got != want {
		t.Fatalf("CSV snapshot did not retain protected row names: %q, %v", got, err)
	}
	got, err = selection.encode(t.Context(), '\t', false, false)
	if err != nil || got != "=1+2\t002\tMaple\t5.4\t12\tTRUE\n田,三\t003\tBirch\t6.2\t12\tTRUE\n" {
		t.Fatalf("raw TSV without headers: %q, %v", got, err)
	}
}

func TestScienceGridExportOnlySelectedFields(t *testing.T) {
	g := new(scienceGrid)
	page := scienceGridMenuPage()
	page.PreviewID = "first"
	g.accept(page, datasession.Request{}, i18n.English)
	g.startCells(2, 3, false)
	g.extendCells(1, 2)
	snapshot := g.selectedFields()
	g.selectPage()
	if got, err := snapshot.encode(t.Context(), ',', true, true); err != nil || got != "species,ht_m\nMaple,5.4\nBirch,6.2\n" {
		t.Fatalf("unexpectedly exported unselected fields: %q, %v", got, err)
	}
	g.export.includeRowNames = true
	g.hideRowNames = true
	other := *page
	other.PreviewID = "second"
	g.accept(&other, datasession.Request{}, i18n.English)
	if g.includeRowNames() || g.hideRowNames {
		t.Fatal("a new View inherited the previous row-name choices")
	}
}
