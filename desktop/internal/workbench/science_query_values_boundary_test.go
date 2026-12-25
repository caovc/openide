package workbench

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

// Distinct values need not arrive in the same order on different backends.
// At 101 entries any 100 valid members are sufficient, with an overflow hint.
func checkQueryValueBoundary(t *testing.T, lang i18n.Language, v *scienceQueryValues, count int) string {
	t.Helper()
	expected := min(count, queryMaxValues)
	if v == nil || v.token != 0 || v.failed || v.more != (count > expected) || len(v.matches) != expected {
		t.Fatalf("wrong candidate count or overflow at %d distinct values", count)
	}
	seen := make(map[int]bool, expected)
	for _, value := range v.matches {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > count || seen[n] {
			t.Fatalf("unexpected or repeated value %q at %d distinct values", value, count)
		}
		seen[n] = true
	}
	key := "desktop.scienceQuery.values.scope"
	if count > expected {
		key = "desktop.scienceQuery.values.more"
	}
	want := i18n.SharedFormat(lang, key, map[string]string{"count": strconv.Itoa(expected)})
	if got, warn := v.hint(lang); got != want || warn {
		t.Fatalf("unexpected count hint at %d: %q", count, got)
	}
	return want
}

func TestScienceQueryValuesBoundary(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese} {
		f := queryValuesFlow(lang, lang == i18n.Chinese)
		g := &f.tab.grid
		g.filters = []datasession.Filter{{Column: 1, Op: "in", Values: []string{"1"}}}
		page := g.page
		d := f.driver(t)
		for index, count := range []int{99, 100, 101} {
			analysisClick(t, d, strconv.Quote("1"))
			values := make([]string, min(count, queryMaxValues))
			for i := range values {
				values[i] = strconv.Itoa(count - i)
			}
			if len(f.sent) != index+1 {
				t.Fatalf("expected one new request at %d distinct values", count)
			}
			answerQueryValues(t, f, d, f.sent[len(f.sent)-1], datasession.Response{OK: true, Values: values, MoreValues: count > queryMaxValues})
			queryValuesStatus(t, d, checkQueryValueBoundary(t, lang, g.values, count))
			queryValuesKey(t, d, gfx.KeyEscape)
			if g.values != nil || !g.open || g.page != page {
				t.Fatal("canceling an exact-limit lookup changed the page or dismissed the filter editor")
			}
		}
	}
}

func TestScienceQueryValuesBoundaryRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises whole-column distinct values through the workbench")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	control := func(key string) { t.Helper(); h.sendNamed(h.shared(key)); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: `wide <- local({
  i <- seq_len(10001L)
  x <- as.data.frame(matrix(0L, nrow=length(i), ncol=30L))
  x$c31 <- 31000L+i
  x$n99 <- (i-1L) %% 99L+1L
  x$n100 <- (i-1L) %% 100L+1L
  x$n101 <- (i-1L) %% 101L+1L
  x$note <- c("East", strrep("x",513L), rep.int("East", 9998L), "West")
  x
})`})
	open := func(column, offset int, value string) *scienceGrid {
		t.Helper()
		send(datasession.Request{Op: "table", Name: "wide", Offset: offset, Limit: 50, ColumnOffset: 30, ColumnLimit: 5,
			Filters: []datasession.Filter{{Column: column, Op: "in", Values: []string{value}}}})
		tab := s.tables.recent
		if tab == nil || tab.page == nil || tab.page.Name != "wide" || tab.page.Offset != offset || tab.page.ColumnOffset != 30 || len(tab.page.Columns) != 5 {
			t.Fatalf("missing second column window for column %d: %.300s", column, s.console)
		}
		page := tab.page
		control("desktop.scienceQuery.title")
		h.sendNamed(strconv.Quote(value))
		h.settleChain()
		v := tab.grid.values
		if v == nil || v.column != column || v.token != 0 || v.failed || !slices.Equal(v.selected, []string{value}) || tab.page != page {
			t.Fatalf("failed to open the accepted field %d", column)
		}
		return &tab.grid
	}
	for i, count := range []int{99, 100, 101} {
		g := open(32+i, 50, "1")
		page, req := g.page, g.request
		queryValuesStatus(t, h.driver, checkQueryValueBoundary(t, a.language(), g.values, count))
		control("ui.cancel")
		control("ui.cancel")
		if g.page != page || g.request.Offset != 50 || g.request.ColumnOffset != 30 || !sameGridQuery(g.request, req) {
			t.Fatal("lookup changed row page, column window or accepted filter")
		}
	}
	g := open(35, 50, "East")
	if !g.values.more || len(g.values.matches) != 2 || !slices.Contains(g.values.matches, "East") || !slices.Contains(g.values.matches, "West") {
		t.Fatal("the 513-character value must be omitted, not truncated into a selectable condition")
	}
	control("ui.cancel")
	control("ui.cancel")
	g = open(31, 0, "31001")
	page := g.page
	for i, value := range []string{"31119", "41001"} {
		control("desktop.scienceQuery.values.find")
		if i > 0 {
			h.key(gfx.KeyEnd)
			for range len("31119") {
				h.key(gfx.KeyBackspace)
			}
		}
		h.typeText(value)
		h.key(gfx.KeyEnter)
		h.settleChain()
		if g.values == nil || g.values.more || !slices.Equal(g.values.matches, []string{value}) || !slices.Equal(g.values.selected, []string{"31001"}) || g.page != page {
			t.Fatalf("whole-column lookup missed %s or changed the source", value)
		}
	}
	control("ui.clear")
	h.sendNamed("41001")
	control("desktop.scienceQuery.values.use")
	if g.page != page || len(g.filters) != 1 || !slices.Equal(g.filters[0].Values, []string{"41001"}) {
		t.Fatal("confirming search must update the draft only")
	}
	control("desktop.scienceQuery.apply")
	if g.page == page || g.page.Total != 1 || g.page.ColumnOffset != 30 || g.raw(0, 1) == nil || *g.raw(0, 1) != "41001" {
		t.Fatal("applying the final choice did not select source row 10001 in the second column window")
	}
}
