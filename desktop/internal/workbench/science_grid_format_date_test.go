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

// A native DATE9. column previews an integer SAS day count in the grid.
// Day 0 is 01JAN1960 and day 730 is 31DEC1961. Detail, copy, filter and
// export keep each returned token. TIME8. text, including 24:00:00, is not
// rewritten. Total is the loaded window length, not a source row count.
func TestScienceGridFormatDate9KeepsRawDay(t *testing.T) {
	en := i18n.Shared(i18n.English, "desktop.science.grid.context.date9Format")
	zh := i18n.Shared(i18n.Chinese, "desktop.science.grid.context.date9Format")
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "01JAN1960") || !strings.Contains(zh, "01JAN1960") {
		t.Fatalf("DATE9 format en %q zh %q", en, zh)
	}
	two := i18n.Shared(i18n.English, "desktop.science.grid.context.twoDecimals")
	fromFormat := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "2"})
	percent := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.percentFormat", map[string]string{"digits": "2"})
	restore := i18n.Shared(i18n.English, "desktop.science.grid.context.restoreDecimals")

	style := func(typ, format string, length int, nested bool) datasession.Column {
		return datasession.Column{Type: typ, Format: format, Length: length, Nested: nested}
	}
	for _, tc := range []struct {
		col datasession.Column
		ok  bool
	}{
		{style("numeric", "DATE9.", 8, false), true},
		{style("numeric", "DATE9", 8, false), true},
		{style("integer", "  date9.  ", 8, false), true},
		{style("double", "DATE9.", 8, false), true},
		{style("numeric", "DATE9.", 0, false), false},
		{style("numeric", "DATE7.", 8, false), false},
		{style("numeric", "DATE5.", 8, false), false},
		{style("numeric", "DATE11.", 8, false), false},
		{style("numeric", "DATE9.0", 8, false), false},
		{style("numeric", "DATE9.2", 8, false), false},
		{style("numeric", "YYMMDD10.", 8, false), false},
		{style("numeric", "NLDATE20.", 8, false), false},
		{style("numeric", "TIME8.", 8, false), false},
		{style("numeric", "DATETIME20.", 8, false), false},
		{style("numeric", "DOLLAR12.2", 8, false), false},
		{style("numeric", "PERCENT8.2", 8, false), false},
		{style("numeric", "MYDATE9.", 8, false), false},
		{style("numeric", "E8601DA10.", 8, false), false},
		{style("character", "DATE9.", 8, false), false},
		{style("POSIXct", "DATE9.", 8, false), false},
		{style("Date", "DATE9.", 8, false), false},
		{style("haven_labelled", "DATE9.", 8, false), false},
		{style("numeric", "DATE9.", 8, true), false},
	} {
		if ok := gridDate9Style(tc.col); ok != tc.ok {
			t.Fatalf("style %+v ok %v, want %v", tc.col, ok, tc.ok)
		}
	}
	for _, tc := range []struct {
		text, want string
		ok         bool
	}{
		{"0", "01JAN1960", true},
		{"1", "02JAN1960", true},
		{"-1", "31DEC1959", true},
		{"59", "29FEB1960", true},
		{"366", "01JAN1961", true},
		{"730", "31DEC1961", true},
		{"731", "01JAN1962", true},
		{"21915", "01JAN2020", true},
		{"+21915", "01JAN2020", true},
		{" 730 ", "31DEC1961", true},
		{"000730", "31DEC1961", true},
		{"+0", "01JAN1960", true},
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
		got, ok := gridDate9Preview(tc.text)
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("preview %q = %q ok %v, want %q ok %v", tc.text, got, ok, tc.want, tc.ok)
		}
	}
	epoch := time.Date(1960, time.January, 1, 0, 0, 0, 0, time.UTC)
	// time.Duration cannot span these years, so the day count is the AddDate
	// offset that lands on the civil date. That is the same conversion the preview uses.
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
		{time.Date(1000, time.January, 1, 0, 0, 0, 0, time.UTC), "01JAN1000", true},
		{time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC), "31DEC9999", true},
		{time.Date(999, time.December, 31, 0, 0, 0, 0, time.UTC), "", false},
		{time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC), "", false},
	} {
		got, ok := gridDate9Preview(dayCount(tc.day))
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("boundary %s = %q ok %v, want %q ok %v", tc.day.Format("2006-01-02"), got, ok, tc.want, tc.ok)
		}
	}

	day0, day730, dayNeg, day2020 := "0", "730", "-1", "21915"
	fraction, scientific, clock, zero := "730.5", "1e3", "24:00:00", "00:00:00"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	code, plain, special := "1", "2.5", ".A"
	page := &datasession.Table{
		Name: "jb_edge", Total: 8, TotalColumns: 6,
		Columns: []datasession.Column{
			{Name: "enrolled", Type: "numeric", Format: "DATE9.", Length: 8},
			{Name: "note", Type: "character", Format: "DATE9.", Length: 8},
			{Name: "clock", Type: "numeric", Format: "TIME8.", Length: 8},
			{Name: "stamp", Type: "numeric", Format: "YYMMDD10.", Length: 8},
			{Name: "code", Type: "haven_labelled", Storage: "double", Format: "DATE9.", Length: 8},
			{Name: "imported", Type: "numeric", Format: "DATE9."},
		},
		Rows: [][]*string{
			{&day0, &noteA, &clock, &day2020, &code, &plain},
			{&day730, &noteB, &clock, &day2020, &code, &plain},
			{&dayNeg, &nan, &zero, &fraction, &code, &plain},
			{&day2020, &blank, &clock, nil, nil, nil},
			{&fraction, &literal, &clock, &special, &code, &plain},
			{&scientific, &noteA, &clock, &scientific, &code, &plain},
			{&clock, &noteA, &clock, &clock, &code, &plain},
			{nil, &blank, &clock, nil, nil, &plain},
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
	g.widths = []float32{0, 140, 80, 120, 120, 80, 90}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1280, Height: 800}), nil)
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

	pump()
	for _, column := range []int{2, 3, 4, 5} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(two) || has(fromFormat) || has(percent) {
			t.Fatalf("column %d offered a DATE9 or numeric preview", column)
		}
		escape()
	}
	press(headerAt(6), gfx.PointerButtonSecondary)
	if has(en) || has(percent) || !has(two) {
		t.Fatal("a DATE9 format without SAS length invented a date preview or lost two-decimal display")
	}
	escape()
	if g.Cell(0, 3) != clock || g.Cell(2, 3) != zero || g.Cell(6, 1) != clock {
		t.Fatalf("time text changed before any preview: %q %q %q", g.Cell(0, 3), g.Cell(2, 3), g.Cell(6, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(restore) || has(two) || has(fromFormat) || has(percent) {
		t.Fatal("enrolled menu did not offer only the DATE9 preview and restore")
	}
	if checked(en) {
		t.Fatal("DATE9 preview started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "01JAN1960" || g.Cell(1, 1) != "31DEC1961" || g.Cell(2, 1) != "31DEC1959" || g.Cell(3, 1) != "01JAN2020" {
		t.Fatalf("date preview = %q / %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1))
	}
	if g.Cell(4, 1) != fraction || g.Cell(5, 1) != scientific || g.Cell(6, 1) != clock || g.Cell(7, 1) != g.missing {
		t.Fatalf("fraction, scientific, clock or missing changed: %q %q %q %q", g.Cell(4, 1), g.Cell(5, 1), g.Cell(6, 1), g.Cell(7, 1))
	}
	if g.Cell(0, 2) != "甲" || g.Cell(4, 2) != "NA" || g.Cell(0, 3) != clock || g.Cell(2, 3) != zero || g.Cell(0, 4) != day2020 || g.Cell(4, 4) != ".A" || g.Cell(0, 5) != "1" || g.Cell(0, 6) != plain {
		t.Fatalf("DATE9 preview rewrote another column: note %q %q clock %q %q stamp %q %q code %q imported %q",
			g.Cell(0, 2), g.Cell(4, 2), g.Cell(0, 3), g.Cell(2, 3), g.Cell(0, 4), g.Cell(4, 4), g.Cell(0, 5), g.Cell(0, 6))
	}
	if digits, formatted := g.digitFormat(1); formatted || digits != 0 {
		t.Fatalf("DATE9 preview was stored as a decimal format: %d %v", digits, formatted)
	}
	rawUntouched()
	sameQuery()
	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "0\n730" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "730") || strings.Contains(exported, "01JAN1960") || strings.Contains(exported, "31DEC1961") {
		t.Fatalf("export = %q (%v)", exported, err)
	}
	left, issue := g.gridValueRuleFor(1, 1, false)
	if issue != "" || left.Op != "in" || left.Value != "" || len(left.Values) != 1 || left.Values[0] != "730" {
		t.Fatalf("filter used the preview: %+v %q", left, issue)
	}
	unsupported := i18n.Shared(i18n.English, "desktop.science.grid.context.unsupported")
	dateClock, issue := g.gridValueRuleFor(6, 1, false)
	timeClock, timeIssue := g.gridValueRuleFor(0, 3, false)
	if issue != unsupported || dateClock.Value != "" || timeIssue != unsupported || timeClock.Value != "" {
		t.Fatalf("24:00:00 became a filter: date %+v %q time %+v %q", dateClock, issue, timeClock, timeIssue)
	}
	g.startCells(1, 1, false)
	g.showDetail()
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "730" {
		t.Fatalf("detail row 1 = %#v", g.detail.lines)
	}
	g.closeDetail()
	pump()
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	if !checked(en) {
		t.Fatal("DATE9 preview did not stay selected")
	}
	clickText(restore)
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(2, 1) != "-1" || g.Cell(3, 1) != "21915" || g.Cell(6, 1) != clock || len(g.digitFormats) != 0 {
		t.Fatalf("restore = %q / %q / %q / %q clock %q formats %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(3, 1), g.Cell(6, 1), len(g.digitFormats))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "01JAN1960" || g.Cell(1, 1) != "31DEC1961" || g.Cell(0, 3) != clock {
		t.Fatalf("DATE9 preview did not return: %q / %q clock %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(0, 3))
	}
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "01JAN1960" || g.Cell(1, 1) != "31DEC1961" || g.Cell(0, 3) != clock || g.Cell(6, 1) != clock || g.page.Total != 8 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same DATE9 column dropped the preview or invented a total")
	}
	sameQuery()
	rawUntouched()

	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	g.widths = []float32{0, 140, 80, 120, 120, 80, 90}
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || len(g.digitFormats) != 0 || g.Cell(0, 3) != "24:00:00" || g.page.Total != 8 || g.page.SourceTotal != nil || len(sent) != 0 {
		t.Fatalf("renaming enrolled kept the DATE9 preview: cell %q / %q formats %d clock %q sent %d", g.Cell(0, 1), g.Cell(1, 1), len(g.digitFormats), g.Cell(0, 3), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(1, 1) != "31DEC1961" || len(g.digitFormats) != 1 || !g.digitFormats[0].date9 || g.digitFormats[0].name != "other" || g.Cell(0, 3) != clock {
		t.Fatalf("renamed DATE9 column did not preview: cell %q formats %+v clock %q", g.Cell(1, 1), g.digitFormats, g.Cell(0, 3))
	}
	timed := *g.page
	timed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	timed.Columns[0].Format = "TIME8."
	g.accept(&timed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "0" || g.Cell(1, 1) != "730" || g.Cell(6, 1) != "24:00:00" || g.Cell(0, 3) != "24:00:00" || g.Cell(2, 3) != "00:00:00" || len(g.digitFormats) != 0 || len(sent) != 0 {
		t.Fatalf("TIME8. kept a DATE9 preview or rewrote 24:00:00: %q / %q / %q clock %q %q formats %d sent %d",
			g.Cell(0, 1), g.Cell(1, 1), g.Cell(6, 1), g.Cell(0, 3), g.Cell(2, 3), len(g.digitFormats), len(sent))
	}
	if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" || g.page.Total != 8 || g.page.SourceTotal != nil {
		t.Fatalf("format change altered the accepted query: %+v total %d", g.request, g.page.Total)
	}
	rawUntouched()
}
