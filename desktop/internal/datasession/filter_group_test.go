package datasession

import (
	"encoding/json"
	"errors"
	"testing"
)

// demoGridMasks follows docs/development/openide-grid-demo.R: id 1:120,
// group repeats A, B, C, and 净 额 repeats 10, NA, 30, 10.
func demoGridMasks() (groupA, missing, idAtMost12 []bool) {
	const n = 120
	groupA = make([]bool, n)
	missing = make([]bool, n)
	idAtMost12 = make([]bool, n)
	for i := 0; i < n; i++ {
		groupA[i] = i%3 == 0
		missing[i] = i%4 == 1
		idAtMost12[i] = i < 12
	}
	return groupA, missing, idAtMost12
}

func TestFilterGroupParenthesesChangeRowCount(t *testing.T) {
	groupA, missing, idAtMost12 := demoGridMasks()
	orGroup := []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 3, Op: "missing", Group: 1, Or: true},
	}
	n, err := CountFilterMatches(orGroup, [][]bool{groupA, missing})
	if err != nil || n != 60 {
		t.Fatalf("(group = A OR net amount is missing) = %d (%v), want 60", n, err)
	}
	narrowed := []Filter{
		orGroup[0], orGroup[1],
		{Column: 1, Op: "le", Value: "12"},
	}
	n, err = CountFilterMatches(narrowed, [][]bool{groupA, missing, idAtMost12})
	if err != nil || n != 6 {
		t.Fatalf("id ≤ 12 on the whole group = %d (%v), want 6", n, err)
	}
	// The same three leaves without parentheses use AND-before-OR:
	// group = A OR (net amount is missing AND id ≤ 12).
	flat := []Filter{
		{Column: 2, Op: "eq", Value: "A"},
		{Column: 3, Op: "missing", Or: true},
		{Column: 1, Op: "le", Value: "12"},
	}
	n, err = CountFilterMatches(flat, [][]bool{groupA, missing, idAtMost12})
	if err != nil || n != 42 {
		t.Fatalf("removing the parentheses = %d (%v), want 42", n, err)
	}
	inside := []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 3, Op: "missing", Group: 1, Or: true},
		{Column: 1, Op: "le", Value: "12", Group: 1, Or: true},
	}
	n, err = CountFilterMatches(inside, [][]bool{groupA, missing, idAtMost12})
	if err != nil || n != 66 {
		t.Fatalf("id ≤ 12 inside the OR group = %d (%v), want 66", n, err)
	}
	allAnd := []Filter{
		{Column: 2, Op: "eq", Value: "A"},
		{Column: 3, Op: "missing"},
		{Column: 1, Op: "le", Value: "12"},
	}
	n, err = CountFilterMatches(allAnd, [][]bool{groupA, missing, idAtMost12})
	if err != nil || n != 1 {
		t.Fatalf("flat AND of the three conditions = %d (%v), want 1", n, err)
	}
	_, err = CountFilterMatches([]Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 1, Op: "le", Value: "12"},
		{Column: 3, Op: "missing", Group: 1, Or: true},
	}, [][]bool{groupA, idAtMost12, missing})
	if !errors.Is(err, ErrFilterGroup) {
		t.Fatalf("a split group was accepted: %v", err)
	}
}

func TestFilterGroupProtocolOmitsFlatAnd(t *testing.T) {
	req := Request{Op: "table", Name: "demo", Filters: []Filter{
		{Column: 2, Op: "eq", Value: "A", Group: 1},
		{Column: 3, Op: "missing", Group: 1, Or: true},
		{Column: 1, Op: "le", Value: "12"},
	}}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Filters []map[string]any `json:"filters"`
	}
	if err := json.Unmarshal(data, &wire); err != nil || len(wire.Filters) != 3 {
		t.Fatalf("grouped filters did not round-trip: %s (%v)", data, err)
	}
	if wire.Filters[0]["group"] != float64(1) || wire.Filters[0]["or"] != nil || wire.Filters[0]["groupOr"] != nil {
		t.Fatalf("group opener leaked a connector: %#v", wire.Filters[0])
	}
	if wire.Filters[1]["or"] != true || wire.Filters[1]["group"] != float64(1) {
		t.Fatalf("interior OR was dropped: %#v", wire.Filters[1])
	}
	if wire.Filters[2]["group"] != nil || wire.Filters[2]["or"] != nil {
		t.Fatalf("the condition outside the group was parenthesized: %#v", wire.Filters[2])
	}
	var got Request
	if err := json.Unmarshal(data, &got); err != nil || got.Filters[1].Or != true || got.Filters[2].Group != 0 {
		t.Fatalf("decoded groups: %+v (%v)", got.Filters, err)
	}
}
