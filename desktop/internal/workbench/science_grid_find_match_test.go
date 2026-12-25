package workbench

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceGridFindModes(t *testing.T) {
	page := gridFindData(2)
	values := []string{"AB", "ab", "A+B", "ab AB", "", "上海\n杭州", strings.Repeat("海", 1<<14) + "臺北", "ςΣ", "K"}
	for i := range values {
		page.Rows[i/5][i%5] = &values[i]
	}
	page.Rows[1][4] = nil
	source := newGridFindSource(&scienceGrid{page: page})
	for _, tc := range []struct {
		query                   string
		sensitive, whole, regex bool
		bits                    uint64
	}{
		{"a+b", false, false, false, 1 << 2},
		{"ab", true, false, false, 1<<1 | 1<<3},
		{"ab", true, true, false, 1 << 1},
		{"ab", false, true, false, 1<<0 | 1<<1},
		{"σσ", false, true, false, 1 << 7},
		{"k", false, true, false, 1 << 8},
		{"A+B", false, false, true, 1<<0 | 1<<1 | 1<<3},
		{"a|ab", false, true, true, 1<<0 | 1<<1},
		{"a|ab", true, true, true, 1 << 1},
		{"^$", false, false, true, 1 << 4},
		{"^", false, false, true, (1 << 9) - 1},
		{"(?s)上海.*杭州", false, true, true, 1 << 5},
		{"(?s)AB.*上海", false, false, true, 0},
		{"臺北$", false, false, true, 1 << 6},
		{"海+臺北$", true, true, true, 1 << 6},
		{"臺北$", true, true, true, 0},
		{"\\QA+B", false, true, true, 1 << 2},
		{"(?i)k", true, true, true, 1 << 8},
	} {
		key := gridFindKey{query: tc.query, gridFindOptions: gridFindOptions{matchCase: tc.sensitive, whole: tc.whole, regex: tc.regex}}
		got, err := source.search(t.Context(), key)
		if err != nil || got.problem != (gridFindProblem{}) || len(got.matches) != 1 || got.matches[0] != tc.bits {
			t.Errorf("search %+v = %+v, %v, want bitmap %b", key, got, err, tc.bits)
		}
	}
}

func TestScienceGridFindRegexValidation(t *testing.T) {
	source := newGridFindSource(&scienceGrid{page: gridFindData(2)})
	for _, tc := range []struct {
		query string
		at    int
	}{
		{"上海[", 3},
		{"沪(杭", 4},
		{"沪(杭))", 5},
		{"沪\\", 2},
		{"沪\\1", 2},
		{"沪(?=杭)", 2},
		{"沪[月", 2},
	} {
		for _, sensitive := range []bool{false, true} {
			key := gridFindKey{query: tc.query, gridFindOptions: gridFindOptions{regex: true, matchCase: sensitive}}
			result, err := source.search(t.Context(), key)
			p := result.problem
			if err != nil || result.total != 0 || result.matches != nil || p.at != tc.at || p.label(i18n.English) == "" || p.label(i18n.Chinese) == "" {
				t.Errorf("validation %+v = %+v, %v, want character %d", key, result, err, tc.at)
			}
		}
	}
	key := gridFindKey{query: strings.Repeat("海", gridFindRegexLimit), gridFindOptions: gridFindOptions{regex: true}}
	result, err := source.search(t.Context(), key)
	if err != nil || result.problem != (gridFindProblem{}) {
		t.Fatalf("boundary counted bytes instead of runes: %+v %v", result, err)
	}
	key.query += "海"
	result, err = source.search(t.Context(), key)
	if err != nil || !result.problem.long || result.matches != nil {
		t.Fatalf("oversize regex reached scan: %+v %v", result, err)
	}
	key.regex = false
	result, err = source.search(t.Context(), key)
	if err != nil || result.problem != (gridFindProblem{}) || len(result.matches) != 1 {
		t.Fatalf("regex limit applied to literal: %+v %v", result, err)
	}
}

