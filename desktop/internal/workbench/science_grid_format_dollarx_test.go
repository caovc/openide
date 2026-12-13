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

// A native DOLLARX12.4 column previews a plain decimal with the separators
// named by DOLLARX: a leading $, periods between thousands, and a comma
// before the fraction. 1234.5 is $1.234,5000 and -50.25 is ($50,2500).
// Detail, copy, filter and export keep each returned token. Two-decimal
// display and the format's plain decimal count do not add those marks.
// A DOLLAR column is not this picture. TIME8. text, including 24:00:00,
// is not rewritten. Total is the loaded window length, not a source row count.
func TestScienceGridFormatDollarXKeepsRawAmount(t *testing.T) {
	en := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.dollarxFormat", map[string]string{"digits": "4"})
	zh := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.context.dollarxFormat", map[string]string{"digits": "4"})
	if en == "" || zh == "" || en == zh || !strings.Contains(en, "DOLLARX") || !strings.Contains(en, "4") || !strings.Contains(zh, "DOLLARX") || !strings.Contains(zh, "4") {
		t.Fatalf("dollarx format en %q zh %q", en, zh)
	}
	dollar := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.dollarFormat", map[string]string{"digits": "4"})
	if dollar == en {
		t.Fatal("DOLLARX menu reused the DOLLAR label")
	}
	two := i18n.Shared(i18n.English, "desktop.science.grid.context.twoDecimals")
	fromFormat := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.formatDecimals", map[string]string{"digits": "4"})
	percent := i18n.SharedFormat(i18n.English, "desktop.science.grid.context.percentFormat", map[string]string{"digits": "4"})
	date9 := i18n.Shared(i18n.English, "desktop.science.grid.context.date9Format")
	restore := i18n.Shared(i18n.English, "desktop.science.grid.context.restoreDecimals")

	style := func(typ, format string, length int, nested bool) datasession.Column {
		return datasession.Column{Type: typ, Format: format, Length: length, Nested: nested}
	}
	for _, tc := range []struct {
		col    datasession.Column
		digits int
		ok     bool
	}{
		{style("numeric", "DOLLARX12.4", 8, false), 4, true},
		{style("numeric", "DOLLARX12.2", 8, false), 2, true},
		{style("integer", "  dollarx8.0  ", 8, false), 0, true},
		{style("double", "DOLLARX12.2", 8, false), 2, true},
		{style("numeric", "DOLLARX12.2", 0, false), 0, false},
		{style("numeric", "DOLLARX12.", 8, false), 0, false},
		{style("numeric", "DOLLARX12", 8, false), 0, false},
		{style("numeric", "DOLLARX12.9", 8, false), 0, false},
		{style("numeric", "DOLLARX12.10", 8, false), 0, false},
		{style("numeric", "DOLLAR12.4", 8, false), 0, false},
		{style("numeric", "EURO12.2", 8, false), 0, false},
		{style("numeric", "EUROX12.2", 8, false), 0, false},
		{style("numeric", "NLDOLLAR12.2", 8, false), 0, false},
		{style("numeric", "NLMNY12.2", 8, false), 0, false},
		{style("numeric", "MYDOLLARX12.2", 8, false), 0, false},
		{style("numeric", "COMMA12.2", 8, false), 0, false},
		{style("numeric", "PERCENT8.2", 8, false), 0, false},
		{style("numeric", "DATE9.", 8, false), 0, false},
		{style("numeric", "TIME8.", 8, false), 0, false},
		{style("character", "DOLLARX12.2", 8, false), 0, false},
		{style("POSIXct", "DOLLARX12.2", 8, false), 0, false},
		{style("Date", "DOLLARX12.2", 8, false), 0, false},
		{style("haven_labelled", "DOLLARX12.2", 8, false), 0, false},
		{style("numeric", "DOLLARX12.2", 8, true), 0, false},
		{datasession.Column{Type: "numeric", Label: "金额", Length: 8}, 0, false},
	} {
		digits, ok := gridDollarXStyle(tc.col)
		if ok != tc.ok || ok && digits != tc.digits {
			t.Fatalf("style %+v digits %d ok %v, want %d ok %v", tc.col, digits, ok, tc.digits, tc.ok)
		}
	}
	if digits, ok := gridDollarStyle(style("numeric", "DOLLARX12.4", 8, false)); ok || digits != 0 {
		t.Fatal("DOLLARX was treated as DOLLAR")
	}
	if got, ok := gridDollarPreview("1234.5", 4); !ok || got != "$1,234.5000" {
		t.Fatalf("DOLLAR picture changed while adding DOLLARX: %q ok %v", got, ok)
	}
	for _, tc := range []struct {
		text, want string
		digits     int
		ok         bool
	}{
		{"1234.5", "$1.234,5000", 4, true},
		{"1234.6", "$1.234,6000", 4, true},
		{"-50.25", "($50,2500)", 4, true},
		{"1234.5", "$1.234,50", 2, true},
		{"-50.25", "($50,25)", 2, true},
		{"1234", "$1.234", 0, true},
		{"-1234", "($1.234)", 0, true},
		{"0.5", "$1", 0, true},
		{"-0.4", "$0", 0, true},
		{"1.235", "$1,24", 2, true},
		{"999.996", "$1.000,00", 2, true},
		{"-0.001", "$0,00", 2, true},
		{"1234567.891", "$1.234.567,89", 2, true},
		{"+1234.5", "$1.234,50", 2, true},
		{" 1234.5 ", "$1.234,50", 2, true},
		{"0001234.5", "$1.234,50", 2, true},
		{".5", "$0,50", 2, true},
		{"1.231e1", "", 2, false},
		{"24:00:00", "", 2, false},
		{"00:00:00", "", 2, false},
		{".A", "", 2, false},
		{"NaN", "", 2, false},
		{"Inf", "", 2, false},
		{"1,234.5", "", 2, false},
		{"$5", "", 2, false},
		{"(50)", "", 2, false},
		{"1 234", "", 2, false},
		{"", "", 2, false},
		{"   ", "", 2, false},
		{"+", "", 2, false},
		{"-", "", 2, false},
	} {
		got, ok := gridDollarXPreview(tc.text, tc.digits)
		if ok != tc.ok || ok && got != tc.want {
			t.Fatalf("preview %q digits %d = %q ok %v, want %q ok %v", tc.text, tc.digits, got, ok, tc.want, tc.ok)
		}
	}

	amountA, amountB, amountNeg, scientific, special := "1234.5", "1234.6", "-50.25", "1.231e1", ".A"
	noteA, noteB, nan, blank, literal := "甲", "乙", "NaN", "", "NA"
	clock, zero := "24:00:00", "00:00:00"
	plainA, plainB, plainNeg := "1234.5", "1234.6", "-50.25"
	code, plain, other := "1", "2", "10"
	imported := "1234.5"
	page := &datasession.Table{
		Name: "jb_edge", Total: 7, TotalColumns: 7,
		Columns: []datasession.Column{
			{Name: "amount", Type: "numeric", Format: "DOLLARX12.4", Length: 8, Label: "金额"},
			{Name: "note", Type: "character", Format: "DOLLARX12.4", Length: 8},
			{Name: "clock", Type: "numeric", Format: "TIME8.", Length: 8},
			{Name: "plain", Type: "numeric", Format: "DOLLAR12.4", Length: 8, Label: "金额"},
			{Name: "code", Type: "haven_labelled", Storage: "double", Format: "DOLLARX12.4", Length: 8, Label: "金额"},
			{Name: "imported", Type: "numeric", Format: "DOLLARX12.4"},
			{Name: "euro", Type: "numeric", Format: "EURO12.2", Length: 8},
		},
		Rows: [][]*string{
			{&amountA, &noteA, &clock, &plainA, &code, &imported, &other},
			{&amountB, &noteB, &clock, &plainB, &plain, &imported, &other},
			{&amountNeg, &nan, &zero, &plainNeg, &code, &amountNeg, &other},
			{&scientific, &blank, &clock, nil, nil, nil, nil},
			{&special, &literal, &clock, &special, &code, &special, &special},
			{&clock, &noteA, &clock, &clock, &code, &clock, &clock},
			{nil, &blank, &clock, nil, nil, nil, nil},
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
	g.widths = []float32{0, 160, 70, 110, 100, 80, 120, 110}
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1600, Height: 800}), nil)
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
		if g.page == nil || g.page.Total != 7 || g.page.SourceTotal != nil || g.page.Offset != 0 || g.page.ColumnOffset != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 31 || g.request.Filters[0].Op != "eq" || g.request.Filters[0].Value != "A" ||
			len(sent) != 0 {
			t.Fatalf("display changed the loaded page: total %d source %v query %q sort %d desc %v filters %+v sent %d",
				g.page.Total, g.page.SourceTotal, g.request.Query, g.request.SortColumn, g.request.Descending, g.request.Filters, len(sent))
		}
	}
	rawUntouched := func() {
		t.Helper()
		if amountA != "1234.5" || amountB != "1234.6" || amountNeg != "-50.25" || plainA != "1234.5" || clock != "24:00:00" || zero != "00:00:00" {
			t.Fatal("display replaced the returned text")
		}
	}

	pump()
	for _, column := range []int{2, 3, 5} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(dollar) || has(two) || has(fromFormat) || has(percent) || has(date9) {
			t.Fatalf("column %d offered a dollarx or numeric preview", column)
		}
		escape()
	}
	for _, column := range []int{6, 7} {
		press(headerAt(column), gfx.PointerButtonSecondary)
		if has(en) || has(dollar) || !has(two) {
			t.Fatalf("column %d offered a currency preview or lost two-decimal display", column)
		}
		escape()
	}
	press(headerAt(4), gfx.PointerButtonSecondary)
	if has(en) || !has(dollar) || !has(two) {
		t.Fatal("DOLLAR column lost its dollar preview or gained DOLLARX")
	}
	escape()
	if g.Cell(0, 3) != clock || g.Cell(2, 3) != zero || g.Cell(5, 1) != clock {
		t.Fatalf("time text changed before any preview: %q %q %q", g.Cell(0, 3), g.Cell(2, 3), g.Cell(5, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if !has(en) || !has(two) || !has(fromFormat) || !has(restore) || has(dollar) || has(percent) || has(date9) {
		t.Fatal("amount menu did not offer only the DOLLARX preview, two decimals, format decimals and restore")
	}
	if checked(en) || checked(two) || checked(fromFormat) {
		t.Fatal("DOLLARX preview started selected")
	}
	clickText(en)
	if g.Cell(0, 1) != "$1.234,5000" || g.Cell(1, 1) != "$1.234,6000" || g.Cell(2, 1) != "($50,2500)" {
		t.Fatalf("dollarx preview = %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	if g.Cell(3, 1) != scientific || g.Cell(4, 1) != ".A" || g.Cell(5, 1) != clock || g.Cell(6, 1) != g.missing {
		t.Fatalf("scientific, .A, clock or missing changed: %q %q %q %q", g.Cell(3, 1), g.Cell(4, 1), g.Cell(5, 1), g.Cell(6, 1))
	}
	if g.Cell(0, 2) != "甲" || g.Cell(4, 2) != "NA" || g.Cell(0, 3) != clock || g.Cell(2, 3) != zero ||
		g.Cell(0, 4) != plainA || g.Cell(2, 4) != plainNeg || g.Cell(0, 5) != "1" || g.Cell(0, 6) != imported || g.Cell(0, 7) != other ||
		strings.Contains(g.Cell(0, 1), "金额") || strings.Contains(g.Cell(0, 4), "$") || strings.Contains(g.Cell(0, 4), ",") {
		t.Fatalf("dollarx preview rewrote another column: note %q %q clock %q %q plain %q %q code %q imported %q euro %q",
			g.Cell(0, 2), g.Cell(4, 2), g.Cell(0, 3), g.Cell(2, 3), g.Cell(0, 4), g.Cell(2, 4), g.Cell(0, 5), g.Cell(0, 6), g.Cell(0, 7))
	}
	if digits, formatted := g.digitFormat(1); formatted || digits != 0 || len(g.digitFormats) != 1 || g.digitFormats[0].dollar || !g.digitFormats[0].dollarx || g.digitFormats[0].digits != 4 {
		t.Fatalf("dollarx preview was stored as a decimal or DOLLAR format: %d %v %+v", digits, formatted, g.digitFormats)
	}
	rawUntouched()
	sameQuery()
	g.startCells(0, 1, false)
	g.extendCells(1, 1)
	tsv, err := g.selectionTSV()
	if err != nil || tsv != "1234.5\n1234.6" {
		t.Fatalf("clipboard = %q (%v)", tsv, err)
	}
	exported, err := g.selectedFields().encode(context.Background(), ',', false, true)
	if err != nil || !strings.Contains(exported, "1234.5") || !strings.Contains(exported, "1234.6") || strings.Contains(exported, "$") || strings.Contains(exported, "1.234") || strings.Contains(exported, "1,234") {
		t.Fatalf("export = %q (%v)", exported, err)
	}
	left, issue := g.gridValueRuleFor(0, 1, false)
	right, issueB := g.gridValueRuleFor(1, 1, false)
	if issue != "" || issueB != "" || left.Op != "eq" || right.Op != "eq" || left.Value != "1234.5" || right.Value != "1234.6" {
		t.Fatalf("filter used the preview: %+v %+v %q %q", left, right, issue, issueB)
	}
	unsupported := i18n.Shared(i18n.English, "desktop.science.grid.context.unsupported")
	amountClock, issue := g.gridValueRuleFor(5, 1, false)
	timeClock, timeIssue := g.gridValueRuleFor(0, 3, false)
	if issue != unsupported || amountClock.Value != "" || timeIssue != unsupported || timeClock.Value != "" {
		t.Fatalf("24:00:00 became a filter: amount %+v %q time %+v %q", amountClock, issue, timeClock, timeIssue)
	}
	g.startCells(0, 1, false)
	g.showDetail()
	paint()
	if len(g.detail.lines) != 1 || g.detail.lines[0] != "1234.5" {
		t.Fatalf("detail row 0 = %#v", g.detail.lines)
	}
	g.closeDetail()
	pump()
	sameQuery()

	press(headerAt(1), gfx.PointerButtonSecondary)
	if !checked(en) || checked(two) || checked(fromFormat) {
		t.Fatal("DOLLARX preview did not stay distinct from decimal display")
	}
	clickText(two)
	if g.Cell(0, 1) != "1234.50" || g.Cell(1, 1) != "1234.60" || g.Cell(2, 1) != "-50.25" || strings.Contains(g.Cell(0, 1), "$") || strings.Contains(g.Cell(0, 1), ",") {
		t.Fatalf("two decimals added a DOLLARX picture: %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(fromFormat)
	if g.Cell(0, 1) != "1234.5000" || g.Cell(1, 1) != "1234.6000" || g.Cell(2, 1) != "-50.2500" || strings.Contains(g.Cell(0, 1), "$") || strings.Contains(g.Cell(0, 1), ",") {
		t.Fatalf("format decimals added a DOLLARX picture: %q / %q / %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	if checked(en) || !checked(fromFormat) {
		t.Fatal("format decimals did not stay distinct from the DOLLARX preview")
	}
	clickText(en)
	if g.Cell(0, 1) != "$1.234,5000" || g.Cell(1, 1) != "$1.234,6000" || g.Cell(2, 1) != "($50,2500)" || g.Cell(5, 1) != clock || g.Cell(0, 3) != clock || g.Cell(0, 4) != plainA {
		t.Fatalf("dollarx preview did not return: %q / %q / %q clock %q %q plain %q", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(5, 1), g.Cell(0, 3), g.Cell(0, 4))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(restore)
	if g.Cell(0, 1) != "1234.5" || g.Cell(1, 1) != "1234.6" || g.Cell(2, 1) != "-50.25" || g.Cell(5, 1) != clock || len(g.digitFormats) != 0 {
		t.Fatalf("restore = %q / %q / %q clock %q formats %d", g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(5, 1), len(g.digitFormats))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	refreshed := *g.page
	g.accept(&refreshed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "$1.234,5000" || g.Cell(2, 1) != "($50,2500)" || g.Cell(0, 3) != clock || g.Cell(5, 1) != clock || g.Cell(0, 4) != plainA || g.page.Total != 7 || g.page.SourceTotal != nil {
		t.Fatal("a later page of the same DOLLARX column dropped the preview or invented a total")
	}
	sameQuery()
	rawUntouched()

	renamed := *g.page
	renamed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	renamed.Columns[0].Name = "other"
	g.accept(&renamed, g.request, i18n.English)
	g.widths = []float32{0, 160, 70, 110, 100, 80, 120, 110}
	paint()
	if g.Cell(0, 1) != "1234.5" || g.Cell(2, 1) != "-50.25" || len(g.digitFormats) != 0 || g.Cell(0, 3) != "24:00:00" || g.page.Total != 7 || g.page.SourceTotal != nil || len(sent) != 0 {
		t.Fatalf("renaming amount kept the DOLLARX preview: cell %q / %q formats %d clock %q sent %d", g.Cell(0, 1), g.Cell(2, 1), len(g.digitFormats), g.Cell(0, 3), len(sent))
	}
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "$1.234,5000" || len(g.digitFormats) != 1 || !g.digitFormats[0].dollarx || g.digitFormats[0].dollar || g.digitFormats[0].name != "other" || g.Cell(0, 3) != clock {
		t.Fatalf("renamed DOLLARX column did not preview: cell %q formats %+v clock %q", g.Cell(0, 1), g.digitFormats, g.Cell(0, 3))
	}
	swapped := *g.page
	swapped.Columns = append([]datasession.Column(nil), g.page.Columns...)
	swapped.Columns[0].Format = "DOLLAR12.4"
	g.accept(&swapped, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1234.5" || g.Cell(2, 1) != "-50.25" || strings.Contains(g.Cell(0, 1), "$") || len(g.digitFormats) != 0 || g.Cell(0, 3) != "24:00:00" || g.Cell(5, 1) != "24:00:00" || len(sent) != 0 {
		t.Fatalf("DOLLAR kept a DOLLARX preview or rewrote 24:00:00: %q / %q clock %q %q formats %d sent %d",
			g.Cell(0, 1), g.Cell(2, 1), g.Cell(0, 3), g.Cell(5, 1), len(g.digitFormats), len(sent))
	}
	restored := *g.page
	restored.Columns = append([]datasession.Column(nil), g.page.Columns...)
	restored.Columns[0].Format = "DOLLARX12.4"
	g.accept(&restored, g.request, i18n.English)
	g.widths = []float32{0, 160, 70, 110, 100, 80, 120, 110}
	paint()
	press(headerAt(1), gfx.PointerButtonSecondary)
	clickText(en)
	if g.Cell(0, 1) != "$1.234,5000" || g.Cell(5, 1) != clock || g.Cell(0, 4) != plainA {
		t.Fatalf("DOLLARX preview did not return after DOLLAR: %q clock %q plain %q", g.Cell(0, 1), g.Cell(5, 1), g.Cell(0, 4))
	}
	timed := *g.page
	timed.Columns = append([]datasession.Column(nil), g.page.Columns...)
	timed.Columns[0].Format = "TIME8."
	g.accept(&timed, g.request, i18n.English)
	paint()
	if g.Cell(0, 1) != "1234.5" || g.Cell(1, 1) != "1234.6" || g.Cell(2, 1) != "-50.25" || g.Cell(5, 1) != "24:00:00" || g.Cell(0, 3) != "24:00:00" || g.Cell(2, 3) != "00:00:00" || len(g.digitFormats) != 0 || len(sent) != 0 {
		t.Fatalf("TIME8. kept a DOLLARX preview or rewrote 24:00:00: %q / %q / %q clock %q %q %q formats %d sent %d",
			g.Cell(0, 1), g.Cell(1, 1), g.Cell(2, 1), g.Cell(5, 1), g.Cell(0, 3), g.Cell(2, 3), len(g.digitFormats), len(sent))
	}
	if g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending || len(g.request.Filters) != 1 || g.request.Filters[0].Value != "A" || g.page.Total != 7 || g.page.SourceTotal != nil {
		t.Fatalf("format change altered the accepted query: %+v total %d", g.request, g.page.Total)
	}
	rawUntouched()
}
