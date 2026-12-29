package workbench

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func nestedAnalysisGrid(t *testing.T, lang i18n.Language, dark bool) *analysisGrid {
	t.Helper()
	var page datasession.Table
	const wire = `{"name":"patients","queryVersion":1,"drillToken":"snapshot-a","total":3,"totalColumns":3,"columnOffset":1,
	"columns":[{"name":"id","type":"integer"},{"name":"visits","type":"AsIs","nested":true}],
	"rows":[["11","list [3]"],["8","NULL"],["2","list [2]"]],"sourceRows":[11,8,2],
	"cellDetails":[{"row":1,"column":2,"text":"list [3]\\n  visit = data.frame [120 × 2]\\n  visit = data.frame [3 × 2]","drillKind":"list"}]}`
	if err := json.Unmarshal([]byte(wire), &page); err != nil {
		t.Fatal(err)
	}
	req := datasession.Request{Op: "table", Name: page.Name, ColumnOffset: 1, ColumnLimit: 2, SortColumn: 2, Descending: true, Filters: []datasession.Filter{{Column: 2, Op: "ge", Value: "2"}}}
	f := newAnalysisGrid(&page, req, lang, dark)
	g := &f.tab.grid
	g.startCells(0, 2, false)
	g.showDetail()
	return f
}

func gridDrillDirectory() *datasession.TableDrill {
	return &datasession.TableDrill{Kind: "list", Total: 3, Items: []datasession.DrillItem{
		{Index: 1, Name: "visit", Kind: "data.frame", Preview: "data.frame [120 × 2]"},
		{Index: 2, Name: "visit", Kind: "data.frame", Preview: "data.frame [3 × 2]"},
		{Index: 3, Name: "site", Preview: `"Palo Alto"`},
	}}
}

func gridDrillFrame(offset int) *datasession.TableDrill {
	page := &datasession.Table{Name: "data.frame", Total: 120, Offset: offset, TotalColumns: 2,
		Columns: []datasession.Column{{Name: "day", Type: "integer"}, {Name: "observations", Type: "list", Nested: true}}}
	for i := offset; i < min(120, offset+gridDrillRows); i++ {
		day := strconv.Itoa(i + 1)
		child := "matrix [3 × 2]"
		page.Rows = append(page.Rows, []*string{&day, &child})
		page.SourceRows = append(page.SourceRows, i+1)
		page.CellDetails = append(page.CellDetails, datasession.CellDetail{Row: i - offset + 1, Column: 2, DrillKind: "matrix"})
	}
	return &datasession.TableDrill{Kind: "data.frame", Table: page}
}

func namedGridDrillFrame(offset int) *datasession.TableDrill {
	data := gridDrillFrame(offset)
	data.Table.Columns[0].Label = "Day after dose"
	data.Table.Columns[0].Format = "4."
	data.Table.Columns[1].Label = "检测结果与采样记录"
	for _, position := range data.Table.SourceRows {
		data.Table.RowNames = append(data.Table.RowNames, "Visit-"+strconv.Itoa(position))
	}
	data.Table.RowNames[1] = "Patient\tA / 复查血压与脉搏记录"
	return data
}

func gridDrillReply(t *testing.T, f *analysisGrid, d *app.Driver, data *datasession.TableDrill) {
	t.Helper()
	if len(f.sent) == 0 {
		t.Fatal("no nested data request")
	}
	req := f.sent[len(f.sent)-1]
	if req.Op != "tableDrill" || req.Name != f.tab.page.Name || req.DrillToken != f.tab.page.DrillToken || req.DrillSerial == 0 ||
		req.Code != "" || len(req.ObjectPath) != 0 || len(req.Filters) != 0 || !req.StableOnly || !req.Silent {
		t.Fatalf("not an isolated source read: %+v", req)
	}
	data.Token, data.Path = req.DrillToken, req.DrillPath
	reply, err := json.Marshal(datasession.Response{OK: true, Drill: data})
	if err != nil {
		t.Fatal(err)
	}
	f.reply(t, d, string(reply))
	if f.tab.grid.drill == nil || f.tab.grid.drill.answer == nil || f.tab.grid.drill.failed {
		t.Fatalf("nested page refused: %+v", req)
	}
}

