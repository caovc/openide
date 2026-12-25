package integrations

import (
	"strconv"
	"strings"
	"testing"
)

func TestConsoleArkSafeInsert(t *testing.T) {
	code := "🌱 <- 1\nmea"
	local := R.ConsoleSuggestions(code, len(code), true, ConsoleScope{})
	if len(local.Items) != 1 || local.Items[0].Insert != "mean()" {
		t.Fatalf("missing immediate result: %+v", local.Items)
	}
	for _, candidate := range []struct{ label, insert string }{
		{"mean", "mean($0)"}, {"mean", "mean"}, {"foreign", "foreign"},
		{"meanBad", "meanBad();quit()"}, {"mea\nn", "mea\nn"}, {"mea;quit()", ""},
		{"meaFake", "other($0)"}, {"meaUnsafe", "meaUnsafe(x)"}, {"mea", "mea"},
		{"mea\u202e", ""}, {"mea" + strings.Repeat("x", consoleMaxName), ""},
	} {
		if local.AppendArk(code, len(code), candidate.label, candidate.insert, false) {
			t.Errorf("accepted %+v", candidate)
		}
	}
	if !local.AppendArk(code, len(code), "mean.custom", "mean.custom($0)", false) {
		t.Fatal("did not accept a normal Ark function")
	}
	if got := local.Items[1]; got.Kind != ConsoleFunction || got.Source != "Ark" || got.Insert != "mean.custom()" || !got.InsideCall {
		t.Fatalf("wrong function edit: %+v", got)
	}
	for i := 0; i < consoleMaxSuggestions*2; i++ {
		local.AppendArk(code, len(code), "measure"+strconv.Itoa(i), "", false)
	}
	if len(local.Items) != consoleMaxSuggestions || local.Items[0].Insert != "mean()" {
		t.Fatal("lost the bound or displaced the first local item")
	}
}

func TestConsoleArkKeepsQualifiedInserts(t *testing.T) {
	code := "library(dp"
	start, end, ok := ConsoleArkRange(code, len(code))
	if !ok || code[start:end] != "dp" {
		t.Fatalf("range %d:%d of %q", start, end, code)
	}
	edits := ConsoleSuggestions{Start: start, End: end}
	if !edits.AppendArkCandidate(code, len(code), ConsoleArkCandidate{
		Label: "dplyr: A Grammar of Data Manipulation", Insert: "dplyr", Detail: "package", Documentation: "Data verbs", Package: true,
	}) {
		t.Fatal("rejected a library package name")
	}
	if got := edits.Items[0]; got.Kind != ConsolePackageName || got.Insert != "dplyr" || got.Detail != "package" || got.Documentation != "Data verbs" {
		t.Fatalf("package = %+v", got)
	}
	qualified := "stats:::me"
	start, end, ok = ConsoleArkRange(qualified, len(qualified))
	if !ok || qualified[start:end] != "me" {
		t.Fatalf("qualified range %q", qualified[start:end])
	}
	list := ConsoleSuggestions{Start: start, End: end}
	if !list.AppendArkCandidate(qualified, len(qualified), ConsoleArkCandidate{
		Label: "median", Insert: "stats:::median", Detail: "function", Documentation: "Middle value",
	}) {
		t.Fatal("rejected pkg:::name")
	}
	item := list.Items[0]
	from, to := list.Start, list.End
	if item.ReplaceSpan {
		from, to = item.ReplaceFrom, item.ReplaceTo
	}
	if got := qualified[:from] + item.Insert + qualified[to:]; got != "stats:::median" || item.Detail != "function" || item.Documentation != "Middle value" {
		t.Fatalf("qualified edit %+v produced %q", item, got)
	}
	kept := ConsoleSuggestions{Start: 0, End: 1}
	if !kept.AppendArkCandidate("s", 1, ConsoleArkCandidate{Label: "sleep", Insert: "sleep", Detail: "data.frame", Documentation: "Student's sleep data"}) {
		t.Fatal("rejected an object note")
	}
	if got := kept.Items[0]; got.Detail != "data.frame" || got.Documentation != "Student's sleep data" || got.Insert != "sleep" {
		t.Fatalf("object = %+v", got)
	}
	if kept.AppendArk("s", 1, "stop", "stop(); quit()", false) {
		t.Fatal("accepted a second statement")
	}
	quoted := `df[["se`
	start = strings.Index(quoted, "se")
	cols := ConsoleSuggestions{Start: start, End: len(quoted)}
	if !cols.AppendArkCandidate(quoted, len(quoted), ConsoleArkCandidate{Label: "sepal width", Insert: `"sepal width"`, Column: true, Documentation: "Sepal width"}) {
		t.Fatal("rejected a quoted column")
	}
	col := cols.Items[0]
	from, to = cols.Start, cols.End
	if col.ReplaceSpan {
		from, to = col.ReplaceFrom, col.ReplaceTo
	}
	if got := quoted[:from] + col.Insert + quoted[to:]; got != `df[["sepal width"` || col.Kind != ConsoleColumn || col.Documentation != "Sepal width" {
		t.Fatalf("column %+v produced %q", col, got)
	}
}

