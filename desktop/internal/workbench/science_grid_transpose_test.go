package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// A loaded rectangle swaps axes: row names become titles, an unnamed row
// uses its absolute number, and copy follows that direction with the loaded
// range. The East query, the filter, total 1000 and an empty source total
// stay, and the grid does not ask for the other rows or columns. A selection
// of every loaded row, or one past the short-view limit, is refused.
func TestScienceGridTransposeLoadedSelection(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.transpose.swap",
		"desktop.science.grid.transpose.restore",
		"desktop.science.grid.transpose.needRange",
		"desktop.science.grid.transpose.tooLarge",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	enRange := i18n.SharedFormat(i18n.English, "desktop.science.grid.transpose.range", map[string]string{
		"rows": "5–7", "columns": "31–32",
	})
	zhRange := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.transpose.range", map[string]string{
		"rows": "5–7", "columns": "31–32",
	})
	if enRange == zhRange || !strings.Contains(enRange, "Loaded selection") || !strings.Contains(enRange, "5–7") ||
		!strings.Contains(enRange, "31–32") || !strings.Contains(enRange, "not a source row count") ||
		strings.Contains(enRange, "100") || strings.Contains(enRange, "65") ||
		!strings.Contains(zhRange, "已加载选区") || !strings.Contains(zhRange, "5–7") ||
		!strings.Contains(zhRange, "31–32") || !strings.Contains(zhRange, "不是源表行数") {
		t.Fatalf("range label: %q / %q", enRange, zhRange)
	}
	needEN := i18n.Shared(i18n.English, "desktop.science.grid.transpose.needRange")
	needZH := i18n.Shared(i18n.Chinese, "desktop.science.grid.transpose.needRange")
	largeEN := i18n.Shared(i18n.English, "desktop.science.grid.transpose.tooLarge")
	largeZH := i18n.Shared(i18n.Chinese, "desktop.science.grid.transpose.tooLarge")
	if !strings.Contains(needEN, "rest of the table stays") || !strings.Contains(needZH, "保持原位") ||
		!strings.Contains(largeEN, "Nothing else is loaded") || !strings.Contains(largeZH, "不会再加载") {
		t.Fatalf("refusal copy: %q / %q / %q / %q", needEN, needZH, largeEN, largeZH)
	}

	const loaded = gridTransposeMaxSelectedRows + 1
	cities := [loaded]string{}
	scores := [loaded]string{}
	cities[0], scores[0] = "Nanjing", "1006"
	cities[1] = "NA"
	cities[2], scores[2] = "Suzhou", "1.231"
	for i := 3; i < loaded-1; i++ {
		cities[i] = "r" + strconv.Itoa(i)
		scores[i] = "s" + strconv.Itoa(i)
	}
	cities[loaded-1], scores[loaded-1] = "outside-limit", "tail"
	rows := make([][]*string, loaded)
	for i := range rows {
		rows[i] = []*string{&cities[i], nil}
		if i != 1 {
			rows[i][1] = &scores[i]
		}
	}
	page := &datasession.Table{
		Name: "jb", Total: 1000, TotalColumns: 65, Offset: 4, ColumnOffset: 30,
		Columns: []datasession.Column{
			{Name: "city", Type: "character"},
			{Name: "score", Type: "numeric"},
		},
		Rows:     rows,
		RowNames: []string{"case-02", "case-03", ""},
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	g := &scienceGrid{}
	g.accept(page, datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30,
		Filters: []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}},
	}, i18n.English)
	g.setDisplayDigits(2, 2)
	g.toggleFrozenColumn(1)
	g.keptColumns = []int{31, 32}
	a := &App{systemLanguage: i18n.English}
	a.theme, a.colors = lightLook()
	var sent []datasession.Request
	view := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		a.scienceGridPage(c, g, false, func(req datasession.Request) { sent = append(sent, req) })
	}})
	driver, err := app.NewDriver(ui.Configure(view, app.Config{Width: 1100, Height: 720}), nil)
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
	openActions := func() {
		t.Helper()
		if !g.actionsOpen {
			click("desktop.scienceGrid.actions")
		}
	}
	sameQuery := func() {
		t.Helper()
		digits, formatted := g.digitFormat(2)
		if g.page != page || g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			g.request.Offset != 4 || g.request.ColumnOffset != 30 || g.page.Total != 1000 || g.page.TotalColumns != 65 ||
			g.page.SourceTotal != nil || len(sent) != 0 || g.pinIndex(1) < 0 || !slices.Equal(g.keptColumns, []int{31, 32}) ||
			len(g.request.Filters) != 1 || g.request.Filters[0].Column != 31 || g.request.Filters[0].Op != "eq" ||
			g.request.Filters[0].Value != "A" || !formatted || digits != 2 || g.Cell(2, 2) != "1.23" ||
			g.raw(0, 1) == nil || *g.raw(0, 1) != "Nanjing" || g.raw(1, 1) == nil || *g.raw(1, 1) != "NA" ||
			g.raw(1, 2) != nil || g.raw(2, 2) == nil || *g.raw(2, 2) != "1.231" ||
			g.raw(loaded-1, 1) == nil || *g.raw(loaded-1, 1) != "outside-limit" {
			t.Fatalf("transpose rewrote the page: query %q sort %d total %d source %v sent %d digits %d cell %q",
				g.request.Query, g.request.SortColumn, g.page.Total, g.page.SourceTotal, len(sent), digits, g.Cell(2, 2))
		}
	}
	swapped := enRange + "\n\tcase-02\tcase-03\t7\ncity\tNanjing\tNA\tSuzhou\nscore\t1006\t\t1.231"
	original := "Nanjing\t1006\nNA\t\nSuzhou\t1.231"
	pump()
	paint()
	sameQuery()
	openActions()
	click("desktop.science.grid.transpose.swap")
	paint()
	sameQuery()
	if g.transpose.on || g.transpose.notice != gridTransposeNoticeNeedRange || !strings.Contains(rendered(), needEN) {
		t.Fatalf("empty selection swapped or hid the refusal: on %v notice %v\n%s", g.transpose.on, g.transpose.notice, rendered())
	}
	if got, err := g.selectionTSV(); err != nil || got != "" {
		t.Fatalf("empty selection copy = %q (%v)", got, err)
	}

	g.startCells(0, 1, false)
	g.extendCells(2, 2)
	pump()
	openActions()
	click("desktop.science.grid.transpose.swap")
	paint()
	sameQuery()
	if !g.transpose.on || g.transpose.notice != gridTransposeNoticeNone || len(g.transpose.headers) != 3 || len(g.transpose.lines) != 2 {
		t.Fatalf("selection did not swap: on %v notice %v headers %v lines %d", g.transpose.on, g.transpose.notice, g.transpose.headers, len(g.transpose.lines))
	}
	got, err := g.selectionTSV()
	if err != nil || got != swapped {
		t.Fatalf("swapped copy =\n%q\nwant\n%q\n(%v)", got, swapped, err)
	}
	text := rendered()
	unknown := i18n.SharedFormat(i18n.English, "desktop.science.grid.unknownCount", map[string]string{"count": "1000"})
	if !strings.Contains(text, enRange) || !strings.Contains(text, unknown) {
		t.Fatalf("range and source total were not both shown:\n%s", text)
	}
	for _, value := range []string{"case-02", "case-03", "7", "Nanjing", "NA", "Suzhou", "1006", "1.231", "⟨NA⟩"} {
		if !strings.Contains(text, "\n"+value+"\n") && !strings.HasPrefix(text, value+"\n") {
			t.Fatalf("swapped view missing %q\n%s", value, text)
		}
	}
	if strings.Contains(text, "outside-limit") || strings.Contains(text, "\nr3\n") || strings.Contains(got, "1.23\n") {
		t.Fatalf("swapped view pulled another row or the decimal preview:\n%s\ncopy %q", text, got)
	}
	openActions()
	click("desktop.science.grid.transpose.restore")
	paint()
	sameQuery()
	got, err = g.selectionTSV()
	if err != nil || got != original || g.transpose.on || strings.Contains(rendered(), enRange) {
		t.Fatalf("restore copy = %q on %v (%v)\n%s", got, g.transpose.on, err, rendered())
	}

	g.selectPage()
	g.toggleTranspose()
	pump()
	paint()
	sameQuery()
	if g.transpose.on || g.transpose.notice != gridTransposeNoticeNeedRange || len(sent) != 0 {
		t.Fatalf("every loaded row was treated as a rectangle: on %v notice %v sent %d", g.transpose.on, g.transpose.notice, len(sent))
	}

	g.startCells(0, 1, false)
	g.extendCells(gridTransposeMaxSelectedRows-1, 2)
	g.toggleTranspose()
	pump()
	paint()
	sameQuery()
	limitRange := i18n.SharedFormat(i18n.English, "desktop.science.grid.transpose.range", map[string]string{
		"rows": "5–504", "columns": "31–32",
	})
	got, err = g.selectionTSV()
	if err != nil || !g.transpose.on || len(g.transpose.headers) != gridTransposeMaxSelectedRows ||
		!strings.HasPrefix(got, limitRange+"\n") || strings.Contains(got, "outside-limit") ||
		strings.Contains(limitRange, "100") || strings.Contains(limitRange, "65") || !strings.Contains(rendered(), limitRange) {
		t.Fatalf("limit rectangle: on %v headers %d copy %q err %v", g.transpose.on, len(g.transpose.headers), got, err)
	}
	g.toggleTranspose()
	if g.transpose.on {
		t.Fatal("second toggle left the axes swapped")
	}

	g.startCells(0, 1, false)
	g.extendCells(loaded-1, 2)
	openActions()
	click("desktop.science.grid.transpose.swap")
	paint()
	sameQuery()
	got, err = g.selectionTSV()
	if err != nil || g.transpose.on || g.transpose.notice != gridTransposeNoticeTooLarge ||
		!strings.Contains(rendered(), largeEN) || strings.Contains(got, "Loaded selection") ||
		!strings.HasPrefix(got, "Nanjing\t1006\n") || !strings.HasSuffix(got, "outside-limit\ttail") ||
		strings.Contains(got, "case-02") {
		t.Fatalf("oversized selection swapped or requested rows: on %v notice %v copy %q (%v)\n%s",
			g.transpose.on, g.transpose.notice, got, err, rendered())
	}

	g.startCells(0, 1, false)
	g.extendCells(2, 2)
	g.toggleTranspose()
	if !g.transpose.on {
		t.Fatal("small range did not swap again")
	}
	other := *page
	other.Name = "jb-next"
	g.accept(&other, g.request, i18n.English)
	if g.transpose.on || g.page == page || g.page.Name != "jb-next" || len(sent) != 0 || g.page.SourceTotal != nil || g.page.Total != 1000 {
		t.Fatalf("a new table kept the swapped axes: on %v name %q sent %d", g.transpose.on, g.page.Name, len(sent))
	}
}
