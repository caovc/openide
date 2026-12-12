package workbench

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/integrations"
)

// Use a deterministic fixture without row names for overlap checks.
func gridExportFixture(req datasession.Request, total int) *datasession.Table {
	const width = 65
	p := &datasession.Table{QueryVersion: 1, Name: req.Name, PreviewID: req.PreviewID, Total: total, TotalColumns: width, Offset: req.Offset, ColumnOffset: req.ColumnOffset}
	for j := range min(req.ColumnLimit, width-req.ColumnOffset) {
		name := "v" + strconv.Itoa(req.ColumnOffset+j+1)
		p.Columns = append(p.Columns, datasession.Column{Name: name, Type: "character"})
	}
	for i := range min(req.Limit, total-req.Offset) {
		row := make([]*string, len(p.Columns))
		for j := range row {
			value := strconv.Itoa(req.Offset+i+1) + "-" + p.Columns[j].Name
			switch req.ColumnOffset + j {
			case 1:
				value = "=1+1"
			case 2:
				value = "-3.14"
			case 3:
				continue
			case 4:
				value = "quoted,\t\"value\"\nline"
			}
			row[j] = &value
		}
		p.Rows = append(p.Rows, row)
	}
	return p
}

func readGridExport(t *testing.T, path string, delimiter rune) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(strings.NewReader(string(data)))
	r.Comma = delimiter
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func TestScienceGridExportAllPages(t *testing.T) {
	for _, tc := range []struct {
		name          string
		delimiter     rune
		safe, headers bool
	}{
		{"protected CSV", ',', true, true}, {"raw TSV", '\t', false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "result")
			req := datasession.Request{Op: "table", StableOnly: true, Name: "demo", Query: "demo", Offset: 50, Limit: 50, ColumnOffset: 18, ColumnLimit: 12, SortColumn: 65, Descending: true,
				SortKeys: []datasession.SortKey{{Column: 1}}, Filters: []datasession.Filter{{Column: 3, Op: "present"}},
				ColumnGuards: []datasession.ColumnGuard{{Column: 65, Name: "v65", Type: "character"}, {Column: 1, Name: "v1", Type: "character"}, {Column: 3, Name: "v3", Type: "character"}},
			}
			source := gridExportFixture(req, 80)
			calls := 0
			fetch := func(q datasession.Request) (*datasession.Table, error) {
				calls++
				if q.Op != "table" || !q.StableOnly || q.Name != req.Name || q.Query != req.Query || q.SortColumn != 65 || !q.Descending || !slices.Equal(q.SortKeys, req.SortKeys) ||
					!slices.Equal(q.ColumnGuards, req.ColumnGuards) || len(q.Filters) != 1 || q.Filters[0].Column != 3 || q.Filters[0].Op != "present" ||
					q.Limit < 1 || q.ColumnLimit < 1 || q.Limit > 500 || q.ColumnLimit > 100 || q.Limit*q.ColumnLimit > 25000 {
					t.Fatal("export did not retain a bounded query")
				}
				return gridExportFixture(q, 80), nil
			}
			var progress []int
			err := exportScienceResult(t.Context(), path, source, req, tc.delimiter, tc.headers, tc.safe, false, fetch, func(done, total int) {
				if total != 80 {
					t.Fatal("wrong progress denominator")
				}
				progress = append(progress, done)
			})
			if err != nil || calls < 4 || !slices.Equal(progress, []int{50, 80}) {
				t.Fatalf("calls %d progress %v err %v", calls, progress, err)
			}
			rows := readGridExport(t, path, tc.delimiter)
			if tc.headers {
				if len(rows) != 81 || rows[0][0] != "v1" || rows[0][64] != "v65" {
					t.Fatal("missing full-width header")
				}
				rows = rows[1:]
			}
			formula := "=1+1"
			if tc.safe {
				formula = "'" + formula
			}
			if len(rows) != 80 {
				t.Fatal("wrong number of data rows")
			}
			for i, row := range rows {
				if len(row) != 65 || row[0] != strconv.Itoa(i+1)+"-v1" || row[64] != strconv.Itoa(i+1)+"-v65" || row[1] != formula || row[2] != "-3.14" || row[3] != "" || row[4] != "quoted,\t\"value\"\nline" {
					t.Fatalf("corrupt row %d", i+1)
				}
			}
		})
	}
}

