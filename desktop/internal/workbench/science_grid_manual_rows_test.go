package workbench

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceGridManualColumns(t *testing.T) {
	for _, tc := range []struct {
		name         string
		lang         i18n.Language
		sas, inspect bool
	}{
		{"R", i18n.English, false, true},
		{"SAS", i18n.Chinese, true, false},
		{"R/Chinese", i18n.Chinese, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pageAt := func(offset int) *datasession.Table {
				p := wideScrollPage(0, 100, offset, 4, 100, 12)
				if tc.sas {
					p.RowNames = nil
				} else {
					p.SourceRows = make([]int, len(p.Rows))
					for i := range p.Rows {
						p.SourceRows[i] = i + 1
						if tc.lang == i18n.Chinese {
							p.RowNames[i] = "记录-" + strconv.Itoa(i+1)
						}
					}
				}
				return p
			}
			old := pageAt(0)
			f := newAnalysisGrid(old, datasession.Request{Op: "table", Name: old.Name, Limit: 100, ColumnLimit: 4, SortColumn: 1}, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.toggleFrozenRow(1)
			g.startCells(42, 3, true)
			if tc.inspect {
				g.showDetail()
			} else {
				g.extendCells(43, 4)
			}
			d := f.driver(t)
			offset := 37*g.rowHeight() + 7
			g.state.Scroll.Offset = offset
			analysisPaint(t, d)
			accept := func(column int) {
				t.Helper()
				if len(f.sent) != 1 || !f.sent[0].ColumnPage || f.sent[0].ColumnOffset != column || f.sent[0].Offset != 0 {
					t.Fatalf("unexpected column page %+v", f.sent)
				}
				req := f.sent[0]
				plain := req
				plain.ColumnPage = false
				sent, err := json.Marshal(req)
				want, err2 := json.Marshal(plain)
				if err != nil || err2 != nil || !bytes.Equal(sent, want) {
					t.Fatal("manual page flag escaped onto the wire")
				}
				f.sent = nil
				f.tab.receivePage(pageAt(column), req)
				g.acceptArrivedPage(f.tab, tc.lang)
				analysisPaint(t, d)
				if g.page.ColumnOffset != column || g.request.ColumnPage || f.tab.request.ColumnPage || g.holdRow || g.frozenRow != 2 ||
					g.scrollTopRow() != 38 || g.state.Scroll.Offset != offset || g.request.SortColumn != 1 || len(f.sent) != 0 {
					t.Fatalf("page %d lost row 39 or left an active request: top %d offset %v", column, g.scrollTopRow()+1, g.state.Scroll.Offset)
				}
				if tc.inspect {
					if !g.inspecting || g.currentRow() != 42 || g.active != 1 || g.Cell(42, 1) != wideScrollValue(42, column) || g.detail.originRow != 42 {
						t.Fatal("record inspector opened on a different row")
					}
				} else if g.selected.Len() != 0 {
					t.Fatal("a prior range selected unrelated columns")
				}
			}
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.nextColumns"))
			accept(4)
			analysisClick(t, d, g.columnJump.label)
			if err := d.Type("9"); err != nil {
				t.Fatal(err)
			}
			recordSearchKey(t, d, gfx.KeyEnter)
			accept(8)
			analysisClick(t, d, i18n.Shared(tc.lang, "desktop.scienceGrid.previousColumns"))
			accept(4)
		})
	}
}

func TestScienceGridManualColumnsIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*datasession.Request, *datasession.Table)
	}{
		{"source", func(_ *datasession.Request, p *datasession.Table) { p.SourceRows[3]++ }},
		{"name", func(_ *datasession.Request, p *datasession.Table) { p.RowNames[3] = "changed" }},
		{"field", func(_ *datasession.Request, p *datasession.Table) { p.Columns[0].Name = "renamed" }},
		{"value", func(_ *datasession.Request, p *datasession.Table) { p.Rows[9][0] = p.Rows[10][0] }},
		{"order", func(r *datasession.Request, _ *datasession.Table) { r.Descending = true }},
		{"filter", func(r *datasession.Request, _ *datasession.Table) { r.Query = "changed" }},
		{"refresh", func(r *datasession.Request, _ *datasession.Table) { r.Refresh = true }},
		{"reused", func(r *datasession.Request, _ *datasession.Table) { r.ColumnPage = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := newWideScrollTab()
			g := &tab.grid
			g.setContinuous(false)
			g.page.SourceRows = make([]int, g.Len())
			for i := range g.page.SourceRows {
				g.page.SourceRows[i] = i + 1
			}
			placeWideRow(g, 12, 3)
			req := g.pagingRequest()
			req.ColumnOffset, req.ColumnPage = 29, true
			next := wideScrollPart(req, 400, 65)
			next.SourceRows = slices.Clone(g.page.SourceRows)
			if !g.sameManualRows(next, req) {
				t.Fatal("identical overlap was not eligible")
			}
			tc.change(&req, next)
			tab.receivePage(next, req)
			g.acceptArrivedPage(tab, i18n.English)
			if g.page != next || g.state.Scroll.Offset != 0 || g.request.ColumnPage || tab.request.ColumnPage {
				t.Fatal("restored an unrelated viewport")
			}
		})
	}
}

func TestScienceGridManualColumnsRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises manual columns in a live R tab")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "manual_cols <- as.data.frame(lapply(1:12, function(i) 1000L*i + 1:100)); names(manual_cols) <- paste0('v',1:12); row.names(manual_cols) <- paste0('记录-',1:100)"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "manual_cols", Limit: 100, ColumnLimit: 4, SortColumn: 1})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.TotalColumns != 12 {
		t.Fatal("missing R table")
	}
	g := &tab.grid
	g.toggleFrozenRow(1)
	g.startCells(42, 3, true)
	g.showDetail()
	h.frames()
	top := 37*g.rowHeight() + 7
	g.state.Scroll.Offset = top
	h.frames()
	h.sendNamed(h.shared("desktop.scienceGrid.nextColumns"))
	h.settleChain()
	if g.page.ColumnOffset != 4 || g.scrollTopRow() != 38 || g.state.Scroll.Offset != top || g.currentRow() != 42 || g.rowName(42) != "记录-43" || g.Cell(42, 1) != "5043" {
		t.Fatalf("wrong R record after switching columns: offset %d, top %d, selected %d", g.page.ColumnOffset, g.scrollTopRow()+1, g.currentRow()+1)
	}
}

// A nested data frame can be replaced between column windows without
// changing its source positions, name, dimensions or column headers.
func TestScienceGridManualColumnsSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		changed             bool
	}{
		{"same", "snapshot A", "snapshot A", false},
		{"scalarNext", "snapshot A", "", false},
		{"scalarFirst", "", "snapshot A", false},
		{"replaced", "snapshot A", "snapshot B", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := &scienceTableTab{}
			old := wideScrollPage(10, 40, 0, 2, 80, 4)
			next := wideScrollPage(10, 40, 2, 2, 80, 4)
			old.RowNames, next.RowNames = nil, nil
			old.SourceRows = make([]int, len(old.Rows))
			for i := range old.SourceRows {
				old.SourceRows[i] = old.Offset + i + 1
			}
			next.SourceRows = slices.Clone(old.SourceRows)
			old.DrillToken, next.DrillToken = tc.before, tc.after
			query := datasession.Request{Op: "table", Name: old.Name, Offset: 10, Limit: 40, ColumnLimit: 2}
			tab.receivePage(old, query)
			g := &tab.grid
			g.acceptArrivedPage(tab, i18n.English)
			g.setContinuous(false)
			g.startCells(19, 1, true)
			g.showDetail()
			placeWideRow(g, 28, 5)
			req := g.pagingRequest()
			req.ColumnOffset, req.ColumnPage = 2, true
			if g.sameManualRows(next, req) == tc.changed {
				t.Fatal("snapshot check disagrees with source identity")
			}
			tab.receivePage(next, req)
			g.acceptArrivedPage(tab, i18n.English)
			if !tc.changed {
				if g.stale || g.page != next || g.currentRow() != 19 || !g.inspecting {
					t.Fatal("compatible page lost the record")
				}
				return
			}
			if !g.stale || g.page != old || tab.page != old || g.inspecting || g.active != 0 || tab.request.ColumnOffset != 0 {
				t.Fatal("replacement moved the inspector onto a different frame")
			}
			req.Refresh, req.ColumnPage = true, false
			tab.receivePage(next, req)
			g.acceptArrivedPage(tab, i18n.English)
			if g.stale || g.page != next || g.inspecting {
				t.Fatal("explicit refresh failed to accept a new snapshot")
			}
		})
	}
}
