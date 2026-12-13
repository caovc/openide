package workbench

import (
	"context"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Two decimal places change only the grid preview. 1.231 and 1.234 both read
// as 1.23 there, while detail, sort, filter and export still have each
// returned token. Total is the loaded window length, not a SAS row count.
func TestScienceGridTwoDecimalsKeepRawAmount(t *testing.T) {
	amountA, amountB, scientific, special := "1.231", "1.234", "1.231e1", ".A"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	midnight, last := "2024-02-29 00:00:00", "2024-02-29 23:59:59"
	yes, code := "Yes", "1"
	page := &datasession.Table{
		Name: "jb_edge", Total: 5, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "amount", Type: "numeric"},
			{Name: "note", Type: "character"},
			{Name: "when", Type: "POSIXct"},
			{Name: "agree", Type: "haven_labelled", Storage: "double", Label: "同意"},
		},
		Rows: [][]*string{
			{&amountA, &noteA, &midnight, &yes},
			{&amountB, &noteB, &last, &code},
			{&scientific, &nan, &midnight, &yes},
			{nil, &blank, &last, nil},
			{&special, &literal, &midnight, &code},
		},
	}
	if page.SourceTotal != nil {
		t.Fatal("this fixture must not invent a SAS row count")
	}
	request := datasession.Request{
		Op: "table", Name: "jb_edge", Limit: 100, ColumnLimit: 30,
		Query: "East", SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{{Column: 2, Op: "eq", Value: "East"}},
	}
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	g.widths = []float32{0, 160, 90, 180, 90}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 720, Height: 480}), nil)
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
	label := func(key string) string { return i18n.Shared(i18n.English, key) }
	has := func(text string) bool {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == text {
				return true
			}
		}
		return false
	}
	clickLabel := func(key string) {
		t.Helper()
		text := label(key)
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == text {
				press(center(hit.Bounds), gfx.PointerButtonPrimary)
				return
			}
		}
		t.Fatalf("missing action %s", key)
	}
	escape := func() {
		t.Helper()
		if err := driver.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		pump()
	}
	headerAt := func(column int) gfx.Point {
		t.Helper()
		rect, ok := g.headerRect(column)
		if !ok {
			t.Fatalf("column %d has no header", column)
		}
		return center(rect)
	}
	for _, key := range []string{"desktop.science.grid.context.twoDecimals", "desktop.science.grid.context.restoreDecimals"} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	pump()
	g.setDisplayDigits(2, 2)
	g.setDisplayDigits(3, 2)
	g.setDisplayDigits(4, 2)
	if len(g.digitFormats) != 0 || g.Cell(0, 2) != "甲" || g.Cell(0, 3) != midnight || g.Cell(0, 4) != "Yes" || g.Cell(1, 4) != "1" {
		t.Fatal("two decimals rewrote a character, time or labelled column")
	}
	for _, column := range []int{2, 3, 4} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(label("desktop.science.grid.context.twoDecimals")) {
			t.Fatalf("column %d offered decimal display", column)
		}
		escape()
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(label("desktop.science.grid.context.twoDecimals")) || !has(label("desktop.science.grid.context.restoreDecimals")) {
		t.Fatal("amount menu did not offer two decimals and restore")
	}
	clickLabel("desktop.science.grid.context.twoDecimals")
	if g.Cell(0, 1) != "1.23" || g.Cell(1, 1) != "1.23" {
		t.Fatalf("preview = %q / %q", g.Cell(0, 1), g.Cell(1, 1))
	}
	if g.Cell(2, 1) != scientific || g.Cell(3, 1) != g.missing || g.Cell(4, 1) != ".A" || g.Cell(4, 2) != "NA" {
		t.Fatalf("scientific, missing, .A or literal NA changed: %q %q %q %q", g.Cell(2, 1), g.Cell(3, 1), g.Cell(4, 1), g.Cell(4, 2))
	}
	if amountA != "1.231" || amountB != "1.234" || page.Total != 5 || page.SourceTotal != nil {
		t.Fatal("display replaced the returned text or invented a source total")
	}
	if g.request.Query != "East" || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "East" || g.request.Filters[0].Column != 2 || g.request.SortColumn != 2 || !g.request.Descending {
		t.Fatalf("display changed the accepted query: %+v", g.request)
	}
	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "1.231\n1.234" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "1.231") || !strings.Contains(exported, "1.234") || strings.Contains(exported, "1.23\n") {
		t.Fatalf("export = %q (%v)", exported, err)
	}
	left, issue := g.gridValueRuleFor(0, 1, false)
	right, issueB := g.gridValueRuleFor(1, 1, false)
	if issue != "" || issueB != "" || left.Op != "in" || right.Op != "in" || len(left.Values) != 1 || len(right.Values) != 1 || left.Values[0] != "1.231" || right.Values[0] != "1.234" {
		t.Fatalf("filter collapsed the two amounts: %+v %+v %q %q", left, right, issue, issueB)
	}
	g.startCells(0, 1, false)
	g.showDetail()
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "1.231" {
		t.Fatalf("detail row 0 = %#v", g.detail.lines)
	}
	g.startCells(1, 1, false)
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "1.234" {
		t.Fatalf("detail row 1 = %#v", g.detail.lines)
	}
	g.closeDetail()
	pump()
	if len(sent) != 0 {
		t.Fatalf("display or detail requested data: %+v", sent)
	}
	header, ok := g.headerRect(1)
	if !ok {
		t.Fatal("amount header is not painted")
	}
	press(center(header), gfx.PointerButtonPrimary)
	if len(sent) != 1 || sent[0].SortColumn != 1 || sent[0].Descending || sent[0].Query != "East" || len(sent[0].Filters) != 1 || sent[0].Filters[0].Value != "East" {
		t.Fatalf("sort did not keep the raw column and the East filter: %+v", sent)
	}
	if g.Cell(0, 1) != "1.23" || g.Cell(1, 1) != "1.23" || amountA != "1.231" || amountB != "1.234" {
		t.Fatal("sort rewrote the loaded amounts")
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1.23" || g.Cell(1, 1) != "1.23" || g.page.Total != 5 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same amount column dropped the display or invented a total")
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickLabel("desktop.science.grid.context.restoreDecimals")
	if g.Cell(0, 1) != "1.231" || g.Cell(1, 1) != "1.234" || g.Cell(2, 1) != scientific {
		t.Fatalf("restore = %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	g.setDisplayDigits(1, 2)
	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1.231" || len(g.digitFormats) != 0 {
		t.Fatalf("a renamed column stayed on the amount format: %q formats %d", g.Cell(0, 1), len(g.digitFormats))
	}
}
