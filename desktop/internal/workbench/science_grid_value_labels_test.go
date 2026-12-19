package workbench

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func surveyGrid(t *testing.T, lang i18n.Language, dark bool) *analysisGrid {
	t.Helper()
	var page datasession.Table
	const sample = `{"name":"survey","queryVersion":1,"total":6,"totalColumns":3,
	"columns":[{"name":"id","type":"integer"},{"name":"stage","label":"Interview status","type":"haven_labelled_spss","storage":"double"},{"name":"score","type":"haven_labelled","storage":"double"}],
	"rows":[["11",null,"1"],["12","2","1"],["13","3","3"],["14",null,null],["15",null,"1"],["16","4","1"]],
	"valueLabels":[{"column":2,"entries":[{"code":"1","label":"Skipped"},{"code":"2","label":"Completed"},{"code":"3","label":"In progress"},{"code":"4","label":"Call back"}],
	"codes":[1,2,3,0,0,4],"missingValues":["1"],"missingRange":["7","9"],"userMissing":[{"row":1,"code":"1"},{"row":5,"code":"8"}]},
	{"column":3,"entries":[{"code":"1","label":"One"},{"code":"1.0000000000000002","label":"Above one"}],"codes":[1,2,0,0,1,1]}]}`
	if err := json.Unmarshal([]byte(sample), &page); err != nil {
		t.Fatal(err)
	}
	return newAnalysisGrid(&page, datasession.Request{Op: "table", Name: page.Name}, lang, dark)
}

