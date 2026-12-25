package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func gridWhitespaceFixture(lang i18n.Language, sas bool) *analysisGrid {
	page := &datasession.Table{Name: "visits", QueryVersion: 1, TotalColumns: 4,
		Columns: []datasession.Column{{Name: "note", Type: "character"}, {Name: "id", Type: "integer"}, {Name: "score", Type: "numeric"}, {Name: "active", Type: "logical"}}}
	active := "TRUE"
	if sas {
		page.Columns[0].Length = 64
		for i := 1; i < len(page.Columns); i++ {
			page.Columns[i].Type, page.Columns[i].Length = "numeric", 8
		}
		active = "1"
	}
	notes := []*string{nil, new(""), new(" "), new("NA"), new("⟨NA⟩"), new("East West"), new(" A\tB\nC "), new("a·b"), new("A\u00a0B"), new("\"\"")}
	for i, note := range notes {
		// COM trims trailing spaces and Session maps blank text to null.
		if sas && note != nil {
			text := strings.TrimRight(*note, " ")
			note = &text
			if text == "" {
				note = nil
			}
		}
		page.Rows = append(page.Rows, []*string{note, new(strconv.Itoa(i + 1)), new(strconv.Itoa(i) + ".125"), new(active)})
	}
	page.Total = len(notes)
	if !sas {
		page.SourceTotal = new(page.Total)
	}
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 100}, lang, !sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	g := &f.tab.grid
	g.setDisplayDigits(3, 2)
	if !sas {
		g.enableScale(3, gridColumnRange{hasEndpoints: true, rows: page.Total, valid: page.Total, minimum: 0.125, maximum: 9.125})
	}
	g.startCells(5, 1, false)
	return f
}

func TestScienceGridWhitespace(t *testing.T) {
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		if sas {
			lang = i18n.Chinese
		}
		f := gridWhitespaceFixture(lang, sas)
		g := &f.tab.grid
		d := f.driver(t)
		page, req, scale := g.page, g.request, g.scale
		if !sas && scale == nil {
			t.Fatal("missing color scale fixture")
		}
		copyValue := queryPreviewClipboard(t)
		before, err := g.selectionTSV()
		if err != nil || before != "East West" || g.markWhitespace || g.Cell(5, 1) != "East West" {
			t.Fatalf("unexpected default: %q %v", before, err)
		}
		click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, key)) }
		click("desktop.scienceGrid.actions")
		click("desktop.science.grid.whitespace.show")
		if !gridScrollHit(t, d, i18n.Shared(lang, "desktop.science.grid.whitespace.show")).Checked {
			t.Fatal("display menu lost the check mark")
		}
		if err := d.Key(gfx.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		markers := []string{g.missing, "\"\"", "·", "NA", "\"⟨NA⟩\"", "East·West", "·A⇥B↵C·", "a\\·b", "A\\u00a0B", "\\\"\\\""}
		if sas {
			markers[1], markers[2], markers[6] = g.missing, g.missing, "·A⇥B↵C"
		}
		for row, want := range markers {
			if got := g.Cell(row, 1); got != want {
				t.Fatalf("row %d: %q, want %q", row, got, want)
			}
		}
		if g.Cell(5, 3) != "5.12" || g.scale != scale || g.page != page || !sameGridQuery(g.request, req) {
			t.Fatal("whitespace changed numeric formatting, heatmap or source query")
		}
		after, err := g.selectionTSV()
		if err != nil || after != before {
			t.Fatalf("preview markers reached TSV: %q %v", after, err)
		}
		click("desktop.science.grid.whitespace.raw")
		if !g.inspecting || len(g.detail.lines) == 0 || g.detail.lines[0] != "East West" {
			t.Fatal("raw record did not retain its internal space")
		}
		click("desktop.scienceGrid.copyCell")
		if *copyValue != "East West" {
			t.Fatalf("raw copy=%q", *copyValue)
		}
		click("desktop.scienceGrid.close")
		click("desktop.science.grid.find.toggle")
		if err := d.Type("East West"); err != nil {
			t.Fatal(err)
		}
		awaitGridFind(t, d, g)
		if g.find.total != 1 || g.currentRow() != 5 || g.active != 1 {
			t.Fatal("find used the marked preview")
		}
		click("desktop.science.grid.whitespace.hide")
		if g.markWhitespace || g.Cell(5, 1) != "East West" || g.find.total != 1 || g.scale != scale || len(f.sent) != 0 {
			t.Fatal("hiding marks invalidated the search, scale or page")
		}
		g.showGridWhitespace(true)
		same := *page
		g.accept(&same, req, lang)
		if !g.markWhitespace || g.Cell(5, 1) != "East·West" {
			t.Fatal("same-source page lost its display option")
		}
		other := same
		other.PreviewID = "other"
		g.accept(&other, req, lang)
		if g.markWhitespace || g.Cell(5, 1) != "East West" {
			t.Fatal("display option leaked into another source")
		}
	}
}