func TestScienceGridFindSnapshot(t *testing.T) {
	g := &projectedPinGrid(i18n.English, false).tab.grid
	source := newGridFindSource(g)
	clear(g.pinLocals)
	key := gridFindKey{query: "CONFIRM(ED)?", gridFindOptions: gridFindOptions{whole: true, regex: true}}
	got, err := source.search(t.Context(), key)
	if err != nil || got.total != 1 || got.matches[0] != 1<<2 {
		t.Fatalf("search lost the snapshotted pin: %+v %v", got, err)
	}
	if got, err = newGridFindSource(g).search(t.Context(), key); err != nil || got.total != 0 {
		t.Fatalf("search included a removed pin: %+v %v", got, err)
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Time{})
	defer cancel()
	if got, err = source.search(ctx, key); !errors.Is(err, context.DeadlineExceeded) || got.total != 0 || len(got.matches) > 0 {
		t.Fatalf("expired search returned partial results: %+v %v", got, err)
	}
	ctx, stop := context.WithCancel(t.Context())
	reader := gridFindReader{ctx: ctx, text: strings.Repeat("海", gridFindCheckBytes)}
	if ch, _, err := reader.ReadRune(); err != nil || ch != '海' {
		stop()
		t.Fatalf("first character = %q %v", ch, err)
	}
	stop()
	for i := 0; i < gridFindCheckBytes; i++ {
		if _, _, err := reader.ReadRune(); errors.Is(err, context.Canceled) {
			return
		}
	}
	t.Fatal("canceled search scanned the entire cell")
}

// Trigger cancellation on a known scan checkpoint, independently of CPU speed.
type gridFindCancelContext struct {
	context.Context
	stop      context.CancelFunc
	remaining int
}

func (c *gridFindCancelContext) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.stop()
	}
	return c.Context.Err()
}

func TestScienceGridFindCancelWithinRow(t *testing.T) {
	for _, tc := range []struct {
		name, value, query string
		columns            int
	}{
		{"between-cells", "a", "^a$", 5},
		{"within-last-cell", strings.Repeat("a", 4096), ".{0,1000}Z", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := gridFindData(1)
			page.Columns, page.Rows[0] = page.Columns[:tc.columns], page.Rows[0][:tc.columns]
			for i := range page.Rows[0] {
				page.Rows[0][i] = &tc.value
			}
			source := newGridFindSource(&scienceGrid{page: page})
			key := gridFindKey{query: tc.query, gridFindOptions: gridFindOptions{regex: true}}
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			count := &gridFindCancelContext{Context: ctx, stop: stop, remaining: 5}
			got := source.scan(count, key, nil)
			if !errors.Is(ctx.Err(), context.Canceled) || got.matches != nil || got.total != 0 {
				t.Fatalf("scan missed cancellation or published partial results: %v, %+v", ctx.Err(), got)
			}
		})
	}
}

func BenchmarkScienceGridFindWindow(b *testing.B) {
	source := newGridFindSource(&scienceGrid{page: gridFindData(1000)})
	for _, tc := range []struct {
		name string
		key  gridFindKey
	}{
		{"literal", gridFindKey{query: "east"}},
		{"case", gridFindKey{query: "East", gridFindOptions: gridFindOptions{matchCase: true}}},
		{"whole", gridFindKey{query: "east", gridFindOptions: gridFindOptions{whole: true}}},
		{"regex", gridFindKey{query: "^e[ae]st$", gridFindOptions: gridFindOptions{regex: true}}},
		{"regexWhole", gridFindKey{query: "e[ae]st", gridFindOptions: gridFindOptions{regex: true, whole: true}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, err := source.search(b.Context(), tc.key)
				if err != nil || result.total != 500 {
					b.Fatalf("matches = %d, %v", result.total, err)
				}
			}
		})
	}
}