func openSurveyBook(t *testing.T, f *analysisGrid, d *app.Driver) {
	t.Helper()
	g := &f.tab.grid
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
	if err := d.Type("stage"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.valueLabels.title"))
	if g.overview.book == nil || g.overview.book.column != 2 {
		t.Fatal("wrong column dictionary")
	}
}

func TestScienceGridValueLabelsDialog(t *testing.T) {
	f := surveyGrid(t, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	openSurveyBook(t, f, d)
	if err := d.Type("comp"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if !slices.Equal(g.overview.book.matches, []int{1}) || g.request.Query != "" {
		t.Fatal("dictionary search changed the table query or matched the wrong code")
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.valueLabels.toggle"))
	if !g.showingValueLabels(2) || g.Cell(1, 2) != "2 · Completed" {
		t.Fatalf("label not shown: %q", g.Cell(1, 2))
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.profile.back"))
	if g.overview.book != nil || !g.overview.open || g.overview.search.Text() != "stage" {
		t.Fatal("back lost the variable search")
	}
	g.overview.open = false
	g.startCells(0, 2, false)
	g.showDetail()
	analysisPaint(t, d)
	want := g.Cell(0, 2)
	displayed := 0
	for _, line := range d.Snapshot().Texts {
		if line.Value == want {
			displayed++
		}
	}
	if displayed < 2 || !strings.Contains(want, "Skipped") || len(f.sent) != 0 {
		t.Fatalf("inspector lost code %q or started a read", want)
	}
}

func TestScienceGridValueLabelsRawSemantics(t *testing.T) {
	f := surveyGrid(t, i18n.English, false)
	g := &f.tab.grid
	if g.Cell(0, 2) != g.missing || g.Cell(1, 2) != "2" {
		t.Fatal("opening a page changed the original display")
	}
	before, err := g.loadedExportSelection(false, false).encode(t.Context(), ',', true, true)
	if err != nil {
		t.Fatal(err)
	}
	g.toggleValueLabels(2)
	g.toggleValueLabels(3)
	user := i18n.Shared(g.language, "desktop.science.grid.valueLabels.user")
	for i, want := range []string{"1 · Skipped · " + user, "2 · Completed", "3 · In progress", g.missing, "8 · " + user, "4 · Call back"} {
		if got := g.Cell(i, 2); got != want {
			t.Errorf("stage row %d = %q, want %q", i, got, want)
		}
	}
	if g.Cell(0, 3) != "1 · One" || g.Cell(1, 3) != "1.0000000000000002 · Above one" || g.Cell(2, 3) != "3" {
		t.Fatal("looked up rounded display values")
	}
	g.startCells(0, 2, false)
	if got, ok := g.currentCell(); !ok || got != g.missing || g.raw(0, 2) != nil {
		t.Fatal("user-defined missing became a regular value")
	}
	g.startCells(1, 3, false)
	if got, ok := g.currentCell(); !ok || got != "1" {
		t.Fatal("copy used the decorated value")
	}
	after, err := g.loadedExportSelection(false, false).encode(t.Context(), ',', true, true)
	if err != nil || before != after {
		t.Fatalf("display labels leaked into export %q: %v", after, err)
	}
	g.toggleValueLabels(2)
	if g.Cell(1, 2) != "2" || g.Cell(1, 3) == "1" {
		t.Fatal("toggling one column affected another")
	}
	refreshed := *g.page
	request := g.request
	request.Refresh = true
	g.accept(&refreshed, request, g.language)
	if g.Cell(1, 3) != "1" || g.showingValueLabels(3) {
		t.Fatal("refresh retained a stale dictionary choice")
	}
}

func TestScienceGridValueLabelsScroll(t *testing.T) {
	f := surveyGrid(t, i18n.English, false)
	g := &f.tab.grid
	g.toggleValueLabels(2)
	g.toggleValueLabels(3)
	original := g.page
	next := *original
	next.Offset = 6
	next.Total = 12
	merged, reuse := g.mergedValueLabels(&next, 3, 9)
	if !reuse || len(merged) != 2 || !slices.Equal(merged[0].Codes, []int{0, 0, 4, 1, 2, 3}) ||
		!slices.Equal(merged[0].UserMissing, []datasession.ValueMissing{{Row: 2, Code: "8"}, {Row: 4, Code: "1"}}) {
		t.Fatalf("evicted window misaligned the labels: %+v", merged)
	}
	g.page = &next
	g.loadValueLabels(&next, false)
	back, reuse := g.mergedValueLabels(original, 3, 9)
	if !reuse || !slices.Equal(back[0].Codes, merged[0].Codes) || !slices.Equal(back[0].UserMissing, merged[0].UserMissing) {
		t.Fatal("scroll direction changed the metadata")
	}
	changed := *original
	changed.ValueLabels = slices.Clone(original.ValueLabels)
	changed.ValueLabels[0].Entries = slices.Clone(original.ValueLabels[0].Entries)
	changed.ValueLabels[0].Entries[0].Label = "Other"
	fields, reuse := g.mergedValueLabels(&changed, 3, 9)
	if reuse || !fields[0].Truncated || len(fields[0].Codes) != 0 || !slices.Equal(fields[1].Codes, merged[1].Codes) {
		t.Fatal("mixed old cells with a different dictionary or lost the unaffected column")
	}
	changed.ValueLabels[0].Codes = []int{999}
	if gridLabelFields(&changed)[2] != nil {
		t.Fatal("accepted malformed indexes")
	}
}

func TestScienceGridValueLabelsHeader(t *testing.T) {
	f := surveyGrid(t, i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	toggle := i18n.Shared(g.language, "desktop.science.grid.valueLabels.toggle")
	menu := func(column int) {
		t.Helper()
		point := center(g.headings[column].rect)
		if err := d.ClickButton(point.X, point.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	for _, want := range []string{"2 · Completed", "2"} {
		menu(2)
		analysisClick(t, d, toggle)
		if got := g.Cell(1, 2); got != want || len(f.sent) != 0 {
			t.Fatalf("cell = %q, want %q without reading the source", got, want)
		}
	}
	menu(1)
	for _, hit := range d.Snapshot().Hits {
		if hit.Label == toggle {
			t.Fatal("ordinary R column offered a code book")
		}
	}
}

func TestScienceGridValueLabelsTextMissing(t *testing.T) {
	literal := "NA"
	page := &datasession.Table{Name: "survey", Total: 3, TotalColumns: 8, ColumnOffset: 7,
		Columns: []datasession.Column{{Name: "status", Type: "haven_labelled_spss", Storage: "character"}},
		Rows:    [][]*string{{nil}, {&literal}, {nil}},
		ValueLabels: []datasession.ValueLabels{{Column: 8,
			Entries:       []datasession.ValueLabel{{Code: "", Label: "Blank"}, {Code: "NA", Label: "Literal"}, {Code: "NA", Label: "Unknown", Missing: true}},
			MissingValues: []string{""}, Codes: []int{1, 2, 3}, UserMissing: []datasession.ValueMissing{{Row: 1, Code: ""}}}},
	}
	g := previewGrid(page)
	g.toggleValueLabels(1)
	user := i18n.Shared(g.language, "desktop.science.grid.valueLabels.user")
	for row, want := range []string{`"" · Blank · ` + user, `"NA" · Literal`, "NA · Unknown"} {
		if got := g.Cell(row, 1); got != want {
			t.Fatalf("cell = %q, want %q", got, want)
		}
	}
	// Do not reuse a display mode by name across horizontal windows.
	first := *page
	first.ColumnOffset = 0
	first.ValueLabels = slices.Clone(page.ValueLabels)
	first.ValueLabels[0].Column = 1
	g.accept(&first, g.request, g.language)
	if g.showingValueLabels(1) || g.Cell(1, 1) != literal {
		t.Fatal("a duplicate column name reused an unrelated preference")
	}
	g.accept(page, g.request, g.language)
	if !g.showingValueLabels(1) || g.Cell(1, 1) != `"NA" · Literal` {
		t.Fatal("returning to the original column lost its preference")
	}
}
