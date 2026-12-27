package workbench

import (
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
)

func TestScienceGridSliceCodeMenu(t *testing.T) {
	copied := queryPreviewClipboard(t)
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		page := wideScrollPage(10, 8, 30, 5, 100, 35)
		page.Columns[0].Name = "dose-mg"
		page.Columns[1].Name = "dose-mg"
		f := newAnalysisGrid(page, datasession.Request{Op: "table", Name: page.Name, Limit: 8, Offset: 10, ColumnOffset: 30, ColumnLimit: 5, SortColumn: 32, Descending: true, Filters: []datasession.Filter{{Column: 31, Op: "present"}}}, lang, lang == i18n.Chinese)
		g := &f.tab.grid
		g.slice.open = true
		g.slice.draft.SetText("14,12-13 | 33,31-32")
		if reason := g.applyLoadedSlice(); reason != "" {
			t.Fatal(reason)
		}
		d := f.driver(t)
		analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.actions"))
		analysisClick(t, d, i18n.Shared(lang, "desktop.science.grid.slice.copyR"))
		if len(f.sent) != 1 {
			t.Fatalf("expected one translation, sent %d", len(f.sent))
		}
		req := f.sent[0]
		if req.Op != "queryCode" || req.QueryToken == 0 || !req.Silent || req.Name != page.Name || req.Code != "" || req.Limit != 0 || req.Offset != 0 || req.ColumnOffset != 0 || req.SortColumn != 32 ||
			!req.Descending || len(req.Filters) != 1 || req.Filters[0].Column != 31 {
			t.Fatalf("sent more than the accepted query: %+v", req)
		}
		if _, ok := g.sliceCodeRequest(); ok {
			t.Fatal("started a second translation")
		}
		const query = "base::local({ x <- demo; x })"
		f.app.receiveScienceFor(f.app.project, req, datasession.Response{OK: true, QueryCode: query}, nil, f.tab)
		if !strings.HasSuffix(*copied, ")("+query+")") || !strings.Contains(*copied, "rows <- base::c(14, 12:13)") || !strings.Contains(*copied, "columns <- base::c(33, 31:32)") ||
			strings.Contains(*copied, "dose-mg") || g.page != page || g.querySlice != nil || g.queryCodeToken != 0 || !g.slice.on || f.app.project.science.console != "" {
			t.Fatalf("wrong slice code, page or console: %q", *copied)
		}
		f.app.project.science.provider = &integrations.SAS
		analysisPaint(t, d)
		analysisClick(t, d, i18n.Shared(lang, "desktop.scienceGrid.actions"))
		for _, hit := range d.Snapshot().Hits {
			if hit.Label == i18n.Shared(lang, "desktop.science.grid.slice.copyR") {
				t.Fatal("SAS grid offered R code")
			}
		}
	}
}

func TestScienceGridSliceCodeGuard(t *testing.T) {
	copied := queryPreviewClipboard(t)
	*copied = "unchanged"
	for _, tc := range []string{"unnamed", "preview", "stale", "scroll", "draft", "incomplete", "edited", "changed", "closed", "late", "interrupted", "replaced", "whole"} {
		t.Run(tc, func(t *testing.T) {
			f := gridPreviewFixture(12, 6, i18n.English, false)
			g := &f.tab.grid
			g.slice.draft.SetText("1,3-4 | 3,1")
			if reason := g.applyLoadedSlice(); reason != "" {
				t.Fatal(reason)
			}
			g.slice.view = &gridPreviewTable{}
			blocked := true
			switch tc {
			case "unnamed":
				g.page.Name = ""
			case "preview":
				g.page.PreviewID = "anonymous"
			case "stale":
				g.stale = true
			case "scroll":
				g.pendingRows = &gridScrollRead{}
			case "draft":
				g.slice.draft.SetText("1 | 2")
			case "incomplete":
				g.page.Rows[0] = nil
			default:
				blocked = false
			}
			req, ok := g.sliceCodeRequest()
			if blocked {
				if ok || g.queryCodeToken != 0 || g.querySlice != nil {
					t.Fatal("submitted unavailable slice")
				}
				return
			}
			if !ok {
				t.Fatalf("cannot copy named slice %q", g.page.Name)
			}
			reply := datasession.Response{OK: true, QueryCode: "whole_table"}
			switch tc {
			case "edited":
				g.slice.draft.SetText("1 | 2")
			case "changed":
				g.slice.view = &gridPreviewTable{}
			case "closed":
				g.restoreSlice()
			case "late":
				f.tab.markStale()
			case "interrupted":
				reply.Interrupted = true
			case "replaced":
				g.page.Rows[0] = nil
			case "whole":
				next, ok := g.queryCodeRequest(false)
				if !ok {
					t.Fatal("missing whole table query")
				}
				f.app.receiveScienceFor(f.app.project, req, reply, nil, f.tab)
				if *copied != "unchanged" {
					t.Fatal("late slice changed the clipboard")
				}
				f.app.receiveScienceFor(f.app.project, next, reply, nil, f.tab)
				if *copied != "whole_table" {
					t.Fatal("whole query inherited slice")
				}
				return
			}
			f.app.receiveScienceFor(f.app.project, req, reply, nil, f.tab)
			if *copied != "unchanged" || g.querySlice != nil || g.queryCodeToken != 0 {
				t.Fatal("stale translation changed clipboard or blocked retry")
			}
		})
	}
}

