package workbench

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func findPageAt(offset int) *datasession.Table {
	p := gridFindData(8)
	p.Offset, p.Total, p.ColumnOffset, p.TotalColumns, p.QueryVersion = offset, 840, 30, 35, 1
	// Duplicate field names and an earlier matching field must not change
	// the search scope when returning to the same columns on another page.
	p.Columns[1].Name = p.Columns[2].Name
	p.Rows[0][1] = new("East")
	if offset != 0 {
		for i := range p.Rows {
			p.Rows[i][2] = new("east")
		}
		p.Rows[3][2] = new("East Bay")
		if offset == 8 {
			p.Rows[5][2] = new("East")
		}
	}
	return p
}

func pageFindFixture(lang i18n.Language, sas bool) *analysisGrid {
	p := findPageAt(0)
	f := newAnalysisGrid(p, datasession.Request{Op: "table", Name: p.Name, Limit: 8, ColumnOffset: 30, ColumnLimit: 5, SortColumn: 31, Descending: true}, lang, sas)
	if sas {
		f.app.project.science.provider = &integrations.SAS
	}
	f.tab.grid.startCells(2, 2, false)
	f.tab.grid.extendCells(5, 3)
	return f
}

func startPageFind(t *testing.T, f *analysisGrid, d *app.Driver) {
	t.Helper()
	g := &f.tab.grid
	analysisPaint(t, d)
	for _, name := range []string{"desktop.science.grid.find.toggle", "desktop.science.grid.find.startOnly", "desktop.editorFind.case", "desktop.science.grid.find.whole", "desktop.editorFind.regex"} {
		analysisClick(t, d, i18n.Shared(g.language, name))
	}
	if err := d.Type("E.st"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, d, g)
	if g.find.total != 4 || g.find.startColumn != 3 || g.currentRow() != 0 || g.active != 3 {
		t.Fatal("initial search did not respect its scope")
	}
}

func acceptPageFind(t *testing.T, f *analysisGrid, d *app.Driver, offset int) {
	t.Helper()
	g := &f.tab.grid
	if len(f.sent) != 1 || f.sent[0].Offset != offset || f.sent[0].GridFindToken == 0 {
		t.Fatalf("expected one manual request at %d: %+v", offset, f.sent)
	}
	req := f.sent[0]
	f.sent = nil
	plain := req
	plain.GridFindToken = 0
	sent, err := json.Marshal(req)
	want, err2 := json.Marshal(plain)
	if err != nil || err2 != nil || !bytes.Equal(sent, want) {
		t.Fatal("local Find state reached the interpreter")
	}
	old := g.find.gridFindSession
	f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: findPageAt(offset)}, nil, f.tab)
	g.acceptArrivedPage(f.tab, g.language)
	awaitGridFind(t, d, g)
	if old == g.find.gridFindSession || g.find.page != g.page || g.page.Offset != offset || g.find.startColumn != 3 ||
		g.find.options != (gridFindOptions{matchCase: true, whole: true, regex: true, columnOnly: true}) || g.find.field.Text() != "E.st" ||
		g.request.GridFindToken != 0 || f.tab.request.GridFindToken != 0 || len(f.sent) != 0 || g.request.SortColumn != 31 || !g.request.Descending {
		t.Fatalf("the old page, matches or request survived at %d", offset)
	}
}

func TestScienceGridFindPage(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		sas   bool
		width int
	}{
		{"R", i18n.English, false, 920}, {"SAS", i18n.Chinese, true, 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pageFindFixture(tc.lang, tc.sas)
			g := &f.tab.grid
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 535}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			startPageFind(t, f, d)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.nextRows"))
			acceptPageFind(t, f, d, 8)
			if g.find.total != 1 || g.currentRow() != 5 || g.active != 3 || !strings.Contains(g.find.location, "14") || !strings.Contains(g.find.location, "33") {
				t.Fatalf("did not locate row 14, column 33: %s", g.find.location)
			}
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.previousRows"))
			acceptPageFind(t, f, d, 0)
			if g.find.total != 4 || g.currentRow() != 0 || g.active != 3 {
				t.Fatal("previous page reused a different page's match count")
			}
			analysisClick(t, d, g.rowJump.label)
			if err := d.Type("820"); err != nil {
				t.Fatal(err)
			}
			recordSearchKey(t, d, gfx.KeyEnter)
			acceptPageFind(t, f, d, 819)
			if g.find.total != 0 || g.selected.Len() != 0 {
				t.Fatal("jumping to a page without matches selected a stale row")
			}
			recordSearchKey(t, d, gfx.KeyEscape)
			if g.find.open || g.selected.Len() != 0 || g.currentRow() >= 0 || g.cells.anchorColumn != 0 || g.page.Offset != 819 || len(f.sent) != 0 {
				t.Fatal("dismissing Find restored an earlier page or rectangle")
			}
		})
	}
}

