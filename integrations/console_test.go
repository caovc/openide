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

func TestConsoleFunctionParameterHint(t *testing.T) {
	const staticFormals = "formula, family, data, subset, weights, na.action"
	hint := func(scope ConsoleScope, code string) ConsoleSuggestion {
		t.Helper()
		got := R.ConsoleSuggestions(code, len(code), false, scope)
		for _, item := range got.Items {
			if item.Kind == ConsoleFunction && item.Label == code+"()" {
				return item
			}
		}
		t.Fatalf("%q produced no function candidate: %+v", code, got.Items)
		return ConsoleSuggestion{}
	}
	if got := hint(ConsoleScope{}, "glm"); got.Detail != staticFormals || got.Documentation != "" {
		t.Fatalf("static formals = %+v", got)
	}
	if got := hint(ConsoleScope{}, "summary"); got.Detail != "" {
		t.Fatalf("summary invented a signature: %+v", got)
	}
	custom := ConsoleScope{Index: ConsoleIndex{Members: []ConsoleMember{{Name: "glm", Arguments: []string{"custom"}}}}}
	if got := hint(custom, "glm"); got.Detail != "custom" {
		t.Fatalf("session arguments = %+v", got)
	}
	user := ConsoleScope{Variables: func(yield func(string, string) bool) { yield("zebra", "function") }}
	partial := R.ConsoleSuggestions("zeb", 3, false, user)
	var zebra ConsoleSuggestion
	for _, item := range partial.Items {
		if item.Kind == ConsoleFunction && item.Label == "zebra()" {
			zebra = item
		}
	}
	if zebra.Label == "" || zebra.Detail != "" {
		t.Fatalf("unknown function = %+v in %+v", zebra, partial.Items)
	}
}

func TestConsoleSuggestionsFromLoadedFieldPath(t *testing.T) {
	for _, tc := range []struct {
		before string
		path   []string
	}{
		{"table$", []string{"table"}},
		{"sum(model $ `拟合 甲` $ result $ ", []string{"model", "拟合 甲", "result"}},
		{"x <- `数据`$`环$比`$`if`$", []string{"数据", "环$比", "if"}},
		{"数据$" + rConsoleName("a\\b`x") + "$", []string{"数据", "a\\b`x"}},
		{"x %in% 结果$测试$", []string{"结果", "测试"}},
		{"# model$fit$", nil}, {"'model$fit$", nil}, {"r\"(model$fit$", nil},
		{"model()$fit$", nil}, {"model[['x']]$fit$", nil}, {"(model)$fit$", nil},
		{"other::model$fit$", nil}, {"other@model$fit$", nil}, {"%model$fit$", nil},
		{"model$$fit$", nil}, {"$model$fit$", nil}, {"model$1$", nil}, {"model$if$", nil},
		{"model$`bad\\n`$", nil}, {"model$`bad\\u1234`$", nil}, {"foo model$fit$", nil},
		{strings.Repeat("model$", 17), nil},
	} {
		var path []string
		scope := ConsoleScope{Fields: func(names []string) ConsoleNames {
			path = slices.Clone(names)
			return consoleNames("净 额", "other")
		}}
		result := R.ConsoleSuggestions(tc.before+"净", len(tc.before+"净"), true, scope)
		if !slices.Equal(path, tc.path) {
			t.Errorf("%q resolved %q, want %q", tc.before, path, tc.path)
		}
		if tc.path == nil {
			if len(result.Items) > 0 {
				t.Errorf("unexpected completion in %q: %+v", tc.before, result)
			}
			continue
		}
		if len(result.Items) != 1 || result.Items[0].Insert != "`净 额`" || result.Items[0].Kind != ConsoleColumn || result.Start != len(tc.before) {
			t.Errorf("bad field suggestion for %q: %+v", tc.before, result)
		}
	}
}
