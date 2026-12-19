package workbench

import (
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridDrillCellMenu(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g := &f.tab.grid
	g.inspecting = false
	g.startCells(1, 1, false)
	d := f.driver(t)
	rect, ok := g.state.CellRect(0, 2)
	if !ok {
		t.Fatal("list cell is not visible")
	}
	point := center(rect)
	if err := d.ClickButton(point.X, point.Y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.drill.open"))
	want := []datasession.DrillStep{{Row: 11, Column: 3}}
	if len(f.sent) != 1 || !slices.Equal(f.sent[0].DrillPath, want) {
		t.Fatalf("menu did not address the clicked source cell: %+v", f.sent)
	}
	gridDrillReply(t, f, d, gridDrillDirectory())
	analysisClick(t, d, i18n.Shared(g.language, "ui.close"))
	if g.drill != nil || g.inspecting {
		t.Fatal("closing the menu drill changed the inspector")
	}
}

func TestScienceGridDrillSourceBounds(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g := &f.tab.grid
	total := 10
	g.page.SourceTotal = &total
	if _, ok := f.app.gridDrillTarget(g, 0, 2); ok {
		t.Fatal("source row exceeds the parent length")
	}
	total = 11
	if _, ok := f.app.gridDrillTarget(g, 0, 2); !ok {
		t.Fatal("the last valid parent row was rejected")
	}
	full := g.page.Rows[0]
	g.page.Rows[0] = g.page.Rows[0][:1]
	if _, ok := f.app.gridDrillTarget(g, 0, 2); ok {
		t.Fatal("an absent column was addressed by metadata alone")
	}
	g.page.Rows[0] = full
	g.page.SourceRows = nil
	if _, ok := f.app.gridDrillTarget(g, 0, 2); ok {
		t.Fatal("a missing source position was inferred from the row label")
	}
}

func TestScienceGridDrillScroll(t *testing.T) {
	a := nestedAnalysisGrid(t, i18n.English, false).app
	tab := newGridScrollTab(0)
	g := &tab.grid
	annotate := func(p *datasession.Table) {
		p.DrillToken = "patient-snapshot"
		p.SourceRows = make([]int, len(p.Rows))
		for i := range p.Rows {
			p.SourceRows[i] = 1000 - (p.Offset + i)
		}
		if p.Offset == 0 {
			p.CellDetails[0].DrillKind = "list"
		} else {
			p.CellDetails[2].DrillKind = "matrix"
		}
	}
	annotate(g.page)
	if level, ok := a.gridDrillTarget(g, 0, 2); !ok || level.kind != "list" {
		t.Fatal("initial source was unavailable")
	}
	read := func(offset int, token string) {
		t.Helper()
		g.state.Scroll.Offset = float32(g.Len()-6)*g.rowHeight() + 7
		req := requireGridScroll(t, g, offset)
		page := gridScrollRows(req.Offset, req.Limit)
		annotate(page)
		page.DrillToken = token
		tab.receiveScrollRows(req, datasession.Response{OK: true, Table: page})
	}
	for _, offset := range []int{30, 60, 90} {
		read(offset, "patient-snapshot")
	}
	if _, ok := a.gridDrillTarget(g, 0, 2); ok || g.page.Offset != 30 {
		t.Fatal("evicted cell retained a drill target")
	}
	level, ok := a.gridDrillTarget(g, 2, 2)
	if !ok || level.kind != "matrix" || level.step.Row != 968 || level.step.Column != 4 {
		t.Fatalf("lost source after eviction: %+v", level)
	}
	read(120, "another-snapshot")
	if _, ok := a.gridDrillTarget(g, 2, 2); ok || !g.stale {
		t.Fatal("mixed roots of adjacent windows")
	}
}

func TestScienceGridDrillColumns(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	d := f.driver(t)
	lang := f.tab.grid.language
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.drill.open"))
	gridDrillReply(t, f, d, gridDrillDirectory())
	analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.drill.item", map[string]string{"index": "2"}))
	if len(f.sent) != 2 || f.sent[1].ColumnLimit <= 0 {
		t.Fatal("missing first column page")
	}
	limit := f.sent[1].ColumnLimit
	part := func(start, n int) *datasession.TableDrill {
		p := &datasession.Table{
			Name: "data.frame", SourceRows: []int{1}, Total: 1,
			ColumnOffset: start, TotalColumns: limit + 1, Columns: make([]datasession.Column, n),
			Rows: [][]*string{make([]*string, n)},
		}
		for i := range p.Columns {
			p.Columns[i] = datasession.Column{Name: "samples", Type: "list", Nested: true}
		}
		if start > 0 {
			label := "list [2]"
			p.Rows[0][0] = &label
			p.CellDetails = []datasession.CellDetail{{Row: 1, Column: 1, DrillKind: "list"}}
		}
		return &datasession.TableDrill{Kind: "data.frame", Table: p}
	}
	gridDrillReply(t, f, d, part(0, limit))
	// The parent grid has a disabled button with the same accessible name.
	gridFindClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.nextColumns"))
	if len(f.sent) != 3 || f.sent[2].ColumnOffset != limit || !slices.Equal(f.sent[2].DrillPath, f.sent[1].DrillPath) {
		t.Fatal("changing columns lost the current path")
	}
	gridDrillReply(t, f, d, part(limit, 1))
	analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.drill.cell", map[string]string{"row": "1", "column": strconv.Itoa(limit + 1)}))
	want := []datasession.DrillStep{{Row: 11, Column: 3}, {Index: 2}, {Row: 1, Column: limit + 1}}
	if len(f.sent) != 4 || f.sent[3].ColumnOffset != 0 || !slices.Equal(f.sent[3].DrillPath, want) {
		t.Fatalf("wrong column on the second page: %+v", f.sent)
	}
	f.reply(t, d, `{"ok":false,"error":"unsupported"}`)
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.drill.back"))
	if len(f.sent) != 5 || f.sent[4].ColumnOffset != limit || !slices.Equal(f.sent[4].DrillPath, want[:2]) {
		t.Fatal("return after a failed read lost the verified column window")
	}
	gridDrillReply(t, f, d, part(limit, 1))
}