func TestConsoleArkRetainsSuffix(t *testing.T) {
	for _, tc := range []struct{ code, needle, label, insert, want string }{
		{"数据 <- mine(1)", "mi", "minimum", "minimum($0)", "数据 <- minimum(1)"},
		{"model(wei = 1)", "wei", "weights", "weights = ", "model(weights = 1)"},
		{"model(wei", "wei", "weights", "weights = ", "model(weights = "},
		{"df$地", "地", "地区", "地区", "df$地区"},
	} {
		caret := strings.Index(tc.code, tc.needle) + len(tc.needle)
		edits := R.ConsoleSuggestions(tc.code, caret, true, ConsoleScope{})
		if !edits.AppendArk(tc.code, caret, tc.label, tc.insert, false) {
			t.Fatalf("rejected %q", tc.label)
		}
		got := tc.code[:edits.Start] + edits.Items[len(edits.Items)-1].Insert + tc.code[edits.End:]
		if got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func TestConsoleArkSlot(t *testing.T) {
	for _, tc := range []struct{ code, prefix, label, insert, want string }{
		{"box@", "", "records", "", "box@records"},
		{"box@\n  ab", "ab", "ab\\tcd", "`ab\\tcd`", "box@\n  `ab\\\\tcd`"},
		{"box@ab", "ab", "ab\\", "`ab\\`", "box@`ab\\\\`"},
		{"box@ab", "ab", "ab`cd", "`ab\\`cd`", "box@`ab\\`cd`"},
		{"box@a", "a", "a(b)", "`a(b)`", "box@`a(b)`"},
		{"box@\"co\"", "co", "count", "", "box@count"},
		{"box@'if'", "if", "if", "`if`", "box@`if`"},
		{"box@re + y", "re", "records", "", "box@records + y"},
		{"例子@净", "净", "净收入", "", "例子@净收入"},
		{"box @ ne", "ne", "net amount", "`net amount`", "box @ `net amount`"},
		{"box@`ne`", "ne", "net amount", "`net amount`", "box@`net amount`"},
		{"data@data[[1L]]@大小", "大小", "大小值", "", "data@data[[1L]]@大小值"},
	} {
		caret := strings.LastIndex(tc.code, tc.prefix) + len(tc.prefix)
		start, end, ok := ConsoleArkRange(tc.code, caret)
		edit := ConsoleSuggestions{Start: start, End: end}
		if !ok || !edit.AppendArkCandidate(tc.code, caret, ConsoleArkCandidate{Label: tc.label, Insert: tc.insert, Detail: "box"}) {
			t.Fatalf("%q missing %q", tc.code, tc.label)
		}
		item := edit.Items[0]
		if item.ReplaceSpan {
			start, end = item.ReplaceFrom, item.ReplaceTo
		}
		got := tc.code[:start] + item.Insert + tc.code[end:]
		if item.Kind != ConsoleSlot || item.Source != "Ark" || item.Detail != "box" || got != tc.want || item.InsideCall {
			t.Fatalf("%q got %q, %+v", tc.code, got, item)
		}
	}
	code := "box@re"
	edit := ConsoleSuggestions{Start: 4, End: len(code)}
	if edit.AppendArk(code, len(code), "records", "records; f()", false) {
		t.Fatal("accepted a second statement")
	}
}

func TestConsoleArkFieldEncoding(t *testing.T) {
	for _, tc := range []struct{ code, name, insert, want string }{
		{"df$ab", "ab\\tcd", "`ab\\tcd`", "df$`ab\\\\tcd`"},
		{"df$ab", "ab`x", "`ab\\`x`", "df$`ab\\`x`"},
		{"df$\n  ab", "ab\\", "`ab\\`", "df$\n  `ab\\\\`"},
		{"df[[", "a\"b", "\"a\"b\"", "df[[\"a\\\"b\""},
		{"df[[", "a\\t", "\"a\\t\"", "df[[\"a\\\\t\""},
		{"df[[", "if", "\"if\"", "df[[\"if\""},
		{"df[[", "ab\\", "\"ab\\\"", "df[[\"ab\\\\\""},
		{"df[[", "ab\"); q(); #", "\"ab\"); q(); #\"", "df[[\"ab\\\"); q(); #\""},
	} {
		caret := len(tc.code)
		start, end, ok := ConsoleArkRange(tc.code, caret)
		edit := ConsoleSuggestions{Start: start, End: end}
		if !ok || !edit.AppendArk(tc.code, caret, tc.name, tc.insert, false) {
			t.Fatalf("refused %q in %q", tc.name, tc.code)
		}
		item := edit.Items[0]
		if got := tc.code[:start] + item.Insert + tc.code[end:]; got != tc.want || item.Kind != ConsoleColumn {
			t.Fatalf("%q got %q, %+v, want %q", tc.code, got, item, tc.want)
		}
	}
	for _, code := range []string{"df$", "df@", "df[["} {
		edits := ConsoleSuggestions{Start: len(code), End: len(code)}
		for _, bad := range []string{"wrong", "`wrong`", "\"ok\"; system()", "ok; system()"} {
			if edits.AppendArk(code, len(code), "ok", bad, false) {
				t.Fatalf("accepted %q instead of the returned name for %q", bad, code)
			}
		}
	}
}

func TestConsoleArkComputedIndex(t *testing.T) {
	for _, tc := range []struct {
		code, name, insert, want string
		fn                       bool
	}{
		{"df[[se", "selected", "selected", "df[[selected", false},
		{"df[[wh", "which", "which($0)", "df[[which()", true},
		{"counter$ge", "get_count", "get_count($0)", "counter$get_count()", true},
	} {
		caret := len(tc.code)
		start, end, ok := ConsoleArkRange(tc.code, caret)
		edit := ConsoleSuggestions{Start: start, End: end}
		if !ok || !edit.AppendArk(tc.code, caret, tc.name, tc.insert, tc.fn) {
			t.Fatalf("refused %q in %q", tc.name, tc.code)
		}
		if got := tc.code[:start] + edit.Items[0].Insert + tc.code[end:]; got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func TestConsoleArkIndexAndField(t *testing.T) {
	for _, test := range []struct {
		prefix, name, quoted, index, field string
	}{
		{"env[[", "ab value", "`ab value`", "`ab value`", "\"ab value\""},
		{"`a#b`[[ # notes\r\n # more\n\t", "ab\\t", "`ab\\t`", "`ab\\\\t`", "\"ab\\\\t\""},
		{"x[[ # $ and @\n", "ab`x", "`ab\\`x`", "`ab\\`x`", "\"ab`x\""},
	} {
		code := test.prefix + "ab"
		edits := ConsoleSuggestions{Start: len(test.prefix), End: len(code)}
		add := edits.ArkAppender(code, len(code))
		if !add(ConsoleArkCandidate{Label: test.name, Insert: test.quoted}) ||
			!add(ConsoleArkCandidate{Label: test.name, Insert: "\"" + test.name + "\""}) {
			t.Fatalf("lost a choice in %q: %+v", code, edits.Items)
		}
		index, field := edits.Items[0], edits.Items[1]
		if index.Kind != ConsoleExport || index.Insert != test.index || field.Kind != ConsoleColumn || field.Insert != test.field {
			t.Fatalf("index or literal field in %q: %+v", code, edits.Items)
		}
		if add(ConsoleArkCandidate{Label: "ab value", Insert: "`ab wrong`; foo()`"}) {
			t.Fatalf("accepted mismatched code in %q", code)
		}
	}
}

func TestConsoleArkIndexOrder(t *testing.T) {
	// x <- c(abvar=100L, other=200L); abvar <- 2L
	// x[["abvar"]] selects 100, x[[abvar]] selects 200.
	for _, literalFirst := range []bool{true, false} {
		field := ConsoleArkCandidate{Label: "abvar", Insert: "\"abvar\""}
		variable := ConsoleArkCandidate{Label: "abvar"}
		first, second := variable, field
		if literalFirst {
			first, second = second, first
		}
		edits := ConsoleSuggestions{Start: 3, End: 6}
		add := edits.ArkAppender("x[[abv", 6)
		if !add(first) || !add(second) || add(first) || add(second) || len(edits.Items) != 2 {
			t.Fatalf("literalFirst=%v: %+v", literalFirst, edits.Items)
		}
		for _, item := range edits.Items {
			if (item.Insert != "abvar" || item.Kind != ConsoleExport) && (item.Insert != field.Insert || item.Kind != ConsoleColumn) {
				t.Fatalf("wrong subscript %+v", item)
			}
		}
	}
}

func TestConsoleArkCommentAccess(t *testing.T) {
	for code, want := range map[string]string{
		"obj$ # ignored @\n ":              "$",
		"obj@ # ' [[ \n # #\n ":            "@",
		"obj[[ # ' \n\"":                   "[[",
		"f(\"#\")$ # comment\n":            "$",
		"f(r\"(a # ' \"\n b)\")@ # more\n": "@",
		"`a\\`#b`$ # comment\n`":           "$",
		"obj # not an operator $\n":        "",
		"obj$ # typed inside comment @":    "",
		"obj$ \nother\n":                   "",
		"\"foo$\n":                         "",
	} {
		if got := consoleArkAccess(code, len(code)); got != want {
			t.Errorf("access after %q = %q, want %q", code, got, want)
		}
	}
}

func TestConsoleArkCompletionDocument(t *testing.T) {
	// | marks the original and transformed UTF-8 caret, including a
	// multibyte suffix and text after the cursor.
	for draft, want := range map[string]string{
		"\n`x#y` $ # 注释\r\n# another\n  ab|cd + 1": "\n`x#y` $ab|cd + 1",
		"x@\n \n净|额":              "x@净|额",
		"x$ # foo\n# bar\n`gr|`":  "x$`gr|`",
		"x[[ # foo\n# bar\nab|]]": "x[[ # foo\n# bar\nab|]]",
		"x$ # foo\n  ab|":         "x$ # foo\n  ab|",
		"x$\n# foo\n|":            "x$|",
		"x + 1 # $\n# skip\nzz|":  "x + 1 # $\n# skip\nzz|",
		"x@\n# skip\ny\nzz|":      "x@\n# skip\ny\nzz|",
		"\"x$\n\nzz|\"":           "\"x$\n\nzz|\"",
	} {
		src := strings.Replace(draft, "|", "", 1)
		text, caret := ConsoleArkCompletionDocument(src, strings.IndexByte(draft, '|'))
		if caret < 0 || caret > len(text) || text[:caret]+"|"+text[caret:] != want {
			t.Fatalf("completion document for %q: %q at %d, want %q", draft, text, caret, want)
		}
	}
}
