package datasession

import (
	"context"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// Opt in on an idle host. Time the actual desktop-to-Ark request, excluding
// fixture setup and verification. Timings are evidence, never pass criteria.
func TestArkTableMillion(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" || os.Getenv("OPENIDE_TEST_ARK_SCALE") != "1" {
		t.Skip("set OPENIDE_TEST_ARK_SCALE=1 and OPENIDE_TEST_ARK_ADAPTER")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	client := NewWithArk(ctx, t.TempDir(), "", func(ctx context.Context) (string, error) { return adapter, ctx.Err() })
	defer func() {
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := client.Wait(shutdown); err != nil {
			t.Errorf("closing Ark: %v", err)
		}
	}()
	do := func(req Request) (Response, time.Duration) {
		t.Helper()
		req.MergeConsole = true
		start := time.Now()
		r, err := client.Do(ctx, req)
		elapsed := time.Since(start)
		if err != nil || !r.OK {
			t.Fatalf("%s %s at %d: %v %.250s", req.Op, req.Name, req.Offset, err, r.Error)
		}
		return r, elapsed
	}
	do(Request{Op: "start"})
	ready, setup := do(Request{Op: "execute", Code: `
stopifnot(interactive())
scale_data <- local({
  id <- as.double(seq_len(1000000L))
  data.frame(id = id, bucket = (id - 1) %% 10,
             setNames(lapply(2:24, function(j) id + j * 1000000), paste0("v", 2:24)))
})
cat(R.version.string, R.version$platform, as.numeric(object.size(scale_data)), "bytes")
`})
	t.Logf("setup %v, %s", setup, ready.Output)
	plain := Request{Op: "table", Name: "scale_data", Limit: 100, ColumnLimit: 25}
	first, elapsed := do(plain)
	checkMillionPage(t, first.Table, 0, false)
	t.Logf("first ever page %v", elapsed)
	query := plain
	query.Filters = []Filter{{Column: 1, Op: "ge", Value: "500001"}}
	query.SortColumn = 2
	query.SortKeys = []SortKey{{Column: 1, Descending: true}}
	for _, tc := range []struct {
		label   string
		req     Request
		refresh bool
		stride  int
	}{
		{"first-page-refresh", plain, true, 0},
		{"sequential", plain, false, 100},
		{"deep", plain, false, 49999},
		{"rebuild-index", query, true, 0},
		{"indexed-sequential", query, false, 100},
		{"indexed-deep", query, false, 24997},
	} {
		sampleArkTable(t, tc.label, func(i int) time.Duration {
			req := tc.req
			req.Refresh = tc.refresh
			req.Offset = tc.stride * (i + 1)
			if i == 19 && tc.stride > 100 {
				req.Offset = 999900
				if len(req.Filters) != 0 {
					req.Offset = 499900
				}
			}
			reply, elapsed := do(req)
			checkMillionPage(t, reply.Table, req.Offset, len(req.Filters) != 0)
			return elapsed
		})
	}
	// Preserve the shape and query but change one matching row. The next
	// ordinary read must not reuse its pre-execution index.
	do(Request{Op: "execute", Code: "scale_data$id[999991L] <- 0"})
	changed, _ := do(query)
	p := changed.Table
	if p == nil || p.Total != 499999 || len(p.SourceRows) != 100 || p.SourceRows[0] != 999981 {
		t.Fatal("stale index after changing a value in place")
	}
	do(Request{Op: "execute", Code: `
choices <- data.frame(id = seq_len(1000000L), tag = "ordinary", stringsAsFactors = FALSE)
choices$tag[c(4096L, 4097L, 8193L, 1000000L)] <- c("rare-a", "rare-b", "rare-b", "rare-end")
`})
	for _, tc := range []struct {
		label   string
		column  int
		search  string
		filters []Filter
		want    []string
	}{
		{"short-circuit", 1, "", nil, nil},
		{"no-match", 2, "absent", nil, []string{}},
		{"boundaries", 2, "RARE", nil, []string{"rare-a", "rare-b", "rare-end"}},
		{"filtered", 2, "rare", []Filter{{Column: 1, Op: "gt", Value: "4096"}}, []string{"rare-b", "rare-end"}},
	} {
		sampleArkTable(t, tc.label, func(i int) time.Duration {
			reply, elapsed := do(Request{Op: "columnValues", Silent: true, Name: "choices",
				ValueColumn: tc.column, ValueSearch: tc.search, Filters: tc.filters})
			if tc.want == nil {
				if !reply.MoreValues || len(reply.Values) != 100 || reply.Values[0] != "1" || reply.Values[99] != "100" {
					t.Fatalf("%s: missing cap or wrong order", tc.label)
				}
			} else if reply.MoreValues || !slices.Equal(reply.Values, tc.want) {
				t.Fatalf("%s: got %q, more=%v", tc.label, reply.Values, reply.MoreValues)
			}
			return elapsed
		})
	}
}

func sampleArkTable(t *testing.T, label string, sample func(int) time.Duration) {
	t.Helper()
	var times [20]time.Duration
	for i := range times {
		times[i] = sample(i)
	}
	slices.Sort(times[:])
	t.Logf("%s n=20 median=%v p95=%v max=%v", label, (times[9]+times[10])/2, times[18], times[19])
}

func checkMillionPage(t *testing.T, page *Table, offset int, query bool) {
	t.Helper()
	total := 1000000
	if query {
		total /= 2
	}
	if page == nil || page.Total != total || page.Offset != offset || len(page.Rows) != 100 ||
		len(page.SourceRows) != 100 || page.TotalColumns != 25 || len(page.Columns) != 25 || page.ColumnOffset != 0 {
		t.Fatalf("wrong dimensions at offset %d, query=%v", offset, query)
	}
	for row, cells := range page.Rows {
		i := offset + row
		id := i + 1
		if query {
			// Ten buckets of 50,000 ids, descending within each bucket.
			id = 999991 + i/50000 - 10*(i%50000)
		}
		if page.SourceRows[row] != id || len(cells) != 25 {
			t.Fatalf("at display row %d got source row %d and %d cells, want %d and 25", i+1, page.SourceRows[row], len(cells), id)
		}
		for j, cell := range cells {
			want := id + j*1000000
			if j == 1 {
				want = (id - 1) % 10
			}
			if cell == nil {
				t.Fatalf("unexpected NA at row %d, column %d", id, j+1)
			}
			if got, err := strconv.ParseFloat(*cell, 64); err != nil || got != float64(want) {
				t.Fatalf("row %d, column %d: got %q, want %d", id, j+1, *cell, want)
			}
		}
	}
}
