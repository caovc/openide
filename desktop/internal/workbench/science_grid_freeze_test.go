package workbench

import (
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The second column named group holds B. Freezing it, not the earlier group
// that holds A, keeps that cell beside the row index while the others move.
func TestScienceGridFrozenColumnStaysWhileTheRestScroll(t *testing.T) {
	id, groupA, groupB, amount := "7", "A", "B", "30"
	page := &datasession.Table{
		Name: "demo", Total: 1, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "group", Type: "character"},
			{Name: "group", Type: "character"},
			{Name: "净 额", Type: "character"},
		},
		Rows: [][]*string{{&id, &groupA, &groupB, &amount}},
	}
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: "demo", Limit: 100, ColumnLimit: 30}, i18n.English)
	g.widths = []float32{0, 220, 220, 220, 220}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 640, Height: 480}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	press := func(point gfx.Point, button gfx.PointerButton) {
		t.Helper()
		if err := driver.ClickButton(point.X, point.Y, button); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	shown := func(key string) bool {
		t.Helper()
		label := i18n.Shared(g.language, key)
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == label {
				return true
			}
		}
		return false
	}
	clickLabel := func(key string) {
		t.Helper()
		label := i18n.Shared(g.language, key)
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == label {
				press(center(hit.Bounds), gfx.PointerButtonPrimary)
				return
			}
		}
		t.Fatalf("missing action %s", key)
	}
	headerX := func(column int) float32 {
		t.Helper()
		rect, ok := g.headerRect(column)
		if !ok {
			t.Fatalf("column %d has no header", column)
		}
		return rect.X
	}
	cellX := func(column int) float32 {
		t.Helper()
		rect, ok := g.cellRect(0, column)
		if !ok {
			t.Fatalf("column %d cell is not painted", column)
		}
		return rect.X
	}
	names := func() []string {
		out := make([]string, len(g.page.Columns))
		for i, column := range g.page.Columns {
			out[i] = column.Name
		}
		return out
	}
	pump()
	origin, ok := g.cellRect(0, 3)
	if !ok {
		t.Fatal("group B is not on screen")
	}
	press(center(origin), gfx.PointerButtonSecondary)
	if !shown("desktop.science.grid.context.freezeColumn") {
		t.Fatal("cell menu did not offer freeze column")
	}
	clickLabel("desktop.science.grid.context.freezeColumn")
	pump()
	if g.Cell(0, 1) != "7" || g.Cell(0, 2) != "A" || g.Cell(0, 3) != "B" || g.Cell(0, 4) != "30" {
		t.Fatalf("pin changed cell values: %q %q %q %q", g.Cell(0, 1), g.Cell(0, 2), g.Cell(0, 3), g.Cell(0, 4))
	}
	if got := names(); len(got) != 4 || got[0] != "id" || got[1] != "group" || got[2] != "group" || got[3] != "净 额" {
		t.Fatalf("pin reordered the page: %q", got)
	}
	if headerX(3) >= headerX(1) || headerX(1) >= headerX(2) || headerX(2) >= headerX(4) {
		t.Fatalf("group B was not placed first: B %v id %v other group %v amount %v", headerX(3), headerX(1), headerX(2), headerX(4))
	}
	kept := *page
	keptB := "B2"
	kept.Rows = [][]*string{{&id, &groupA, &keptB, &amount}}
	g.accept(&kept, g.request, i18n.English)
	paint()
	pinned, idX, other := headerX(3), headerX(1), headerX(2)
	if pinned >= idX || idX >= other || other >= headerX(4) || g.Cell(0, 3) != "B2" {
		t.Fatalf("a row page of the same columns dropped the pin: B %v id %v other %v value %q", pinned, idX, other, g.Cell(0, 3))
	}
	if cellX(3) != pinned || cellX(1) != idX {
		t.Fatalf("header and body diverged: B %v/%v id %v/%v", pinned, cellX(3), idX, cellX(1))
	}
	if g.state.Scroll.MaxX() < 80 {
		t.Fatalf("MaxX = %v, want room to scroll past the pin", g.state.Scroll.MaxX())
	}
	g.state.Scroll.ScrollToX(80)
	paint()
	if g.state.Scroll.OffsetX != 80 {
		t.Fatalf("OffsetX = %v, want 80", g.state.Scroll.OffsetX)
	}
	if headerX(3) != pinned || cellX(3) != pinned {
		t.Fatalf("group B moved from %v to header %v cell %v", pinned, headerX(3), cellX(3))
	}
	if headerX(1) != idX-80 || cellX(1) != idX-80 || headerX(2) != other-80 {
		t.Fatalf("unpinned columns did not scroll: id %v (%v) other group %v (%v)", headerX(1), idX-80, headerX(2), other-80)
	}
	if len(sent) != 0 {
		t.Fatalf("pin or scroll requested data: %+v", sent)
	}
	pinnedCell, ok := g.cellRect(0, 3)
	if !ok {
		t.Fatal("pinned cell is not painted")
	}
	press(center(pinnedCell), gfx.PointerButtonSecondary)
	if shown("desktop.science.grid.context.freezeColumn") || !shown("desktop.science.grid.context.unfreezeColumn") {
		t.Fatal("the pinned column did not offer unfreeze")
	}
	clickLabel("desktop.science.grid.context.unfreezeColumn")
	pump()
	if !(headerX(1) < headerX(2) && headerX(2) < headerX(3) && headerX(3) < headerX(4)) {
		t.Fatalf("unfreeze did not restore id, group, group, 净 额: %v %v %v %v", headerX(1), headerX(2), headerX(3), headerX(4))
	}
	unfrozen := headerX(3)
	if unfrozen == pinned {
		t.Fatal("unfreeze left group B beside the row index")
	}
	g.state.Scroll.ScrollToX(0)
	paint()
	if headerX(3) != unfrozen+80 || cellX(3) != unfrozen+80 {
		t.Fatalf("group B did not follow the scroll after unfreeze: %v to %v", unfrozen, headerX(3))
	}
	if g.Cell(0, 2) != "A" || g.Cell(0, 3) != "B2" {
		t.Fatal("the two group columns were exchanged")
	}
}

