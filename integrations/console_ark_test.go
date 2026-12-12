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
