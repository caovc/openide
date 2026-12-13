package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Loaded finite scores use R type 7. Q1 is 2.75, Q3 is 6.25, and the upper
// fence is 11.5, so only 100 is outside. The edge value 6 sits on its own
// upper fence and stays unmarked. Inf is excluded, not an outside value, and
// a logical column has no numeric fences. Total is the loaded page length.
func TestScienceGridQuartileFences(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.profile.fences",
		"desktop.science.grid.profile.outside",
		"desktop.science.grid.profile.inside",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	score := [8]string{"1", "2", "3", "4", "5", "6", "7", "100"}
	edge := [5]string{"0", "1", "2", "3", "6"}
	flag := [8]string{"TRUE", "FALSE", "TRUE", "FALSE", "TRUE", "FALSE", "TRUE", "FALSE"}
	messy := [8]string{"1", "2", "Inf", "-Inf", "NaN", "3", "4", "5"}
	rows := make([][]*string, 8)
	for i := range score {
		row := []*string{&score[i], nil, &flag[i], &messy[i]}
		if i < len(edge) {
			row[1] = &edge[i]
		}
		rows[i] = row
	}
	page := &datasession.Table{
		Name: "jb", Total: 8, TotalColumns: 4,
		Columns: []datasession.Column{
			{Name: "score", Type: "numeric"},
			{Name: "edge", Type: "numeric"},
			{Name: "flag", Type: "logical"},
			{Name: "messy", Type: "numeric"},
		},
		Rows: rows,
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	request := datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30,
	}
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	g.widths = []float32{0, 120, 120, 120, 120}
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
	click := func(key string) {
		t.Helper()
		text := i18n.Shared(i18n.English, key)
		hits := driver.Snapshot().Hits
		for i := len(hits) - 1; i >= 0; i-- {
			hit := hits[i]
			if !hit.IsLabel && !hit.Disabled && hit.Label == text {
				if err := driver.ClickButton(center(hit.Bounds).X, center(hit.Bounds).Y, gfx.PointerButtonPrimary); err != nil {
					t.Fatal(err)
				}
				pump()
				return
			}
		}
		t.Fatalf("missing action %s", key)
	}
	rendered := func() string {
		t.Helper()
		var buf strings.Builder
		for _, line := range driver.Snapshot().Texts {
			buf.WriteString(line.Value)
		}
		return buf.String()
	}
	samePage := func() {
		t.Helper()
		if g.page != page || g.page.Total != 8 || g.page.SourceTotal != nil || len(sent) != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			g.Cell(7, 1) != "100" || g.Cell(4, 2) != "6" || g.Cell(2, 4) != "Inf" || g.Cell(5, 1) != "6" {
			t.Fatalf("fences rewrote the page: total %d source %v sent %d query %q cell %q",
				g.page.Total, g.page.SourceTotal, len(sent), g.request.Query, g.Cell(7, 1))
		}
	}
	pump()
	click("desktop.science.grid.overview")
	click("desktop.science.grid.profile.open")
	paint()
	p := g.overview.profile
	if p == nil || !p.fences || p.q1 != 2.75 || p.q3 != 6.25 || p.lowerFence != -2.5 || p.upperFence != 11.5 ||
		p.excluded != 0 || p.valid != 8 || !slices.Equal(p.outside, []string{"100"}) || !g.outlierCell(7, 1) ||
		g.outlierCell(5, 1) || g.outlierCell(6, 1) || g.outlierCell(7, 2) || g.outlierCell(7, 0) {
		t.Fatalf("score fences = q1 %v q3 %v lower %v upper %v excluded %d outside %v",
			p.q1, p.q3, p.lowerFence, p.upperFence, p.excluded, p.outside)
	}
	text := rendered()
	outside := i18n.SharedFormat(i18n.English, "desktop.science.grid.profile.outside", map[string]string{
		"count": "1", "values": "100",
	})
	for _, part := range []string{"R type 7", "Q1 2.75", "Q3 6.25", "-2.5 to 11.5", outside} {
		if !strings.Contains(text, part) {
			t.Fatalf("score summary missing %q\n%s", part, text)
		}
	}
	samePage()

	g.overview.showProfile(g, 1)
	paint()
	p = g.overview.profile
	if p == nil || !p.fences || p.q1 != 1 || p.q3 != 3 || p.upperFence != 6 || p.lowerFence != -2 ||
		len(p.outside) != 0 || len(p.marked) != 0 || g.outlierCell(4, 2) || g.outlierCell(7, 1) {
		t.Fatalf("edge 6 was marked: q1 %v q3 %v upper %v outside %v marked %v",
			p.q1, p.q3, p.upperFence, p.outside, p.marked)
	}
	text = rendered()
	inside := i18n.Shared(i18n.English, "desktop.science.grid.profile.inside")
	for _, part := range []string{"Q1 1", "Q3 3", "-2 to 6", inside} {
		if !strings.Contains(text, part) {
			t.Fatalf("boundary summary missing %q\n%s", part, text)
		}
	}
	if strings.Contains(text, outside) {
		t.Fatalf("boundary value 6 was listed as outside\n%s", text)
	}
	samePage()

	g.overview.showProfile(g, 2)
	paint()
	p = g.overview.profile
	if p == nil || p.fences || p.mode != gridProfileValues || len(p.outside) != 0 || g.outlierCell(0, 3) {
		t.Fatalf("logical column received numeric fences: mode %v fences %v outside %v", p.mode, p.fences, p.outside)
	}
	if strings.Contains(rendered(), "R type 7") {
		t.Fatal("logical column showed quartile fences")
	}
	samePage()

	g.overview.showProfile(g, 3)
	paint()
	p = g.overview.profile
	if p == nil || !p.fences || p.excluded != 2 || p.missing != 1 || p.valid != 5 || len(p.outside) != 0 ||
		slices.Contains(p.outside, "Inf") || slices.Contains(p.outside, "-Inf") || slices.Contains(p.outside, "NaN") {
		t.Fatalf("non-finite values were not excluded: excluded %d missing %d valid %d outside %v",
			p.excluded, p.missing, p.valid, p.outside)
	}
	text = rendered()
	if !strings.Contains(text, "Excluded 2") || !strings.Contains(text, inside) {
		t.Fatalf("excluded count was not shown\n%s", text)
	}
	samePage()
}
