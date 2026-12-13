package workbench

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A native DDMMYY10. column previews an integer SAS day count in the grid
// as dd/mm/yyyy. Day 0 is 01/01/1960 and day 730 is 31/12/1961. Detail,
// copy, filter and export keep each returned token. MMDDYY10 stays
// mm/dd/yyyy, YYMMDD10 stays yyyy-mm-dd and DATE9 stays ddMMMyyyy.
// DOLLAR, DOLLARX, EURO and EUROX keep their pictures. TIME8. text,
// including 24:00:00, is not rewritten. Total is the loaded window length,
// not a source row count.
func TestScienceGridFormatDdmmyy10KeepsRawDay(t *testing.T) {
	en := i18n.Shared(i18n.English, "desktop.science.grid.context.ddmmyy10Format")
	zh := i18n.Shared(i18n.Chinese, "desktop.science.grid.context.ddmmyy10Format")
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "DDMMYY10") || !strings.Contains(en, "01/01/1960") || !strings.Contains(zh, "DDMMYY10") || !strings.Contains(zh, "01/01/1960") {
		t.Fatalf("DDMMYY10 format en %q zh %q", en, zh)
	}
	date9 := i18n.Shared(i18n.English, "desktop.science.grid.context.date9Format")
	yymmdd := i18n.Shared(i18n.English, "desktop.science.grid.context.yymmdd10Format")
	mmddyy := i18n.Shared(i18n.English, "desktop.science.grid.context.mmddyy10Format")
	dollar := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.dollarFormat", map[string]string{"digits": "4"})
	dollarx := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.dollarxFormat", map[string]string{"digits": "4"})
	euro := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.euroFormat", map[string]string{"digits": "4"})
	eurox := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.euroxFormat", map[string]string{"digits": "4"})
	if date9 == en || yymmdd == en || mmddyy == en || dollar == en || dollarx == en || euro == en || eurox == en {
		t.Fatal("DDMMYY10 menu reused the DATE9, YYMMDD10, MMDDYY10, DOLLAR, DOLLARX, EURO, or EUROX label")
	}
	two := i18n.Shared(i18n.English, "desktop.science.grid.context.twoDecimals")
	fromFormat := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "4"})
	percent := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.percentFormat", map[string]string{"digits": "4"})
	restore := i18n.Shared(i18n.English, "desktop.science.grid.context.restoreDecimals")

	style := func(typ, format string, length int, nested bool) datasession.Column {
		return datasession.Column{Type: typ, Format: format, Length: length, Nested: nested}
	}
	for _, tc := range []struct {
		col datasession.Column
		ok  bool
	}{
		{style("numeric", "DDMMYY10.", 8, false), true},
		{style("numeric", "DDMMYY10", 8, false), true},
		{style("integer", "  ddmmyy10.  ", 8, false), true},
		{style("double", "DDMMYY10.", 8, false), true},
		{datasession.Column{Type: "numeric", Format: "DDMMYY10.", Length: 8, Label: "访视日期"}, true},
		{style("numeric", "DDMMYY10.", 0, false), false},
		{style("numeric", "DDMMYY", 8, false), false},
		{style("numeric", "DDMMYY8.", 8, false), false},
		{style("numeric", "DDMMYY6.", 8, false), false},
		{style("numeric", "DDMMYY10.0", 8, false), false},
		{style("numeric", "DDMMYY10.2", 8, false), false},
		{style("numeric", "DDMMYYB10.", 8, false), false},
		{style("numeric", "DDMMYYC10.", 8, false), false},
		{style("numeric", "DDMMYYD10.", 8, false), false},
		{style("numeric", "DDMMYYN10.", 8, false), false},
		{style("numeric", "DDMMYYP10.", 8, false), false},
		{style("numeric", "DDMMYYS10.", 8, false), false},
		{style("numeric", "MMDDYY10.", 8, false), false},
		{style("numeric", "YYMMDD10.", 8, false), false},
		{style("numeric", "DATE9.", 8, false), false},
		{style("numeric", "DATE11.", 8, false), false},
		{style("numeric", "NLDATE20.", 8, false), false},
		{style("numeric", "E8601DA10.", 8, false), false},
		{style("numeric", "TIME8.", 8, false), false},
		{style("numeric", "DATETIME20.", 8, false), false},
		{style("numeric", "DOLLAR12.4", 8, false), false},
		{style("character", "DDMMYY10.", 8, false), false},
		{style("POSIXct", "DDMMYY10.", 8, false), false},
		{style("Date", "DDMMYY10.", 8, false), false},
		{style("haven_labelled", "DDMMYY10.", 8, false), false},
		{style("numeric", "DDMMYY10.", 8, true), false},
		{datasession.Column{Type: "numeric", Label: "访视日期", Length: 8}, false},
	} {
		if ok := gridDdmmyy10Style(tc.col); ok != tc.ok {
			t.Fatalf("style %+v ok %v, want %v", tc.col, ok, tc.ok)
		}
	}
	if gridDate9Style(style("numeric", "DDMMYY10.", 8, false)) {
		t.Fatal("DDMMYY10. was treated as DATE9")
	}
	if gridYymmdd10Style(style("numeric", "DDMMYY10.", 8, false)) {
		t.Fatal("DDMMYY10. was treated as YYMMDD10")
	}
	if gridMmddyy10Style(style("numeric", "DDMMYY10.", 8, false)) {
		t.Fatal("DDMMYY10. was treated as MMDDYY10")
	}
	if gridDdmmyy10Style(style("numeric", "MMDDYY10.", 8, false)) || gridDdmmyy10Style(style("numeric", "YYMMDD10.", 8, false)) || gridDdmmyy10Style(style("numeric", "DATE9.", 8, false)) {
		t.Fatal("MMDDYY10., YYMMDD10., or DATE9. was treated as DDMMYY10")
	}
	if got, ok := gridDate9Preview("0"); !ok || got != "01JAN1960" {
		t.Fatalf("DATE9 picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDate9Preview("730"); !ok || got != "31DEC1961" {
		t.Fatalf("DATE9 day 730 changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDate9Preview("-1"); !ok || got != "31DEC1959" {
		t.Fatalf("DATE9 negative day changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridYymmdd10Preview("0"); !ok || got != "1960-01-01" {
		t.Fatalf("YYMMDD10 picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridYymmdd10Preview("730"); !ok || got != "1961-12-31" {
		t.Fatalf("YYMMDD10 day 730 changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridYymmdd10Preview("-1"); !ok || got != "1959-12-31" {
		t.Fatalf("YYMMDD10 negative day changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("0"); !ok || got != "01/01/1960" {
		t.Fatalf("MMDDYY10 picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("730"); !ok || got != "12/31/1961" {
		t.Fatalf("MMDDYY10 day 730 changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("-1"); !ok || got != "12/31/1959" {
		t.Fatalf("MMDDYY10 negative day changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("1"); !ok || got != "01/02/1960" {
		t.Fatalf("MMDDYY10 day 1 changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("59"); !ok || got != "02/29/1960" {
		t.Fatalf("MMDDYY10 leap day changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDollarPreview("1234.5", 4); !ok || got != "$1,234.5000" {
		t.Fatalf("DOLLAR picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDollarPreview("-50.25", 4); !ok || got != "($50.2500)" {
		t.Fatalf("DOLLAR negative picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDollarXPreview("1234.5", 4); !ok || got != "$1.234,5000" {
		t.Fatalf("DOLLARX picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridDollarXPreview("-50.25", 4); !ok || got != "($50,2500)" {
		t.Fatalf("DOLLARX negative picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridEuroPreview("1234.5", 4); !ok || got != "€1,234.5000" {
		t.Fatalf("EURO picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridEuroPreview("-50.25", 4); !ok || got != "(€50.2500)" {
		t.Fatalf("EURO negative picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridEuroXPreview("1234.5", 4); !ok || got != "€1.234,5000" {
		t.Fatalf("EUROX picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	if got, ok := gridEuroXPreview("-50.25", 4); !ok || got != "(€50,2500)" {
		t.Fatalf("EUROX negative picture changed while adding DDMMYY10: %q ok %v", got, ok)
	}
	for _, tc := range []struct {
		text, want string
		ok         bool
	}{
		{"0", "01/01/1960", true},
		{"1", "02/01/1960", true},
		{"-1", "31/12/1959", true},
		{"59", "29/02/1960", true},
		{"366", "01/01/1961", true},
		{"730", "31/12/1961", true},
		{"731", "01/01/1962", true},
		{"16734", "25/10/2005", true},
		{"21915", "01/01/2020", true},
		{"+21915", "01/01/2020", true},
		{" 730 ", "31/12/1961", true},
		{"000730", "31/12/1961", true},
		{"+0", "01/01/1960", true},
		{"730.5", "", false},
		{"1e3", "", false},
		{"1E3", "", false},
		{"24:00:00", "", false},
		{"00:00:00", "", false},
		{".A", "", false},
		{"NaN", "", false},
		{"Inf", "", false},
		{"NA", "", false},
		{"01JAN1960", "", false},
		{"1960-01-01", "", false},
		{"01/01/1960", "", false},
		{"31/12/1961", "", false},
		{"12/31/1961", "", false},
		{"1,960", "", false},
		{"(730)", "", false},
		{"7 30", "", false},
		{"", "", false},
		{"   ", "", false},
		{"+", "", false},
		{"-", "", false},
		{"5000000", "", false},
		{"-2000000", "", false},
	} {
		got, ok := gridDdmmyy10Preview(tc.text)
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("preview %q = %q ok %v, want %q ok %v", tc.text, got, ok, tc.want, tc.ok)
		}
	}
	epoch := time.Date(1960, time.January, 1, 0, 0, 0, 0, time.UTC)
	dayCount := func(day time.Time) string {
		t.Helper()
		lo, hi := gridDate9MinDay, gridDate9MaxDay
		for lo < hi {
			mid := lo + (hi-lo)/2
			if epoch.AddDate(0, 0, mid).Before(day) {
				lo = mid + 1
				continue
			}
			hi = mid
		}
		if !epoch.AddDate(0, 0, lo).Equal(day) {
			t.Fatalf("%s is outside the searchable day span", day.Format("2006-01-02"))
		}
		return strconv.Itoa(lo)
	}
	for _, tc := range []struct {
		day          time.Time
		want, wantUS string
		ok           bool
	}{
		{time.Date(1000, time.January, 1, 0, 0, 0, 0, time.UTC), "01/01/1000", "01/01/1000", true},
		{time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC), "31/12/9999", "12/31/9999", true},
		{time.Date(999, time.December, 31, 0, 0, 0, 0, time.UTC), "", "", false},
		{time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC), "", "", false},
	} {
		got, ok := gridDdmmyy10Preview(dayCount(tc.day))
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("boundary %s = %q ok %v, want %q ok %v", tc.day.Format("2006-01-02"), got, ok, tc.want, tc.ok)
		}
		us, usOK := gridMmddyy10Preview(dayCount(tc.day))
		if usOK != tc.ok || usOK && us != tc.wantUS {
			t.Fatalf("MMDDYY10 year bound changed for %s: %q ok %v, want %q ok %v", tc.day.Format("2006-01-02"), us, usOK, tc.wantUS, tc.ok)
		}
		date9Got, date9OK := gridDate9Preview(dayCount(tc.day))
		if date9OK != tc.ok {
			t.Fatalf("DATE9 year bound changed for %s: ok %v want %v (%q)", tc.day.Format("2006-01-02"), date9OK, tc.ok, date9Got)
		}
		yymmddGot, yymmddOK := gridYymmdd10Preview(dayCount(tc.day))
		if yymmddOK != tc.ok {
			t.Fatalf("YYMMDD10 year bound changed for %s: ok %v want %v (%q)", tc.day.Format("2006-01-02"), yymmddOK, tc.ok, yymmddGot)
		}
	}

	day0, day730, dayNeg, day2020 := "0", "730", "-1", "21915"
	fraction, scientific, clock, zero := "730.5", "1e3", "24:00:00", "00:00:00"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	code, plain, special := "1", "2", ".A"
	amountA, amountB, amountNeg := "1234.5", "1234.6", "-50.25"
	imported := "1.231"
	page := &datasession.Table{
		Name: "jb_edge", Total: 8, TotalColumns: 12,
		Columns: []datasession.Column{
			{Name: "visit", Type: "numeric", Format: "DDMMYY10.", Length: 8, Label: "访视日期"},
			{Name: "note", Type: "character", Format: "DDMMYY10.", Length: 8},
			{Name: "clock", Type: "numeric", Format: "TIME8.", Length: 8},
			{Name: "dollar", Type: "numeric", Format: "DOLLAR12.4", Length: 8},
			{Name: "dollarx", Type: "numeric", Format: "DOLLARX12.4", Length: 8},
			{Name: "euro", Type: "numeric", Format: "EURO12.4", Length: 8},
			{Name: "eurox", Type: "numeric", Format: "EUROX12.4", Length: 8},
			{Name: "dated", Type: "numeric", Format: "DATE9.", Length: 8},
			{Name: "stamp", Type: "numeric", Format: "YYMMDD10.", Length: 8},
			{Name: "us", Type: "numeric", Format: "MMDDYY10.", Length: 8, Label: "访视日期"},
			{Name: "code", Type: "haven_labelled", Storage: "double", Format: "DDMMYY10.", Length: 8, Label: "访视日期"},
			{Name: "imported", Type: "numeric", Format: "DDMMYY10."},
		},
		Rows: [][]*string{
			{&day0, &noteA, &clock, &amountA, &amountA, &amountA, &amountA, &day0, &day0, &day0, &code, &imported},
			{&day730, &noteB, &clock, &amountB, &amountB, &amountB, &amountB, &day730, &day730, &day730, &plain, &imported},
			{&dayNeg, &nan, &zero, &amountNeg, &amountNeg, &amountNeg, &amountNeg, &dayNeg, &dayNeg, &dayNeg, &code, &amountNeg},
			{&day2020, &blank, &clock, nil, nil, nil, nil, &day2020, &day2020, &day2020, nil, nil},
			{&fraction, &literal, &clock, &special, &special, &special, &special, &fraction, &fraction, &fraction, &code, &special},
			{&scientific, &noteA, &clock, &scientific, &scientific, &scientific, &scientific, &scientific, &scientific, &scientific, &code, &scientific},
			{&clock, &noteA, &clock, &clock, &clock, &clock, &clock, &clock, &clock, &clock, &code, &clock},
			{nil, &blank, &clock, nil, nil, nil, nil, nil, nil, nil, nil, nil},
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
	g.widths = []float32{0, 160, 70, 110, 140, 150, 140, 160, 150, 160, 160, 80, 110}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 2800, Height: 900}), nil)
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
		if g.page == nil || g.page.Total != 8 || g.page.SourceTotal != nil || g.page.Offset != 0 || g.page.ColumnOffset != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 31 || g.request.Filters[0].Op != "eq" || g.request.Filters[0].Value != "A" ||
			len(sent) != 0 {
			t.Fatalf("display changed the loaded page: total %d source %v query %q sort %d desc %v filters %+v sent %d",
				g.page.Total, g.page.SourceTotal, g.request.Query, g.request.SortColumn, g.request.Descending, g.request.Filters, len(sent))
		}
	}
	rawUntouched := func() {
		t.Helper()
		if day0 != "0" || day730 != "730" || dayNeg != "-1" || day2020 != "21915" || clock != "24:00:00" || zero != "00:00:00" ||
			amountA != "1234.5" || amountB != "1234.6" || amountNeg != "-50.25" {
			t.Fatal("display replaced the returned text")
		}
	}
	widths := []float32{0, 160, 70, 110, 140, 150, 140, 160, 150, 160, 160, 80, 110}

	pump()
	for _, column := range []int{2, 3, 11} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(dollar) || has(dollarx) || has(euro) || has(eurox) || has(two) || has(fromFormat) || has(percent) {
			t.Fatalf("column %d offered a DDMMYY10 or numeric preview", column)
		}
		escape()
	}
	press(headerAt(12), gfx.PointerButtonSecondary)
	if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(percent) || !has(two) {
		t.Fatal("a DDMMYY10 format without SAS length invented a date preview or lost two-decimal display")
	}
	escape()
	press(headerAt(4), gfx.PointerButtonSecondary)
	if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(dollarx) || has(euro) || has(eurox) || !has(dollar) || !has(two) {
		t.Fatal("DOLLAR column lost its dollar preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(5), gfx.PointerButtonSecondary)
	if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(dollar) || has(euro) || has(eurox) || !has(dollarx) || !has(two) {
		t.Fatal("DOLLARX column lost its dollarx preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(6), gfx.PointerButtonSecondary)
	if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(dollar) || has(dollarx) || has(eurox) || !has(euro) || !has(two) {
		t.Fatal("EURO column lost its euro preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(7), gfx.PointerButtonSecondary)
	if has(en) || has(date9) || has(yymmdd) || has(mmddyy) || has(dollar) || has(dollarx) || has(euro) || !has(eurox) || !has(two) {
		t.Fatal("EUROX column lost its eurox preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(8), gfx.PointerButtonSecondary)
	if !has(date9) || !has(restore) || has(en) || has(yymmdd) || has(mmddyy) || has(two) || has(dollar) || has(euro) || has(eurox) {
		t.Fatal("DATE9 column lost its DATE9 preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(9), gfx.PointerButtonSecondary)
	if !has(yymmdd) || !has(restore) || has(en) || has(date9) || has(mmddyy) || has(two) || has(dollar) || has(euro) || has(eurox) {
		t.Fatal("YYMMDD10 column lost its YYMMDD10 preview or gained DDMMYY10")
	}
	escape()
	press(headerAt(10), gfx.PointerButtonSecondary)
	if !has(mmddyy) || !has(restore) || has(en) || has(date9) || has(yymmdd) || has(two) || has(dollar) || has(euro) || has(eurox) {
		t.Fatal("MMDDYY10 column lost its MMDDYY10 preview or gained DDMMYY10")
	}
	escape()
	if g.Cell(0, 3) != clock || g.Cell(2, 3) != zero || g.Cell(6, 1) != clock {
		t.Fatalf("time text changed before any preview: %q %q %q", g.Cell(0, 3), g.Cell(2, 3), g.Cell(6, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(restore) || has(date9) || has(yymmdd) || has(mmddyy) || has(two) || has(fromFormat) || has(percent) || has(dollar) || has(dollarx) || has(euro) || has(eurox) {
		t.Fatal("visit menu did not offer only the DDMMYY10 preview and restore")
	}
	if checked(en) {
		t.Fatal("DDMMYY10 preview started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || g.Cell(2, 1) != "31/12/1959" || g.Cell(3, 1) != "01/01/2020" {
		t.Fatalf("date preview = %q / %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1))
	}
	if g.Cell(4, 1) != fraction || g.Cell(5, 1) != scientific || g.Cell(6, 1) != clock || g.Cell(7, 1) != g.missing {
		t.Fatalf("fraction, scientific, clock or missing changed: %q %q %q %q", g.Cell(4, 1), g.Cell(5, 1), g.Cell(6, 1), g.Cell(7, 1))
	}
	if strings.Contains(g.Cell(0, 1), "访视日期") || strings.Contains(g.Cell(0, 1), "01JAN") || strings.Contains(g.Cell(0, 1), "1960-01-01") || strings.Contains(g.Cell(1, 1), "12/31/1961") || strings.Contains(g.Cell(0, 1), "$") || strings.Contains(g.Cell(0, 1), "€") {
		t.Fatalf("DDMMYY10 preview used a label, DATE9, YYMMDD10, MMDDYY10, or currency: %q / %q", g.Cell(0, 1), g.Cell(1, 1))
	}
	if g.Cell(0, 2) != "甲" || g.Cell(4, 2) != "NA" || g.Cell(0, 3) != clock || g.Cell(2, 3) != zero ||
		g.Cell(0, 4) != amountA || g.Cell(2, 4) != amountNeg || g.Cell(0, 5) != amountA || g.Cell(0, 6) != amountA || g.Cell(0, 7) != amountA ||
		g.Cell(0, 8) != day0 || g.Cell(1, 8) != day730 || g.Cell(0, 9) != day0 || g.Cell(1, 9) != day730 ||
		g.Cell(0, 10) != day0 || g.Cell(1, 10) != day730 || g.Cell(0, 11) != code || g.Cell(0, 12) != imported {
		t.Fatalf("DDMMYY10 preview rewrote another column: note %q clock %q dollar %q date9 %q yymmdd %q mmddyy %q code %q imported %q",
			g.Cell(0, 2), g.Cell(0, 3), g.Cell(0, 4), g.Cell(0, 8), g.Cell(0, 9), g.Cell(0, 10), g.Cell(0, 11), g.Cell(0, 12))
	}
	if digits, formatted := g.digitFormat(1); formatted || digits != 0 || len(g.digitFormats) != 1 || !g.digitFormats[0].ddmmyy10 || g.digitFormats[0].mmddyy10 || g.digitFormats[0].date9 || g.digitFormats[0].yymmdd10 || g.digitFormats[0].dollar || g.digitFormats[0].dollarx || g.digitFormats[0].euro || g.digitFormats[0].eurox {
		t.Fatalf("DDMMYY10 preview was stored as a decimal, DATE9, YYMMDD10, MMDDYY10, or currency format: %d %v %+v", digits, formatted, g.digitFormats)
	}
	rawUntouched()
	sameQuery()

	press(headerAt(4), gfx.PointerButtonSecondary)
	clickText(dollar)
	if g.Cell(0, 4) != "$1,234.5000" || g.Cell(2, 4) != "($50.2500)" || g.Cell(6, 4) != clock {
		t.Fatalf("DOLLAR column did not keep its dollar picture: %q / %q clock %q", g.Cell(0, 4), g.Cell(2, 4), g.Cell(6, 4))
	}
	press(headerAt(5), gfx.PointerButtonSecondary)
	clickText(dollarx)
	if g.Cell(0, 5) != "$1.234,5000" || g.Cell(2, 5) != "($50,2500)" || strings.Contains(g.Cell(0, 5), "€") {
		t.Fatalf("DOLLARX column did not keep its dollarx picture: %q / %q", g.Cell(0, 5), g.Cell(2, 5))
	}
	press(headerAt(6), gfx.PointerButtonSecondary)
	clickText(euro)
	if g.Cell(0, 6) != "€1,234.5000" || g.Cell(2, 6) != "(€50.2500)" || g.Cell(0, 6) == "€1.234,5000" {
		t.Fatalf("EURO column did not keep its euro picture: %q / %q", g.Cell(0, 6), g.Cell(2, 6))
	}
	press(headerAt(7), gfx.PointerButtonSecondary)
	clickText(eurox)
	if g.Cell(0, 7) != "€1.234,5000" || g.Cell(2, 7) != "(€50,2500)" || g.Cell(0, 7) == "€1,234.5000" {
		t.Fatalf("EUROX column did not keep its eurox picture: %q / %q", g.Cell(0, 7), g.Cell(2, 7))
	}
	press(headerAt(8), gfx.PointerButtonSecondary)
	clickText(date9)
	if g.Cell(0, 8) != "01JAN1960" || g.Cell(1, 8) != "31DEC1961" || g.Cell(2, 8) != "31DEC1959" || g.Cell(6, 8) != clock {
		t.Fatalf("DATE9 column did not keep its DATE9 picture: %q / %q / %q clock %q", g.Cell(0, 8), g.Cell(1, 8), g.Cell(2, 8), g.Cell(6, 8))
	}
	press(headerAt(9), gfx.PointerButtonSecondary)
	clickText(yymmdd)
	if g.Cell(0, 9) != "1960-01-01" || g.Cell(1, 9) != "1961-12-31" || g.Cell(2, 9) != "1959-12-31" || g.Cell(6, 9) != clock {
		t.Fatalf("YYMMDD10 column did not keep its YYMMDD10 picture: %q / %q / %q clock %q", g.Cell(0, 9), g.Cell(1, 9), g.Cell(2, 9), g.Cell(6, 9))
	}
	press(headerAt(10), gfx.PointerButtonSecondary)
	clickText(mmddyy)
	if g.Cell(0, 10) != "01/01/1960" || g.Cell(1, 10) != "12/31/1961" || g.Cell(2, 10) != "12/31/1959" || g.Cell(6, 10) != clock {
		t.Fatalf("MMDDYY10 column did not keep its MMDDYY10 picture: %q / %q / %q clock %q", g.Cell(0, 10), g.Cell(1, 10), g.Cell(2, 10), g.Cell(6, 10))
	}
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || g.Cell(2, 1) != "31/12/1959" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("other pictures rewrote DDMMYY10 or 24:00:00: visit %q %q %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	for _, column := range []int{4, 5, 6, 7, 8, 9, 10} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		clickText(restore)
	}
	if g.Cell(0, 4) != amountA || g.Cell(0, 5) != amountA || g.Cell(0, 6) != amountA || g.Cell(0, 7) != amountA || g.Cell(0, 8) != day0 || g.Cell(0, 9) != day0 || g.Cell(0, 10) != day0 || g.Cell(1, 10) != day730 ||
		g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || len(g.digitFormats) != 1 || !g.digitFormats[0].ddmmyy10 || g.digitFormats[0].mmddyy10 || g.digitFormats[0].yymmdd10 || g.digitFormats[0].date9 {
		t.Fatalf("restoring currency, DATE9, YYMMDD10, and MMDDYY10 disturbed DDMMYY10: dollar %q dollarx %q euro %q eurox %q date9 %q yymmdd %q mmddyy %q visit %q formats %+v",
			g.Cell(0, 4), g.Cell(0, 5), g.Cell(0, 6), g.Cell(0, 7), g.Cell(0, 8), g.Cell(0, 9), g.Cell(0, 10), g.Cell(0, 1), g.digitFormats)
	}
	sameQuery()
	rawUntouched()

	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "0\n730" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "0") || !strings.Contains(exported, "730") || strings.Contains(exported, "01/01/1960") || strings.Contains(exported, "31/12/1961") || strings.Contains(exported, "12/31/1961") || strings.Contains(exported, "1960-01-01") || strings.Contains(exported, "1961-12-31") || strings.Contains(exported, "01JAN1960") || strings.Contains(exported, "$") || strings.Contains(exported, "€") {
		t.Fatalf("export = %q (%v)", exported, err)
	}
	left, issue := g.gridValueRuleFor(0, 1, false)
	right, issueB := g.gridValueRuleFor(1, 1, false)
	if issue != "" || issueB != "" || left.Op != "in" || right.Op != "in" || left.Value != "" || right.Value != "" || len(left.Values) != 1 || len(right.Values) != 1 || left.Values[0] != "0" || right.Values[0] != "730" {
		t.Fatalf("filter used the preview: %+v %+v %q %q", left, right, issue, issueB)
	}
	unsupported := i18n.Shared(i18n.English, "desktop.science.grid.context.unsupported")
	dateClock, issue := g.gridValueRuleFor(6, 1, false)
	timeClock, timeIssue := g.gridValueRuleFor(0, 3, false)
	if issue != unsupported || dateClock.Value != "" || timeIssue != unsupported || timeClock.Value != "" {
		t.Fatalf("24:00:00 became a filter: date %+v %q time %+v %q", dateClock, issue, timeClock, timeIssue)
	}
	g.startCells(0, 1, false)
	g.showDetail()
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "0" {
		t.Fatalf("detail row 0 = %#v", g.detail.lines)
	}
	g.startCells(1, 1, false)
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "730" {
		t.Fatalf("detail row 1 = %#v", g.detail.lines)
	}
	g.closeDetail()
	pump()
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	if !checked(en) {
		t.Fatal("DDMMYY10 preview did not stay selected")
	}
	clickText(restore)
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(2, 1) != "-1" || g.Cell(3, 1) != "21915" || g.Cell(6, 1) != clock || len(g.digitFormats) != 0 {
		t.Fatalf("restore = %q / %q / %q / %q clock %q formats %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1), g.Cell(6, 1), len(g.digitFormats))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || g.Cell(0, 3) != clock || g.Cell(0, 8) != day0 || g.Cell(0, 9) != day0 || g.Cell(0, 10) != day0 {
		t.Fatalf("DDMMYY10 preview did not return: %q / %q clock %q date9 %q yymmdd %q mmddyy %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(0, 8), g.Cell(0, 9), g.Cell(0, 10))
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock || g.Cell(0, 4) != amountA || g.Cell(0, 8) != day0 || g.Cell(0, 9) != day0 || g.Cell(1, 10) != day730 || g.page.Total != 8 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same DDMMYY10 column dropped the preview or invented a total")
	}
	sameQuery()
	rawUntouched()

	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || len(g.digitFormats) != 0 || g.Cell(0, 3) != "24:00:00" || g.page.Total != 8 || g.page.SourceTotal != nil || len(sent) != 0 {
		t.Fatalf("renaming visit kept the DDMMYY10 preview: cell %q / %q formats %d clock %q sent %d", g.Cell(0, 1), g.Cell(1, 1), len(g.digitFormats), g.Cell(0, 3), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(1, 1) != "31/12/1961" || len(g.digitFormats) != 1 || !g.digitFormats[0].ddmmyy10 || g.digitFormats[0].mmddyy10 || g.digitFormats[0].date9 || g.digitFormats[0].yymmdd10 || g.digitFormats[0].name != "other" || g.Cell(0, 3) != clock {
		t.Fatalf("renamed DDMMYY10 column did not preview: cell %q formats %+v clock %q", g.Cell(1, 1), g.digitFormats, g.Cell(0, 3))
	}
	asMmddyy := *g.page
	asMmddyy.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asMmddyy.Columns[0].Format = "MMDDYY10."
	g.accept(&asMmddyy, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(1, 1) == "31/12/1961" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("MMDDYY10. kept a DDMMYY10 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(mmddyy) || has(en) || has(date9) || has(yymmdd) {
		t.Fatal("MMDDYY10. column did not offer MMDDYY10, or still offered DDMMYY10")
	}
	clickText(mmddyy)
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "12/31/1961" || g.Cell(1, 1) == "31/12/1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("MMDDYY10 preview did not stay available: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	asYymmdd := *g.page
	asYymmdd.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asYymmdd.Columns[0].Format = "YYMMDD10."
	g.accept(&asYymmdd, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(0, 1) == "12/31/1961" || g.Cell(0, 1) == "1960-01-01" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("YYMMDD10. kept an MMDDYY10 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(yymmdd) || has(en) || has(mmddyy) || has(date9) {
		t.Fatal("YYMMDD10. column did not offer YYMMDD10, or still offered DDMMYY10 or MMDDYY10")
	}
	clickText(yymmdd)
	if g.Cell(0, 1) != "1960-01-01" || g.Cell(1, 1) != "1961-12-31" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("YYMMDD10 preview did not stay available: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	asDate9 := *g.page
	asDate9.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asDate9.Columns[0].Format = "DATE9."
	g.accept(&asDate9, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(0, 1) == "1960-01-01" || g.Cell(0, 1) == "01JAN1960" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("DATE9. kept a YYMMDD10 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(date9) || has(en) || has(yymmdd) || has(mmddyy) {
		t.Fatal("DATE9. column did not offer DATE9, or still offered DDMMYY10, MMDDYY10, or YYMMDD10")
	}
	clickText(date9)
	if g.Cell(0, 1) != "01JAN1960" || g.Cell(1, 1) != "31DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("DATE9 preview did not stay available: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	timed := *g.page
	timed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	timed.Columns[0].Format = "TIME8."
	g.accept(&timed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(6, 1) != "24:00:00" || g.Cell(0, 3) != "24:00:00" || g.Cell(2, 3) != "00:00:00" || len(g.digitFormats) != 0 || len(sent) != 0 {
		t.Fatalf("TIME8. kept a date preview or rewrote 24:00:00: %q / %q / %q clock %q %q formats %d sent %d",
			g.Cell(0, 1), g.Cell(1, 1), g.Cell(6, 1), g.Cell(0, 3), g.Cell(2, 3), len(g.digitFormats), len(sent))
	}
	if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" || g.page.Total != 8 || g.page.SourceTotal != nil {
		t.Fatalf("format change altered the accepted query: %+v total %d", g.request, g.page.Total)
	}
	rawUntouched()
}
