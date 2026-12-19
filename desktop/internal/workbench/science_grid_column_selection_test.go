package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func clickGridHeaderWith(t *testing.T, d *app.Driver, g *scienceGrid, column int, mods gfx.Modifiers) {
	t.Helper()
	rect, ok := g.headerRect(column)
	if !ok {
		t.Fatalf("missing header %d", column)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	key := gfx.KeyControlLeft
	if ui.Primary == gfx.ModifierMeta {
		key = gfx.KeyMetaLeft
	}
	if mods&ui.Primary != 0 {
		must(d.KeyDown(key, ""))
	}
	if mods&ui.Shift != 0 {
		must(d.KeyDown(gfx.KeyShiftLeft, ""))
	}
	must(d.Click(rect.X+18, center(rect).Y))
	if mods&ui.Shift != 0 {
		must(d.KeyUp(gfx.KeyShiftLeft, ""))
	}
	if mods&ui.Primary != 0 {
		must(d.KeyUp(key, ""))
	}
	analysisPaint(t, d)
}

func TestScienceGridHeaderColumns(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	g.toggleFrozenRow(1)
	g.suppressedConstants = []int{33}
	d := f.driver(t)
	click := func(col int, mods gfx.Modifiers) { t.Helper(); clickGridHeaderWith(t, d, g, col, mods) }
	check := func(want string, columns ...int) {
		t.Helper()
		raw, err := g.selectionTSV()
		first, _, _ := strings.Cut(raw, "\n")
		if err != nil || first != want || g.selected.Len() != 10 || !g.selected.Has(1) || len(f.sent) != 0 || g.cells.order == nil || !slices.Equal(g.cells.order.columns, columns) {
			t.Fatalf("selection %q, order %+v, rows %d, requests %d: %v", raw, g.cells.order, g.selected.Len(), len(f.sent), err)
		}
	}
	click(4, ui.Primary)
	check("approved", 4)
	click(1, ui.Primary)
	check("approved\tLyon", 4, 1)
	click(5, ui.Shift)
	check("approved\tintake\tLyon\t74", 4, 2, 1, 5)
	previous := g.selectedFields()
	click(2, ui.Primary)
	check("approved\tLyon\t74", 4, 1, 5)
	if text, err := previous.tsv(); err != nil || !strings.HasPrefix(text, "approved\tintake\tLyon\t74\n") {
		t.Fatalf("pending export changed: %q %v", text, err)
	}
	menu := func(label string) {
		t.Helper()
		rect, _ := g.headerRect(2)
		if err := d.ClickButton(rect.X+18, center(rect).Y, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisClick(t, d, label)
		analysisPaint(t, d)
	}
	menu(i18n.Shared(g.language, "desktop.science.grid.headers.add"))
	check("approved\tintake\tLyon\t74", 4, 2, 1, 5)
	menu(i18n.Shared(g.language, "desktop.science.grid.headers.remove"))
	check("approved\tLyon\t74", 4, 1, 5)
	click(4, ui.Primary)
	check("Lyon\t74", 1, 5)
	click(5, ui.Primary)
	check("Lyon", 1)
	click(1, ui.Primary)
	if g.selected.Len() != 0 || g.cells.anchorColumn != 0 || g.active != 0 {
		t.Fatal("last toggle left a hidden selection")
	}
	click(2, 0)
	if len(f.sent) != 1 || f.sent[0].SortColumn != 32 {
		t.Fatalf("ordinary header sort changed: %+v", f.sent)
	}
}

func TestScienceGridHeaderReferences(t *testing.T) {
	f := projectedPinGrid(i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	clickGridHeaderWith(t, d, g, 1, ui.Primary)
	clickGridHeaderWith(t, d, g, 3, ui.Primary)
	if len(f.sent) != 0 || g.cells.order == nil || !slices.Equal(g.cells.order.ordinals, []int{34, 61}) {
		t.Fatal("modifier followed a source link or lost selected columns")
	}
	s := g.selectedFields()
	if got, err := s.tsv(); err != nil || !strings.HasPrefix(got, "confirmed\tLyon\napproved\tOslo\n") {
		t.Fatalf("selected references %q %v", got, err)
	}
	if got := g.planLocal(gridExportPlan{}, s, true, false, ','); !strings.HasPrefix(got.preview, "note,note\nconfirmed,Lyon\n") || !slices.Equal(got.checks, []gridExportCheck{{34, "note"}, {61, "note"}}) {
		t.Fatalf("preview %+v", got)
	}
	clickGridHeaderWith(t, d, g, 4, 0)
	if len(f.sent) != 1 || f.sent[0].ColumnOffset != 31 || f.sent[0].SortColumn != 0 {
		t.Fatalf("ordinary reference no longer navigates: %+v", f.sent)
	}
}

func TestScienceGridHeaderViewport(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	page := *g.page
	page.Rows, page.RowNames, page.Total = nil, nil, 200
	for range 10 {
		page.Rows = append(page.Rows, g.page.Rows...)
	}
	f.tab.receivePage(&page, g.request)
	g.acceptArrivedPage(f.tab, i18n.English)
	d := f.driver(t)
	g.state.Scroll.ScrollTo(g.rowHeight() * 30)
	analysisPaint(t, d)
	top := g.scrollTopRow()
	if top <= 0 {
		t.Fatal("viewport did not scroll")
	}
	clickGridHeaderWith(t, d, g, 5, ui.Primary)
	clickGridHeaderWith(t, d, g, 2, ui.Primary)
	clickGridHeaderWith(t, d, g, 4, ui.Primary|ui.Shift)
	if g.scrollTopRow() != top || g.cells.order == nil || !slices.Equal(g.cells.order.columns, []int{2, 4, 5}) || g.selected.Len() != 100 || len(f.sent) != 0 {
		t.Fatalf("additive range moved the viewport or read another page: top=%d, selection=%+v, rows=%d, requests=%d", g.scrollTopRow(), g.cells.order, g.selected.Len(), len(f.sent))
	}
	// A later append must not silently expand the selection or its export.
	extended := page
	extended.Rows = append(slices.Clone(page.Rows), page.Rows[0])
	f.tab.acceptScrollWindow(&extended, make([][]string, len(extended.Rows)))
	analysisPaint(t, d)
	if g.selected.Len() != 100 || g.selected.Has(100) || len(g.selectedFields().rows) != 100 {
		t.Fatal("the appended row changed the accepted selection")
	}
}

func TestScienceGridHeaderRows(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	first := *g.page
	first.Rows = g.page.Rows[:1]
	first.RowNames = g.page.RowNames[:1]
	first.Total = 200
	g.accept(&first, g.request, g.language)
	g.syncFrozenColumns()
	g.selectHeaderColumns(1, ui.Primary)
	g.selectHeaderColumns(4, ui.Primary)
	if raw, err := g.selectionTSV(); err != nil || raw != "Lyon\tapproved" || g.active == g.cells.anchorColumn {
		t.Fatalf("one-row multi-column selection %q %v", raw, err)
	}
	g.viewport = 820
	scope := i18n.SharedFormat(g.language, "desktop.science.grid.headers.scope", map[string]string{"rows": "1", "columns": "2"})
	if got := g.selectionLabel(); got != scope {
		t.Fatalf("selection scope %q, want %q", got, scope)
	}
	g.suppressedConstants = []int{31}
	g.syncFrozenColumns()
	if g.selectHeaderColumns(6, ui.Shift) {
		t.Fatal("invisible anchor allowed a new range")
	}
	g.suppressedConstants = nil
	g.syncFrozenColumns()
	part := *g.page
	part.Offset = 1
	f.tab.acceptScrollWindow(&part, make([][]string, 1))
	if !g.selectionDropped || g.selected.Len() != 0 {
		t.Fatal("evicted header selection was silently extended")
	}
	g.stale = true
	if g.selectHeaderColumns(1, ui.Primary) {
		t.Fatal("stale grid accepted input")
	}
}
