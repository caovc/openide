package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridFindManualColumns(t *testing.T) {
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		if sas {
			lang = i18n.Chinese
		}
		f := pageFindFixture(lang, sas)
		g := &f.tab.grid
		g.setContinuous(false)
		d := f.driver(t)
		startPageFind(t, f, d)
		accept := func(offset int) {
			t.Helper()
			if len(f.sent) != 1 || !f.sent[0].ColumnPage || f.sent[0].GridFindToken == 0 || f.sent[0].ColumnOffset != offset {
				t.Fatalf("invalid manual request %+v", f.sent)
			}
			req := f.sent[0]
			f.sent = nil
			p := findPageAt(0)
			p.ColumnOffset = offset
			f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, Table: p}, nil, f.tab)
			g.acceptArrivedPage(f.tab, lang)
			awaitGridFind(t, d, g)
			if g.find.field.Text() != "E.st" || !g.find.options.matchCase || !g.find.options.whole || !g.find.options.regex || g.request.GridFindToken != 0 || g.request.ColumnPage || len(f.sent) != 0 {
				t.Fatal("lost search options or issued another request")
			}
		}
		previous := i18n.Shared(lang, "desktop.scienceGrid.previousColumns")
		next := i18n.Shared(lang, "desktop.scienceGrid.nextColumns")
		scope := i18n.Shared(lang, "desktop.science.grid.find.startOnly")
		analysisClick(t, d, previous)
		accept(25)
		if g.find.outside == nil || g.find.startColumn != 0 || g.find.total != 0 || g.selected.Len() != 0 || g.find.pending || g.find.startMark != "#33" ||
			g.find.count != i18n.Shared(lang, "desktop.science.grid.find.paused") || !strings.Contains(g.find.startScope, "33") ||
			strings.Contains(g.find.startScope, "region") || !strings.Contains(g.find.startHint, "region") {
			t.Fatal("same-name field or previous matches survived outside the original column")
		}
		analysisClick(t, d, g.columnJump.label)
		if err := d.Type("31"); err != nil {
			t.Fatal(err)
		}
		recordSearchKey(t, d, gfx.KeyEnter)
		accept(30)
		if g.find.outside != nil || g.find.startColumn != 3 || g.active != 3 || g.find.total != 4 || !g.find.options.columnOnly {
			t.Fatal("jump did not restore the original scope")
		}
		analysisClick(t, d, previous)
		accept(25)
		analysisClick(t, d, scope)
		awaitGridFind(t, d, g)
		if g.find.total != 5 || g.active != 2 || g.find.options.columnOnly {
			t.Fatal("explicitly expanding search scope failed")
		}
		analysisClick(t, d, next)
		accept(30)
		if g.find.total != 5 || g.find.startColumn != 3 || g.find.options.columnOnly {
			t.Fatal("unrestricted search lost on return")
		}
		recordSearchKey(t, d, gfx.KeyEscape)
		if g.find.open || g.selected.Len() != 0 || g.currentRow() >= 0 || g.cells.anchorColumn != 0 {
			t.Fatal("restored an obsolete selection")
		}
	}
}

func TestScienceGridFindManualColumnGuards(t *testing.T) {
	for _, tc := range []string{"order", "axis", "different", "source", "width", "close", "identity", "renamed", "overlap", "projection"} {
		t.Run(tc, func(t *testing.T) {
			f := pageFindFixture(i18n.English, false)
			g := &f.tab.grid
			g.setContinuous(false)
			g.toggleFind()
			g.find.options.columnOnly = true
			g.find.field.SetText("East")
			g.updateFind()
			turn := func(pos int) (*datasession.Table, datasession.Request) {
				next := findPageAt(0)
				next.ColumnOffset = pos
				req := g.pagingRequest()
				req.ColumnOffset, req.ColumnPage, req.GridFindToken = pos, true, g.findTurnToken(pos, true)
				return next, req
			}
			accept := func(next *datasession.Table, req datasession.Request) {
				f.tab.receivePage(next, req)
				g.acceptArrivedPage(f.tab, g.language)
				g.updateFind()
			}
			next, req := turn(25)
			switch tc {
			case "order":
				g.findTurnToken(20, true)
			case "axis":
				req.ColumnPage = false
			case "different":
				req.Descending = false
			case "source":
				g.page.SourceRows = []int{1, 2, 3, 4, 5, 6, 7, 8}
				next.SourceRows = []int{2, 1, 3, 4, 5, 6, 7, 8}
			case "width":
				next.Columns = next.Columns[:4]
			case "close":
				g.toggleFind()
				g.toggleFind()
				g.find.field.SetText("East")
			case "identity":
				g.page.DrillToken = "first"
				next.DrillToken = "new"
			case "renamed":
				accept(next, req)
				if !g.find.open || g.find.outside == nil {
					t.Fatal("missing paused state")
				}
				next, req = turn(30)
				next.Columns[2].Label = "Other source"
			case "overlap":
				next, req = turn(29)
				next.Columns[1].Name = "changed"
			case "projection":
				g.toggleFrozenColumn(3)
				projected := datasession.PinValues{Column: 33, Field: g.page.Columns[2]}
				for _, row := range g.page.Rows {
					projected.Values = append(projected.Values, row[2])
				}
				next.PinColumns = []datasession.PinValues{projected}
				accept(next, req)
				if !g.find.open || g.find.outside != nil || g.find.startColumn != 6 || g.find.total != 4 || g.active != 6 {
					t.Fatal("lost a matching projected field")
				}
				return
			}
			accept(next, req)
			if g.find.open || g.selected.Len() != 0 {
				t.Fatal("carried Find into an unrelated page")
			}
		})
	}
}

