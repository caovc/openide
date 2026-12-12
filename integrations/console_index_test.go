package integrations

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestConsoleIndexUpdates(t *testing.T) {
	var index, first, next, empty ConsoleIndex
	for _, packet := range []struct {
		dst  *ConsoleIndex
		body string
	}{
		{&first, `{"packages":[{"name":"stats","attached":true,"exports":["acf"]}],"members":[{"name":"cities","fields":["code"]}]}`},
		{&next, `{"members":[{"name":"forecast","arguments":["days"]}]}`},
		{&empty, `{"packages":[],"members":[]}`},
	} {
		if err := json.Unmarshal([]byte(packet.body), packet.dst); err != nil {
			t.Fatal(err)
		}
	}
	index.Update(&first)
	index.Update(nil)
	index.Update(&next)
	if len(index.Packages) != 1 || index.Packages[0].Name != "stats" || !index.Packages[0].Attached || !slices.Equal(index.Packages[0].Exports, []string{"acf"}) ||
		len(index.Members) != 1 || index.Members[0].Name != "forecast" || !slices.Equal(index.Members[0].Arguments, []string{"days"}) {
		t.Fatal("a members-only response should replace members and keep package metadata")
	}
	index.Update(&empty)
	if len(index.Packages) != 0 || len(index.Members) != 0 {
		t.Fatal("an explicit empty snapshot retained stale completions")
	}
}

func TestConsoleDynamicCompletion(t *testing.T) {
	scope := ConsoleScope{
		Index: ConsoleIndex{
			Packages: []ConsolePackage{
				{Name: "stats", Attached: true, Exports: []string{"acf", "acf2AR", "aggregate", "predict", "acf"}},
				{Name: "datasets", Attached: false, Exports: []string{"iris", "AirPassengers"}},
				{Name: "base", Attached: true, Exports: []string{"pi", "mean", "is.null"}},
			},
			Members: []ConsoleMember{
				{Name: "cities", Fields: []string{"case count", "中文", "if", "case count", "bad\nname"}},
				{Name: "user fn", Arguments: []string{"chart.Title", "alpha", "...", "two words"}},
				{Name: "mean", Arguments: []string{"custom"}},
			},
		},
		Variables: func(yield func(string, string) bool) {
			if yield("acfLocal", "logical") {
				yield("user fn", "function")
			}
		},
	}
	for _, tc := range []struct {
		draft, insert, source string
		kind                  ConsoleKind
	}{
		{"ac|", "acf", "stats", ConsoleExport},
		{"stats::|", "acf2AR", "stats", ConsoleExport},
		{"stats::pred|", "predict()", "stats", ConsoleFunction},
		{"stats::pred|(x)", "predict", "stats", ConsoleFunction},
		{"datasets::ir|", "iris", "datasets", ConsoleExport},
		{"datase|", "datasets::", "", ConsolePackageName},
		{"f(cities$ca|)", "`case count`", "cities", ConsoleColumn},
		{"cities$中|", "中文", "cities", ConsoleColumn},
		{"cities$|", "`if`", "cities", ConsoleColumn},
		{"user|", "`user fn`()", "", ConsoleFunction},
		{"`user fn`(ch|)", "chart.Title = ", "user fn", ConsoleArgument},
		{"`user fn`(nested(')'), al| = 2)", "alpha", "user fn", ConsoleArgument},
		{"`user fn`(nested(')'), tw|)", "`two words` = ", "user fn", ConsoleArgument},
		{"mean(cu|)", "custom = ", "mean", ConsoleArgument},
		{"base::mean(x, na|)", "na.rm = ", "mean", ConsoleArgument},
		{"read.csv(he|)", "header = ", "read.csv", ConsoleArgument},
		{"plot(df[1,2],\nxl|)", "xlab = ", "plot", ConsoleArgument},
	} {
		left, right, _ := strings.Cut(tc.draft, "|")
		got := R.ConsoleSuggestions(left+right, len(left), false, scope)
		hits := 0
		for _, item := range got.Items {
			if item.Insert == tc.insert {
				hits++
				if item.Kind != tc.kind || item.Source != tc.source {
					t.Fatalf("wrong source or kind for %s: %+v", tc.draft, item)
				}
			}
		}
		if hits != 1 {
			t.Fatalf("%s produced %d copies of %q, got %+v", tc.draft, hits, tc.insert, got.Items)
		}
	}
	if items := R.ConsoleSuggestions("ac", 2, false, scope).Items; len(items) < 2 || items[0].Label != "acfLocal" {
		t.Fatal("global names must precede attached exports")
	}
	for _, code := range []string{"stats:::ac", "other::ac", "stats::ir", "obj$cities$", "other$", "nested@ca", "'cities$", "# mean(x, na"} {
		if got := R.ConsoleSuggestions(code, len(code), true, scope); len(got.Items) != 0 {
			t.Errorf("unexpected suggestions for %q: %+v", code, got.Items)
		}
	}
	for _, code := range []string{"ir", "stats::", "cities$", "mean(x, na", "plot(df[1, xl", "unknown$mean(na"} {
		for _, item := range R.ConsoleSuggestions(code, len(code), false, scope).Items {
			if item.Insert == "iris" || item.Insert == "pi()" || strings.Contains(item.Insert, "\n") || item.Kind == ConsoleArgument {
				t.Fatalf("completion escaped its context for %q: %+v", code, item)
			}
		}
	}
}

func TestConsoleExportSearchBound(t *testing.T) {
	var scope ConsoleScope
	for i := range 4 {
		pkg := ConsolePackage{Name: "pkg" + strconv.Itoa(i), Attached: true}
		for j := range 4000 {
			pkg.Exports = append(pkg.Exports, "item"+strconv.Itoa(i*4000+j))
		}
		scope.Index.Packages = append(scope.Index.Packages, pkg)
	}
	if got := R.ConsoleSuggestions("item", 4, false, scope); len(got.Items) != consoleMaxSuggestions {
		t.Fatalf("expected bounded completion list, got %d entries", len(got.Items))
	}
	if got := R.ConsoleSuggestions("item1599", 8, false, scope); len(got.Items) != 10 || got.Items[9].Insert != "item15999" {
		t.Fatal("the final attached package should remain searchable")
	}
}
