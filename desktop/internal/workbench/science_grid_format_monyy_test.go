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

// A native MONYY7. column previews an integer SAS day count in the grid
// as MMMyyyy. Day 0 is JAN1960 and day 730 is DEC1961. Detail, copy, filter
// and export keep each returned token. DATE11 stays dd-mmm-yyyy, MMDDYY10
// stays mm/dd/yyyy, and DDMMYY10 stays dd/mm/yyyy. TIME8. text, including
// 24:00:00, is not rewritten. Total is the loaded window length, not a
// source row count.
func TestScienceGridFormatMonyy7KeepsRawDay(t *testing.T) {
	en := i18n.Shared(i18n.English, "desktop.science.grid.context.monyy7Format")
	zh := i18n.Shared(i18n.Chinese, "desktop.science.grid.context.monyy7Format")
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "MONYY7") || !strings.Contains(en, "JAN1960") || !strings.Contains(zh, "MONYY7") || !strings.Contains(zh, "JAN1960") {
		t.Fatalf("MONYY7 format en %q zh %q", en, zh)
	}
	date9 := i18n.Shared(i18n.English, "desktop.science.grid.context.date9Format")
	date11 := i18n.Shared(i18n.English, "desktop.science.grid.context.date11Format")
	yymmdd := i18n.Shared(i18n.English, "desktop.science.grid.context.yymmdd10Format")
	mmddyy := i18n.Shared(i18n.English, "desktop.science.grid.context.mmddyy10Format")
	ddmmyy := i18n.Shared(i18n.English, "desktop.science.grid.context.ddmmyy10Format")
	if date9 == en || date11 == en || yymmdd == en || mmddyy == en || ddmmyy == en {
		t.Fatal("MONYY7 menu reused the DATE9, DATE11, YYMMDD10, MMDDYY10, or DDMMYY10 label")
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
		{style("numeric", "MONYY7.", 8, false), true},
		{style("numeric", "MONYY7", 8, false), true},
		{style("integer", "  monyy7.  ", 8, false), true},
		{style("double", "MONYY7.", 8, false), true},
		{datasession.Column{Type: "numeric", Format: "MONYY7.", Length: 8, Label: "访视月份"}, true},
		{style("numeric", "MONYY7.", 0, false), false},
		{style("numeric", "MONYY", 8, false), false},
		{style("numeric", "MONYY.", 8, false), false},
		{style("numeric", "MONYY5.", 8, false), false},
		{style("numeric", "MONYY5", 8, false), false},
		{style("numeric", "MONYY6.", 8, false), false},
		{style("numeric", "MONYY7.0", 8, false), false},
		{style("numeric", "MONYY7.2", 8, false), false},
		{style("numeric", "DTMONYY7.", 8, false), false},
		{style("numeric", "YYMON7.", 8, false), false},
		{style("numeric", "NLDATE20.", 8, false), false},
		{style("numeric", "DATE9.", 8, false), false},
		{style("numeric", "DATE11.", 8, false), false},
		{style("numeric", "YYMMDD10.", 8, false), false},
		{style("numeric", "YYMMDD8.", 8, false), false},
		{style("numeric", "MMDDYY10.", 8, false), false},
		{style("numeric", "MMDDYY8.", 8, false), false},
		{style("numeric", "DDMMYY10.", 8, false), false},
		{style("numeric", "DDMMYY8.", 8, false), false},
		{style("numeric", "DDMMYYD10.", 8, false), false},
		{style("numeric", "TIME8.", 8, false), false},
		{style("numeric", "DATETIME20.", 8, false), false},
		{style("numeric", "DOLLAR12.4", 8, false), false},
		{style("character", "MONYY7.", 8, false), false},
		{style("POSIXct", "MONYY7.", 8, false), false},
		{style("Date", "MONYY7.", 8, false), false},
		{style("haven_labelled", "MONYY7.", 8, false), false},
		{style("numeric", "MONYY7.", 8, true), false},
		{datasession.Column{Type: "numeric", Label: "访视月份", Length: 8}, false},
	} {
		if ok := gridMonyy7Style(tc.col); ok != tc.ok {
			t.Fatalf("style %+v ok %v, want %v", tc.col, ok, tc.ok)
		}
	}
	if gridDate9Style(style("numeric", "MONYY7.", 8, false)) || gridDate11Style(style("numeric", "MONYY7.", 8, false)) || gridYymmdd10Style(style("numeric", "MONYY7.", 8, false)) || gridMmddyy10Style(style("numeric", "MONYY7.", 8, false)) || gridDdmmyy10Style(style("numeric", "MONYY7.", 8, false)) {
		t.Fatal("MONYY7. was treated as DATE9, DATE11, YYMMDD10, MMDDYY10, or DDMMYY10")
	}
	if gridMonyy7Style(style("numeric", "DATE11.", 8, false)) || gridMonyy7Style(style("numeric", "MMDDYY10.", 8, false)) || gridMonyy7Style(style("numeric", "DDMMYY10.", 8, false)) || gridMonyy7Style(style("numeric", "DATE9.", 8, false)) {
		t.Fatal("DATE11., MMDDYY10., DDMMYY10., or DATE9. was treated as MONYY7")
	}
	if got, ok := gridDate11Preview("0"); !ok || got != "01-JAN-1960" {
		t.Fatalf("DATE11 picture changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDate11Preview("730"); !ok || got != "31-DEC-1961" {
		t.Fatalf("DATE11 day 730 changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDate11Preview("730.5"); ok || got != "" {
		t.Fatalf("DATE11 fractional day changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("0"); !ok || got != "01/01/1960" {
		t.Fatalf("MMDDYY10 picture changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("730"); !ok || got != "12/31/1961" {
		t.Fatalf("MMDDYY10 day 730 changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridMmddyy10Preview("1"); !ok || got != "01/02/1960" {
		t.Fatalf("MMDDYY10 day 1 changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDdmmyy10Preview("0"); !ok || got != "01/01/1960" {
		t.Fatalf("DDMMYY10 picture changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDdmmyy10Preview("730"); !ok || got != "31/12/1961" {
		t.Fatalf("DDMMYY10 day 730 changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDdmmyy10Preview("1"); !ok || got != "02/01/1960" {
		t.Fatalf("DDMMYY10 day 1 changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDate9Preview("0"); !ok || got != "01JAN1960" {
		t.Fatalf("DATE9 picture changed while adding MONYY7: %q ok %v", got, ok)
	}
	if got, ok := gridDate9Preview("730"); !ok || got != "31DEC1961" {
		t.Fatalf("DATE9 day 730 changed while adding MONYY7: %q ok %v", got, ok)
	}
	for _, tc := range []struct {
		text, want string
		ok         bool
	}{
		{"0", "JAN1960", true},
		{"30", "JAN1960", true},
		{"31", "FEB1960", true},
		{"59", "FEB1960", true},
		{"60", "MAR1960", true},
		{"-1", "DEC1959", true},
		{"366", "JAN1961", true},
		{"730", "DEC1961", true},
		{"731", "JAN1962", true},
		{"21915", "JAN2020", true},
		{"+21915", "JAN2020", true},
		{" 730 ", "DEC1961", true},
		{"000730", "DEC1961", true},
		{"+0", "JAN1960", true},
		{"730.5", "", false},
		{"1e3", "", false},
		{"1E3", "", false},
		{"24:00:00", "", false},
		{"00:00:00", "", false},
		{".A", "", false},
		{"NaN", "", false},
		{"Inf", "", false},
		{"NA", "", false},
		{"JAN1960", "", false},
		{"01JAN1960", "", false},
		{"01-JAN-1960", "", false},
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
		got, ok := gridMonyy7Preview(tc.text)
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
		day  time.Time
		want string
		ok   bool
	}{
		{time.Date(1000, time.January, 1, 0, 0, 0, 0, time.UTC), "JAN1000", true},
		{time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC), "DEC9999", true},
		{time.Date(999, time.December, 31, 0, 0, 0, 0, time.UTC), "", false},
		{time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC), "", false},
	} {
		got, ok := gridMonyy7Preview(dayCount(tc.day))
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("boundary %s = %q ok %v, want %q ok %v", tc.day.Format("2006-01-02"), got, ok, tc.want, tc.ok)
		}
		if _, date11OK := gridDate11Preview(dayCount(tc.day)); date11OK != tc.ok {
			t.Fatalf("DATE11 year bound changed for %s", tc.day.Format("2006-01-02"))
		}
		if us, usOK := gridMmddyy10Preview(dayCount(tc.day)); usOK != tc.ok || (tc.ok && tc.day.Year() == 1000 && us != "01/01/1000") {
			t.Fatalf("MMDDYY10 year bound changed for %s: %q ok %v", tc.day.Format("2006-01-02"), us, usOK)
		}
		if eu, euOK := gridDdmmyy10Preview(dayCount(tc.day)); euOK != tc.ok || (tc.ok && tc.day.Year() == 1000 && eu != "01/01/1000") {
			t.Fatalf("DDMMYY10 year bound changed for %s: %q ok %v", tc.day.Format("2006-01-02"), eu, euOK)
		}
	}

	day0, day730, dayNeg, day2020 := "0", "730", "-1", "21915"
	fraction, scientific, clock, zero := "730.5", "1e3", "24:00:00", "00:00:00"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	code, plain, special := "1", "2", ".A"
	imported := "1.231"
	page := &datasession.Table{
		Name: "jb_edge", Total: 8, TotalColumns: 9,
		Columns: []datasession.Column{
			{Name: "month", Type: "numeric", Format: "MONYY7.", Length: 8, Label: "访视月份"},
			{Name: "note", Type: "character", Format: "MONYY7.", Length: 8},
			{Name: "clock", Type: "numeric", Format: "TIME8.", Length: 8},
			{Name: "us", Type: "numeric", Format: "MMDDYY10.", Length: 8, Label: "访视日期"},
			{Name: "eu", Type: "numeric", Format: "DDMMYY10.", Length: 8, Label: "访视日期"},
			{Name: "visit", Type: "numeric", Format: "DATE11.", Length: 8, Label: "访视日期"},
			{Name: "dated", Type: "numeric", Format: "DATE9.", Length: 8},
			{Name: "code", Type: "haven_labelled", Storage: "double", Format: "MONYY7.", Length: 8, Label: "访视月份"},
			{Name: "imported", Type: "numeric", Format: "MONYY7."},
		},
		Rows: [][]*string{
			{&day0, &noteA, &clock, &day0, &day0, &day0, &day0, &code, &imported},
			{&day730, &noteB, &clock, &day730, &day730, &day730, &day730, &plain, &imported},
			{&dayNeg, &nan, &zero, &dayNeg, &dayNeg, &dayNeg, &dayNeg, &code, &special},
			{&day2020, &blank, &clock, &day2020, &day2020, &day2020, &day2020, nil, nil},
			{&fraction, &literal, &clock, &fraction, &fraction, &fraction, &fraction, &code, &special},
			{&scientific, &noteA, &clock, &scientific, &scientific, &scientific, &scientific, &code, &scientific},
			{&clock, &noteA, &clock, &clock, &clock, &clock, &clock, &code, &clock},
			{nil, &blank, &clock, nil, nil, nil, nil, nil, nil},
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
	g.widths = []float32{0, 150, 70, 110, 160, 160, 180, 150, 80, 110}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 2200, Height: 900}), nil)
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
		if day0 != "0" || day730 != "730" || dayNeg != "-1" || day2020 != "21915" || clock != "24:00:00" || zero != "00:00:00" {
			t.Fatal("display replaced the returned text")
		}
	}
	widths := []float32{0, 150, 70, 110, 160, 160, 180, 150, 80, 110}

	pump()
	for _, column := range []int{2, 3, 8} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(date9) || has(date11) || has(yymmdd) || has(mmddyy) || has(ddmmyy) || has(two) || has(fromFormat) || has(percent) {
			t.Fatalf("column %d offered a MONYY7 or numeric preview", column)
		}
		escape()
	}
	press(headerAt(9), gfx.PointerButtonSecondary)
	if has(en) || has(date11) || has(mmddyy) || has(ddmmyy) || has(percent) || !has(two) {
		t.Fatal("a MONYY7 format without SAS length invented a date preview or lost two-decimal display")
	}
	escape()
	press(headerAt(4), gfx.PointerButtonSecondary)
	if !has(mmddyy) || has(en) || has(ddmmyy) || has(date11) || has(date9) {
		t.Fatal("MMDDYY10 column lost its MMDDYY10 preview or gained MONYY7")
	}
	escape()
	press(headerAt(5), gfx.PointerButtonSecondary)
	if !has(ddmmyy) || has(en) || has(mmddyy) || has(date11) || has(date9) {
		t.Fatal("DDMMYY10 column lost its DDMMYY10 preview or gained MONYY7")
	}
	escape()
	press(headerAt(6), gfx.PointerButtonSecondary)
	if !has(date11) || has(en) || has(mmddyy) || has(ddmmyy) || has(date9) {
		t.Fatal("DATE11 column lost its DATE11 preview or gained MONYY7")
	}
	escape()
	press(headerAt(7), gfx.PointerButtonSecondary)
	if !has(date9) || has(en) || has(date11) || has(mmddyy) || has(ddmmyy) {
		t.Fatal("DATE9 column lost its DATE9 preview or gained MONYY7")
	}
	escape()
	if g.Cell(0, 3) != clock || g.Cell(2, 3) != zero || g.Cell(6, 1) != clock {
		t.Fatalf("time text changed before any preview: %q %q %q", g.Cell(0, 3), g.Cell(2, 3), g.Cell(6, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(restore) || has(date9) || has(date11) || has(yymmdd) || has(mmddyy) || has(ddmmyy) || has(two) || has(fromFormat) || has(percent) {
		t.Fatal("month menu did not offer only the MONYY7 preview and restore")
	}
	if checked(en) {
		t.Fatal("MONYY7 preview started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "JAN1960" || g.Cell(1, 1) != "DEC1961" || g.Cell(2, 1) != "DEC1959" || g.Cell(3, 1) != "JAN2020" {
		t.Fatalf("month preview = %q / %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1))
	}
	if g.Cell(4, 1) != fraction || g.Cell(5, 1) != scientific || g.Cell(6, 1) != clock || g.Cell(7, 1) != g.missing {
		t.Fatalf("fraction, scientific, clock or missing changed: %q %q %q %q", g.Cell(4, 1), g.Cell(5, 1), g.Cell(6, 1), g.Cell(7, 1))
	}
	if strings.Contains(g.Cell(0, 1), "访视") || g.Cell(0, 1) == "01JAN1960" || g.Cell(0, 1) == "01-JAN-1960" || g.Cell(1, 1) == "12/31/1961" || g.Cell(1, 1) == "31/12/1961" || g.Cell(1, 1) == "31-DEC-1961" {
		t.Fatalf("MONYY7 preview used a label or another date picture: %q / %q", g.Cell(0, 1), g.Cell(1, 1))
	}
	if g.Cell(0, 4) != day0 || g.Cell(1, 4) != day730 || g.Cell(0, 5) != day0 || g.Cell(1, 5) != day730 || g.Cell(0, 6) != day0 || g.Cell(1, 6) != day730 || g.Cell(0, 3) != clock {
		t.Fatalf("MONYY7 preview rewrote MMDDYY10, DDMMYY10, DATE11, or 24:00:00: us %q / %q eu %q / %q visit %q / %q clock %q", g.Cell(0, 4), g.Cell(1, 4), g.Cell(0, 5), g.Cell(1, 5), g.Cell(0, 6), g.Cell(1, 6), g.Cell(0, 3))
	}
	if digits, formatted := g.digitFormat(1); formatted || digits != 0 || len(g.digitFormats) != 1 || !g.digitFormats[0].monyy7 || g.digitFormats[0].date11 || g.digitFormats[0].mmddyy10 || g.digitFormats[0].ddmmyy10 || g.digitFormats[0].date9 {
		t.Fatalf("MONYY7 preview was stored as another date picture: %d %v %+v", digits, formatted, g.digitFormats)
	}
	rawUntouched()
	sameQuery()

	press(headerAt(4), gfx.PointerButtonSecondary)
	clickText(mmddyy)
	press(headerAt(5), gfx.PointerButtonSecondary)
	clickText(ddmmyy)
	press(headerAt(6), gfx.PointerButtonSecondary)
	clickText(date11)
	if g.Cell(0, 4) != "01/01/1960" || g.Cell(1, 4) != "12/31/1961" || g.Cell(0, 5) != "01/01/1960" || g.Cell(1, 5) != "31/12/1961" || g.Cell(0, 6) != "01-JAN-1960" || g.Cell(1, 6) != "31-DEC-1961" {
		t.Fatalf("sibling pictures left their own order: us %q / %q eu %q / %q visit %q / %q", g.Cell(0, 4), g.Cell(1, 4), g.Cell(0, 5), g.Cell(1, 5), g.Cell(0, 6), g.Cell(1, 6))
	}
	if g.Cell(0, 1) != "JAN1960" || g.Cell(1, 1) != "DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("sibling pictures rewrote MONYY7 or 24:00:00: month %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	for _, column := range []int{4, 5, 6} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		clickText(restore)
	}
	if g.Cell(0, 4) != day0 || g.Cell(1, 4) != day730 || g.Cell(0, 5) != day0 || g.Cell(1, 5) != day730 || g.Cell(0, 6) != day0 || g.Cell(1, 6) != day730 ||
		g.Cell(0, 1) != "JAN1960" || g.Cell(1, 1) != "DEC1961" || len(g.digitFormats) != 1 || !g.digitFormats[0].monyy7 {
		t.Fatalf("restoring the other date pictures disturbed MONYY7: us %q eu %q visit %q month %q formats %+v", g.Cell(0, 4), g.Cell(0, 5), g.Cell(0, 6), g.Cell(0, 1), g.digitFormats)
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
	if err != nil || !strings.Contains(exported, "0") || !strings.Contains(exported, "730") || strings.Contains(exported, "JAN1960") || strings.Contains(exported, "DEC1961") || strings.Contains(exported, "31-DEC-1961") || strings.Contains(exported, "12/31/1961") || strings.Contains(exported, "31/12/1961") {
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
		t.Fatal("MONYY7 preview did not stay selected")
	}
	clickText(restore)
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(2, 1) != "-1" || g.Cell(3, 1) != "21915" || g.Cell(6, 1) != clock || len(g.digitFormats) != 0 {
		t.Fatalf("restore = %q / %q / %q / %q clock %q formats %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1), g.Cell(6, 1), len(g.digitFormats))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "JAN1960" || g.Cell(1, 1) != "DEC1961" || g.Cell(0, 3) != clock || g.Cell(0, 4) != day0 || g.Cell(0, 5) != day0 || g.Cell(0, 6) != day0 {
		t.Fatalf("MONYY7 preview did not return: %q / %q clock %q us %q eu %q visit %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(0, 4), g.Cell(0, 5), g.Cell(0, 6))
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "JAN1960" || g.Cell(1, 1) != "DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock || g.page.Total != 8 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same MONYY7 column dropped the preview or invented a total")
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
		t.Fatalf("renaming month kept the MONYY7 preview: cell %q / %q formats %d clock %q sent %d", g.Cell(0, 1), g.Cell(1, 1), len(g.digitFormats), g.Cell(0, 3), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(1, 1) != "DEC1961" || len(g.digitFormats) != 1 || !g.digitFormats[0].monyy7 || g.digitFormats[0].name != "other" || g.Cell(0, 3) != clock {
		t.Fatalf("renamed MONYY7 column did not preview: cell %q formats %+v clock %q", g.Cell(1, 1), g.digitFormats, g.Cell(0, 3))
	}
	asMmddyy := *g.page
	asMmddyy.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asMmddyy.Columns[0].Format = "MMDDYY10."
	g.accept(&asMmddyy, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(1, 1) == "DEC1961" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("MMDDYY10. kept a MONYY7 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(mmddyy) || has(en) || has(ddmmyy) || has(date11) {
		t.Fatal("MMDDYY10. column did not offer MMDDYY10, or still offered MONYY7")
	}
	clickText(mmddyy)
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "12/31/1961" || g.Cell(1, 1) == "DEC1961" || g.Cell(1, 1) == "31/12/1961" || g.Cell(1, 1) == "31-DEC-1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("MMDDYY10 preview did not stay in month/day order: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	asDdmmyy := *g.page
	asDdmmyy.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asDdmmyy.Columns[0].Format = "DDMMYY10."
	g.accept(&asDdmmyy, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(0, 1) == "12/31/1961" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("DDMMYY10. kept an MMDDYY10 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(ddmmyy) || has(en) || has(mmddyy) || has(date11) {
		t.Fatal("DDMMYY10. column did not offer DDMMYY10, or still offered MONYY7 or MMDDYY10")
	}
	clickText(ddmmyy)
	if g.Cell(0, 1) != "01/01/1960" || g.Cell(1, 1) != "31/12/1961" || g.Cell(1, 1) == "12/31/1961" || g.Cell(1, 1) == "DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("DDMMYY10 preview did not stay in day/month order: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
	}
	asDate11 := *g.page
	asDate11.Columns = append([]datasession.Column(nil), g.page.Columns...)
	asDate11.Columns[0].Format = "DATE11."
	g.accept(&asDate11, g.request, i18n.English)
	g.widths = widths
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(0, 1) == "31/12/1961" || g.Cell(0, 1) == "01-JAN-1960" || len(g.digitFormats) != 0 || g.Cell(0, 3) != clock || len(sent) != 0 {
		t.Fatalf("DATE11. kept a DDMMYY10 preview: %q / %q clock %q formats %d sent %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), len(g.digitFormats), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(date11) || has(en) || has(ddmmyy) || has(mmddyy) {
		t.Fatal("DATE11. column did not offer DATE11, or still offered MONYY7, DDMMYY10, or MMDDYY10")
	}
	clickText(date11)
	if g.Cell(0, 1) != "01-JAN-1960" || g.Cell(1, 1) != "31-DEC-1961" || g.Cell(1, 1) == "DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock {
		t.Fatalf("DATE11 preview did not stay dd-mmm-yyyy: %q / %q clock %q %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3), g.Cell(6, 1))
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