func TestScienceGridFindSameColumnJump(t *testing.T) {
	for _, continuous := range []bool{false, true} {
		f := pageFindFixture(i18n.English, false)
		g := &f.tab.grid
		g.setContinuous(false)
		d := f.driver(t)
		startPageFind(t, f, d)
		g.setContinuous(continuous)
		analysisPaint(t, d)
		search, original := g.find.gridFindSession, g.page
		analysisClick(t, d, g.columnJump.label)
		if err := d.Type("31"); err != nil {
			t.Fatal(err)
		}
		recordSearchKey(t, d, gfx.KeyEnter)
		analysisPaint(t, d)
		if len(f.sent) != 0 || g.columnJump.open || g.page != original || !g.find.open || g.find.gridFindSession != search || g.find.total != 4 ||
			g.find.turn.token != 0 || g.find.field.Text() != "E.st" || g.active != 3 || g.currentRow() != 0 {
			t.Fatalf("same first column disturbed search (continuous=%v, requests=%d)", continuous, len(f.sent))
		}
	}
}

func TestScienceGridFindColumnEscapeAnchor(t *testing.T) {
	f := pageFindFixture(i18n.English, false)
	g := &f.tab.grid
	g.setContinuous(false)
	g.toggleFind()
	g.find.field.SetText("East")
	g.updateFind()
	y := g.rowHeight()*2 + .5
	g.state.Scroll.ScrollTo(y)
	req := g.pagingRequest()
	req.ColumnPage, req.ColumnOffset, req.GridFindToken = true, 25, g.findTurnToken(25, true)
	page := findPageAt(0)
	page.ColumnOffset = 25
	f.tab.receivePage(page, req)
	g.acceptArrivedPage(f.tab, g.language)
	if !g.find.open || g.state.Scroll.Offset != y {
		t.Fatal("column turn lost the first visible record")
	}
	g.updateFind()
	if g.find.total != 5 || g.currentRow() != 0 {
		t.Fatal("new page did not get a fresh match")
	}
	g.state.Scroll.ScrollTo(0)
	g.toggleFind()
	if g.state.Scroll.Offset != y || g.selected.Len() != 0 || g.currentRow() >= 0 {
		t.Fatal("closing Find restored a stale selection or first row")
	}
}

func TestScienceGridFindContinuousColumns(t *testing.T) {
	for _, tc := range []string{"valid", "rowName", "source", "sharedValue", "sharedField", "target", "axis", "mode", "prefetch", "window"} {
		t.Run(tc, func(t *testing.T) {
			f := pageFindFixture(i18n.English, false)
			g := &f.tab.grid
			g.setContinuous(true)
			g.toggleFind()
			g.find.options.columnOnly = true
			g.find.field.SetText("East")
			g.updateFind()
			g.state.Scroll.ScrollTo(3*g.rowHeight() + .5)
			req := g.pagingRequest()
			req.Offset, req.ColumnOffset = g.scrollTopRow(), 28
			req.GridFindToken = g.findTurnToken(req.ColumnOffset, true)
			if req.Offset != 3 || req.GridFindToken == 0 || req.ColumnPage {
				t.Fatal("incorrect start of continuous window")
			}
			old := g.page
			old.RowNames = []string{"a", "b", "c", "d", "e", "f", "g", "h"}
			old.SourceRows = []int{1, 2, 3, 4, 5, 6, 7, 8}
			next := *old
			next.Offset, next.ColumnOffset = req.Offset, req.ColumnOffset
			next.RowNames = []string{"d", "e", "f", "g", "h", "i", "j", "k"}
			next.SourceRows = []int{4, 5, 6, 7, 8, 9, 10, 11}
			next.Columns = append([]datasession.Column{{Name: "other"}, {Name: "region"}}, old.Columns[:3]...)
			next.Rows = make([][]*string, 8)
			values := gridFindData(11)
			for row := range next.Rows {
				next.Rows[row] = append([]*string{new("East"), new("East")}, values.Rows[row+3][:3]...)
			}
			switch tc {
			case "rowName":
				next.RowNames[1] = "different"
			case "source":
				next.SourceRows[2]++
			case "sharedValue":
				next.Rows[3][3] = nil
			case "sharedField":
				next.Columns[4].Label = "changed"
			case "target":
				req.Offset++
			case "axis":
				req.ColumnPage = true
			case "mode":
				g.setContinuous(false)
			case "prefetch":
				req.ScrollRows = true
			case "window":
				next.Rows = next.Rows[:7]
			}
			f.tab.receivePage(&next, req)
			g.acceptArrivedPage(f.tab, g.language)
			g.updateFind()
			if tc != "valid" {
				if g.find.open || g.selected.Len() != 0 {
					t.Fatal("retained an unrelated view")
				}
				return
			}
			if !g.find.open || g.find.startColumn != 5 || g.find.total != 4 || g.currentRow() != 1 || g.active != 5 || g.find.outside != nil {
				t.Fatal("lost original column as both axes moved")
			}
		})
	}
}
