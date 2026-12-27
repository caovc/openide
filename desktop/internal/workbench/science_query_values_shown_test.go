package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestScienceQueryValuesDeselectShown(t *testing.T) {
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		retained := []string{"A", "", " ", "上海"}
		if sas {
			lang = i18n.Chinese
			// SAS blank character values are missing, not a literal choice.
			retained = []string{"A", "上海"}
		}
		for _, op := range []string{"in", "not_in"} {
			f := queryValuesFlow(lang, sas)
			g := &f.tab.grid
			original := append([]string{"NA", retained[0], "AA"}, retained[1:]...)
			g.filters[0] = datasession.Filter{Column: 2, Op: op, Values: slices.Clone(original)}
			missing := datasession.Filter{Column: 2, Op: "missing"}
			g.filters = append(g.filters, missing)
			g.openQueryValues(0)
			v := g.values
			v.search = "A"
			req, ok := g.queryValuesRequest()
			if !ok {
				t.Fatal("no lookup")
			}
			d := f.driver(t)
			answerQueryValues(t, f, d, req, datasession.Response{OK: true, Values: []string{"AA", "NA", "AA"}, MoreValues: true})
			click := func(key string) { t.Helper(); analysisClick(t, d, i18n.Shared(lang, key)) }
			click("desktop.scienceQuery.values.deselectShown")
			if !slices.Equal(v.selected, retained) || v.picked("NA") || v.picked("AA") || !v.picked("A") || !slices.Equal(g.filters[0].Values, original) || len(f.sent) != 0 {
				t.Fatalf("%s: deselect affected hidden picks or the parent draft: %q", op, v.selected)
			}
			click("desktop.scienceQuery.values.selectAll")
			if !slices.Equal(v.selected, append(slices.Clone(retained), "AA", "NA")) {
				t.Fatalf("earlier search order or visible order changed: %q", v.selected)
			}
			click("desktop.scienceQuery.values.deselectShown")
			click("desktop.scienceQuery.values.use")
			if g.values != nil || !slices.Equal(g.filters[0].Values, retained) || g.filters[0].Op != op || len(g.filters) != 3 ||
				g.filters[2].Column != missing.Column || g.filters[2].Op != missing.Op || len(f.sent) != 0 || !slices.Equal(g.request.Filters[0].Values, []string{"A"}) {
				t.Fatalf("changed negation, missing rule or applied query: %+v", g.filters)
			}
		}
	}
}

func TestScienceQueryValuesDeselectLimit(t *testing.T) {
	f := queryValuesAtLimit(t, i18n.English, false)
	v := f.tab.grid.values
	original := slices.Clone(v.selected)
	v.acceptChoices([]string{"A10", "A1", "A101"}, false)
	d := f.driver(t)
	analysisClick(t, d, i18n.Shared(i18n.English, "desktop.scienceQuery.values.deselectShown"))
	want := slices.DeleteFunc(original, func(s string) bool { return s == "A10" || s == "A1" })
	if !slices.Equal(v.selected, want) || len(v.selected) != 98 || v.picked("A10") || v.picked("A1") || !v.picked("A11") || len(f.sent) != 0 {
		t.Fatal("full selection lost unrelated values or retained a stale membership index")
	}
	if remove, enabled := v.shownAction(); remove || !enabled {
		t.Fatal("failed to restore select-shown action")
	}
	v.acceptChoices([]string{"A11"}, false)
	if remove, enabled := v.shownAction(); !remove || !enabled {
		t.Fatal("checked subset is not removable")
	}
	for _, tc := range []string{"loading", "empty", "pending", "failed", "selectedOnly"} {
		trial := *v
		switch tc {
		case "loading":
			trial.token = 1
		case "pending":
			trial.search += "other"
		case "failed":
			trial.failed = true
		case "empty":
			trial.matches = nil
		case "selectedOnly":
			trial.selectedOnly = true
		}
		if remove, enabled := trial.shownAction(); remove || enabled {
			t.Fatalf("enabled a stale bulk operation for %s", tc)
		}
	}
}
