package workbench

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func gridHeaderFocusFixture(lang i18n.Language, dark bool) *analysisGrid {
	page := &datasession.Table{Name: "visits", ColumnOffset: 30, TotalColumns: 34, Total: 3, QueryVersion: 1, Columns: []datasession.Column{
		{Name: "visit", Type: "integer", Label: " "},
		{Name: "score", Type: "numeric", Label: "评分 Score", Format: "8.2", Length: 8, Ambiguous: true},
		{Name: "score", Type: "numeric", Label: "评分 Score", Format: "8.3", Length: 8, Ambiguous: true},
		{Name: "备注_" + strings.Repeat("Demographics测量", 50), Type: "character", Label: "诊疗记录 " + strings.Repeat("详细说明 ", 100), Length: 64},
	}}
	for n := 1; n <= page.Total; n++ {
		page.Rows = append(page.Rows, []*string{new(strconv.Itoa(n)), new("12.5"), new("12.875"), new("East")})
	}
	f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, ColumnOffset: 30, Limit: 100, ColumnLimit: 4, Query: "East", Filters: []datasession.Filter{{Column: 32, Op: "ge", Value: "0"}}, SortColumn: 33, Descending: true}, lang, dark)
	g := &f.tab.grid
	g.widths = []float32{0, 104, 122, 158, 188}
	g.startCells(0, 2, false)
	return f
}

func focusGridHeader(t *testing.T, d *app.Driver, g *scienceGrid, column int) gfx.Hit {
	t.Helper()
	analysisPaint(t, d)
	var target gfx.Hit
	for _, hit := range d.Snapshot().Hits {
		if hit.Role == gfx.RoleColumnHeader && hit.Description == g.headings[column].hint {
			target = hit
			break
		}
	}
	if target.ID.IsZero() {
		t.Fatalf("header %d missing or lost its accessible description", column)
	}
	for n := len(d.Snapshot().Hits) + 1; n > 0; n-- {
		if d.Snapshot().Focused == target.ID {
			return target
		}
		if err := d.Key(gfx.KeyTab, 0); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
	}
	t.Fatalf("header %d not Tab reachable", column)
	return gfx.Hit{}
}

func TestScienceGridHeaderFocus(t *testing.T) {
	f := gridHeaderFocusFixture(i18n.English, false)
	g := &f.tab.grid
	d := f.driver(t)
	page, req := g.page, g.request
	painted := func() string {
		var lines strings.Builder
		for _, item := range d.Snapshot().Texts {
			lines.WriteString(item.Value)
			lines.WriteByte('\n')
		}
		return lines.String()
	}
	for _, mode := range []gridHeaderMode{gridHeaderLabels, gridHeaderNames, gridHeaderBoth} {
		g.setHeaderMode(mode)
		hit := focusGridHeader(t, d, g, 3)
		if hit.Label != "score" || hit.Sort != gfx.SortDescending || hit.Description == g.headings[2].hint {
			t.Fatalf("ambiguous label or wrong sort: %+v", hit)
		}
		for _, value := range []string{"Column 33", "Name · score", "Label · 评分 Score", "numeric", "8.3", "Storage in bytes · 8"} {
			if !strings.Contains(hit.Description, value) || !strings.Contains(painted(), value) {
				t.Fatalf("missing %q from keyboard hint in mode %v: %s", value, mode, painted())
			}
		}
		if g.page != page || !sameGridQuery(g.request, req) || len(f.sent) != 0 || g.active != 2 || g.currentRow() != 0 || !g.selected.Has(0) {
			t.Fatal("focus or heading preference changed the accepted query or selection")
		}
	}
	long := focusGridHeader(t, d, g, 4)
	note := i18n.Shared(g.language, "desktop.science.grid.headers.shortened")
	if !utf8.ValidString(long.Description) || !strings.Contains(long.Description, note) || !strings.Contains(long.Description, "…") || !strings.Contains(painted(), note) || strings.Contains(long.Description, page.Columns[3].Name) {
		t.Fatalf("unmarked or unsafe metadata truncation: %q", long.Description)
	}
	col := page.Columns[3]
	if exportColumnHeader(col, false) != col.Name || exportColumnHeader(col, true) != strings.TrimSpace(col.Label) {
		t.Fatal("header clipping changed exported metadata")
	}
}

func TestScienceGridHeaderFocusPin(t *testing.T) {
	f := projectedPinGrid(i18n.Chinese, true)
	g := &f.tab.grid
	d := f.driver(t)
	hit := focusGridHeader(t, d, g, 3)
	if !strings.Contains(hit.Description, "第 34 列") || !strings.Contains(hit.Description, g.referenceLabel(3)) || len(f.sent) != 0 || g.page.ColumnOffset != 60 {
		t.Fatal("pinned header did not identify the absolute source column")
	}
}

func TestScienceGridHeaderFocusNarrow(t *testing.T) {
	f := gridHeaderFocusFixture(i18n.Chinese, true)
	g := &f.tab.grid
	d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: 280, Height: 370}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	g.setHeaderMode(gridHeaderLabels)
	hit := focusGridHeader(t, d, g, 2)
	if !strings.Contains(hit.Description, "第 32 列") || !strings.Contains(g.headings[2].keyboardTip.text, "评分 Score") || len(f.sent) != 0 {
		t.Fatalf("lost the identity of a narrow column: %q", hit.Description)
	}
}

func TestScienceGridHeaderFocusRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises column metadata against R")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.sendScience(p, datasession.Request{Op: "execute", Code: "grid_visits <- data.frame(first=1:3, second=factor(c('B','A','B')), third=4:6); attr(grid_visits[[2]],'label') <- '基线评分'; attr(grid_visits[[3]],'label') <- strrep('随访',200); names(grid_visits)[2:3] <- 'score'"})
	h.settleChain()
	a.sendScience(p, datasession.Request{Op: "table", Name: "grid_visits", Limit: 100, ColumnOffset: 1, ColumnLimit: 2, SortColumn: 1, Descending: true})
	h.settleChain()
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.ColumnOffset != 1 || len(tab.page.Columns) != 2 {
		t.Fatalf("missing accepted metadata: %s", p.science.console)
	}
	g := &tab.grid
	page, console := g.page, p.science.console
	for _, mode := range []gridHeaderMode{gridHeaderNames, gridHeaderLabels, gridHeaderBoth} {
		g.setHeaderMode(mode)
		analysisPaint(t, h.driver)
		first, next := g.headings[1].metadata, g.headings[2].metadata
		for _, text := range []string{"Column 2", "score", "factor", "Storage type · integer", "基线评分"} {
			if !strings.Contains(first, text) {
				t.Fatalf("missing %q in R metadata %q", text, first)
			}
		}
		if !strings.Contains(next, "Column 3") || !strings.Contains(next, "随访") || !strings.Contains(next, h.shared("desktop.science.grid.headers.shortened")) ||
			!g.page.Columns[0].Ambiguous || !g.page.Columns[1].Ambiguous || g.page != page || g.request.SortColumn != 1 || !g.request.Descending || p.science.busy || p.science.console != console {
			t.Fatalf("metadata lost a duplicate field, shortened label, or original query: %q", next)
		}
	}
}