func TestScienceGridWhitespaceBounded(t *testing.T) {
	const missing = "⟨NA⟩"
	for _, tc := range []struct{ raw, want string }{
		{"x\r\ny", "x↵y"}, {"a\u3000b", "a\\u3000b"}, {"\u200b", "\\u200b"}, {"\\t", "\\\\t"}, {"↵⇥", "\\↵\\⇥"},
	} {
		if got := gridMarkedText(tc.raw, missing); got != tc.want {
			t.Fatalf("%q shown as %q, want %q", tc.raw, got, tc.want)
		}
	}
	raw := strings.Repeat("序 ", 1<<20)
	got := gridMarkedText(raw, missing)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || len(got) > gridTextPreviewBytes*3 {
		t.Fatalf("unbounded or corrupt preview: %d", len(got))
	}
	wide := strings.Repeat("\u3000\u00a0", 64)
	if n := testing.AllocsPerRun(20, func() { gridMarkedText(wide, missing) }); n > 6 {
		t.Fatalf("Unicode markers allocated per character: %.0f allocations", n)
	}
	if allocs := testing.AllocsPerRun(20, func() { gridMarkedText("North", missing) }); allocs != 0 {
		t.Fatalf("unmarked text allocated %.0f times", allocs)
	}
}

func TestScienceGridWhitespaceRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 checks distinct raw values in R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "special <- data.frame(note=c(NA_character_, 'NA', '', ' ', 'NaN', '⟨NA⟩'), x=c(NaN,Inf,-Inf,0,1,NA_real_), flag=c(TRUE,FALSE,NA,TRUE,FALSE,TRUE), stringsAsFactors=FALSE)"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "special", Limit: 100, ColumnLimit: 3})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 6 {
		t.Fatalf("missing table: %.400s", p.science.console)
	}
	g := &tab.grid
	page := g.page
	g.selectPage()
	original, err := g.selectionTSV()
	if err != nil {
		t.Fatal(err)
	}
	h.sendNamed(h.shared("desktop.scienceGrid.actions"))
	h.sendNamed(h.shared("desktop.science.grid.whitespace.show"))
	h.key(gfx.KeyEscape)
	if !g.markWhitespace {
		t.Fatal("marks not enabled")
	}
	shown := []string{g.missing, "NA", "\"\"", "·", "NaN", "\"⟨NA⟩\""}
	var missing []int
	for i, text := range shown {
		if g.Cell(i, 1) != text {
			t.Fatalf("row %d: %q, want %q", i, g.Cell(i, 1), text)
		}
		if gridMissingFor(page.Columns[0], false).matches(g.raw(i, 1)) {
			missing = append(missing, i)
		}
	}
	if !slices.Equal(missing, []int{0}) || !gridMissingFor(page.Columns[1], false).matches(g.raw(0, 2)) || g.Cell(1, 2) != "Inf" || g.Cell(2, 2) != "-Inf" || g.Cell(0, 3) != "TRUE" || g.Cell(1, 3) != "FALSE" {
		t.Fatal("missing, NaN, signed infinity or boolean values changed")
	}
	if got, err := g.selectionTSV(); err != nil || got != original || g.page != page || p.science.busy {
		t.Fatal("the display choice changed copy or reloaded the result")
	}
}
