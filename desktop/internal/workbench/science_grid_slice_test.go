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

// Rows 2–4 and columns 1 and 3 are already on the page, so the bar can
// preview those six cells and the breadcrumb can put the scroll back.
// The draft is not run while it changes, an expression is refused, and a
// column or row that is not on the page is not read. The East query, the
// filter, the sort, total 100 and an empty source total stay.
func TestScienceGridLoadedSlicePreview(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.slice.open",
		"desktop.science.grid.slice.input",
		"desktop.science.grid.slice.hint",
		"desktop.science.grid.slice.preview",
		"desktop.science.grid.slice.back",
		"desktop.science.grid.slice.notLoaded",
		"desktop.science.grid.slice.notRun",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	enRange := i18n.SharedFormat(i18n.English, "desktop.science.grid.slice.range", map[string]string{
		"rows": "2–4", "columns": "1, 3",
	})
	zhRange := i18n.SharedFormat(i18n.Chinese, "desktop.science.grid.slice.range", map[string]string{
		"rows": "2–4", "columns": "1, 3",
	})
	if enRange == zhRange || !strings.Contains(enRange, "Loaded rows") || !strings.Contains(enRange, "2–4") ||
		!strings.Contains(enRange, "1, 3") || !strings.Contains(enRange, "not a source row count") ||
		!strings.Contains(zhRange, "2–4") || !strings.Contains(zhRange, "1, 3") || !strings.Contains(zhRange, "不是源表行数") {
		t.Fatalf("range label en %q zh %q", enRange, zhRange)
	}
	notRun := i18n.Shared(i18n.English, "desktop.science.grid.slice.notRun")
	notLoaded := i18n.Shared(i18n.English, "desktop.science.grid.slice.notLoaded")
	hint := i18n.Shared(i18n.English, "desktop.science.grid.slice.hint")
	if !strings.Contains(hint, "does not run") || !strings.Contains(hint, "2-4 | 1,3") || !strings.Contains(hint, "5-7,1,3") {
		t.Fatalf("hint does not keep the draft local: %q", hint)
	}

	const loaded = 30
	id := make([]string, loaded)
	note := make([]string, loaded)
	score := make([]string, loaded)
	names := make([]string, loaded)
	id[0], id[1], id[2], id[3] = "2", "NA", "4", "only-row-5"
	note[0], note[1], note[2], note[3] = "skip2", "skip3", "skip4", "skip5"
	score[0], score[2], score[3] = "20", "1.231", "only-score-5"
	names[0], names[1], names[3] = "case-02", "case-03", "case-05"
	for i := 4; i < loaded; i++ {
		id[i] = "pad-id-" + strconv.Itoa(i)
		note[i] = "pad-note-" + strconv.Itoa(i)
		score[i] = "pad-score-" + strconv.Itoa(i)
	}
	rows := make([][]*string, loaded)
	for i := range id {
		row := []*string{&id[i], &note[i], nil}
		if i != 1 {
			row[2] = &score[i]
		}
		rows[i] = row
	}
	page := &datasession.Table{
		Name: "jb", Total: 100, TotalColumns: 65, Offset: 1,
		Columns: []datasession.Column{
			{Name: "id", Type: "character"},
			{Name: "note", Type: "character"},
			{Name: "score", Type: "numeric"},
		},
		Rows:     rows,
		RowNames: names,
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	request := datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30, Offset: 1,
		Filters: []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}},
	}
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	g.setDisplayDigits(3, 2)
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
	sameQuery := func() {
		t.Helper()
		digits, formatted := g.digitFormat(3)
		filter := g.request.Filters
		if g.page != page || g.request.Query != "East" || g.filter.Text() != "East" ||
			g.request.SortColumn != 2 || !g.request.Descending || g.request.Offset != 1 ||
			g.request.ColumnOffset != 0 || g.page.Offset != 1 || g.page.Total != 100 ||
			g.page.TotalColumns != 65 || g.page.SourceTotal != nil || len(sent) != 0 ||
			g.Len() != loaded || len(filter) != 1 || filter[0].Column != 31 || filter[0].Op != "eq" ||
			filter[0].Value != "A" || !formatted || digits != 2 || g.Cell(2, 3) != "1.23" ||
			g.raw(2, 3) == nil || *g.raw(2, 3) != "1.231" || g.raw(1, 3) != nil ||
			g.raw(0, 3) == nil || *g.raw(0, 3) != "20" || g.raw(0, 2) == nil || *g.raw(0, 2) != "skip2" {
			t.Fatalf("slice rewrote the page: query %q filter %q sort %d desc %v offset %d col %d total %d source %v sent %d rows %d digits %v cell %q",
				g.request.Query, g.filter.Text(), g.request.SortColumn, g.request.Descending, g.request.Offset, g.request.ColumnOffset,
				g.page.Total, g.page.SourceTotal, len(sent), g.Len(), formatted, g.Cell(2, 3))
		}
	}
	pump()
	paint()
	sameQuery()
	click("desktop.science.grid.slice.open")
	paint()
	sameQuery()
	g.state.Scroll.ScrollTo(36)
	pump()
	paint()
	sameQuery()
	if g.state.Scroll.Offset != 36 {
		t.Fatalf("scroll did not stay at 36: %v", g.state.Scroll.Offset)
	}
	if !g.slice.open || g.slice.on {
		t.Fatalf("opening the bar previewed cells: open %v on %v", g.slice.open, g.slice.on)
	}

	// Typing an expression, then inserting the rest of it, does not preview.
	g.slice.draft.SetText("jb[2:4, c(1,3)]")
	pump()
	paint()
	sameQuery()
	if g.slice.on || g.slice.notice != gridSliceNoticeNone || len(sent) != 0 {
		t.Fatalf("typing an expression ran it: on %v notice %v sent %d", g.slice.on, g.slice.notice, len(sent))
	}
	g.slice.draft.SetText("jb[2:4, c(1,3)] + extra")
	pump()
	paint()
	sameQuery()
	if g.slice.on || len(sent) != 0 {
		t.Fatal("completing the draft ran it")
	}
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if g.slice.on || g.slice.notice != gridSliceNoticeNotRun || !strings.Contains(rendered(), notRun) ||
		g.state.Scroll.Offset != 36 || len(sent) != 0 {
		t.Fatalf("explicit preview ran the expression: on %v notice %v scroll %v\n%s",
			g.slice.on, g.slice.notice, g.state.Scroll.Offset, rendered())
	}

	// A valid local form still waits for the explicit preview.
	g.slice.draft.SetText("2-4 |")
	pump()
	paint()
	g.slice.draft.SetText("2-4 | 1,3")
	pump()
	paint()
	sameQuery()
	if g.slice.on || len(g.slice.rows) != 0 || len(sent) != 0 {
		t.Fatalf("inserting a local form previewed it: on %v rows %v sent %d", g.slice.on, g.slice.rows, len(sent))
	}
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if !g.slice.on || g.slice.notice != gridSliceNoticeNone || len(g.slice.rows) != 3 || len(g.slice.cols) != 2 ||
		g.slice.rows[0] != 2 || g.slice.rows[2] != 4 || g.slice.cols[0] != 1 || g.slice.cols[1] != 3 ||
		g.state.Scroll.Offset != 36 {
		t.Fatalf("preview = on %v rows %v cols %v scroll %v", g.slice.on, g.slice.rows, g.slice.cols, g.state.Scroll.Offset)
	}
	checks := []struct {
		row, col       int
		text           string
		missing, named bool
	}{
		{2, 1, "2", false, true},
		{2, 3, "20", false, true},
		{2, 2, "", false, false},
		{3, 1, "NA", false, true},
		{3, 3, "", true, true},
		{4, 1, "4", false, true},
		{4, 3, "1.231", false, true},
		{5, 1, "", false, false},
		{1, 1, "", false, false},
	}
	for _, check := range checks {
		text, missing, ok := g.sliceValue(check.row, check.col)
		if ok != check.named || missing != check.missing || text != check.text {
			t.Fatalf("cell %d,%d = %q missing %v ok %v", check.row, check.col, text, missing, ok)
		}
	}
	if g.sliceRowHeader(2) != "case-02" || g.sliceRowHeader(3) != "case-03" || g.sliceRowHeader(4) != "4" ||
		g.sliceColumnTitle(1) != "id" || g.sliceColumnTitle(3) != "score" {
		t.Fatalf("headers row %q %q %q col %q %q", g.sliceRowHeader(2), g.sliceRowHeader(3), g.sliceRowHeader(4), g.sliceColumnTitle(1), g.sliceColumnTitle(3))
	}
	text := rendered()
	unknown := i18n.SharedFormat(i18n.English, "desktop.science.grid.unknownCount", map[string]string{"count": "100"})
	for _, part := range []string{enRange, unknown, "case-02", "case-03", "1.231", "⟨NA⟩"} {
		if !strings.Contains(text, part) {
			t.Fatalf("preview missing %q\n%s", part, text)
		}
	}
	if !exact("4") || !exact("20") || !exact("NA") || !exact("2") {
		t.Fatalf("preview texts:\n%s", text)
	}
	for _, hidden := range []string{"skip2", "skip3", "skip4", "only-row-5", "only-score-5", "1.23"} {
		if exact(hidden) {
			t.Fatalf("preview showed %q\n%s", hidden, text)
		}
	}
	if strings.Contains(text, "1.23") && !strings.Contains(text, "1.231") {
		t.Fatalf("preview rounded 1.231\n%s", text)
	}

	g.state.Scroll.ScrollTo(4)
	click("desktop.science.grid.slice.back")
	paint()
	sameQuery()
	if g.slice.on || g.slice.draft.Text() != "2-4 | 1,3" || g.state.Scroll.Offset != 36 ||
		strings.Contains(rendered(), enRange) || len(sent) != 0 {
		t.Fatalf("back left the preview: on %v draft %q scroll %v\n%s",
			g.slice.on, g.slice.draft.Text(), g.state.Scroll.Offset, rendered())
	}

	g.state.Scroll.ScrollTo(12)
	g.slice.draft.SetText("2-4 | 1,65")
	pump()
	paint()
	if g.slice.on {
		t.Fatal("an off-page column previewed before the button")
	}
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if g.slice.on || g.slice.notice != gridSliceNoticeNotLoaded || !strings.Contains(rendered(), notLoaded) ||
		g.state.Scroll.Offset != 12 || len(sent) != 0 {
		t.Fatalf("column 65 was read: on %v notice %v scroll %v\n%s",
			g.slice.on, g.slice.notice, g.state.Scroll.Offset, rendered())
	}
	g.slice.draft.SetText("1 | 1,3")
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if g.slice.on || g.slice.notice != gridSliceNoticeNotLoaded || g.state.Scroll.Offset != 12 || len(sent) != 0 {
		t.Fatalf("rows past the page were read: on %v notice %v sent %d", g.slice.on, g.slice.notice, len(sent))
	}
	g.slice.draft.SetText("2-4 | 1-3")
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if !g.slice.on || g.slice.notice != gridSliceNoticeNone || len(sent) != 0 ||
		len(g.slice.cols) != 3 || g.slice.cols[0] != 1 || g.slice.cols[1] != 2 || g.slice.cols[2] != 3 {
		t.Fatalf("missing local column range: on %v notice %v cols %v", g.slice.on, g.slice.notice, g.slice.cols)
	}

	g.slice.draft.SetText("2-4 | 1,3")
	click("desktop.science.grid.slice.preview")
	paint()
	sameQuery()
	if !g.slice.on || len(sent) != 0 {
		t.Fatal("the loaded form did not preview again")
	}
	next := *page
	next.Name = "jb-next"
	g.accept(&next, g.request, i18n.English)
	pump()
	paint()
	if g.slice.on || g.slice.open || g.page == page || g.page.Name != "jb-next" || g.page.Total != 100 ||
		g.page.SourceTotal != nil || g.request.Query != "East" || len(sent) != 0 {
		t.Fatalf("a new table kept the slice: on %v open %v name %q sent %d", g.slice.on, g.slice.open, g.page.Name, len(sent))
	}
}
