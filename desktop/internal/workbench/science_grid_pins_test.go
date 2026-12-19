package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The two identically named fields have different source ordinals and
// values. The third record matches the first only in those two fields.
func pinAnalysisGrid(lang i18n.Language, dark bool) *analysisGrid {
	page := &datasession.Table{Name: "visits", QueryVersion: 1, Total: 10, TotalColumns: 65, ColumnOffset: 30,
		Columns: []datasession.Column{
			{Name: "city", Type: "character"}, {Name: "note", Type: "character"}, {Name: "year", Type: "integer"},
			{Name: "note", Type: "character"}, {Name: "score", Type: "numeric"}, {Name: "group", Type: "factor"},
		}}
	for i, city := range []string{"Lyon", "Oslo", "Turin", "London", "Riga", "Tallinn", "Vienna", "Dublin", "Zürich", "Paris"} {
		page.RowNames = append(page.RowNames, "case-"+strconv.Itoa(i+1))
		before, after := "intake", "approved"
		if i != 0 && i != 2 {
			before = "in review"
		}
		if i > 2 {
			after = "pending"
		}
		year, score, group := strconv.Itoa(2016+i), strconv.Itoa(74+2*i), []string{"A", "B"}[i%2]
		page.Rows = append(page.Rows, []*string{&city, &before, &year, &after, &score, &group})
	}
	req := datasession.Request{Op: "table", Name: page.Name, Limit: 100, ColumnOffset: 30, ColumnLimit: 6}
	f := newAnalysisGrid(page, req, lang, dark)
	f.tab.grid.widths = []float32{0, 125, 125, 125, 125, 125, 125}
	return f
}

