package workbench

import (
	"os"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceGridDrillRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs the nested grid against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: `
    patients <- data.frame(group="A", id=c(3,1,2))
    visit <- data.frame(day=1:120, row.names=paste0("周",1:120))
    visit$observations <- I(lapply(1:120, function(n) matrix(c(n,n+1),nrow=1,dimnames=list(paste0("标本",n),NULL))))
    visit$date <- as.Date("2024-01-01") + 0:119
    visit$time <- as.POSIXct("2024-01-01",tz="UTC") + (0:119)*86400
    attr(visit, "variable.labels") <- c("Day", "Samples", "Visit date", "Visit time")
    attr(visit$date, "label") <- "访视日期"
    attr(visit$date, "format.sas") <- "DATE9."
    patients$visits <- I(list(list(),list(visit=visit, visit=data.frame(day=3:1)),list()))
    class(patients) <- c("tbl_df", "tbl", "data.frame")`})
	h.settleChain()
	req := datasession.Request{Op: "table", Name: "patients", SortColumn: 2, ColumnOffset: 1, ColumnLimit: 2,
		Filters: []datasession.Filter{{Column: 2, Op: "le", Value: "2"}}}
	a.sendScience(p, req)
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 2 || len(tab.page.SourceRows) != 2 || tab.page.SourceRows[0] != 2 {
		t.Fatalf("sorted table did not open: %s", p.science.console)
	}
	g := &tab.grid
	original := g.page
	level, ok := a.gridDrillTarget(g, 0, 2)
	if !ok || level.step.Row != 2 || level.step.Column != 3 {
		t.Fatalf("no verified source cell: %+v", g.page)
	}
	send := func(r datasession.Request) { a.postGridDrill(p, tab, r) }
	settle := func(kind string) *datasession.TableDrill {
		t.Helper()
		h.settleChain()
		if p.science.busy || tab.page != original || g.page != original || p.science.tables.recent != tab ||
			g.drill == nil || g.drill.failed || g.drill.answer == nil || g.drill.answer.Kind != kind {
			t.Fatalf("failed nested %s or replaced parent: %+v %s", kind, g.drill, p.science.console)
		}
		return g.drill.answer
	}
	a.openGridDrill(g, level, send)
	dir := settle("list")
	if len(dir.Items) != 2 || dir.Items[0].Name != "visit" || dir.Items[1].Name != "visit" {
		t.Fatal("duplicate field names were merged")
	}
	g.drill.enter(datasession.DrillStep{Index: 1}, send)
	if data := settle("data.frame"); data.Table.Total != 120 {
		t.Fatal("wrong duplicate field opened")
	}
	g.drill.drillPage(false, 50, send)
	data := settle("data.frame")
	if data.Table.Offset != 50 || *data.Table.Rows[0][0] != "51" || g.drillRowTitle(data.Table, 0) != "51  周51" {
		t.Fatal("child row 51 missing")
	}
	if len(data.Table.Columns) != 4 || data.Table.Columns[2].Type != "Date" || data.Table.Columns[3].Type != "POSIXct" ||
		*data.Table.Rows[0][2] != "2024-02-20" || *data.Table.Rows[0][3] != "2024-02-20 00:00:00" {
		t.Fatal("child row 51 changed calendar date or lost midnight")
	}
	if data.Table.Columns[2].Label != "访视日期" || data.Table.Columns[2].Format != "DATE9." ||
		data.Table.Columns[3].Label != "Visit time" || data.Table.Columns[3].TimeZone != "UTC" {
		t.Fatal("child field metadata changed after paging")
	}
	g.drill.enter(datasession.DrillStep{Row: 51, Column: 2}, send)
	leaf := settle("matrix")
	if *leaf.Table.Rows[0][1] != "52" || g.drillRowTitle(leaf.Table, 0) != "1  标本51" {
		t.Fatal("matrix lost the selected row")
	}
	g.drill.back(send)
	if previous := settle("data.frame"); previous.Table.Offset != 50 || g.drillRowTitle(previous.Table, 0) != "51  周51" {
		t.Fatal("back lost the nested page")
	}
	g.drill.back(send)
	settle("list")
	g.drill.enter(datasession.DrillStep{Index: 2}, send)
	if sibling := settle("data.frame"); sibling.Table.Total != 3 || *sibling.Table.Rows[0][0] != "3" || g.drillRowTitle(sibling.Table, 0) != "1" {
		t.Fatal("sibling position was ignored")
	}
	a.sendScience(p, datasession.Request{Op: "execute", Code: "rm(patients)"})
	h.settleChain()
	if !g.stale || g.drill != nil && g.drill.open {
		t.Fatal("removing the root retained a live child")
	}
}