func TestScienceGridFindPageGuard(t *testing.T) {
	for _, tc := range []string{"reopened", "cleared", "changed", "wrongOffset", "wrongWidth", "refresh", "missingToken", "newer", "renamed", "replaced", "edited", "empty", "unrestricted"} {
		t.Run(tc, func(t *testing.T) {
			f := pageFindFixture(i18n.English, false)
			g := &f.tab.grid
			g.toggleFind()
			g.find.field.SetText("East")
			g.updateFind()
			req := g.pagingRequest()
			req.Offset = 8
			req.GridFindToken = g.findPageToken(req.Offset)
			next := findPageAt(8)
			switch tc {
			case "reopened":
				g.toggleFind()
				g.toggleFind()
				g.find.field.SetText("East")
				g.updateFind()
			case "cleared":
				g.find.field.SetText("")
				g.updateFind()
				g.find.field.SetText("East")
				g.updateFind()
			case "changed":
				req.Descending = false
			case "wrongOffset":
				next.Offset++
				req.Offset++
			case "wrongWidth":
				req.ColumnOffset++
				next.ColumnOffset++
			case "refresh":
				req.Refresh = true
			case "missingToken":
				req.GridFindToken = 0
			case "newer":
				g.findPageToken(req.Offset)
			case "renamed":
				next.Columns[2].Name = "other"
			case "replaced":
				g.page.DrillToken, next.DrillToken = "old", "new"
			case "edited":
				g.find.field.SetText("Bay")
				g.updateFind()
			case "empty":
				g.find.field.SetText("")
				g.updateFind()
			}
			f.tab.receivePage(next, req)
			g.acceptArrivedPage(f.tab, g.language)
			if tc == "edited" || tc == "unrestricted" {
				if !g.find.open || g.find.startColumn != 3 || g.find.options.columnOnly {
					t.Fatal("unrestricted search scope was lost")
				}
				g.updateFind()
				if tc == "edited" {
					if g.find.field.Text() != "Bay" || g.find.total != 1 || g.currentRow() != 3 {
						t.Fatal("an in-flight edit was lost")
					}
				} else if g.find.total != 9 || g.active != 2 {
					t.Fatalf("did not search all current fields: %d", g.find.total)
				}
				g.toggleFind()
				if g.currentRow() >= 0 || g.selected.Len() != 0 {
					t.Fatal("closing selected a match from an earlier page")
				}
				return
			}
			if g.find.open || g.find.gridFindSession != nil || g.request.GridFindToken != 0 || f.tab.request.GridFindToken != 0 {
				t.Fatal("unrelated search restored")
			}
			if tc == "replaced" && (!g.stale || g.page == next) {
				t.Fatal("accepted a new snapshot as another page")
			}
		})
	}
}

