package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const qualitySelectAll = "desktop.science.grid.quality.selectAll"

func TestScienceGridQualitySelectAll(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sas    bool
		lang   i18n.Language
		width  int
		kind   string
		values []*string
		rows   []int
	}{
		{"R numeric", false, i18n.English, 160, "numeric", []*string{new("Inf"), new("NaN"), new("0"), nil, new("-Inf"), new("NaN")}, []int{1, 3, 5}},
		{"R text", false, i18n.Chinese, 230, "character", []*string{new("NA"), nil, new(""), new(" "), nil, new("NaN")}, []int{1, 4}},
		{"SAS fallback", true, i18n.Chinese, 320, "character", []*string{new("NA"), new(" "), new("\t"), nil, new("\u00a0"), new("")}, []int{1, 3, 5}},
		{"R all missing", false, i18n.English, 960, "numeric", []*string{nil, nil, nil, nil, nil, nil}, []int{0, 1, 2, 3, 4, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cols := []datasession.Column{{Name: "id", Type: "integer"}, {Name: "v", Type: tc.kind}, {Name: "other", Type: "integer"}}
			page := gridQualityPage(cols, nil)
			for r, value := range tc.values {
				page.Rows = append(page.Rows, []*string{new(strconv.Itoa(100 - r)), value, new("7")})
			}
			page.QueryVersion, page.ColumnOffset, page.TotalColumns = 1, 30, 33
			page.Offset, page.Total = 18, 52
			req := datasession.Request{Name: page.Name, Query: "East", SortColumn: 31, Descending: true, ColumnOffset: 30, Offset: 18}
			f := newAnalysisGrid(page, req, tc.lang, tc.sas)
			if tc.sas {
				f.app.project.science.provider = &integrations.SAS
			}
			g := &f.tab.grid
			g.hideOtherColumns([]int{1, 3})
			g.toggleFrozenRow(tc.rows[0])
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 540}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			open := func() {
				t.Helper()
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.overview"))
				analysisClick(t, d, i18n.Shared(tc.lang, "desktop.science.grid.quality.open"))
				if q := g.overview.quality; q == nil || q.selectAll {
					t.Fatal("bulk selection must be opt-in on each opening")
				}
			}
			open()
			label := i18n.Shared(tc.lang, qualitySelectAll)
			bounds := gridScrollHit(t, d, label).Bounds
			if bounds.X < 0 || bounds.Right() > float32(tc.width) || bounds.Height < 14 {
				t.Fatalf("clipped selector %v", bounds)
			}
			analysisClick(t, d, label)
			if !g.overview.quality.selectAll || g.columnShown(2) || g.selected.Len() != 0 {
				t.Fatal("choosing the mode itself changed the table")
			}
			n := len(tc.rows)
			count := gridQualityShare(n, len(tc.values))
			if tc.width == 230 {
				item := g.overview.quality.columns[0]
				r := gridScrollHit(t, d, item.label).Bounds
				if err := d.Click(r.X+12, r.Y+9); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if err := d.Key(gfx.KeyEnter, 0); err != nil {
					t.Fatal(err)
				}
			} else {
				analysisClick(t, d, count)
			}
			analysisPaint(t, d)
			if g.overview.open || g.overview.quality != nil || g.active != 2 || !g.columnShown(2) || g.currentRow() != tc.rows[0] || g.selected.Len() != n || g.bodySelected.Len() != n-1 || d.Snapshot().Focused != g.frozenCells.At(2) {
				t.Fatalf("wrong selection %v, active %d/%d, focus %v", slices.Collect(g.selected.All()), g.currentRow(), g.active, d.Snapshot().Focused)
			}
			for _, r := range tc.rows {
				if !g.selected.Has(r) {
					t.Fatalf("missing row %d", r)
				}
			}
			selection := g.selectedFields()
			if selection.first != 1 || selection.end != 2 || !slices.Equal(selection.rows, tc.rows) || g.aggregate.values[metricMissing] != strconv.Itoa(n) || g.aggregate.values[metricValid] != "0" {
				t.Fatalf("export, selected cells, and summary disagree: %v, %v", selection, g.aggregate.values)
			}
			keep := g.gridKeepRule(&gridContext{source: page, row: tc.rows[0], column: 2}, tc.sas)
			if keep.issue != "" || keep.rule.Op != "missing" || keep.rule.Column != 32 {
				t.Fatalf("selected non-missing rows: %+v", keep)
			}
			open()
			analysisClick(t, d, count)
			if g.selected.Len() != 1 || g.currentRow() != tc.rows[0] || g.request.Query != "East" || g.request.SortColumn != 31 || !g.request.Descending || g.page != page || len(f.sent) != 0 {
				t.Fatal("ordinary jump unexpectedly changed scope, order, or filters")
			}
		})
	}
}