// The row whose group is B, not the earlier row whose group is A, stays under
// the header while a vertical scroll moves the other loaded rows.
func TestScienceGridFrozenRowStaysWhileTheRestScroll(t *testing.T) {
	const rows = 30
	const moved = 5
	records := make([]struct{ id, group string }, rows)
	records[0] = struct{ id, group string }{"7", "A"}
	records[1] = struct{ id, group string }{"8", "B"}
	for i := 2; i < rows; i++ {
		records[i] = struct{ id, group string }{strconv.Itoa(i + 7), "C"}
	}
	pageRows := func() [][]*string {
		out := make([][]*string, rows)
		for i := range records {
			out[i] = []*string{&records[i].id, &records[i].group}
		}
		return out
	}
	page := &datasession.Table{
		Name: "demo", Total: rows, TotalColumns: 2,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "group", Type: "character"},
		},
		Rows: pageRows(),
	}
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(page, datasession.Request{Op: "table", Name: "demo", Limit: 100, ColumnLimit: 30}, i18n.English)
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 640, Height: 480}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	pump := func() {
		t.Helper()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	paint := func() {
		t.Helper()
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	press := func(point gfx.Point, button gfx.PointerButton) {
		t.Helper()
		if err := driver.ClickButton(point.X, point.Y, button); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	shown := func(key string) bool {
		t.Helper()
		label := i18n.Shared(g.language, key)
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == label {
				return true
			}
		}
		return false
	}
	clickLabel := func(key string) {
		t.Helper()
		label := i18n.Shared(g.language, key)
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == label {
				press(center(hit.Bounds), gfx.PointerButtonPrimary)
				return
			}
		}
		t.Fatalf("missing action %s", key)
	}
	cellY := func(row int) float32 {
		t.Helper()
		rect, ok := g.cellRect(row, 2)
		if !ok {
			t.Fatalf("row %d group cell is not painted", row)
		}
		return rect.Y
	}
	pump()
	if g.Cell(0, 1) != "7" || g.Cell(0, 2) != "A" || g.Cell(1, 1) != "8" || g.Cell(1, 2) != "B" || g.Cell(moved, 2) != "C" {
		t.Fatalf("fixture values changed before the pin: %q %q %q %q %q", g.Cell(0, 1), g.Cell(0, 2), g.Cell(1, 1), g.Cell(1, 2), g.Cell(moved, 2))
	}
	origin, ok := g.cellRect(1, 2)
	if !ok {
		t.Fatal("group B is not on screen")
	}
	press(center(origin), gfx.PointerButtonSecondary)
	if !shown("desktop.science.grid.context.freezeRow") {
		t.Fatal("cell menu did not offer freeze row")
	}
	clickLabel("desktop.science.grid.context.freezeRow")
	pump()
	if g.Cell(0, 2) != "A" || g.Cell(1, 2) != "B" || g.Cell(moved, 2) != "C" {
		t.Fatal("pin changed cell values")
	}
	pinned, above := cellY(1), cellY(0)
	if pinned >= above {
		t.Fatalf("group B was not placed above A: B %v A %v", pinned, above)
	}
	records[1].group = "B2"
	kept := *page
	kept.Rows = pageRows()
	g.accept(&kept, g.request, i18n.English)
	paint()
	if g.Cell(0, 2) != "A" || g.Cell(1, 2) != "B2" || cellY(1) >= cellY(0) {
		t.Fatalf("a later page of the same rows dropped the pin: A %q B %q yB %v yA %v", g.Cell(0, 2), g.Cell(1, 2), cellY(1), cellY(0))
	}
	pinned, later := cellY(1), cellY(moved)
	if g.state.Scroll.Max() < 80 {
		t.Fatalf("Max = %v, want room to scroll past the pin", g.state.Scroll.Max())
	}
	g.state.Scroll.ScrollTo(80)
	paint()
	if g.state.Scroll.Offset != 80 {
		t.Fatalf("Offset = %v, want 80", g.state.Scroll.Offset)
	}
	if cellY(1) != pinned {
		t.Fatalf("group B2 moved from %v to %v", pinned, cellY(1))
	}
	if cellY(moved) != later-80 {
		t.Fatalf("unpinned row did not scroll: C %v (%v)", cellY(moved), later-80)
	}
	if _, painted := g.cellRect(0, 2); painted {
		t.Fatal("group A stayed on screen")
	}
	if len(sent) != 0 {
		t.Fatalf("pin or scroll requested data: %+v", sent)
	}
	keptCell, ok := g.cellRect(1, 2)
	if !ok {
		t.Fatal("pinned cell is not painted")
	}
	press(center(keptCell), gfx.PointerButtonSecondary)
	if shown("desktop.science.grid.context.freezeRow") || !shown("desktop.science.grid.context.unfreezeRow") {
		t.Fatal("the pinned row did not offer unfreeze")
	}
	clickLabel("desktop.science.grid.context.unfreezeRow")
	pump()
	if _, painted := g.cellRect(1, 2); painted {
		t.Fatal("unfreeze left group B2 under the header")
	}
	g.state.Scroll.ScrollTo(0)
	paint()
	if cellY(0) >= cellY(1) || g.Cell(0, 2) != "A" || g.Cell(1, 2) != "B2" {
		t.Fatalf("unfreeze did not restore A above B2: yA %v yB %v %q %q", cellY(0), cellY(1), g.Cell(0, 2), g.Cell(1, 2))
	}
	if len(sent) != 0 {
		t.Fatalf("unfreeze requested data: %+v", sent)
	}
}
