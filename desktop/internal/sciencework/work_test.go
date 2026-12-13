package sciencework

import "testing"

func TestStorageKeyKeepsHistoricalScriptFile(t *testing.T) {
	if got := StorageKey("r", ""); got != "r" {
		t.Fatalf("empty work stored as %q", got)
	}
	if got := StorageKey("r", Script); got != "r" {
		t.Fatalf("script stored as %q", got)
	}
	if got := StorageKey("r", Notebook); got != "r-notebook" {
		t.Fatalf("notebook stored as %q", got)
	}
	if got := StorageKey("sas", Notebook); got != "sas" {
		t.Fatalf("SAS stored as %q", got)
	}
	if got := StorageKey("r", "other"); got != "r" {
		t.Fatalf("unknown work stored as %q", got)
	}
}

func TestPreferenceWork(t *testing.T) {
	if got := PreferenceWork(""); got != "" {
		t.Fatalf("script preference = %q", got)
	}
	if got := PreferenceWork(Notebook); got != Notebook {
		t.Fatalf("notebook preference = %q", got)
	}
	work, ok := ParsePreferenceWork("")
	if !ok || work != Script {
		t.Fatalf("omitted work = %q, ok=%v", work, ok)
	}
	work, ok = ParsePreferenceWork(Notebook)
	if !ok || work != Notebook {
		t.Fatalf("notebook parse = %q, ok=%v", work, ok)
	}
	work, ok = ParsePreferenceWork("r-notebook")
	if ok || work != Script {
		t.Fatalf("unknown work = %q, ok=%v", work, ok)
	}
}

func TestClosedInNotebook(t *testing.T) {
	closed := []string{
		"dataScience", "scienceLog", "scienceHistory", "scienceVariables",
		"sciencePackages", "sciencePlots", "scienceViewer", "scienceHelp",
	}
	for _, id := range closed {
		if !ClosedInNotebook(id) {
			t.Fatalf("%s stayed open in the notebook preset", id)
		}
	}
	for _, id := range []string{"project", "terminal", "find", ""} {
		if ClosedInNotebook(id) {
			t.Fatalf("%s was closed with the analysis panes", id)
		}
	}
}

func TestFocusTool(t *testing.T) {
	cases := []struct {
		control bool
		text    string
		want    string
		ok      bool
	}{
		{true, "1", FocusSource, true},
		{true, "2", FocusConsole, true},
		{true, "3", FocusVariables, true},
		{true, "4", FocusPlots, true},
		{false, "1", "", false},
		{true, "5", "", false},
		{true, "l", "", false},
		{true, "", "", false},
	}
	for _, tc := range cases {
		got, ok := FocusTool(tc.control, tc.text)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("FocusTool(%v, %q) = %q, %v", tc.control, tc.text, got, ok)
		}
	}
	if digit, ok := FocusCommandDigit(CommandFocusPlots); !ok || digit != "4" {
		t.Fatalf("plots chord = %q, ok=%v", digit, ok)
	}
	if WorkCommandChecked(CommandNotebook, "") || !WorkCommandChecked(CommandScript, "") {
		t.Fatal("empty work was not the script preset")
	}
	if !WorkCommandChecked(CommandNotebook, Notebook) || WorkCommandChecked(CommandScript, Notebook) {
		t.Fatal("notebook preset checked the script command")
	}
}

func TestConsoleActionsInline(t *testing.T) {
	if ConsoleActionsInline(ConsoleActionsMinWidth-1) || !ConsoleActionsInline(ConsoleActionsMinWidth) {
		t.Fatal("session buttons did not move to the overflow menu below the header minimum")
	}
	if ConsoleActionsInline(0) {
		t.Fatal("a zero-width header showed session buttons")
	}
}
