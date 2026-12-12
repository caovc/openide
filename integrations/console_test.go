package integrations

import (
	"iter"
	"slices"
	"strings"
	"testing"
)

func consoleNames(values ...string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, name := range values {
			if !yield(name, "numeric") {
				break
			}
		}
	}
}

func TestConsoleSuggestionsContext(t *testing.T) {
	scope := ConsoleScope{
		Variables: consoleNames("数据集", "data", "data frame", "data\\`example"),
		Tables: func(yield func(string, ConsoleNames) bool) {
			if yield("data frame", consoleNames("id")) {
				yield("data", consoleNames("count", "cost (USD)", "count", "if"))
			}
		},
		History: []string{"data <- iris", "data <- iris", "data\nrm(data)", "print(data)"},
	}
	for _, tc := range []struct {
		draft, replacement, want string
	}{
		{"结果 <- 数字|", "", ""},
		{"结果 <- 数据|", "数据集", "结果 <- 数据集"},
		{"plot(da|, y)", "`data frame`", "plot(`data frame`, y)"},
		{"plot(da|, y)", "`data\\\\\\`example`", "plot(`data\\\\\\`example`, y)"},
		{"mean(data$co|)", "`cost (USD)`", "mean(data$`cost (USD)`)"},
		{"data$|", "`if`", "data$`if`"},
		{"`data frame`$|", "id", "`data frame`$id"},
		{"`data frame`$co|", "", ""},
		{"da|", "data <- iris", "data <- iris"},
		{"mea|n(x)", "", ""},
		{"mea|(data)", "mean", "mean(data)"},
		{"# foo\nme|", "mean()", "# foo\nmean()"},
		{"data$co|", "count", "data$count"},
		{"x <- 'mea|'", "", ""},
		{"x <- \"\\\"mea|", "", ""},
		{"x <- `mea|", "", ""},
		{"# mea|", "", ""},
		{"other$co|", "", ""},
		{"metadata$co|", "", ""},
		{"x$data$co|", "", ""},
		{"x@co|", "", ""},
		{"pkg::mea|", "", ""},
		{"data|", "", ""},
	} {
		left, right, _ := strings.Cut(tc.draft, "|")
		code := left + right
		result := R.ConsoleSuggestions(code, len(left), false, scope)
		if tc.replacement == "" {
			if len(result.Items) != 0 {
				t.Errorf("%q unexpected suggestions %+v", tc.draft, result)
			}
			continue
		}
		matches := 0
		for _, item := range result.Items {
			if item.Insert == tc.replacement {
				matches++
				if got := code[:result.Start] + item.Insert + code[result.End:]; got != tc.want {
					t.Errorf("%q became %q, want %q", tc.draft, got, tc.want)
				}
			}
		}
		if matches != 1 {
			t.Errorf("%q expected one %q, got %+v", tc.draft, tc.replacement, result)
		}
	}
}

func TestConsoleSuggestionsBoundsAndProvider(t *testing.T) {
	for _, tc := range []struct {
		p      *Provider
		code   string
		cursor int
	}{
		{&SAS, "mean", 4}, {&R, "中", 1}, {&R, "abc", -1}, {&R, "a", 2}, {&R, strings.Repeat(" ", consoleMaxDraft+1), 0},
	} {
		if got := tc.p.ConsoleSuggestions(tc.code, tc.cursor, true, ConsoleScope{}); len(got.Items) > 0 {
			t.Fatalf("unexpected suggestions: %v", got)
		}
	}
	empty := R.ConsoleSuggestions("", 0, true, ConsoleScope{})
	if len(empty.Items) != consoleMaxSuggestions || !slices.ContainsFunc(empty.Items, func(item ConsoleSuggestion) bool { return item.Insert == "mean()" && item.InsideCall }) {
		t.Fatalf("expected bounded manual suggestions including mean(): %v", empty)
	}
}