func TestScienceGridFindPagePin(t *testing.T) {
	for _, tc := range []string{"reordered", "missing", "metadata"} {
		t.Run(tc, func(t *testing.T) {
			f := projectedPinGrid(i18n.English, false)
			g := &f.tab.grid
			g.page.Total = 20
			g.request.Limit = 10
			g.startCells(0, 3, false)
			g.toggleFind()
			g.find.options.columnOnly = true
			g.find.field.SetText("confirmed")
			g.updateFind()
			req := g.pagingRequest()
			req.Offset = 10
			req.GridFindToken = g.findPageToken(req.Offset)
			next := *g.page
			next.Offset = req.Offset
			next.PinColumns = slices.Clone(next.PinColumns)
			slices.Reverse(next.PinColumns)
			next.PinColumns[1].Values = slices.Clone(next.PinColumns[1].Values)
			next.PinColumns[1].Values[0], next.PinColumns[1].Values[5] = nil, new("confirmed")
			next.PinColumns[0].Values = slices.Clone(next.PinColumns[0].Values)
			next.PinColumns[0].Values[0] = new("confirmed")
			switch tc {
			case "missing":
				next.PinColumns = next.PinColumns[:1]
			case "metadata":
				next.PinColumns[1].Field.Label = "new label"
			}
			f.tab.receivePage(&next, req)
			g.acceptArrivedPage(f.tab, g.language)
			if tc != "reordered" {
				if g.find.open || g.selected.Len() != 0 {
					t.Fatal("missing field expanded the search to a different pin")
				}
				return
			}
			g.updateFind()
			if !g.find.open || g.find.total != 1 || g.active != 4 || g.currentRow() != 5 || gridFieldNumber(g.page, g.active) != 34 || g.find.startColumn != 4 {
				t.Fatal("reordered pin reused an obsolete ordinal")
			}
		})
	}
}

func TestScienceGridFindPageRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 searches consecutive row windows in an R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "find_pages <- data.frame(id=1:840, station=ifelse(1:840 %in% c(1L,10L,11L,824L), '上海','南京'),other=rep('上海',840L))"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "find_pages", Limit: 8, ColumnLimit: 2})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 840 {
		t.Fatal("missing R page")
	}
	g := &tab.grid
	g.setContinuous(false)
	g.startCells(1, 2, false)
	h.frames()
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.toggle"))
	if err := h.driver.Type("上海"); err != nil {
		t.Fatal(err)
	}
	awaitGridFind(t, h.driver, g)
	if g.find.total != 1 || g.currentRow() != 0 {
		t.Fatal("missing first match")
	}
	h.sendNamed(h.shared("desktop.scienceGrid.nextRows"))
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.Offset != 8 || g.find.total != 2 || g.currentRow() != 1 || g.Cell(1, 1) != "10" {
		t.Fatal("next page contains two matches starting at record 10")
	}
	analysisClick(t, h.driver, g.rowJump.label)
	if err := h.driver.Type("820"); err != nil {
		t.Fatal(err)
	}
	recordSearchKey(t, h.driver, gfx.KeyEnter)
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.Offset != 819 || g.find.total != 1 || g.currentRow() != 4 || g.Cell(4, 1) != "824" || g.request.Query != "" {
		t.Fatal("row jump did not search the new R page independently")
	}
	analysisClick(t, h.driver, h.shared("desktop.science.grid.find.startOnly"))
	h.sendNamed(h.shared("desktop.scienceGrid.nextColumns"))
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.ColumnOffset != 2 || g.find.total != 0 || g.find.outside == nil || g.find.outside.absolute != 2 || g.selected.Len() != 0 || g.find.field.Text() != "上海" {
		t.Fatal("an unavailable R field silently searched another column")
	}
	h.sendNamed(h.shared("desktop.scienceGrid.previousColumns"))
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.Offset != 819 || g.page.ColumnOffset != 0 || g.find.total != 1 || g.find.startColumn != 2 || g.find.outside != nil || g.Cell(g.currentRow(), 1) != "824" {
		t.Fatal("column paging lost the R search or result position")
	}
	g.setContinuous(true)
	// Changing the row pager directly also moves the column buttons.
	// Repaint before looking up the next hit in the driver snapshot.
	h.redraw()
	h.sendNamed(h.shared("desktop.scienceGrid.nextColumns"))
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.ColumnOffset != 2 || g.find.outside == nil || g.find.total != 0 {
		t.Fatalf("continuous page at row %d, column %d: start %d, off-page %v, matches %d", g.page.Offset, g.page.ColumnOffset, g.find.startColumn, g.find.outside != nil, g.find.total)
	}
	analysisClick(t, h.driver, g.columnJump.label)
	if err := h.driver.Type("1"); err != nil {
		t.Fatal(err)
	}
	recordSearchKey(t, h.driver, gfx.KeyEnter)
	h.settleChain()
	awaitGridFind(t, h.driver, g)
	if g.page.ColumnOffset != 0 || g.find.startColumn != 2 || g.find.total != 1 || g.find.outside != nil || g.Cell(g.currentRow(), 1) != "824" {
		t.Fatal("continuous column jump lost the R search")
	}
}
