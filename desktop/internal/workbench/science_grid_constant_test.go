package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The loaded page marks fixed as the entire-column constant 3 and blank as
// all missing. A column whose only non-missing value is 3 is not an entire
// column. Literal NA stays a constant, numeric NaN and SAS spaces are
// missing, and Inf is a constant. Total is the loaded page length.
func TestScienceGridLoadedConstants(t *testing.T) {
	for _, key := range []string{
		"desktop.science.grid.quality.constantSame",
		"desktop.science.grid.quality.constantValues",
		"desktop.science.grid.quality.constantMissing",
		"desktop.science.grid.quality.help",
	} {
		en, zh := i18n.Shared(i18n.English, key), i18n.Shared(i18n.Chinese, key)
		if en == "" || zh == "" || en == zh {
			t.Fatalf("key %s en %q zh %q", key, en, zh)
		}
	}
	helpEN, helpZH := i18n.Shared(i18n.English, "desktop.science.grid.quality.help"), i18n.Shared(i18n.Chinese, "desktop.science.grid.quality.help")
	if !strings.Contains(helpEN, "not counted") || !strings.Contains(helpEN, "non-missing") || !strings.Contains(helpZH, "不计入") || !strings.Contains(helpZH, "非缺失值恒定") {
		t.Fatalf("help does not explain missing values: %q / %q", helpEN, helpZH)
	}
	three := [3]string{"3", "3", "3"}
	part := [3]string{"3", "", ""}
	word := [3]string{"NA", "NA", "NA"}
	nan := [3]string{"NaN", "NaN", "NaN"}
	spaces := [3]string{" ", " ", " "}
	inf := [3]string{"Inf", "Inf", "Inf"}
	mix := [3]string{"A", "B", "C"}
	rows := make([][]*string, 3)
	for i := range rows {
		row := []*string{&three[i], nil, nil, &word[i], &nan[i], &spaces[i], &inf[i], &mix[i]}
		if i == 0 {
			row[2] = &part[0]
		}
		rows[i] = row
	}
	page := &datasession.Table{
		Name: "jb", Total: 3, TotalColumns: 8,
		Columns: []datasession.Column{
			{Name: "fixed", Type: "integer"},
			{Name: "blank", Type: "numeric"},
			{Name: "part", Type: "integer"},
			{Name: "word", Type: "character"},
			{Name: "nan", Type: "numeric"},
			{Name: "spaces", Type: "character", Length: 8},
			{Name: "inf", Type: "numeric"},
			{Name: "mix", Type: "character"},
		},
		Rows:     rows,
		RowNames: []string{"case-01", "case-02", "case-03"},
	}
	if page.SourceTotal != nil {
		t.Fatal("fixture invented a source total")
	}
	request := datasession.Request{
		Query: "East", SortColumn: 2, Descending: true, Limit: 100, ColumnLimit: 30,
	}
	g := &scienceGrid{}
	g.accept(page, request, i18n.English)
	g.widths = []float32{0, 90, 90, 90, 90, 90, 90, 90, 90}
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
			buf.WriteByte('\n')
		}
		return buf.String()
	}
	samePage := func() {
		t.Helper()
		if g.page != page || g.page.Total != 3 || g.page.SourceTotal != nil || len(sent) != 0 ||
			g.request.Query != "East" || g.request.SortColumn != 2 || !g.request.Descending ||
			g.raw(0, 1) == nil || *g.raw(0, 1) != "3" || g.raw(0, 2) != nil || g.raw(1, 3) != nil ||
			g.raw(0, 4) == nil || *g.raw(0, 4) != "NA" || g.Cell(0, 7) != "Inf" {
			t.Fatalf("constants rewrote the page: total %d source %v sent %d query %q",
				g.page.Total, g.page.SourceTotal, len(sent), g.request.Query)
		}
	}
	label := func(key, value string) string {
		t.Helper()
		if value == "" {
			return i18n.Shared(i18n.English, key)
		}
		return i18n.SharedFormat(i18n.English, key, map[string]string{"value": value})
	}
	pump()
	click("desktop.science.grid.overview")
	click("desktop.science.grid.quality.open")
	paint()
	q := g.overview.quality
	if q == nil || q.rows != 3 || len(q.columns) != 8 {
		t.Fatalf("quality = %+v", q)
	}
	want := map[string]struct {
		kind  gridConstant
		value string
	}{
		"fixed":  {gridConstantSame, "3"},
		"blank":  {gridConstantAllMissing, ""},
		"part":   {gridConstantNonMissing, "3"},
		"word":   {gridConstantSame, "NA"},
		"nan":    {gridConstantAllMissing, ""},
		"spaces": {gridConstantAllMissing, ""},
		"inf":    {gridConstantSame, "Inf"},
		"mix":    {gridConstantNone, ""},
	}
	for _, col := range q.columns {
		item, ok := want[col.name]
		if !ok || col.constant != item.kind || col.constantValue != item.value || !col.defined {
			t.Fatalf("column %s constant %v %q, want %v %q", col.name, col.constant, col.constantValue, item.kind, item.value)
		}
	}
	text := rendered()
	sameText := label("desktop.science.grid.quality.constantSame", "3")
	partText := label("desktop.science.grid.quality.constantValues", "3")
	missingText := label("desktop.science.grid.quality.constantMissing", "")
	for _, part := range []struct {
		text  string
		count int
	}{
		{sameText, 1},
		{partText, 1},
		{missingText, 3},
		{label("desktop.science.grid.quality.constantSame", "NA"), 1},
		{label("desktop.science.grid.quality.constantSame", "Inf"), 1},
	} {
		if got := strings.Count(text, part.text); got != part.count {
			t.Fatalf("status %q count %d, want %d\n%s", part.text, got, part.count, text)
		}
	}
	if strings.Contains(text, label("desktop.science.grid.quality.constantSame", "NaN")) ||
		strings.Contains(text, label("desktop.science.grid.quality.constantValues", "NaN")) ||
		strings.Contains(text, label("desktop.science.grid.quality.constantSame", "A")) {
		t.Fatalf("a boundary value was marked as the wrong constant\n%s", text)
	}
	samePage()
}