func TestScienceGridPinsMenuAndResize(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	command := func(column int, label string) {
		t.Helper()
		r, ok := g.cellRect(0, column)
		if !ok {
			t.Fatalf("column %d unavailable", column)
		}
		pt := center(r)
		if err := d.ClickButton(pt.X, pt.Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisClick(t, d, label)
		analysisPaint(t, d)
	}
	freeze := i18n.Shared(g.language, "desktop.science.grid.context.freezeColumn")
	command(4, freeze)
	command(2, freeze)
	g.toggleFrozenRow(1)
	analysisPaint(t, d)
	order := []int{0, 4, 2, 1, 3, 5, 6}
	check := func(width, pins int) {
		t.Helper()
		if err := d.Resize(width, 620); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisPaint(t, d)
		if g.fixedCount != pins || !slices.Equal(g.display, order) || g.body.Width-g.pinnedWidth() < gridWidthMin-1 {
			t.Fatalf("%dpx: body=%.0f fixed=%d width=%.0f order=%v", width, g.body.Width, g.fixedCount, g.pinnedWidth(), g.display)
		}
		for slot, local := range order {
			if g.dataColumn(slot) != local || g.displaySlot(local) != slot || g.columnFrozen(local) != (slot > 0 && slot <= pins) {
				t.Fatalf("%dpx: wrong pin map at slot %d", width, slot)
			}
		}
	}
	check(520, 2)
	x := func(row, column int) float32 {
		t.Helper()
		r, ok := g.cellRect(row, column)
		if !ok || r.X != g.headings[column].rect.X || r.Width != g.headings[column].rect.Width {
			t.Fatalf("body %d, %d at %+v, header %+v", row, column, r, g.headings[column].rect)
		}
		return r.X
	}
	first, second, moving := x(0, 4), x(0, 2), x(0, 1)
	for _, offset := range []float32{85, 200} {
		g.state.Scroll.ScrollToX(offset)
		analysisPaint(t, d)
		if x(0, 4) != first || x(0, 2) != second || x(1, 4) != first || x(1, 2) != second || x(0, 1) >= moving || g.columnAt(0, second+95) != 2 {
			t.Fatalf("offset %.0f: pins moved or wrong hit at %v: %v", offset, second+95, g.headings)
		}
	}
	check(380, 1)
	check(230, 0)
	check(160, 0)
	check(920, 2)
	command(2, i18n.Shared(g.language, "desktop.science.grid.context.unfreezeColumn"))
	if !slices.Equal(g.pinLocals, []int{4}) || g.fixedCount != 1 {
		t.Fatalf("unpin removed a sibling: %v", g.pinLocals)
	}
	command(2, freeze)
	command(4, i18n.Shared(g.language, "desktop.science.grid.context.unfreezeAllColumns"))
	if len(g.pins) != 0 || g.fixedCount != 0 || len(g.display) != 0 || !g.rowFrozen(1) || len(f.sent) != 0 {
		t.Fatalf("clear pins touched row or query: %+v %v", g.pins, f.sent)
	}
}

func TestScienceGridPinsHiddenAnchor(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.startCells(0, 4, false)
	check := func() {
		t.Helper()
		value, err := g.selectionTSV()
		if err != nil || value != "approved" || g.active != 4 {
			t.Fatalf("hidden anchor changed the selection: %q, active=%d, err=%v", value, g.active, err)
		}
	}

	// A row-number gutter is still visible when all data fields are hidden.
	g.suppressedConstants = []int{31, 32, 33, 34, 35, 36}
	g.syncFrozenColumns()
	for _, delta := range []int{-1, 1} {
		g.focusColumn(g.adjacentColumn(delta), true)
		check()
	}

	// Shift+Right or Shift+Click from a hidden anchor must never include
	// the other hidden field (the first "note") in a new rectangle.
	g.suppressedConstants = []int{32, 34}
	g.syncFrozenColumns()
	g.focusColumn(g.adjacentColumn(1), true)
	check()
	g.focusColumn(1, false)
	check()
	g.startCells(0, 1, false)
	g.focusColumn(3, true)
	if value, err := g.selectionTSV(); err != nil || value != "Lyon\t2016" {
		t.Fatalf("visible selection after restarting: %q %v", value, err)
	}

	// Invalid bounds are also refused if supplied by an earlier snapshot.
	invalid := g.selectedFields()
	invalid.first = -1
	if _, err := invalid.tsv(); err == nil {
		t.Fatal("negative column reached the clipboard encoder")
	}
	invalid.first, invalid.end = 0, len(g.page.Columns)+1
	if _, err := invalid.tsv(); err == nil {
		t.Fatal("out-of-range order reached the clipboard encoder")
	}
}

func TestScienceGridPinsSelection(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, true)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	g.toggleFrozenRow(1)
	g.export.includeRowNames = true
	d := f.driver(t)
	start, _ := g.cellRect(0, 4)
	end, _ := g.cellRect(0, 2)
	from, to := center(start), center(end)
	if err := d.Press(from.X, from.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.Move(to.X, to.Y); err != nil {
		t.Fatal(err)
	}
	if err := d.Release(to.X, to.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	check := func() {
		t.Helper()
		if value, err := g.selectionTSV(); err != nil || value != "case-1\tapproved\tintake" {
			t.Fatalf("selected %q, active=%d cells=%+v: %v", value, g.active, g.cells, err)
		}
	}
	check()
	if !slices.Equal(g.columnsToKeep(4), []int{2, 4}) || g.columnSelected(3) || !g.columnSelected(4) || !g.columnSelected(2) {
		t.Fatal("drag included an intervening source column")
	}
	if row, ok := g.nextEqualRow(); !ok || row != 2 {
		t.Fatalf("occurrence ignored the selected fields: %d %v", row, ok)
	}
	var aggregate gridAggregate
	if !aggregate.sync(g) || aggregate.column != 2 || !slices.Equal(aggregate.columns, []int{4, 2}) {
		t.Fatalf("aggregate %+v", aggregate)
	}
	g.openComparison()
	if n := len(g.compare.cells); n != 2 || *g.compare.cells[0].raw != "approved" || *g.compare.cells[1].raw != "intake" {
		t.Fatalf("comparison %+v", g.compare.cells)
	}
	g.compare = gridCompare{}
	tr := g.captureTranspose()
	if !tr.on || len(tr.lines) != 2 || tr.lines[0].values[0] != "approved" || tr.lines[1].values[0] != "intake" {
		t.Fatalf("transpose %+v", tr)
	}
	selected := g.selectedFields()
	if got := selected.rangeLabel(g.language); !strings.Contains(got, "34, 32") {
		t.Fatalf("export coordinates %q", got)
	}
	plan := g.planLocal(gridExportPlan{}, selected, true, false, ',')
	const csv = "row.names,note,note\ncase-1,approved,intake\n"
	if plan.preview != csv || !slices.Equal(plan.checks, []gridExportCheck{{34, "note"}, {32, "note"}}) {
		t.Fatalf("preview %q, checks %+v", plan.preview, plan.checks)
	}
	if err := d.Key(gfx.KeyRight, ui.Shift); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if got, err := g.selectionTSV(); err != nil || got != "case-1\tapproved\tintake\tLyon" {
		t.Fatalf("Shift+Right followed source order: %q %v", got, err)
	}
	if err := d.Key(gfx.KeyLeft, ui.Shift); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	check()
	g.toggleFrozenColumn(2)
	g.toggleFrozenColumn(4)
	analysisPaint(t, d)
	check()
	one, slot, ok := g.nextSelectionBand(1)
	two, _, ok2 := g.nextSelectionBand(slot)
	if !ok || !ok2 || one != g.headings[2].rect || two != g.headings[4].rect {
		t.Fatalf("selection should leave a gap after unpinning: %+v %+v", one, two)
	}
	g.toggleFind()
	g.toggleFind()
	check()
	g.selectGridRow(0)
	if value, err := g.selectionTSV(); err != nil || value != "case-1\tLyon\tintake\t2016\tapproved\t74\tA" {
		t.Fatalf("whole-row order %q %v", value, err)
	}
	if actual, err := selected.encode(t.Context(), ',', true, false); err != nil || actual != csv || len(f.sent) != 0 {
		t.Fatalf("dialog snapshot changed %q %v %v", actual, err, f.sent)
	}
}

func TestScienceGridPinsColumnWindows(t *testing.T) {
	f := pinAnalysisGrid(i18n.Chinese, false)
	g := &f.tab.grid
	original := g.page
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	accept := func(page *datasession.Table, locals ...int) {
		t.Helper()
		g.accept(page, g.request, g.language)
		g.syncFrozenColumns()
		if !slices.Equal(g.pinLocals, locals) {
			t.Fatalf("window %d pins %v, want %v", g.page.ColumnOffset, g.pinLocals, locals)
		}
	}
	next := *original
	next.ColumnOffset = 36
	accept(&next)
	g.toggleFrozenColumn(1)
	overlap := *original
	overlap.ColumnOffset = 32
	overlap.Columns = slices.Concat(original.Columns[2:], next.Columns[:2])
	accept(&overlap, 2, 5)
	accept(original, 4, 2)
	g.hideOtherColumns([]int{2, 3})
	g.syncFrozenColumns()
	if !slices.Equal(g.display, []int{0, 2, 3}) || len(g.pins) != 2 {
		t.Fatalf("hidden pin survived or dormant pin was lost: %+v", g.pins)
	}
	g.restoreColumns()
	accept(&next, 1)
	changed := *original
	changed.Columns = slices.Clone(original.Columns)
	changed.Columns[1].Label = "new field"
	accept(&changed)
	if len(g.pins) != 1 || g.pins[0].absolute != 37 {
		t.Fatalf("pin moved to a renamed field: %+v", g.pins)
	}
	smaller := *original
	smaller.TotalColumns = 36
	accept(&smaller)
	if len(g.pins) != 0 {
		t.Fatal("retained a pin beyond the end of the table")
	}
	g.toggleFrozenColumn(3)
	other := *original
	other.Name = "new-table"
	accept(&other)
	if len(g.pins) != 0 || len(f.sent) != 0 {
		t.Fatal("pins crossed sources or issued a read")
	}
}

func TestScienceGridPinsNarrowJump(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	d := f.driver(t)
	if err := d.Resize(230, 500); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisPaint(t, d)
	// A catalog jump targets the first data column. Two preceding pins
	// temporarily scroll in this pane, so leading the view with the first
	// display slot would obscure the actual target.
	next := *g.page
	g.catalog.arrival = &next
	g.accept(&next, g.request, g.language)
	analysisPaint(t, d)
	analysisPaint(t, d)
	target, ok := g.cellRect(0, 1)
	if !ok || g.fixedCount != 0 || g.active != 1 || !g.selected.Has(0) || target.X < g.body.X+g.pinnedWidth()-1 || target.X >= g.body.Right()-16 {
		t.Fatalf("catalog jump missed #31: rect=%+v, body=%+v, offset=%v, order=%v, active=%d", target, g.body, g.state.Scroll.OffsetX, g.display, g.active)
	}
	if value, err := g.selectionTSV(); err != nil || value != "Lyon" {
		t.Fatalf("jump changed source: %q %v", value, err)
	}
}

func BenchmarkScienceGridPinnedColumns(b *testing.B) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	g.body.Width = 520
	g.syncFrozenColumns()
	b.ReportAllocs()
	for b.Loop() {
		g.syncFrozenColumns()
	}
}
