package workbench

import (
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func projectedPinGrid(lang i18n.Language, dark bool) *analysisGrid {
	f := pinAnalysisGrid(lang, dark)
	g := &f.tab.grid
	original := g.page
	original.PinVersion = 1
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	page := *original
	page.ColumnOffset = 60
	page.Columns = []datasession.Column{{Name: "note", Type: "character"}, {Name: "n", Type: "integer"}}
	page.Rows = make([][]*string, len(original.Rows))
	page.PinColumns = []datasession.PinValues{
		{Column: 34, Field: original.Columns[3]},
		{Column: 32, Field: original.Columns[1]},
	}
	for i, row := range original.Rows {
		page.Rows[i] = []*string{row[0], row[2]}
		for j, source := range []int{3, 1} {
			page.PinColumns[j].Values = append(page.PinColumns[j].Values, row[source])
		}
	}
	// The new read has different values from the window in which the
	// fields were pinned. No cache of the old cells may be used.
	changed := "confirmed"
	page.PinColumns[0].Values[0] = &changed
	page.PinColumns[1].Values[0] = nil
	req := g.request
	req.ColumnOffset = 60
	req.ColumnLimit = 2
	f.tab.receivePage(&page, req)
	g.acceptArrivedPage(f.tab, lang)
	g.widths = []float32{0, 125, 125, 125, 125}
	return f
}

func TestScienceGridProjectionRequest(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenColumn(4)
	g.toggleFrozenColumn(2)
	req := g.request
	req.ColumnOffset = 60
	g.addColumnPins(&req)
	if req.PinColumns != nil {
		t.Fatal("legacy bridge received extra columns")
	}
	g.page.PinVersion = 1
	for _, op := range []string{"table", "refreshTable"} {
		req.Op = op
		g.addColumnPins(&req)
		if !slices.Equal(req.PinColumns, []datasession.PinRequest{{Column: 34, Field: g.page.Columns[3]}, {Column: 32, Field: g.page.Columns[1]}}) {
			t.Fatalf("missing identity in %s: %+v", op, req.PinColumns)
		}
	}
	req.ColumnOffset = 32
	g.addColumnPins(&req)
	if len(req.PinColumns) != 1 || req.PinColumns[0].Column != 32 {
		t.Fatalf("repeated on-page column %+v", req.PinColumns)
	}
	for _, edit := range []func(*datasession.Request){
		func(r *datasession.Request) { r.Name = "another" },
		func(r *datasession.Request) { r.PreviewID = "stale" },
		func(r *datasession.Request) { r.Op = "schema" },
		func(r *datasession.Request) { r.ExportWindow = true },
		func(r *datasession.Request) { r.ExportStart = true },
	} {
		other := req
		edit(&other)
		g.addColumnPins(&other)
		if other.PinColumns != nil {
			t.Fatalf("pins leaked to %+v", other)
		}
	}
	huge := strings.Repeat("x", 33000)
	g.pins = append(g.pins, gridColumnPin{70, datasession.Column{Name: huge}})
	for i := range 35 {
		g.pins = append(g.pins, gridColumnPin{100 + i, datasession.Column{Name: "a"}})
	}
	g.addColumnPins(&req)
	if len(req.PinColumns) != 32 || req.PinColumns[1].Column != 100 {
		t.Fatal("unbounded or lost a valid reference after an oversized field")
	}
}

func TestScienceGridProjectionSelection(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	g.toggleFrozenRow(1)
	g.export.includeRowNames = true
	d := f.driver(t)
	if !slices.Equal(g.display, []int{0, 3, 4, 1, 2}) || g.fixedCount != 2 || g.Cell(0, 3) != "confirmed" || g.Cell(0, 4) != g.missing || g.Cell(0, 1) != "Lyon" {
		t.Fatalf("references %v / %v", g.pinLocals, g.display)
	}
	if g.headings[3].reference != "#34" || g.headings[4].reference != "#32" || g.headings[1].reference != "" {
		t.Fatalf("ambiguous reference headers %q %q %q", g.headings[3].reference, g.headings[4].reference, g.headings[1].reference)
	}
	a, _ := g.cellRect(0, 3)
	b, _ := g.cellRect(0, 1)
	from, to := center(a), center(b)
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
	if actual, err := g.selectionTSV(); err != nil || actual != "case-1\tconfirmed\t\tLyon" {
		t.Fatalf("selection %q %v", actual, err)
	}
	selected := g.selectedFields()
	if got := selected.rangeLabel(g.language); !strings.Contains(got, "34, 32, 61") {
		t.Fatalf("wrong ordinals %q", got)
	}
	plan := g.planLocal(gridExportPlan{}, selected, true, false, ',')
	if plan.preview != "row.names,note,note,note\ncase-1,confirmed,,Lyon\n" || !slices.Equal(plan.checks, []gridExportCheck{{34, "note"}, {32, "note"}, {61, "note"}}) {
		t.Fatalf("duplicate headers: %q %+v", plan.preview, plan.checks)
	}
	if !g.aggregate.sync(g) || !slices.Equal(g.aggregate.columns, []int{3, 4, 1}) {
		t.Fatalf("aggregate %+v", g.aggregate)
	}
	tr := g.captureTranspose()
	if !tr.on || len(tr.lines) != 3 || tr.lines[0].values[0] != "confirmed" || !tr.lines[1].missing[0] || tr.lines[2].values[0] != "Lyon" {
		t.Fatalf("transpose %+v", tr)
	}
	g.openComparison()
	if len(g.compare.cells) != 3 || g.compare.cells[1].raw != nil || *g.compare.cells[0].raw != "confirmed" {
		t.Fatalf("comparison %+v", g.compare.cells)
	}
	g.compare = gridCompare{}
	g.startCells(0, 3, true)
	g.showDetail()
	analysisPaint(t, d)
	if value, ok := g.currentCell(); !ok || value != "confirmed" || len(g.recordFields("#34")) != 1 || !g.recordFields("#34")[0].Loaded {
		t.Fatalf("record %q %+v", value, g.recordFields("#34"))
	}
	g.closeDetail()
	analysisPaint(t, d)
	g.toggleFrozenColumn(3)
	analysisPaint(t, d)
	if g.selected.Len() != 0 || g.columnShown(3) || g.active != 0 || len(f.sent) != 0 {
		t.Fatalf("discarded reference stayed active %+v", g.cells)
	}
	g.selectGridRow(0)
	if actual, err := g.selectionTSV(); err != nil || actual != "case-1\tLyon\t2016" {
		t.Fatalf("whole row repeated reference fields %q %v", actual, err)
	}
	if text, err := selected.tsv(); err != nil || text != "case-1\tconfirmed\t\tLyon" {
		t.Fatalf("snapshot changed %q %v", text, err)
	}
	header, _ := g.headerRect(4)
	if err := d.Click(header.X+18, center(header).Y); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if len(f.sent) != 1 || f.sent[0].Op != "table" || f.sent[0].ColumnOffset != 31 || f.sent[0].SortColumn != 0 {
		t.Fatalf("jump %+v", f.sent)
	}
}

func TestScienceGridProjectionFind(t *testing.T) {
	f := projectedPinGrid(i18n.English, false)
	g := &f.tab.grid
	find := func() {
		g.toggleFind()
		g.find.field.SetText("confirmed")
		g.updateFind()
	}
	find()
	if matched, current := g.findHit(0, 3); !matched || !current || g.find.total != 1 || g.find.location != "Row 1 · Column 34" {
		t.Fatalf("find missed reference field: %q", g.find.location)
	}
	if got, err := g.selectionTSV(); err != nil || got != "confirmed" {
		t.Fatalf("find copied wrong reference: %q %v", got, err)
	}
	g.catalog.columns = make([]datasession.Column, g.page.TotalColumns)
	copy(g.catalog.columns[g.page.ColumnOffset:], g.page.Columns)
	for _, pin := range g.page.PinColumns {
		g.catalog.columns[pin.Column-1] = pin.Field
	}
	if picked := g.overview.filter(g, true); picked != 33 {
		t.Fatalf("overview picked column %d for reference #34", picked+1)
	}
	if fields := g.recordFields("#34"); len(fields) != 1 || fields[0].Value != "confirmed" || fields[0].Local != 3 {
		t.Fatalf("record search missed a loaded reference: %+v", fields)
	}
	g.toggleFrozenColumn(3)
	if fields := g.recordFields("#34"); len(fields) != 1 || fields[0].Loaded {
		t.Fatalf("unpinning left old values in the record search: %+v", fields)
	}
	if g.find.open || g.active == 3 {
		t.Fatal("unpinning left stale search results")
	}
	find()
	if g.find.total != 0 {
		t.Fatal("find kept an inactive reference")
	}
}

func TestScienceGridProjectionHeading(t *testing.T) {
	f := pinAnalysisGrid(i18n.English, false)
	g := &f.tab.grid
	original := g.page
	original.PinVersion = 1
	original.Columns[4].Label = "Follow-up"
	g.toggleFrozenColumn(5)
	g.setDisplayDigits(5, 2)
	page := *original
	page.ColumnOffset = 60
	page.Columns = original.Columns[:1]
	page.Rows = make([][]*string, len(original.Rows))
	item := datasession.PinValues{Column: 35, Field: original.Columns[4]}
	for i, row := range original.Rows {
		page.Rows[i] = row[:1]
		item.Values = append(item.Values, row[4])
	}
	page.PinColumns = []datasession.PinValues{item}
	req := g.request
	req.ColumnOffset, req.ColumnLimit, req.SortColumn = 60, 1, 35
	f.tab.receivePage(&page, req)
	g.acceptArrivedPage(f.tab, i18n.English)
	d := f.driver(t)
	if !g.hasColumnLabels() || g.headings[2].direction != gfx.SortAscending || g.Cell(0, 2) != "74.00" {
		t.Fatalf("lost projected field metadata or formatting: %+v %q", g.headings[2], g.Cell(0, 2))
	}
	g.startCells(0, 2, false)
	if got, err := g.selectionTSV(); err != nil || got != "74" {
		t.Fatalf("display format changed the raw reference: %q %v", got, err)
	}
	g.toggleFrozenColumn(2)
	analysisPaint(t, d)
	if g.hasColumnLabels() {
		t.Fatal("unpinning left an empty header line")
	}
}

func TestScienceGridProjectionScroll(t *testing.T) {
	f := projectedPinGrid(i18n.Chinese, true)
	g := &f.tab.grid
	old := g.page
	next := *old
	next.Offset = 2
	next.Rows = next.Rows[2:]
	next.PinColumns = slices.Clone(old.PinColumns)
	for i := range next.PinColumns {
		next.PinColumns[i].Values = slices.Clone(old.PinColumns[i].Values[2:])
	}
	pins := mergeGridPins(old, &next, 1, 8)
	if len(pins) != 2 || len(pins[0].Values) != 7 || *pins[0].Values[0] != "approved" || !sameGridPinOverlap(old, &next, 2, 8) {
		t.Fatalf("projection overlap %+v", pins)
	}
	changed := "overwritten"
	next.PinColumns[0].Values[0] = &changed
	if sameGridPinOverlap(old, &next, 2, 8) {
		t.Fatal("same-size replacement reused old reference values")
	}
	next.PinColumns = nil
	if mergeGridPins(old, &next, 1, 8) != nil {
		t.Fatal("a partial read must not fill from history")
	}
	d := f.driver(t)
	g.startCells(2, 3, false)
	next = *old
	next.PinColumns = nil
	f.tab.acceptScrollWindow(&next, nil)
	analysisPaint(t, d)
	if len(g.columns) != 3 || g.fixedCount != 0 || g.selected.Len() != 0 || !strings.Contains(g.pinWarning, "#34") || g.Cell(0, 1) != "Lyon" {
		t.Fatalf("missing projection still painted: %v %q", g.display, g.pinWarning)
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.context.unfreezeAllColumns"))
	if len(g.pins) != 0 || g.pinWarning != "" || len(f.sent) != 0 {
		t.Fatal("missing projection forced a retry")
	}
}
