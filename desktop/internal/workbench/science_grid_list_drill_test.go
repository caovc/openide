package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The list frame title uses the session's multiplication sign.
const loadedListFrame = "data.frame [1 \u00d7 3]"

func loadedListCell(id string) string {
	return "list [2] id = " + id + ", measurements = " + loadedListFrame
}

func loadedListDetail(id, group string) string {
	return strings.Join([]string{
		"list [2]",
		"  id = integer [1] " + id,
		"  measurements = " + loadedListFrame,
		"    [1] " + loadedListFrame,
		"      group = factor [1] \"" + group + "\"",
		"      score = numeric [1] " + id,
		"      note = character [1] \"上海\"",
	}, "\n")
}

// Row 6 of the loaded page is absolute row 6 because the page offset is 4
// and the structural preview is stored at page-local row 2. Drilling reads
// that preview, keeps the id cell 6, and does not run an expression or ask
// for another window. The East query, the filter, the sort, total 100 and
// an empty source total stay.
func TestScienceGridLoadedListDrill(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.listDrill.open",
		"desktop.science.grid.listDrill.field",
		"desktop.science.grid.listDrill.value",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	idHeading := i18n.SharedFormat(i18n.English, "desktop.science.grid.listDrill.row", map[string]string{
		"row": "6", "id": "6",
	})
	zhHeading := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.listDrill.row", map[string]string{
		"row": "6", "id": "6",
	})
	fieldsHeading := i18n.SharedFormat(i18n.English, "desktop.science.grid.listDrill.fields", map[string]string{
		"row": "6",
	})
	zhFields := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.listDrill.fields", map[string]string{
		"row": "6",
	})
	if idHeading == zhHeading || fieldsHeading == zhFields || idHeading == fieldsHeading ||
		!strings.Contains(idHeading, "Row 6") || !strings.Contains(idHeading, "id 6") ||
		!strings.Contains(idHeading, "not a source row count") || !strings.Contains(zhHeading, "第 6 行") ||
		!strings.Contains(zhHeading, "id 6") || !strings.Contains(zhHeading, "不是源表行数") ||
		!strings.Contains(fieldsHeading, "Row 6") || strings.Contains(fieldsHeading, "id 6") ||
		!strings.Contains(zhFields, "第 6 行") || strings.Contains(zhFields, "id 6") {
		t.Fatalf("headings id %q zh %q fields %q zh %q", idHeading, zhHeading, fieldsHeading, zhFields)
	}
	detail6 := loadedListDetail("6", "B")
	oneLine6 := loadedListCell("6")
	fields, ok := parseLoadedListFields(detail6)
	if !ok || len(fields) != 2 || fields[0].name != "id" || fields[0].value != "integer [1] 6" ||
		fields[1].name != "measurements" || fields[1].value != loadedListFrame || strings.Contains(fields[0].value, "上海") {
		t.Fatalf("detail fields %+v ok %v", fields, ok)
	}
	fields, ok = parseLoadedListFields(oneLine6)
	if !ok || len(fields) != 2 || fields[0].name != "id" || fields[0].value != "6" || fields[1].value != loadedListFrame {
		t.Fatalf("cell fields %+v ok %v", fields, ok)
	}
	fields, ok = parseLoadedListFields("list [2] counts = integer [4] 1, 2, 3, …, id = 6")
	if !ok || len(fields) != 2 || fields[0].value != "integer [4] 1, 2, 3, …" || fields[1].name != "id" || fields[1].value != "6" {
		t.Fatalf("vector fields %+v ok %v", fields, ok)
	}
	fields, ok = parseLoadedListFields("list [2] note = \"a, b\", id = 6")
	if !ok || len(fields) != 2 || fields[0].value != "\"a, b\"" || fields[1].value != "6" {
		t.Fatalf("quoted fields %+v ok %v", fields, ok)
	}
	fields, ok = parseLoadedListFields("list [1] [[1]] = 6")
	if !ok || len(fields) != 1 || fields[0].name != "[[1]]" || fields[0].value != "6" {
		t.Fatalf("positional fields %+v ok %v", fields, ok)
	}
	for _, refused := range []string{
		"", "jb_nested$details[[6]]$id", "2-4 | 1,3", "data.frame [1 \u00d7 3]", "list [2] …", "matrix [1 \u00d7 2] 1, 4",
	} {
		if _, ok := parseLoadedListFields(refused); ok {
			t.Fatalf("accepted %q", refused)
		}
	}

	const loaded = 30
	ids := make([]string, loaded)
	scores := make([]string, loaded)
	lists := make([]string, loaded)
	matrix := "matrix [1 \u00d7 2] 1, 4"
	rows := make([][]*string, loaded)
	for i := range rows {
		abs := strconv.Itoa(i + 5)
		ids[i] = abs
		scores[i] = "s" + abs
		lists[i] = loadedListCell(abs)
		rows[i] = []*string{&ids[i], &scores[i], &lists[i], &matrix}
	}
	detail5 := loadedListDetail("5", "A")
	page := &datasession.Table{
		Name: "jb_nested", Total: 100, TotalColumns: 65, Offset: 4,
		Columns: []datasession.Column{
			{Name: "id", Type: "integer"},
			{Name: "score", Type: "numeric"},
			{Name: "details", Type: "list", Nested: true},
			{Name: "grid", Type: "matrix", Nested: true},
		},
		Rows: rows,
		CellDetails: []datasession.CellDetail{
			{Row: 1, Column: 3, Text: detail5},
			{Row: 2, Column: 3, Text: detail6},
		},
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	request := datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30, Offset: 4,
		Filters: []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}},
	}
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1200, Height: 720}), nil)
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
	rendered := func() string {
		t.Helper()
		var buf strings.Builder
		for _, line := range driver.Snapshot().Texts {
			buf.WriteString(line.Value)
			buf.WriteByte('\n')
		}
		return buf.String()
	}
	exact := func(want string) bool {
		t.Helper()
		for _, line := range driver.Snapshot().Texts {
			if line.Value == want {
				return true
			}
		}
		return false
	}
	click := func(key string) {
		t.Helper()
		text := i18n.Shared(i18n.English, key)
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			hit := hits[i]
			if hit.IsLabel || hit.Disabled || hit.Label != text {
				continue
			}
			if err := driver.Click(center(hit.Bounds).X, center(hit.Bounds).Y); err != nil {
				t.Fatal(err)
			}
			pump()
			return
		}
		t.Fatalf("missing action %s", key)
	}
	disabled := func(key string) bool {
		t.Helper()
		text := i18n.Shared(i18n.English, key)
		found := false
		off := true
		for _, hit := range driver.Snapshot().Hits {
			if hit.IsLabel || hit.Label != text {
				continue
			}
			found = true
			if !hit.Disabled {
				off = false
			}
		}
		if !found {
			t.Fatalf("missing action %s", key)
		}
		return off
	}
	sameQuery := func() {
		t.Helper()
		filter := g.request.Filters
		list := g.raw(1, 3)
		id := g.raw(1, 1)
		if g.page != page || g.request.Query != "East" || g.filter.Text() != "East" ||
			g.request.SortColumn != 2 || !g.request.Descending || g.request.Offset != 4 ||
			g.request.ColumnOffset != 0 || g.page.Offset != 4 || g.page.Total != 100 ||
			g.page.TotalColumns != 65 || g.page.SourceTotal != nil || len(sent) != 0 ||
			g.Len() != loaded || len(filter) != 1 || filter[0].Column != 31 || filter[0].Op != "eq" ||
			filter[0].Value != "A" || id == nil || *id != "6" || list == nil || *list != oneLine6 ||
			g.raw(1, 2) == nil || *g.raw(1, 2) != "s6" || len(g.page.CellDetails) != 2 ||
			!strings.Contains(g.page.CellDetails[1].Text, "上海") || g.page.CellDetails[1].Row != 2 ||
			g.page.CellDetails[1].Column != 3 {
			t.Fatalf("drill rewrote the page: query %q filter %q sort %d desc %v offset %d col %d total %d source %v sent %d rows %d",
				g.request.Query, g.filter.Text(), g.request.SortColumn, g.request.Descending, g.request.Offset, g.request.ColumnOffset,
				g.page.Total, g.page.SourceTotal, len(sent), g.Len())
		}
	}
	pump()
	paint()
	sameQuery()
	g.state.Scroll.ScrollTo(36)
	pump()
	paint()
	sameQuery()
	if g.state.Scroll.Offset != 36 || g.listDrill.on {
		t.Fatalf("scroll %v drill %v", g.state.Scroll.Offset, g.listDrill.on)
	}
	g.startCells(1, 2, false)
	pump()
	paint()
	sameQuery()
	if !disabled("desktop.science.grid.listDrill.open") || g.listDrill.on || len(sent) != 0 {
		t.Fatal("a score cell drilled")
	}
	g.startCells(1, 4, false)
	pump()
	paint()
	sameQuery()
	if !disabled("desktop.science.grid.listDrill.open") || len(sent) != 0 {
		t.Fatal("a matrix cell drilled")
	}

	g.startCells(1, 3, false)
	pump()
	paint()
	sameQuery()
	if disabled("desktop.science.grid.listDrill.open") {
		t.Fatal("the loaded list on row 6 stayed closed")
	}
	click("desktop.science.grid.listDrill.open")
	paint()
	sameQuery()
	if !g.listDrill.on || g.listDrill.row != 6 || g.listDrill.column != 3 || !g.listDrill.idShown || g.listDrill.id != "6" ||
		len(g.listDrill.fields) != 2 || g.listDrill.fields[0].name != "id" || g.listDrill.fields[0].value != "integer [1] 6" ||
		g.listDrill.fields[1].name != "measurements" || g.listDrill.fields[1].value != loadedListFrame ||
		g.slice.on || g.transpose.on || g.state.Scroll.Offset != 36 {
		t.Fatalf("drill = on %v row %d col %d id %q shown %v fields %+v scroll %v",
			g.listDrill.on, g.listDrill.row, g.listDrill.column, g.listDrill.id, g.listDrill.idShown, g.listDrill.fields, g.state.Scroll.Offset)
	}
	text := rendered()
	if !strings.Contains(text, idHeading) || !exact("integer [1] 6") || !exact("id") || !exact(loadedListFrame) ||
		exact("integer [1] 5") || strings.Contains(text, "上海") || strings.Contains(text, "factor") || exact("s6") {
		t.Fatalf("row 6 drill texts:\n%s", text)
	}

	g.state.Scroll.ScrollTo(4)
	click("desktop.science.grid.slice.back")
	paint()
	sameQuery()
	if g.listDrill.on || g.state.Scroll.Offset != 36 || strings.Contains(rendered(), idHeading) || len(sent) != 0 {
		t.Fatalf("back left the drill: on %v scroll %v\n%s", g.listDrill.on, g.state.Scroll.Offset, rendered())
	}

	g.startCells(0, 3, false)
	pump()
	paint()
	click("desktop.science.grid.listDrill.open")
	paint()
	sameQuery()
	if g.listDrill.row != 5 || g.listDrill.id != "5" || g.listDrill.fields[0].value != "integer [1] 5" ||
		exact("integer [1] 6") || strings.Contains(rendered(), idHeading) {
		t.Fatalf("row 5 drill row %d id %q value %q\n%s", g.listDrill.row, g.listDrill.id, g.listDrill.fields[0].value, rendered())
	}
	click("desktop.science.grid.slice.back")
	paint()
	sameQuery()

	g.startCells(2, 3, false)
	pump()
	paint()
	click("desktop.science.grid.listDrill.open")
	paint()
	sameQuery()
	row7 := i18n.SharedFormat(i18n.English, "desktop.science.grid.listDrill.row", map[string]string{"row": "7", "id": "7"})
	if g.listDrill.row != 7 || g.listDrill.id != "7" || len(g.listDrill.fields) != 2 || g.listDrill.fields[0].value != "7" ||
		g.listDrill.fields[1].value != loadedListFrame || !strings.Contains(rendered(), row7) || exact("integer [1] 7") {
		t.Fatalf("row 7 used a structural preview that was not loaded: %+v\n%s", g.listDrill.fields, rendered())
	}
	click("desktop.science.grid.slice.back")
	paint()
	sameQuery()

	page.Columns[0].Nested = true
	g.startCells(1, 3, false)
	pump()
	paint()
	click("desktop.science.grid.listDrill.open")
	paint()
	if g.listDrill.idShown || g.listDrill.row != 6 || g.listDrill.fields[0].value != "integer [1] 6" ||
		!strings.Contains(rendered(), fieldsHeading) || strings.Contains(rendered(), "still shows id") ||
		g.raw(1, 1) == nil || *g.raw(1, 1) != "6" || len(sent) != 0 {
		t.Fatalf("missing id column was invented: shown %v heading %q\n%s", g.listDrill.idShown, g.listDrillLabel(), rendered())
	}
	click("desktop.science.grid.slice.back")
	paint()
	page.Columns[0].Nested = false
	sameQuery()

	g.cells.anchorColumn = 3
	g.cells.row = 99
	g.active = 3
	if g.openLoadedList() || g.listDrill.on || len(sent) != 0 {
		t.Fatal("a row that is not loaded was drilled")
	}
	g.slice.on = true
	if g.loadedListReady() {
		t.Fatal("a slice preview still offered a list drill")
	}
	g.slice.on = false
	g.transpose.on = true
	if g.loadedListReady() {
		t.Fatal("a swapped rectangle still offered a list drill")
	}
	g.transpose.on = false

	g.startCells(1, 3, false)
	pump()
	paint()
	click("desktop.science.grid.listDrill.open")
	paint()
	sameQuery()
	if !g.listDrill.on || g.listDrill.fields[0].value != "integer [1] 6" || len(sent) != 0 {
		t.Fatal("row 6 did not drill again")
	}
	next := *page
	next.Name = "jb-next"
	g.accept(&next, g.request, i18n.English)
	pump()
	paint()
	if g.listDrill.on || g.page == page || g.page.Name != "jb-next" || g.page.Total != 100 ||
		g.page.SourceTotal != nil || g.request.Query != "East" || len(sent) != 0 {
		t.Fatalf("a new table kept the drill: on %v name %q sent %d", g.listDrill.on, g.page.Name, len(sent))
	}
}
