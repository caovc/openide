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