func TestScienceGridQualitySelectAllStale(t *testing.T) {
	page := gridQualityLongPage()
	g := gridQualityGrid(page)
	g.startCells(0, 3, false)
	g.overview.showQuality(g)
	g.overview.quality.selectAll = true
	for _, index := range []int{-1, 2, 5, 6, 7} {
		if g.jumpQualityMissing(index) {
			t.Fatalf("selected invalid or unavailable column %d", index)
		}
	}
	page.Stale = true
	if g.jumpQualityMissing(1) {
		t.Fatal("selected a stale summary")
	}
	page.Stale = false
	g.page = gridQualityLongPage()
	if g.jumpQualityMissing(1) || g.active != 3 || g.selected.Len() != 1 || !g.selected.Has(0) {
		t.Fatal("used a previous page's missing positions")
	}
}

func TestScienceGridQualityMoveFocus(t *testing.T) {
	for _, pin := range []int{-1, 3} {
		t.Run(strconv.Itoa(pin), func(t *testing.T) {
			g, config := gridFindPage(t, i18n.English, false, 8, 860)
			for _, row := range []int{1, 3, 5} {
				g.page.Rows[row][1] = nil
			}
			if pin >= 0 {
				g.toggleFrozenRow(pin)
			}
			d, err := app.NewDriver(config, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.overview"))
			analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.quality.open"))
			analysisClick(t, d, i18n.Shared(g.language, qualitySelectAll))
			analysisClick(t, d, "3/8")
			for _, tc := range []struct {
				key gfx.Key
				row int
			}{{gfx.KeyDown, 2}, {gfx.KeyEnd, 7}, {gfx.KeyHome, 0}} {
				if err := d.Key(tc.key, ui.Primary); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				fields := g.selectedFields()
				if d.Snapshot().Focused != g.state.Rows().At(g.tableSlot(tc.row)) ||
					fields.first != 1 || fields.end != 2 || !slices.Equal(fields.rows, []int{1, 3, 5}) || g.canUnselectOccurrence() {
					t.Fatalf("moving focus to row %d changed the missing cells: %+v", tc.row, fields)
				}
			}
		})
	}
}

// Selecting all missing cells is local. Only applying a filter expands
// the scope to include the matching rows outside the current window.
func TestScienceGridQualitySelectAllRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises bulk selection on a real Ark page")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "missing_set <- data.frame(id=1:128, score=as.double(1:128), arm=ifelse(1:128==40, 'B', 'A')); missing_set$score[c(40,50,125)] <- NA_real_; missing_set$score[127] <- NaN"})
	outside := datasession.Filter{Column: 3, Op: "eq", Value: "A", Group: 1}
	send(datasession.Request{Op: "table", Name: "missing_set", SortColumn: 1, Descending: true, Limit: 50, ColumnLimit: 3, Filters: []datasession.Filter{outside}, FilterDraft: []datasession.Filter{outside}})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 50 || tab.page.Total != 127 {
		t.Fatal("expected a 50-row window of 127 matching rows")
	}
	g := &tab.grid
	start, old := g.page, gridQuerySnapshot(g.request)
	click := func(id string) { t.Helper(); h.sendNamed(h.shared(id)); h.settleChain() }
	click("desktop.science.grid.overview")
	click("desktop.science.grid.quality.open")
	click(qualitySelectAll)
	h.sendNamed("2/50")
	h.settleChain()
	if g.page != start || g.active != 2 || g.currentRow() != 1 || !g.selected.Has(1) || !g.selected.Has(3) || g.selected.Len() != 2 ||
		g.raw(1, 2) == nil || *g.raw(1, 2) != "NaN" || g.raw(3, 2) != nil || !sameGridQuery(g.request, old) {
		t.Fatal("selection should contain only NaN and NA in the loaded rows")
	}
	if err := h.driver.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.frames()
	click("desktop.science.grid.keep.only")
	if !g.open || len(g.filters) != 2 || g.filters[0].Column != 2 || g.filters[0].Op != "missing" || g.page != start || !sameGridQuery(g.request, old) {
		t.Fatal("missing-value filter was not a separate draft")
	}
	click("desktop.scienceQuery.apply")
	if !slices.Equal(g.page.SourceRows, []int{127, 125, 50}) || g.request.SortColumn != 1 || !g.request.Descending {
		t.Fatalf("wrong filtered rows %v", g.page.SourceRows)
	}
	click("desktop.science.grid.undoFilter")
	if g.page.Total != 127 || !sameGridQuery(g.request, old) {
		t.Fatal("undo lost the prior filter")
	}
}