func TestScienceGridExportAllStale(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*datasession.Table)
	}{
		{"old bridge", func(p *datasession.Table) { p.QueryVersion = 0 }},
		{"expired preview", func(p *datasession.Table) { p.PreviewID = "new" }},
		{"changed result", func(p *datasession.Table) { p.Total++ }},
		{"changed source", func(p *datasession.Table) { p.SourceTotal = new(int) }},
		{"extra field", func(p *datasession.Table) { p.TotalColumns++ }},
		{"missing row", func(p *datasession.Table) { p.Rows = p.Rows[1:] }},
		{"short row", func(p *datasession.Table) { p.Rows[0] = p.Rows[0][:1] }},
		{"wrong order", func(p *datasession.Table) { p.Rows[0], p.Rows[1] = p.Rows[1], p.Rows[0] }},
		{"wrong offset", func(p *datasession.Table) { p.Offset++ }},
		{"wrong column offset", func(p *datasession.Table) { p.ColumnOffset++ }},
		{"changed offscreen field", func(p *datasession.Table) { p.Columns[1].Type = "numeric" }},
		{"failed ordinal guard", func(p *datasession.Table) { p.RejectedColumns = []int{65} }},
		{"stale", func(p *datasession.Table) { p.Stale = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "existing.csv")
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			req := datasession.Request{Op: "table", StableOnly: true, Name: "demo", PreviewID: "pinned", Limit: 50, ColumnLimit: 3}
			fetch := func(q datasession.Request) (*datasession.Table, error) {
				p := gridExportFixture(q, 120)
				if q.Offset == 50 && q.ColumnOffset > 0 {
					tc.change(p)
				}
				return p, nil
			}
			err := exportScienceResult(t.Context(), path, gridExportFixture(req, 120), req, ',', true, true, false, fetch, nil)
			if !errors.Is(err, errScienceResultChanged) {
				t.Fatalf("accepted changed result: %v", err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
				t.Fatal("partially replaced the original")
			}
		})
	}
}

