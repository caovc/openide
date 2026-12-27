package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceGridSliceExport(t *testing.T) { checkSliceExport(t, false) }

func TestScienceGridSliceExportRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 saves a real sorted R slice")
	}
	checkSliceExport(t, true)
}

func checkSliceExport(t *testing.T, live bool) {
	t.Helper()
	lang := "zh-Hans"
	if live {
		lang = "en-US"
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{lang})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	req := datasession.Request{Op: "table", Name: "cohort", Limit: 3, Offset: 1, ColumnLimit: 3, ColumnOffset: 1, SortColumn: 1, Descending: true}
	if live {
		a.sendScience(p, datasession.Request{Op: "execute", Code: "cohort <- data.frame(id=1:5, tag=c('x',NA,'','M','z'), name=c('a','上海,南','O\"Brien','A\\tB','b'), text=c('p','=1+2','-12.5','@x','y'),row.names=c('one','二','三','四','five'),stringsAsFactors=FALSE); attr(cohort$tag,'label') <- '组别'; attr(cohort$name,'label') <- attr(cohort$text,'label') <- '项目'"})
		h.settleChain()
		a.sendScience(p, req)
	} else {
		table := &datasession.Table{Name: req.Name, QueryVersion: 1, Total: 5, Offset: 1, TotalColumns: 4, ColumnOffset: 1,
			Columns:  []datasession.Column{{Name: "tag", Type: "character", Label: "组别"}, {Name: "name", Type: "character", Label: "项目"}, {Name: "text", Type: "character", Label: "项目"}},
			Rows:     [][]*string{{new("M"), new("A\tB"), new("@x")}, {new(""), new("O\"Brien"), new("-12.5")}, {nil, new("上海,南"), new("=1+2")}},
			RowNames: []string{"四", "三", "二"}}
		a.showScienceTable(p, nil, table, req)
		h.redraw()
	}
	h.settleChain()
	tab := s.tables.recent
	if tab == nil || tab.page == nil || tab.page.Offset != 1 || tab.page.ColumnOffset != 1 {
		t.Fatal("missing column window")
	}
	g := &tab.grid
	page, console := g.page, s.console
	g.setContinuous(false)
	g.export.preview.scope = gridExportScopeMatching
	g.slice.open = true
	g.slice.draft.SetText("4,2-3 | 4,2,3")
	if issue := g.applyLoadedSlice(); issue != "" {
		t.Fatal(issue)
	}
	h.redraw()
	pick := func(key string) { t.Helper(); h.sendNamed(h.shared(key)); h.settleChain() }
	open := func() {
		t.Helper()
		pick("desktop.scienceGrid.actions")
		for _, hit := range h.driver.Snapshot().Hits {
			if hit.Label == h.shared("desktop.scienceGrid.exportCSV") || hit.Label == h.shared("desktop.science.grid.exportPreview.open") {
				t.Fatal("slice offered the parent table export")
			}
		}
		pick("desktop.science.grid.slice.export")
		if !g.keepExportPreview() || g.export.preview.slice != g.slice.view || g.export.preview.scope != gridExportScopeMatching {
			t.Fatal("failed to bind preview or overwrote the table scope")
		}
	}
	open()
	pick("desktop.science.grid.headerLabels")
	pick("desktop.science.grid.includeRowNames")
	pick("desktop.science.grid.missing.option")
	want := [][]string{{"row.names", "项目", "组别", "项目"}, {"二", "'=1+2", "<NA>", "上海,南"}, {"四", "'@x", "M", "A\tB"}, {"三", "-12.5", "", "O\"Brien"}}
	for _, ext := range []string{"csv", "tsv"} {
		delim := ','
		if ext == "tsv" {
			open()
			pick("desktop.science.grid.exportPreview.tsv")
			delim = '\t'
		}
		plan := g.exportPreviewPlan(live)
		if plan.block != gridExportReady || plan.local == nil || plan.rows != 3 || plan.columns != 4 || plan.remote ||
			plan.scope != gridExportScopeSlice || g.exportPreviewNeedsSchema(plan) || !slices.Equal(plan.checks, []gridExportCheck{{4, "项目"}, {3, "项目"}}) {
			t.Fatalf("lost slice dimensions or absolute duplicate ordinals: %+v", plan)
		}
		if got := previewRecords(t, plan.preview, delim); !slices.EqualFunc(got, want, func(x, y []string) bool { return slices.Equal(x, y) }) {
			t.Fatalf("incorrect preview rows %q", got)
		}
		path := filepath.Join(t.TempDir(), "slice."+ext)
		if err := h.driver.QueueSaveFile(path, nil); err != nil {
			t.Fatal(err)
		}
		pick("desktop.scienceGrid.export" + strings.ToUpper(ext))
		info, ok := h.driver.LastSaveFileRequest()
		if !ok || info.DefaultExtension != ext || !strings.Contains(info.Title, h.shared("desktop.science.grid.slice.exportTitle")) {
			t.Fatalf("missing slice in file dialog: %+v", info)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != plan.preview || !strings.Contains(string(data), "\"\"") {
			t.Fatalf("file did not match the preview: %q, %v", data, err)
		}
		if g.export.preview.open || g.export.preview.slice != nil || g.export.pending != nil || g.page != page || s.console != console || !g.slice.on {
			t.Fatal("save leaked a preview or changed the source")
		}
	}
}

func TestScienceGridSliceExportGuards(t *testing.T) {
	for _, tc := range []string{"partial", "stale", "draft", "changed", "closed", "pending", "replaced", "cancel", "marker"} {
		t.Run(tc, func(t *testing.T) {
			f := gridPreviewFixture(8, 4, i18n.English, false)
			f.app.project.science.provider = &integrations.SAS
			g := &f.tab.grid
			g.slice.open = true
			g.slice.draft.SetText("3,1 | 4,1")
			if reason := g.applyLoadedSlice(); reason != "" {
				t.Fatal(reason)
			}
			g.export.preview.scope = gridExportScopeLoaded
			d := f.driver(t)
			click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(g.language, key)) }
			click("desktop.scienceGrid.actions")
			click("desktop.science.grid.slice.export")
			plan := g.exportPreviewPlan(false)
			if plan.scope != gridExportScopeSlice || plan.local == nil || !g.keepExportPreview() || len(f.sent) > 0 ||
				!slices.Equal(plan.local.rows, []int{2, 0}) || !slices.Equal(plan.local.order.columns, []int{4, 1}) {
				t.Fatal("bad SAS export")
			}
			switch tc {
			case "partial":
				g.page.Rows[0] = nil
			case "stale":
				g.page.Stale = true
			case "draft":
				g.slice.draft.SetText("x[]")
			case "changed":
				g.slice.view = &gridPreviewTable{}
			case "closed":
				g.restoreSlice()
			case "pending":
				g.pendingRows = &gridScrollRead{}
			case "replaced":
				replacement := *g.page
				g.page = &replacement
			case "cancel":
				click("ui.cancel")
			case "marker":
				g.page.Rows[0][0] = new(gridMissingMarker)
				// The conflict message changes the dialog height. Use the
				// actual checkbox so Cancel is resolved after the relayout.
				click("desktop.science.grid.missing.option")
				if g.exportPreviewPlan(false).block != gridExportMarkerConflict {
					t.Fatal("marker collision missed")
				}
				click("ui.cancel")
			}
			if g.keepExportPreview() || g.export.preview.slice != nil || g.export.preview.scope != gridExportScopeLoaded || len(f.sent) > 0 {
				t.Fatal("stale slice retained its preview or changed its parent scope")
			}
			if tc == "draft" {
				analysisPaint(t, d)
				click("desktop.scienceGrid.actions")
				if !gridScrollHit(t, d, i18n.Shared(g.language, "desktop.science.grid.slice.export")).Disabled {
					t.Fatal("unapplied draft could be saved")
				}
			}
		})
	}
}
