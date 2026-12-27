package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridSliceDraftFromSelection(t *testing.T) {
	f := gridPreviewFixture(20, 6, i18n.Chinese, false)
	g := &f.tab.grid
	g.page.Offset, g.page.Total, g.request.Offset = 10, 30, 10
	g.page.ColumnOffset, g.page.TotalColumns, g.request.ColumnOffset = 30, 36, 30
	g.keptColumns = []int{31, 33, 35}
	g.toggleFrozenColumn(3)
	g.slice.open = true
	d := f.driver(t)
	fill := i18n.Shared(g.language, "desktop.science.grid.slice.fill")
	if !gridScrollHit(t, d, fill).Disabled {
		t.Fatal("fill available without a selection")
	}
	g.startCells(0, 3, false)
	g.extendCells(2, 1)
	for _, row := range []int{5, 8, 9, 10} {
		g.selected.Add(row)
	}
	g.syncGridSelection()
	analysisPaint(t, d)
	analysisClick(t, d, fill)
	const prefix = "11-13,16,19-21 | "
	if g.slice.draft.Text() != prefix+"33,31" || g.slice.on || g.selected.Len() != 7 || len(f.sent) != 0 {
		t.Fatalf("selection filled %q, preview %v, selection %d", g.slice.draft.Text(), g.slice.on, g.selected.Len())
	}
	analysisClick(t, d, i18n.Shared(g.language, "desktop.science.grid.slice.preview"))
	if !g.slice.on || !slices.Equal(g.slice.rows, []int{11, 12, 13, 16, 19, 20, 21}) || !slices.Equal(g.slice.cols, []int{33, 31}) || len(f.sent) != 0 {
		t.Fatalf("wrong preview rows %v, columns %v", g.slice.rows, g.slice.cols)
	}
	g.restoreSlice()
	g.cells = gridCells{}
	if err := d.Resize(320, 550); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	analysisClick(t, d, fill)
	if g.slice.on || g.slice.draft.Text() != prefix+"33,31,35" || len(f.sent) != 0 {
		t.Fatalf("whole rows included hidden fields, lost pinned order, or applied: %q", g.slice.draft.Text())
	}
}

func TestScienceGridSliceDraftReject(t *testing.T) {
	f := gridPreviewFixture(20, 6, i18n.English, false)
	g := &f.tab.grid
	g.startCells(0, 1, false)
	g.extendCells(2, 3)
	const draft = "2-4 | 3,1"
	g.slice.draft.SetText(draft)
	reject := func(g *scienceGrid) {
		t.Helper()
		if g.fillSliceDraft() || g.slice.draft.Text() != draft || g.slice.on {
			t.Fatalf("invalid selection changed draft %q", g.slice.draft.Text())
		}
	}
	g.keptColumns = []int{1, 3}
	reject(g)
	g.keptColumns = nil
	g.stale = true
	reject(g)
	g.stale = false
	g.selected.Add(999)
	reject(g)
	g.selected.Remove(999)
	g.page.Rows[1] = g.page.Rows[1][:1]
	reject(g)
	p := projectedPinGrid(i18n.English, false)
	projected := &p.tab.grid
	projected.startCells(0, len(projected.page.Columns)+1, false)
	projected.slice.draft.SetText(draft)
	reject(projected)
	if len(p.sent)+len(f.sent) != 0 {
		t.Fatal("filling a draft requested data")
	}
}

func TestScienceGridSliceMixedRanges(t *testing.T) {
	f := gridPreviewFixture(20, 6, i18n.English, false)
	g := &f.tab.grid
	g.slice.draft.SetText("12-13, 8 , 2 - 4 | 5-6,1, 3 - 4")
	if reason := g.applyLoadedSlice(); reason != "" || !slices.Equal(g.slice.rows, []int{12, 13, 8, 2, 3, 4}) || !slices.Equal(g.slice.cols, []int{5, 6, 1, 3, 4}) {
		t.Fatalf("wrong mixed range %v %v %s", g.slice.rows, g.slice.cols, reason)
	}
	g.restoreSlice()
	for _, draft := range []string{
		"1-4,4-5 | 1", "2,1-2 | 1", "1,2-3,1 | 3,1", "2,6-2 | 2", "1,3-21 | 2",
		"2,,3 | 1", "1-2-3 | 1", "1-2,3 | 1-3-5", "2,3 | 1,1", "2,3 | 1,7",
		"1,3 | 2,", "1,2:4 | 3", "1 | 3-7", "1 | 1-4,3-6", "1 | 1-4,2", "1 | 5-3", "1-2048,2049 | 2", "1,2-999999999 | 1",
	} {
		g.slice.draft.SetText(draft)
		if reason := g.applyLoadedSlice(); reason == "" || g.slice.on || g.slice.draft.Text() != draft || len(f.sent) != 0 {
			t.Fatalf("invalid %q changed preview or requested data", draft)
		}
	}
	if rows, cols, why := parseSliceDraft("1-1024,1025-2048 | 2048,1-2047"); why != gridSliceNoticeNone || len(rows) != gridSliceMax || len(cols) != gridSliceMax || cols[0] != 2048 || cols[1] != 1 {
		t.Fatal("refused legal maximum length")
	}
	if rows, _, why := parseSliceDraft("1-1024,1025-2049 | 3"); why == gridSliceNoticeNone || len(rows) != 0 {
		t.Fatal("expanded past the total bound")
	}
}

