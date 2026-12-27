package workbench

import (
	"encoding/csv"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

func TestScienceGridTransposeBounds(t *testing.T) {
	for _, tc := range []struct {
		rows, columns int
		allowed       bool
	}{{13, 13, true}, {500, 50, true}, {500, 51, false}, {501, 50, false}} {
		t.Run(strconv.Itoa(tc.rows)+"x"+strconv.Itoa(tc.columns), func(t *testing.T) {
			f := gridPreviewFixture(tc.rows, tc.columns, i18n.Chinese, false)
			g := &f.tab.grid
			g.startCells(0, 1, false)
			g.extendCells(tc.rows-1, tc.columns)
			g.toggleTranspose()
			if g.transpose.on != tc.allowed || len(f.sent) != 0 {
				t.Fatalf("unexpected state: transpose %v, requests %d", g.transpose.on, len(f.sent))
			}
			if !tc.allowed {
				if tip := g.transposeNotice(); g.transpose.notice != gridTransposeNoticeTooLarge || !strings.Contains(tip, "500") || !strings.Contains(tip, "50") {
					t.Fatalf("missing size limits: %q", tip)
				}
				return
			}
			if len(g.transpose.headers) != tc.rows || len(g.transpose.lines) != tc.columns || g.transpose.lines[tc.columns-1].values[tc.rows-1] != *g.page.Rows[tc.rows-1][tc.columns-1] {
				t.Fatal("last transposed cell is not the last source value")
			}
		})
	}
}

func TestScienceGridTransposeWideRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises transpose with a full R page")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `
 visits <- data.frame(id=1:500,note=rep("ok",500),row.names=paste0("case-",1:500))
 visits$note[500:498] <- c("",NA,"tab\tand\nquote\"")
 for (j in 3:50) visits[[paste0("score",j)]] <- visits$id+j`})
	send(datasession.Request{Op: "table", Name: "visits", Limit: 500, ColumnLimit: 50, SortColumn: 1, Descending: true})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || len(tab.page.Rows) != 500 || len(tab.page.Columns) != 50 {
		t.Fatalf("missing full table: %.300s", p.science.console)
	}
	g, held := &tab.grid, tab.page
	g.startCells(0, 1, false)
	g.extendCells(499, 50)
	g.toggleTranspose()
	h.redraw()
	v := g.transpose.view
	if v == nil || len(v.columns) != 501 || v.columns[500].Title != "case-1" {
		t.Fatal("last row name missing from swapped columns")
	}
	copied := queryPreviewClipboard(t)
	previewGridClick(t, h.driver, v, 0, 1)
	if err := h.driver.Chord(ui.Primary, "c"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	title, tsv, ok := strings.Cut(*copied, "\n")
	if !ok || title != g.transposeRangeLabel() || !strings.Contains(tsv, "\nnote\t\"\"\t\t") {
		t.Fatal("copy lost the range or merged an empty string with NA")
	}
	reader := csv.NewReader(strings.NewReader(tsv))
	reader.Comma, reader.FieldsPerRecord = '\t', 501
	rows, err := reader.ReadAll()
	if err != nil || len(rows) != 51 || rows[0][1] != "case-500" || rows[0][500] != "case-1" || rows[1][1] != "500" || rows[1][500] != "1" ||
		rows[2][3] != "tab\tand\nquote\"" || rows[50][0] != "score50" || rows[50][500] != "51" {
		t.Fatalf("wrong copied axes or quoting: %d rows, %v", len(rows), err)
	}
	if p.science.busy || tab.page != held || g.page != held || !g.request.Descending || g.request.SortColumn != 1 || g.selected.Len() != 500 {
		t.Fatal("local transpose changed the accepted R page or selection")
	}
}

func BenchmarkScienceGridTranspose(b *testing.B) {
	for _, tc := range []struct {
		name       string
		rows, cols int
	}{{"12x12", 12, 12}, {"100x30", 100, 30}, {"500x50", 500, 50}} {
		f := gridPreviewFixture(tc.rows, tc.cols, i18n.English, false)
		g := &f.tab.grid
		g.startCells(0, 1, false)
		g.extendCells(tc.rows-1, tc.cols)
		b.Run(tc.name+"/capture", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				g.transpose = g.captureTranspose()
				if !g.transpose.on {
					b.Fatal("no swapped preview")
				}
			}
		})
		g.transpose = g.captureTranspose()
		b.Run(tc.name+"/copy", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if out, err := g.selectionTSV(); err != nil || len(out) == 0 {
					b.Fatalf("empty TSV: %v", err)
				}
			}
		})
	}
}
