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

// A numeric format already on the loaded column sets the grid preview.
// COMMA12.4 shows 1.231 and 1.234 as 1.2310 and 1.2340. Detail, copy, filter
// and export keep each returned token. Two-decimal display stays a separate
// action. Total is the loaded window length, not a source row count.
func TestScienceGridFormatDecimalsKeepRawAmount(t *testing.T) {
	en := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "4"})
	zh := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "4"})
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "4") || !strings.Contains(zh, "4") {
		t.Fatalf("format decimals en %q zh %q", en, zh)
	}
	six := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "6"})
	for _, tc := range []struct {
		format string
		digits int
		ok     bool
	}{
		{"COMMA12.4", 4, true},
		{"  8.2  ", 2, true},
		{"F8.0", 0, true},
		{"BEST12.", 0, false},
		{"DATE9.", 0, false},
		{"", 0, false},
		{"note.4", 0, false},
		{".4", 0, false},
		{"12.9", 0, false},
		{"12.10", 0, false},
		{"12.4.2", 0, false},
		{"E8601DT26.6", 6, true},
	} {
		got, ok := gridFormatDecimalDigits(tc.format)
		if ok != tc.ok || ok && got != tc.digits {
			t.Fatalf("format %q digits %d ok %v, want %d ok %v", tc.format, got, ok, tc.digits, tc.ok)
		}
	}

	amountA, amountB, scientific, special := "1.231", "1.234", "1.231e1", ".A"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	midnight, last := "2024-02-29 00:00:00", "2024-02-29 23:59:59"
	plain := "2.5"
	page := &datasession.Table{
		Name: "jb_edge", Total: 5, TotalColumns: 5,
		Columns: []datasession.Column{
			{Name: "amount", Type: "numeric", Format: "COMMA12.4"},
			{Name: "note", Type: "character", Format: "COMMA12.4"},
			{Name: "when", Type: "POSIXct"},
			{Name: "clock", Type: "numeric", Format: "E8601DT26.6", Length: 8},
			{Name: "plain", Type: "numeric", Format: "BEST12."},
		},
		Rows: [][]*string{
			{&amountA, &noteA, &midnight, &amountA, &plain},
			{&amountB, &noteB, &last, &amountB, &plain},
			{&scientific, &nan, &midnight, &scientific, &plain},
			{nil, &blank, &last, nil, &plain},
			{&special, &literal, &midnight, &special, &plain},
		},
	}
	if page.SourceTotal != nil {
		t.Fatal("this fixture must not invent a source total")
	}
	request := datasession.Request{
		Op: "table", Name: "jb_edge", Limit: 100, ColumnLimit: 30,
		Query: "East", SortColumn: 2, Descending: true,
		Filters: []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}},
	}
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	g.widths = []float32{0, 140, 80, 180, 140, 80}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1100, Height: 640}), nil)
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
	checked := func(text string) bool {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && hit.Label == text {
				return hit.Checked
			}
		}
		t.Fatalf("missing menu hit %q", text)
		return false
	}
	clickText := func(text string) {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if !hit.IsLabel && !hit.Disabled && hit.Label == text {
				press(center(hit.Bounds), gfx.PointerButtonPrimary)
				return
			}
		}
		t.Fatalf("missing action %q", text)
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
	sameQuery := func() {
		t.Helper()
		if g.page == nil || g.page.Total != 5 || g.page.SourceTotal != nil || g.page.Offset != 0 || g.page.ColumnOffset != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 31 || g.request.Filters[0].Op != "eq" || g.request.Filters[0].Value != "A" ||
			len(sent) != 0 {
			t.Fatalf("display changed the loaded page: total %d source %v query %q sort %d desc %v filters %+v sent %d",
				g.page.Total, g.page.SourceTotal, g.request.Query, g.request.SortColumn, g.request.Descending, g.request.Filters, len(sent))
		}
	}

	pump()
	for _, column := range []int{2, 3, 4} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(six) {
			t.Fatalf("column %d offered format decimals", column)
		}
		escape()
	}
	press(headerAt(5), gfx.PointerButtonSecondary)
	if !has(label("desktop.science.grid.context.twoDecimals")) || has(en) || has(six) {
		t.Fatal("a numeric format without a precision lost two decimals or invented one")
	}
	escape()
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(label("desktop.science.grid.context.twoDecimals")) || !has(label("desktop.science.grid.context.restoreDecimals")) {
		t.Fatal("amount menu did not offer the format precision and two decimals")
	}
	if checked(en) || checked(label("desktop.science.grid.context.twoDecimals")) {
		t.Fatal("format precision started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "1.2310" || g.Cell(1, 1) != "1.2340" {
		t.Fatalf("preview = %q / %q", g.Cell(0, 1), g.Cell(1, 1))
	}
	if g.Cell(2, 1) != scientific || g.Cell(3, 1) != g.missing || g.Cell(4, 1) != ".A" || g.Cell(4, 2) != "NA" {
		t.Fatalf("scientific, missing, .A or literal NA changed: %q %q %q %q", g.Cell(2, 1), g.Cell(3, 1), g.Cell(4, 1), g.Cell(4, 2))
	}
	if g.Cell(0, 2) != "甲" || g.Cell(0, 3) != midnight || g.Cell(0, 4) != amountA || g.Cell(0, 5) != plain {
		t.Fatalf("format precision rewrote another column: %q %q %q %q", g.Cell(0, 2), g.Cell(0, 3), g.Cell(0, 4), g.Cell(0, 5))
	}
	if amountA != "1.231" || amountB != "1.234" {
		t.Fatal("display replaced the returned text")
	}
	sameQuery()
	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "1.231\n1.234" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "1.231") || !strings.Contains(exported, "1.234") || strings.Contains(exported, "1.2310") {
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
	g.closeDetail()
	pump()
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	if !checked(en) || checked(label("desktop.science.grid.context.twoDecimals")) {
		t.Fatal("format precision did not stay distinct from two decimals")
	}
	clickText(label("desktop.science.grid.context.restoreDecimals"))
	if g.Cell(0, 1) != "1.231" || g.Cell(1, 1) != "1.234" || g.Cell(2, 1) != scientific {
		t.Fatalf("restore = %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "1.2310" {
		t.Fatalf("format precision did not return: %q", g.Cell(0, 1))
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1.2310" || g.Cell(1, 1) != "1.2340" || g.page.Total != 5 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same amount column dropped the format precision or invented a total")
	}
	sameQuery()
	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1.231" || len(g.digitFormats) != 0 || g.page.Total != 5 || g.page.SourceTotal != nil || len(sent) != 0 {
		t.Fatalf("a renamed column stayed on the format precision: %q formats %d sent %d", g.Cell(0, 1), len(g.digitFormats), len(sent))
	}
	if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" {
		t.Fatalf("rename changed the accepted query: %+v", g.request)
	}
}