func TestScienceGridDrillNavigation(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	lang := g.language
	query := gridQuerySnapshot(g.request)
	page := g.page
	top := g.state.Scroll.Offset
	root := datasession.DrillStep{Row: 11, Column: 3}
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.drill.open"))
	if len(f.sent) != 1 || !slices.Equal(f.sent[0].DrillPath, []datasession.DrillStep{root}) {
		t.Fatalf("wrong source path %+v", f.sent)
	}
	gridDrillReply(t, f, d, gridDrillDirectory())
	analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.drill.item", map[string]string{"index": "1"}))
	first := []datasession.DrillStep{root, {Index: 1}}
	if len(f.sent) != 2 || !slices.Equal(f.sent[1].DrillPath, first) {
		t.Fatal("duplicate field names did not use positions")
	}
	gridDrillReply(t, f, d, gridDrillFrame(0))
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.nextRows"))
	if len(f.sent) != 3 || f.sent[2].Offset != 50 || !slices.Equal(f.sent[2].DrillPath, first) {
		t.Fatal("paging changed the path")
	}
	gridDrillReply(t, f, d, namedGridDrillFrame(50))
	visible := func() bool {
		for _, text := range d.Snapshot().Texts {
			if text.Value == "51  Visit-51" {
				return true
			}
		}
		return false
	}
	if !visible() || g.drill.rows.Label(0) != "51  Visit-51" || g.drill.rows.Label(1) != "52  Patient⇥A / 复查血压与脉搏记录" {
		t.Fatal("missing child row name or source position")
	}
	g.hideRowNames = true
	analysisPaint(t, d)
	if visible() || g.drill.rows.Label(0) != "51" {
		t.Fatal("hidden row name still shown")
	}
	g.hideRowNames = false
	analysisPaint(t, d)
	analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.drill.cell", map[string]string{"row": "51", "column": "2"}))
	third := append(slices.Clone(first), datasession.DrillStep{Row: 51, Column: 2})
	if len(f.sent) != 4 || f.sent[3].Offset != 0 || !slices.Equal(f.sent[3].DrillPath, third) {
		t.Fatal("a deeper cell used a local or root row")
	}
	n := "4"
	gridDrillReply(t, f, d, &datasession.TableDrill{Kind: "matrix", Table: &datasession.Table{Name: "matrix", Total: 1, TotalColumns: 1, SourceRows: []int{1}, Rows: [][]*string{{&n}}, Columns: []datasession.Column{{Type: "integer"}}}})
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.drill.back"))
	if len(f.sent) != 5 || f.sent[4].Offset != 50 || !slices.Equal(f.sent[4].DrillPath, first) || g.drill.answer != nil {
		t.Fatal("back used an unverified cached page")
	}
	gridDrillReply(t, f, d, gridDrillFrame(50))
	analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.drill.back"))
	gridDrillReply(t, f, d, gridDrillDirectory())
	analysisClick(t, d, i18n.Shared(lang, "ui.close"))
	if g.drill != nil || len(f.sent) != 6 || g.page != page || !sameGridQuery(query, g.request) || g.active != 2 || g.currentRow() != 0 || g.state.Scroll.Offset != top {
		t.Fatal("closing the nested view disturbed the parent grid")
	}
}

