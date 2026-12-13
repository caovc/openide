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

// A native PERCENT or PERCENTN format already on the loaded column sets the
// grid preview. PERCENT8.2 shows 0.1231 and 0.1234 as 12.31% and 12.34%, and
// -0.05 as (5.00%). PERCENTN8.2 shows -0.05 as -5.00%. Detail, copy, filter
// and export keep each returned token. Two-decimal display and the plain
// format-decimal action do not multiply. A bare PERCENT8. is not a preview.
// Total is the loaded window length, not a source row count.
func TestScienceGridFormatPercentKeepsRawShare(t *testing.T) {
	en := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.percentFormat", map[string]string{"digits": "2"})
	zh := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.context.percentFormat", map[string]string{"digits": "2"})
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "2") || !strings.Contains(zh, "2") {
		t.Fatalf("percent format en %q zh %q", en, zh)
	}
	fromFormat := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "2"})
	two := i18n.Shared(i18n.English, "desktop.science.grid.context.twoDecimals")
	restore := i18n.Shared(i18n.English, "desktop.science.grid.context.restoreDecimals")

	style := func(typ, format string, length int, nested bool) datasession.Column {
		return datasession.Column{Type: typ, Format: format, Length: length, Nested: nested}
	}
	for _, tc := range []struct {
		col             datasession.Column
		digits          int
		parentheses, ok bool
	}{
		{style("numeric", "PERCENT8.2", 8, false), 2, true, true},
		{style("numeric", "percentn8.2", 8, false), 2, false, true},
		{style("integer", "  PERCENT8.0  ", 8, false), 0, true, true},
		{style("numeric", "PERCENT8.", 8, false), 0, false, false},
		{style("numeric", "percentn10.", 8, false), 0, false, false},
		{style("numeric", "PERCENT8.9", 8, false), 0, false, false},
		{style("numeric", "PERCENT8.10", 8, false), 0, false, false},
		{style("numeric", "MYPERCENT8.2", 8, false), 0, false, false},
		{style("numeric", "PERCENT8.2", 0, false), 0, false, false},
		{style("numeric", "DOLLAR12.2", 8, false), 0, false, false},
		{style("numeric", "COMMA12.4", 8, false), 0, false, false},
		{style("numeric", "TIME8.", 8, false), 0, false, false},
		{style("numeric", "DATE9.", 8, false), 0, false, false},
		{style("numeric", "E8601DT26.6", 8, false), 0, false, false},
		{style("character", "PERCENT8.2", 8, false), 0, false, false},
		{style("POSIXct", "PERCENT8.2", 8, false), 0, false, false},
		{style("numeric", "PERCENT8.2", 8, true), 0, false, false},
		{style("haven_labelled", "PERCENT8.2", 8, false), 0, false, false},
	} {
		digits, parentheses, ok := gridPercentStyle(tc.col)
		if ok != tc.ok || ok && (digits != tc.digits || parentheses != tc.parentheses) {
			t.Fatalf("style %+v digits %d parentheses %v ok %v, want %d %v %v", tc.col, digits, parentheses, ok, tc.digits, tc.parentheses, tc.ok)
		}
	}
	for _, tc := range []struct {
		text, want      string
		digits          int
		parentheses, ok bool
	}{
		{"0.1231", "12.31%", 2, true, true},
		{"0.1234", "12.34%", 2, true, true},
		{"0.12345", "12.35%", 2, true, true},
		{"-0.05", "(5.00%)", 2, true, true},
		{"-0.05", "-5.00%", 2, false, true},
		{"0.2", "20.00%", 2, false, true},
		{"0.1", "10%", 0, true, true},
		{"1.2", "120%", 0, true, true},
		{"-0.05", "(5%)", 0, true, true},
		{"-0.1", "-10%", 0, false, true},
		{"0.99996", "100.00%", 2, true, true},
		{"-0.00004", "0.00%", 2, true, true},
		{"+0.5", "50.00%", 2, true, true},
		{" 0.5 ", "50.00%", 2, true, true},
		{"1.231e-2", "", 2, true, false},
		{".A", "", 2, true, false},
		{"24:00:00", "", 2, true, false},
		{"NaN", "", 2, true, false},
		{"", "", 2, true, false},
	} {
		got, ok := gridPercentPreview(tc.text, tc.digits, tc.parentheses)
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("preview %q digits %d parentheses %v = %q ok %v, want %q ok %v", tc.text, tc.digits, tc.parentheses, got, ok, tc.want, tc.ok)
		}
	}

	shareA, shareB, shareNeg, shareSci, special := "0.1231", "0.1234", "-0.05", "1.231e-2", ".A"
	rateNeg, ratePos := "-0.05", "0.2"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	clock, zero := "24:00:00", "00:00:00"
	imported := "0.1231"
	page := &datasession.Table{
		Name: "jb_edge", Total: 6, TotalColumns: 5,
		Columns: []datasession.Column{
			{Name: "share", Type: "numeric", Format: "PERCENT8.2", Length: 8},
			{Name: "rate", Type: "numeric", Format: "PERCENTN8.2", Length: 8},
			{Name: "note", Type: "character", Format: "PERCENT8.2", Length: 8},
			{Name: "clock", Type: "numeric", Format: "TIME8.", Length: 8},
			{Name: "imported", Type: "numeric", Format: "PERCENT8.2"},
		},
		Rows: [][]*string{
			{&shareA, &rateNeg, &noteA, &clock, &imported},
			{&shareB, &ratePos, &noteB, &clock, &imported},
			{&shareNeg, &rateNeg, &nan, &zero, &shareSci},
			{&shareSci, nil, &blank, &clock, nil},
			{nil, &special, &literal, &clock, &special},
			{&special, &special, &noteA, &clock, &special},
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
	g.widths = []float32{0, 150, 140, 120, 140, 160}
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
		if g.page == nil || g.page.Total != 6 || g.page.SourceTotal != nil || g.page.Offset != 0 || g.page.ColumnOffset != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 31 || g.request.Filters[0].Op != "eq" || g.request.Filters[0].Value != "A" ||
			len(sent) != 0 {
			t.Fatalf("display changed the loaded page: total %d source %v query %q sort %d desc %v filters %+v sent %d",
				g.page.Total, g.page.SourceTotal, g.request.Query, g.request.SortColumn, g.request.Descending, g.request.Filters, len(sent))
		}
	}

	pump()
	for _, column := range []int{3, 4} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(fromFormat) || has(two) {
			t.Fatalf("column %d offered a numeric preview", column)
		}
		escape()
	}
	if g.Cell(0, 4) != clock || g.Cell(2, 4) != zero {
		t.Fatalf("time text changed before any preview: %q %q", g.Cell(0, 4), g.Cell(2, 4))
	}
	press(headerAt(5), gfx.PointerButtonSecondary)
	if !has(two) || !has(fromFormat) || has(en) {
		t.Fatal("a percent format without SAS length invented a percent preview or lost decimal display")
	}
	escape()
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(two) || !has(fromFormat) || !has(restore) {
		t.Fatal("share menu did not offer percent, two decimals, format decimals and restore")
	}
	if checked(en) || checked(two) || checked(fromFormat) {
		t.Fatal("percent preview started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "12.31%" || g.Cell(1, 1) != "12.34%" || g.Cell(2, 1) != "(5.00%)" {
		t.Fatalf("share preview = %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	if g.Cell(3, 1) != "1.231e-2" || g.Cell(4, 1) != g.missing || g.Cell(5, 1) != ".A" || g.Cell(4, 3) != "NA" {
		t.Fatalf("scientific, missing, .A or literal NA changed: %q %q %q %q", g.Cell(3, 1), g.Cell(4, 1), g.Cell(5, 1), g.Cell(4, 3))
	}
	if g.Cell(0, 2) != rateNeg || g.Cell(0, 3) != "甲" || g.Cell(0, 4) != clock || g.Cell(0, 5) != imported {
		t.Fatalf("percent preview rewrote another column: %q %q %q %q", g.Cell(0, 2), g.Cell(0, 3), g.Cell(0, 4), g.Cell(0, 5))
	}
	if shareA != "0.1231" || shareB != "0.1234" || shareNeg != "-0.05" || rateNeg != "-0.05" || clock != "24:00:00" {
		t.Fatal("display replaced the returned text")
	}
	sameQuery()
	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "0.1231\n0.1234" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "0.1231") || !strings.Contains(exported, "0.1234") || strings.Contains(exported, "12.31%") || strings.Contains(exported, "%") {
		t.Fatalf("export = %q (%v)", exported, err)
	}
	left, issue := g.gridValueRuleFor(0, 1, false)
	right, issueB := g.gridValueRuleFor(1, 1, false)
	if issue != "" || issueB != "" || left.Op != "eq" || right.Op != "eq" || left.Value != "0.1231" || right.Value != "0.1234" {
		t.Fatalf("filter collapsed the two shares: %+v %+v %q %q", left, right, issue, issueB)
	}
	g.startCells(0, 1, false)
	g.showDetail()
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "0.1231" {
		t.Fatalf("detail row 0 = %#v", g.detail.lines)
	}
	g.closeDetail()
	pump()
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	if !checked(en) || checked(two) || checked(fromFormat) {
		t.Fatal("percent preview did not stay distinct from decimal display")
	}
	clickText(fromFormat)
	if g.Cell(0, 1) != "0.12" || g.Cell(1, 1) != "0.12" || g.Cell(2, 1) != "-0.05" || strings.Contains(g.Cell(0, 1), "%") {
		t.Fatalf("format decimals multiplied or padded the share: %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(two)
	if g.Cell(0, 1) != "0.12" || g.Cell(2, 1) != "-0.05" || g.Cell(3, 1) != shareSci {
		t.Fatalf("two decimals changed the share: %q / %q / %q", g.Cell(0, 1), g.Cell(2, 1), g.Cell(3, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "12.31%" || g.Cell(1, 1) != "12.34%" || g.Cell(2, 1) != "(5.00%)" || g.Cell(3, 1) != shareSci {
		t.Fatalf("percent did not return: %q / %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1))
	}
	press(headerAt(2), gfx.PointerButtonSecondary)
	if !has(en) || checked(en) {
		t.Fatal("PERCENTN column did not offer its own unchecked percent preview")
	}
	clickText(en)
	if g.Cell(0, 2) != "-5.00%" || g.Cell(1, 2) != "20.00%" || g.Cell(2, 2) != "-5.00%" || g.Cell(4, 2) != ".A" {
		t.Fatalf("PERCENTN preview = %q / %q / %q / %q", g.Cell(0, 2), g.Cell(1, 2), g.Cell(2, 2), g.Cell(4, 2))
	}
	if g.Cell(0, 1) != "12.31%" || g.Cell(0, 4) != clock || rateNeg != "-0.05" || ratePos != "0.2" {
		t.Fatal("PERCENTN preview rewrote the share, the time, or the returned text")
	}
	g.startCells(0, 2, false)
	tsv, err = g.selectionTSV()
	if err != nil || tsv != "-0.05" {
		t.Fatalf("PERCENTN clipboard = %q (%v)", tsv, err)
	}
	neg, issue := g.gridValueRuleFor(0, 2, false)
	if issue != "" || neg.Op != "eq" || neg.Value != "-0.05" {
		t.Fatalf("PERCENTN filter used the preview: %+v %q", neg, issue)
	}
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(restore)
	if g.Cell(0, 1) != "0.1231" || g.Cell(1, 1) != "0.1234" || g.Cell(2, 1) != "-0.05" || g.Cell(3, 1) != shareSci || g.Cell(0, 2) != "-5.00%" {
		t.Fatalf("restore = %q / %q / %q / %q, rate %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1), g.Cell(0, 2))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "12.31%" {
		t.Fatalf("percent preview did not return after restore: %q", g.Cell(0, 1))
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "12.31%" || g.Cell(0, 2) != "-5.00%" || g.Cell(0, 4) != clock || g.page.Total != 6 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same percent columns dropped the preview or invented a total")
	}
	sameQuery()
	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "0.1231" || g.Cell(0, 2) != "-5.00%" || len(g.digitFormats) != 1 || g.page.Total != 6 || g.page.SourceTotal != nil || len(sent) != 0 {
		t.Fatalf("renaming share cleared PERCENTN or kept the old preview: share %q rate %q formats %d sent %d", g.Cell(0, 1), g.Cell(0, 2), len(g.digitFormats), len(sent))
	}
	swapped := *g.page
	swapped.Columns = append([]datasession.Column(nil), g.page.Columns...)
	swapped.Columns[1].Format = "COMMA12.2"
	g.accept(&swapped, g.request, i18n.English)
	paint()
	if g.Cell(0, 2) != "-0.05" || g.Cell(1, 2) != "0.2" || len(g.digitFormats) != 0 || g.Cell(0, 4) != "24:00:00" || len(sent) != 0 {
		t.Fatalf("a column that is no longer PERCENTN stayed on the percent preview: %q / %q formats %d clock %q", g.Cell(0, 2), g.Cell(1, 2), len(g.digitFormats), g.Cell(0, 4))
	}
	if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" || g.page.Total != 6 || g.page.SourceTotal != nil {
		t.Fatalf("format change altered the accepted query: %+v total %d", g.request, g.page.Total)
	}
}
