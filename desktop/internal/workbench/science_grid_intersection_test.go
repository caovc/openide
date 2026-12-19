package workbench

import (
	"reflect"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestScienceGridKeepIntersectsBothOrBranches(t *testing.T) {
	a := "1"
	g, m := gridKeepFixture(datasession.Column{Name: "amount", Type: "character"}, &a, &a)
	g.request.Filters = []datasession.Filter{{Column: 31, Op: "eq", Value: "A"}, {Column: 31, Op: "eq", Value: "B", Or: true}}
	previous := cloneQueryFilters(g.request.Filters)
	m.keep = g.gridKeepRule(m, false)
	if m.keep == nil || m.keep.issue != "" {
		t.Fatalf("selection unavailable: %+v", m.keep)
	}
	g.openGridKeep(m, false)
	if !g.open {
		t.Fatal("the filter draft did not open")
	}
	_, rules := g.preparedFilters()
	if len(rules) != 3 || rules[0].Op != "in" {
		t.Fatalf("unexpected draft %+v", rules)
	}
	n, err := datasession.CountFilterMatches(rules, [][]bool{{true, false, true}, {true, false, false}, {false, true, false}})
	if err != nil || n != 1 {
		t.Fatalf("intersection matched %d rows, want only A with value 1 (%v), filters %+v", n, err, rules)
	}
	if !reflect.DeepEqual(g.request.Filters, previous) {
		t.Fatal("the draft changed the accepted request")
	}
}

func TestScienceGridIntersectionTruthTables(t *testing.T) {
	type filter = datasession.Filter
	a, b, c, d := filter{Column: 1}, filter{Column: 2, Or: true}, filter{Column: 3}, filter{Column: 4, Or: true}
	ab := []filter{{Column: 1, Group: 8}, {Column: 2, Group: 8, Or: true}}
	groupedC := filter{Column: 3, Group: 7, GroupOr: true}
	paused := filter{Column: 1, Paused: true}
	pausedOr := filter{Column: 2, Paused: true, Or: true}
	value := filter{Column: 5, Op: "in", Values: []string{"cedar"}}
	between := []filter{{Column: 5}, {Column: 6}}
	mixed := []filter{{Column: 5, Group: 1}, {Column: 6, Group: 1, Or: true}}
	for _, tc := range []struct {
		name         string
		saved, extra []filter
		allowed      bool
	}{
		{"plain OR", []filter{a, b}, []filter{value}, true},
		{"paused OR", []filter{paused, b}, mixed, true},
		{"AND plus OR", []filter{a, b, c}, between, true},
		{"paused OR leader", []filter{a, pausedOr, c}, mixed, true},
		{"sparse group numbers", ab, mixed, true},
		{"outer group connector", []filter{ab[0], ab[1], groupedC, {Column: 4, Group: 7, GroupOr: true}}, mixed, true},
		{"three branches", []filter{a, b, c, d}, []filter{value}, true},
		{"too many leaves", []filter{a, b, c, d}, mixed, false},
		{"leading paused branch", []filter{paused, b, c}, []filter{value}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved, extra := cloneQueryFilters(tc.saved), cloneQueryFilters(tc.extra)
			got, ok := gridIntersectFilters(tc.saved, tc.extra...)
			if ok != tc.allowed || (!ok && got != nil) {
				t.Fatalf("draft %v: %+v", ok, got)
			}
			if !ok {
				return
			}
			if len(got) > queryMaxFilters || datasession.ValidateFilterGroups(got) != nil {
				t.Fatalf("malformed %+v", got)
			}
			// Each assignment represents one input row. Verify every OR
			// branch with both active and paused leaves.
			for bits := 0; bits < 64; bits++ {
				match := func(draft []filter) bool {
					q := scienceQuery{filters: draft}
					_, active := q.preparedFilters()
					if len(active) == 0 {
						return true
					}
					masks := make([][]bool, len(active))
					for i, rule := range active {
						masks[i] = []bool{bits&(1<<(rule.Column-1)) != 0}
					}
					n, err := datasession.CountFilterMatches(active, masks)
					if err != nil {
						t.Fatalf("invalid active rule: %v", err)
					}
					return n == 1
				}
				if match(got) != (match(saved) && match(extra)) {
					t.Fatalf("bits %06b, got %+v", bits, got)
				}
			}
			for i := range got {
				if len(got[i].Values) > 0 {
					got[i].Values[0] = "changed"
				}
			}
			if !reflect.DeepEqual(tc.saved, saved) || !reflect.DeepEqual(tc.extra, extra) {
				t.Fatal("draft aliases the previous filters or the clicked value")
			}
		})
	}
}
