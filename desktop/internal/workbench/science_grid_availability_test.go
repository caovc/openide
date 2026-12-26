package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"strings"
	"testing"
)

// Both session clients reject a short row before delivering a response.
// A locally assembled grid must nevertheless never turn one into a copyable NA.
func TestScienceGridCellAvailability(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, tc := range []struct {
		name string
		lang i18n.Language
		sas  bool
	}{{"R", i18n.English, false}, {"SAS", i18n.Chinese, true}} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridQualityPage([]datasession.Column{{Name: "key", Type: "integer"}, {Name: "value", Type: "character"}}, [][]*string{{new("1"), nil}, {new("2")}, {new("3"), new("")}})
			page.ColumnOffset, page.TotalColumns = 30, 32
			f := newAnalysisGrid(page, datasession.Request{ColumnOffset: 30}, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.toggleFrozenRow(1)
			g.startCells(1, 2, false)
			d := f.driver(t)
			label := func(id string) string { return i18n.Shared(tc.lang, id) }
			unavailable := label("desktop.science.grid.cell.unavailable")
			incomplete := label("desktop.science.grid.cell.incomplete")
			if unavailable == "" || unavailable == g.missing || g.Cell(1, 2) != unavailable || g.Cell(0, 2) != g.missing || g.Cell(2, 2) != "" {
				t.Fatal("unreturned, missing and empty values did not remain distinct")
			}
			field := g.recordField(gridRecordMatch{number: 32, local: 2})
			if shown, _ := recordFieldShown(tc.lang, field); field.Loaded || field.Missing || shown != unavailable {
				t.Fatalf("wrong record field: %+v", field)
			}
			if _, ok, _ := g.copyableCell(); ok {
				t.Fatal("unavailable cell can be copied")
			}
			*copied = "untouched"
			f.app.copyScienceCell(g)
			if *copied != "untouched" {
				t.Fatal("copied an absent cell")
			}
			if caption := (&gridContext{row: 1, column: 2}).caption(g); !strings.Contains(caption, unavailable) {
				t.Fatal(caption)
			}
			analysisClick(t, d, label("desktop.scienceGrid.actions"))
			if !gridScrollHit(t, d, label("desktop.scienceGrid.copyCell")).Disabled {
				t.Fatal("copy command is active")
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			g.showDetail()
			analysisPaint(t, d)
			g.closeDetail()
			g.slice.open = true
			g.slice.draft.SetText("1-3 | 32,31")
			if g.applyLoadedSlice() == "" || g.slice.on || g.sliceNotice() != incomplete {
				t.Fatalf("preview accepted a short row: %+v", g.slice.notice)
			}
			g.slice.draft.SetText("1-3 | 31")
			if issue := g.applyLoadedSlice(); issue != "" || !g.slice.on {
				t.Fatal("unselected missing field blocked a complete slice")
			}
			g.restoreSlice()
			g.slice.open = false
			g.startCells(1, 1, false)
			g.extendCells(1, 2)
			g.toggleTranspose()
			if g.transpose.on || g.transposeNotice() != incomplete {
				t.Fatalf("transpose accepted an incomplete row: %v", g.transposeNotice())
			}
			if text, err := g.selectionTSV(); err != errScienceResultChanged || text != "" {
				t.Fatalf("returned an incomplete range %q (%v)", text, err)
			}
			for _, r := range []int{0, 2} {
				g.startCells(r, 2, false)
				v, ok, _ := g.copyableCell()
				if !ok || r == 0 && v != g.missing || r == 2 && v != "" {
					t.Fatalf("lost ordinary copy for row %d: %q", r, v)
				}
			}
			g.keptColumns = []int{31}
			g.startCells(1, 1, false)
			g.toggleTranspose()
			if !g.transpose.on || g.transpose.lines[0].values[0] != "2" || len(f.sent) != 0 {
				t.Fatal("unrelated hidden field blocked a local view")
			}
		})
	}
}
