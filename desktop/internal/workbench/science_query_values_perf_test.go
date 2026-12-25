package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func pickerCandidates(prefix string) []string {
	values := make([]string, queryMaxValues)
	for i := range values {
		values[i] = prefix + strconv.Itoa(100+i)
	}
	return values
}

func TestScienceQueryValuesIndex(t *testing.T) {
	v := &scienceQueryValues{selected: []string{"earlier"}}
	choices := pickerCandidates(strings.Repeat("北", 509))
	v.acceptChoices(choices, false)
	v.selectShown()
	check := func() {
		t.Helper()
		for _, value := range append(slices.Clone(choices), "earlier", "later") {
			if v.picked(value) != slices.Contains(v.selected, value) {
				t.Fatal("check mark disagrees with the ordered filter")
			}
		}
	}
	check()
	if v.selected[0] != "earlier" || !slices.Equal(v.selected[1:], choices[:queryMaxValues-1]) || v.more {
		t.Fatal("select-shown lost the original order or confused the cap with an omitted result")
	}
	v.acceptChoices([]string{"later", "later", choices[0], strings.Repeat("北", 513), "\n"}, false)
	if !v.more || !slices.Equal(v.matches, []string{"later", choices[0]}) {
		t.Fatal("invalid or repeated candidate became selectable")
	}
	v.toggle("earlier")
	v.toggle("later")
	check()
	v.selectedOnly = true
	for _, value := range slices.Clone(v.selected) {
		v.toggle(value)
	}
	if len(v.selected) != 0 || v.selectedOnly {
		t.Fatal("deselecting the last checked value should restore candidate mode")
	}
	check()
	v.selectShown()
	check()
	if !slices.Equal(v.selected, v.matches) {
		t.Fatal("reselecting after a search lost values")
	}
}

func BenchmarkScienceQueryValues(b *testing.B) {
	for _, tc := range []struct{ name, prefix string }{
		{"short", "city"},
		{"common-prefix", strings.Repeat("北", 509)},
	} {
		choices := pickerCandidates(tc.prefix)
		b.Run(tc.name+"/receive", func(b *testing.B) {
			v := &scienceQueryValues{}
			b.ReportAllocs()
			for b.Loop() {
				v.acceptChoices(choices, false)
			}
		})
		b.Run(tc.name+"/select", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v := scienceQueryValues{matches: choices}
				v.selectShown()
			}
		})
		b.Run(tc.name+"/ten-checks", func(b *testing.B) {
			v := &scienceQueryValues{selected: slices.Clone(choices)}
			slices.Reverse(v.selected)
			v.picked(choices[0])
			b.ReportAllocs()
			for b.Loop() {
				for _, value := range choices[:10] {
					if !v.picked(value) {
						b.Fatal("missing selection")
					}
				}
			}
		})
	}
}