func TestScienceGridSliceCodeIndex(t *testing.T) {
	values := make([]int, gridSliceMax)
	for i := range values {
		values[i] = 999999999 - i*2
	}
	code := gridSliceIndex(values)
	if strings.ReplaceAll(code, ",\n    ", ", ") != "base::c("+formatSliceNumbers(values, ", ", ":")+")" || gridSliceIndex([]int{3}) != "3" || gridSliceIndex([]int{2, 3, 4}) != "2:4" {
		t.Fatal("lost positions or order")
	}
	for line := range strings.SplitSeq(code, "\n") {
		if len(line) > 80 {
			t.Fatal("unbounded R input line")
		}
	}
}

func TestScienceGridSliceCodeRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 replays a copied R slice")
	}
	copied := queryPreviewClipboard(t)
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-CN"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `sample_grid <- data.frame(id=1:7, rows=11:17, columns=21:27)
names(sample_grid) <- c("case id", "剂量-mg", "剂量-mg")`})
	send(datasession.Request{Op: "table", Name: "sample_grid", Limit: 3, Offset: 1, ColumnLimit: 3, SortColumn: 1, Descending: true, Filters: []datasession.Filter{{Column: 1, Op: "ge", Value: "2"}}})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 6 || tab.page.Offset != 1 {
		t.Fatal("missing sorted table")
	}
	g := &tab.grid
	g.setContinuous(false)
	g.slice.open = true
	g.slice.draft.SetText("4,2 | 3,2,1")
	if reason := g.applyLoadedSlice(); reason != "" {
		t.Fatal(reason)
	}
	h.redraw()
	page, console := g.page, p.science.console
	h.clickLabeled(h.shared("desktop.scienceGrid.actions"))
	h.clickLabeled(h.shared("desktop.science.grid.slice.copyR"))
	h.settleChain()
	if *copied == "" || !g.slice.on || g.page != page || p.science.console != console || g.queryCodeToken != 0 || g.querySlice != nil {
		t.Fatal("copy ran code, lost the grid or failed to translate the query")
	}
	// The grid did not execute the copied code. Replay it explicitly here.
	one := gridSliceCode("base::as.matrix(sample_grid)", []int{5}, []int{3})
	typed := gridSliceCode("source_table", []int{4, 6}, []int{3, 2, 1})
	send(datasession.Request{Op: "execute", Code: "copied_check <- base::local({\nreplay <- " + *copied + "\nsingle <- " + one + `
stopifnot(identical(names(replay), c("剂量-mg","剂量-mg","case id")),
          identical(replay[[1]],c(24L,26L)), identical(replay[[3]],c(4L,6L)),
          identical(dim(single),c(1L,1L)), single[1,1]==25L)
for (pkg in c("data.table", "tibble")) {
  if (!requireNamespace(pkg, quietly=TRUE)) next
  source_table <- if (pkg == "data.table") data.table::as.data.table(sample_grid) else tibble::as_tibble(sample_grid, .name_repair="minimal")
  result <- ` + typed + `
  stopifnot(identical(names(result), names(replay)), identical(result[[1]], replay[[1]]),
            identical(result[[3]], replay[[3]]), identical(class(result), class(source_table)))
}
data.frame(success=1L)
})`})
	send(datasession.Request{Op: "table", Name: "copied_check", Limit: 1, ColumnLimit: 1})
	got := p.science.tables.recent
	if got == nil || got.page == nil || got.page.Name != "copied_check" || got.grid.Cell(0, 1) != "1" {
		t.Fatalf("R could not reproduce the selected values, shape or names: %s", p.science.console)
	}
}