func TestScienceGridSliceKeepsAppliedPreview(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := gridPreviewFixture(20, 6, lang, lang == i18n.Chinese)
		g := &f.tab.grid
		g.slice.open = true
		g.slice.draft.SetText("1-2 | 2,1")
		if issue := g.applyLoadedSlice(); issue != "" {
			t.Fatal(issue)
		}
		d := f.driver(t)
		v := g.slice.view
		previewGridClick(t, d, v, 1, 2)
		preview := i18n.Shared(lang, "desktop.science.grid.slice.preview")
		for _, tc := range []struct {
			draft string
			kind  gridSliceNotice
		}{
			{"2,2-3 | 3", gridSliceNoticeDuplicate},
			{"1 | 1,1", gridSliceNoticeDuplicate},
			{"2-4 | 3-5,5", gridSliceNoticeDuplicate},
			{"2-4 | 3-5-6", gridSliceNoticeSyntax},
			{"2-4 | 3-7", gridSliceNoticeNotLoaded},
			{"2-4 | 1-2048,2050", gridSliceNoticeTooMany},
			{"2-4 | 1-999999999", gridSliceNoticeTooMany},
			{"2-4 | dose-mg", gridSliceNoticeNotRun},
			{"4-2 | 2", gridSliceNoticeSyntax},
			{"1-2047,2048-2049 | 1", gridSliceNoticeTooMany},
			{"21 | 1", gridSliceNoticeNotLoaded},
			{"x[1:2,]", gridSliceNoticeNotRun},
		} {
			g.slice.draft.SetText(tc.draft)
			analysisPaint(t, d)
			if g.sliceNotice() != i18n.Shared(lang, "desktop.science.grid.slice.pending") {
				t.Fatal("old error shown after editing")
			}
			analysisClick(t, d, preview)
			if !g.slice.on || g.slice.view != v || v.state.Selected() != 1 || v.active != 2 || g.slice.notice != tc.kind || g.slice.draft.Text() != tc.draft || len(f.sent) != 0 {
				t.Fatalf("invalid %q lost the previous cursor or produced wrong notice %d", tc.draft, g.slice.notice)
			}
			if reason := g.sliceIssue(); reason == "" || g.sliceNotice() != i18n.SharedFormat(lang, "desktop.science.grid.slice.previous", map[string]string{"reason": reason}) {
				t.Fatalf("unclear refusal for %q: %q", tc.draft, g.sliceNotice())
			}
		}
		analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.actions"))
		analysisClick(t, d, i18n.SharedFormat(lang, "desktop.science.grid.slice.copyPrevious", map[string]string{"rows": "2", "columns": "2"}))
		if *copied != "dose_mg\tsite\n2\tSeattle\n12.75\tNY" {
			t.Fatalf("copied %q", *copied)
		}
		g.slice.draft.SetText("3 | 1")
		analysisPaint(t, d)
		analysisClick(t, d, preview)
		if g.slice.view == v || g.sliceNotice() != "" || g.sliceCopyLabel() != i18n.Shared(lang, "desktop.science.grid.slice.copy") || len(f.sent) != 0 {
			t.Fatal("valid replacement left the old preview or warning")
		}
		// Losing a source field always retires the previous view.
		g.page.Rows[2] = nil
		g.slice.draft.SetText("4 | 7")
		if reason := g.applyLoadedSlice(); reason == "" || g.slice.on || g.slice.view != nil {
			t.Fatal("unavailable preview survived")
		}
	}
}