func TestScienceGridExportAllGuarded(t *testing.T) {
	req := datasession.Request{Op: "table", StableOnly: true, Name: "demo", Limit: 50, ColumnLimit: 4}
	source := gridExportFixture(req, 120)
	fetch := func(q datasession.Request) (*datasession.Table, error) { return gridExportFixture(q, 120), nil }
	for _, existing := range []bool{false, true} {
		for _, abort := range []bool{false, true} {
			path := filepath.Join(t.TempDir(), "target.csv")
			if existing {
				if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			err := exportScienceResult(ctx, path, source, req, ',', true, true, false, fetch, func(done, total int) {
				if done != total {
					return
				}
				if abort {
					cancel()
					return
				}
				if err := os.WriteFile(path, []byte("external"), 0600); err != nil {
					t.Fatal(err)
				}
			})
			cancel()
			text, readErr := os.ReadFile(path)
			if abort {
				if !errors.Is(err, context.Canceled) || existing && string(text) != "original" || !existing && !errors.Is(readErr, os.ErrNotExist) {
					t.Fatal("cancellation published data")
				}
			} else if !errors.Is(err, documentio.ErrConflict) || string(text) != "external" {
				t.Fatalf("lost concurrent edit: %v", err)
			}
		}
	}
	fetchEmpty := func(q datasession.Request) (*datasession.Table, error) { return gridExportFixture(q, 0), nil }
	path := filepath.Join(t.TempDir(), "empty.csv")
	if err := exportScienceResult(t.Context(), path, gridExportFixture(req, 0), req, ',', true, true, false, fetchEmpty, nil); err != nil {
		t.Fatal(err)
	}
	if rows := readGridExport(t, path, ','); len(rows) != 1 || len(rows[0]) != 65 || rows[0][64] != "v65" {
		t.Fatal("empty export lost its header")
	}
}

func TestScienceGridExportAllR(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 uses a live R session")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	root := t.TempDir()
	client := datasession.New(ctx, &integrations.R, root)
	defer func() {
		end, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := client.Wait(end); err != nil {
			t.Error(err)
		}
	}()
	oversized := 0
	query := func(q datasession.Request) (*datasession.Table, error) {
		r, err := client.Do(ctx, q)
		if err != nil {
			return nil, err
		}
		if !r.OK {
			if q.StableOnly && gridResultPageTooLarge(r.Error) {
				oversized++
				return nil, documentio.ErrTooLarge
			}
			return nil, errors.New(r.Error)
		}
		return r.Table, nil
	}
	_, err := query(datasession.Request{Op: "execute", Code: `demo <- data.frame(id=1:120, group=rep(c("A","B","C"),40), row.names=sprintf("subject-%03d", 1:120), stringsAsFactors=FALSE)
for (j in 3:65) demo[[sprintf("v%02d",j)]] <- seq_len(120) + j`})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "demo.csv")
	req := datasession.Request{Op: "table", StableOnly: true, Name: "demo", Offset: 50, Limit: 50, ColumnLimit: 4}
	for _, want := range []int{120, 80} {
		if want == 80 {
			req.Filters = []datasession.Filter{{Column: 2, Op: "in", Values: []string{"A", "B"}}}
			req.SortColumn, req.SortKeys = 2, []datasession.SortKey{{Column: 1, Descending: true}}
		}
		source, err := query(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := exportScienceResult(ctx, path, source, req, ',', true, true, true, query, nil); err != nil {
			t.Fatal(err)
		}
		rows := readGridExport(t, path, ',')
		if len(rows) != want+1 || len(rows[0]) != 66 || rows[0][0] != "row.names" || rows[0][65] != "v65" {
			t.Fatalf("wrong output for %d rows", want)
		}
		for i, row := range rows[1:] {
			id := i + 1
			if want == 80 {
				id = 118 + i/40 - 3*(i%40)
			}
			if row[0] != fmt.Sprintf("subject-%03d", id) || row[1] != strconv.Itoa(id) || row[65] != strconv.Itoa(id+65) {
				t.Fatalf("sorted result lost row or column identity at %d", i)
			}
		}
	}

	// The accepted 30-column page fits, but a 64-column export batch
	// exceeds R's 8 MiB limit. It must restart at row zero with fewer rows.
	if _, err := query(datasession.Request{Op: "execute", Code: `x <- matrix(strrep("a", 1536), nrow=100, ncol=64)`}); err != nil {
		t.Fatal(err)
	}
	req = datasession.Request{Op: "table", StableOnly: true, Name: "x", Limit: 100, ColumnLimit: 30}
	source, err := query(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := exportScienceResult(ctx, path, source, req, ',', false, true, false, query, nil); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != 100*64*(1536+1) || oversized != 1 {
		t.Fatalf("oversized pages=%d file=%v error=%v", oversized, info, err)
	}
}

// The default request has no stability guarantee. A repeated boundary
// column could be constant across every row, even with sort keys applied.
func TestScienceGridExportAllSASSingleRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sas.csv")
	req := datasession.Request{Op: "table", Name: "WORK.DEMO", Limit: 5, ColumnLimit: 3, Offset: 50, ColumnOffset: 61, SortColumn: 64}
	page := func(q datasession.Request, rows, width int) *datasession.Table {
		result := &datasession.Table{Name: q.Name, QueryVersion: 1, Offset: q.Offset, ColumnOffset: q.ColumnOffset, Total: rows, TotalColumns: width}
		for i := range q.ColumnLimit {
			result.Columns = append(result.Columns, datasession.Column{Name: "c" + strconv.Itoa(q.ColumnOffset+i+1), Type: "character"})
		}
		tie := "same"
		for i := range q.Limit {
			row := make([]*string, q.ColumnLimit)
			for j := range row {
				value := strconv.Itoa(q.Offset + i + 1)
				row[j] = &value
				if q.ColumnOffset+j+1 == 64 {
					row[j] = &tie
				}
			}
			result.Rows = append(result.Rows, row)
		}
		return result
	}
	source := page(req, 500, 100)
	calls := 0
	fetch := func(q datasession.Request) (*datasession.Table, error) {
		calls++
		if calls != 1 || q.StableOnly || q.Offset != 0 || q.ColumnOffset != 0 || q.Limit != 500 || q.ColumnLimit != 100 || q.SortColumn != 64 {
			t.Fatal("SAS export attempted a partial or repeated SELECT")
		}
		return page(q, 500, 100), nil
	}
	if !gridResultSinglePage(source) {
		t.Fatal("bridge limit should fit one request")
	}
	if err := exportScienceResult(t.Context(), path, source, req, ',', true, true, false, fetch, nil); err != nil {
		t.Fatal(err)
	}
	rows := readGridExport(t, path, ',')
	if calls != 1 || len(rows) != 501 || len(rows[0]) != 100 || rows[500][63] != "same" || rows[500][99] != "500" {
		t.Fatal("incomplete single-read export")
	}
	for _, shape := range [][2]int{{501, 100}, {500, 101}, {501, 101}} {
		source = page(req, shape[0], shape[1])
		if gridResultSinglePage(source) {
			t.Fatal("oversize SAS export should be disabled")
		}
		if err := exportScienceResult(t.Context(), path, source, req, ',', true, true, false, fetch, nil); !errors.Is(err, errGridResultUnstable) {
			t.Fatalf("unexpected multi-read error: %v", err)
		}
	}
	if after := readGridExport(t, path, ','); calls != 1 || len(after) != 501 || after[500][99] != "500" {
		t.Fatal("rejected multi-page export changed the file")
	}
}

func TestScienceGridExportAllAdaptiveWindows(t *testing.T) {
	if !gridResultPageTooLarge("Session result exceeds 16 MiB") || gridResultPageTooLarge("user data exceeds 16 MiB") {
		t.Fatal("only the bundled frame error should be retried")
	}
	req := datasession.Request{Op: "table", Name: "demo", StableOnly: true, Limit: 100, ColumnLimit: 30}
	path := filepath.Join(t.TempDir(), "wide.csv")
	calls := 0
	fetch := func(q datasession.Request) (*datasession.Table, error) {
		calls++
		if calls > 16 {
			t.Fatal("paging made no progress")
		}
		// Simulate an oversized last window after a partial horizontal
		// batch. Reducing only its row count would break row alignment.
		if q.ColumnOffset > 0 && q.Limit > 25 {
			return nil, documentio.ErrTooLarge
		}
		return gridExportFixture(q, 100), nil
	}
	var progress []int
	if err := exportScienceResult(t.Context(), path, gridExportFixture(req, 100), req, ',', true, true, false, fetch, func(done, total int) { progress = append(progress, done) }); err != nil {
		t.Fatal(err)
	}
	got := readGridExport(t, path, ',')
	if !slices.Equal(progress, []int{25, 50, 75, 100}) || len(got) != 101 || got[100][64] != "100-v65" {
		t.Fatal("retried batch duplicated headers or lost rows")
	}

	calls = 0
	fetch = func(q datasession.Request) (*datasession.Table, error) {
		calls++
		if calls > 3 {
			t.Fatal("single-column retry made no progress")
		}
		// The last two-column window cannot include its overlap.
		if q.ColumnOffset == 63 {
			return nil, documentio.ErrTooLarge
		}
		return gridExportFixture(q, 1), nil
	}
	if err := exportScienceResult(t.Context(), path, gridExportFixture(req, 1), req, ',', true, true, false, fetch, nil); err != nil {
		t.Fatal(err)
	}
	got = readGridExport(t, path, ',')
	if calls != 3 || len(got) != 2 || got[1][64] != "1-v65" {
		t.Fatal("final single column not emitted exactly once")
	}

	for _, stable := range []bool{true, false} {
		req.StableOnly = stable
		calls = 0
		fetch = func(q datasession.Request) (*datasession.Table, error) {
			calls++
			if calls > 7 || !stable && calls > 1 {
				t.Fatal("retried an indivisible or unstable page")
			}
			return nil, documentio.ErrTooLarge
		}
		err := exportScienceResult(t.Context(), path, gridExportFixture(req, 1), req, ',', true, true, false, fetch, nil)
		if !errors.Is(err, documentio.ErrTooLarge) || stable && calls != 7 || !stable && calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
		if got := readGridExport(t, path, ','); len(got) != 2 || got[1][64] != "1-v65" {
			t.Fatal("an oversized cell replaced the target")
		}
	}
}