func TestScienceGridDrillIdentity(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g, a := &f.tab.grid, f.app
	p := a.project
	target, ok := a.gridDrillTarget(g, 0, 2)
	if !ok {
		t.Fatal("no safe directory entry")
	}
	if _, ok := a.gridDrillTarget(g, 1, 2); ok {
		t.Fatal("ordinary cell with no verified subtable was accepted")
	}
	start := func() datasession.Request {
		t.Helper()
		var req datasession.Request
		a.openGridDrill(g, target, func(r datasession.Request) { req = r })
		if req.DrillSerial == 0 {
			t.Fatal("no source read was sent")
		}
		return req
	}
	req := start()
	reply := gridDrillDirectory()
	reply.Token, reply.Path = req.DrillToken, req.DrillPath
	result := datasession.Response{OK: true, Drill: reply}
	g.drill.open = false
	a.receiveGridDrill(p, f.tab, req, result)
	if g.drill.answer != nil {
		t.Fatal("late result reopened the modal")
	}
	next := start()
	a.receiveGridDrill(p, f.tab, req, result)
	if g.drill.answer != nil || g.drill.serial != next.DrillSerial {
		t.Fatal("old request consumed the current answer")
	}
	reply.Path = []datasession.DrillStep{{Row: 1, Column: 3}}
	a.receiveGridDrill(p, f.tab, next, result)
	if !g.drill.failed || g.drill.answer != nil {
		t.Fatal("accepted an unrelated path")
	}
	req = start()
	reply.Path = req.DrillPath
	p.science.rGeneration++
	a.receiveGridDrill(p, f.tab, req, result)
	if g.drill.answer != nil {
		t.Fatal("a restarted kernel returned an old source")
	}
	p.science.rGeneration--
	req = start()
	p.science.client = new(datasession.Client)
	a.receiveGridDrill(p, f.tab, req, result)
	if g.drill.answer != nil {
		t.Fatal("a replaced kernel returned an old source")
	}
	f.tab.markStale()
	if _, ok := a.gridDrillTarget(g, 0, 2); ok {
		t.Fatal("a stale table retained a drill target")
	}
}

func TestScienceGridDrillUnverified(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := nestedAnalysisGrid(t, lang, lang == i18n.Chinese)
		g := &f.tab.grid
		g.page.CellDetails[0].DrillKind = gridDrillUnverified
		if lang == i18n.Chinese {
			g.page.DrillToken = ""
		}
		g.detail.structures, g.detail.drillKinds = nil, nil
		d := f.driver(t)
		if _, ok := f.app.gridDrillTarget(g, 0, 2); ok || !g.drillUnverified(0, 2) || g.drillUnverified(1, 2) {
			t.Fatal("a preview without a matching source was actionable or marked the wrong cell")
		}
		var text strings.Builder
		for _, line := range d.Snapshot().Texts {
			text.WriteString(line.Value)
		}
		hint := i18n.Shared(lang, "desktop.science.grid.drill.unverified")
		compact := func(s string) string { return strings.Join(strings.Fields(s), "") }
		if hint == "" || !strings.Contains(compact(text.String()), compact(hint)) || len(f.sent) != 0 {
			t.Fatalf("missing reason for blocked source, got %q", text.String())
		}
	}
}

func TestScienceGridDrillHeadings(t *testing.T) {
	f := nestedAnalysisGrid(t, i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.drill.open"))
	gridDrillReply(t, f, d, gridDrillDirectory())
	analysisClick(t, d, i18n.SharedFormat(g.language, "desktop.science.grid.drill.item", map[string]string{"index": "1"}))
	data := namedGridDrillFrame(0)
	data.Table.Columns[1].Name = "day"
	gridDrillReply(t, f, d, data)
	var fullHeight float32
	for _, mode := range []gridHeaderMode{gridHeaderBoth, gridHeaderNames, gridHeaderLabels} {
		g.setHeaderMode(mode)
		analysisPaint(t, d)
		first, second := "#1  day", "#2  day"
		if mode == gridHeaderLabels {
			first, second = "Day after dose", "检测结果与采样记录"
		}
		a, b := gridScrollHit(t, d, first), gridScrollHit(t, d, second)
		if a.Role != gfx.RoleColumnHeader || b.Role != gfx.RoleColumnHeader || a.Bounds.Right() > b.Bounds.X ||
			!strings.Contains(a.Hint, "Day after dose") || !strings.Contains(a.Description, "integer") ||
			!strings.Contains(a.Description, "4.") || !strings.Contains(b.Description, "检测结果与采样记录") || !strings.Contains(b.Hint, "list") {
			t.Fatalf("missing or overlapping child headers %v: %+v %+v", mode, a, b)
		}
		if mode == gridHeaderBoth {
			fullHeight = a.Bounds.Height
		} else if a.Bounds.Height >= fullHeight {
			t.Fatal("one-line child heading did not reclaim vertical space")
		}
	}
	if len(f.sent) != 2 || g.drill == nil || g.drill.current().step.Index != 1 {
		t.Fatal("a display change reloaded or navigated the child")
	}
}
