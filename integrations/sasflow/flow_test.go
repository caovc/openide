package sasflow

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestJSONTextBytesMatchesEncoding(t *testing.T) {
	// Cover short escapes, control bytes, HTML escaping, line separators
	// and code points that encoding/json preserves verbatim.
	var text strings.Builder
	for r := rune(0); r <= 0xff; r++ {
		text.WriteRune(r)
	}
	text.WriteString("中文😀\u2028\u2029\ufffd")
	value := text.String()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if got := jsonTextBytes(value) + 2; got != len(encoded) {
		t.Fatalf("estimated %d bytes, encoded %d", got, len(encoded))
	}
}

func TestFlowRoundTrip(t *testing.T) {
	steps := []Step{{"输入", "data work.a;\n  a=1;\nrun;"}, {"Print", "proc print data=work.a; run;"}}
	body, err := Encode(steps)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(body)
	if err != nil || !slices.Equal(steps, got) {
		t.Fatalf("decoded %v, %v", got, err)
	}
	for _, file := range []string{
		`{"version":2,"steps":[]}`, `{"version":1,"steps":null}`,
		`{"version":1,"steps":[],"run":true}`,
		`{"version":1,"steps":[{"title":"ok","code":" "}]}`,
		`{"version":1,"steps":[{"title":"a\nb","code":"x"}]}`,
		`{"version":1,"steps":[]} {}`,
	} {
		if _, err := Decode([]byte(file)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted %q: %v", file, err)
		}
	}
	if Fits(make([]Step, MaxSteps), MaxSteps, steps[0]) || (Step{Title: "name", Code: strings.Repeat("x", MaxCodeBytes+1)}).Valid() {
		t.Fatal("missing size guard")
	}
}

func TestFlowEscapingCannotMakeAcceptedStepsUnsavable(t *testing.T) {
	oversize := Step{Title: "job", Code: strings.Repeat("&", 3<<20)}
	if !oversize.Valid() {
		t.Fatal("fixture must fit the per-step limit")
	}
	original := []Step{{Title: "keep", Code: "run;"}}
	if Fits(nil, 0, oversize) || Fits(original, 0, oversize) || Fits(original, 1, oversize) {
		t.Error("accepted an edit that would exceed the JSON file limit")
	}
	if original[0].Title != "keep" {
		t.Error("checking a replacement mutated the saved step")
	}
	// A compact document from another application can be much smaller
	// than the indented, HTML-escaped version saved by the workbench.
	raw := []byte(`{"version":1,"steps":[{"title":"job","code":"` + oversize.Code + `"}]}`)
	if _, err := Decode(raw); !errors.Is(err, ErrLimit) {
		t.Fatalf("accepted an unsavable document: %v", err)
	}
}

func TestFlowFitsIncludesIndentationAndFinalNewline(t *testing.T) {
	step := Step{Title: "A < B", Code: "run;\n"}
	body, err := Encode([]Step{step})
	if err != nil {
		t.Fatal(err)
	}
	// Each ampersand occupies six bytes in the encoded file.
	padding := MaxFileBytes - len(body)
	step.Code += strings.Repeat("&", padding/6) + strings.Repeat("x", padding%6)
	if !Fits(nil, 0, step) {
		t.Fatal("exactly MaxFileBytes should fit")
	}
	if data, err := Encode([]Step{step}); err != nil || len(data) != MaxFileBytes {
		t.Fatalf("encoded size = %d, error = %v", len(data), err)
	}
	step.Code += "x"
	if Fits(nil, 0, step) {
		t.Fatal("accepted a document one byte over the limit")
	}
}

func TestRunRangeAndStaleReplies(t *testing.T) {
	var run Sequence
	if !run.Begin(4, 1, 3, "first") || run.Begin(4, 0, 4, "another") || run.Status(1) != Executing || run.Status(2) != Queued || run.Status(3) != Ready {
		t.Fatal("range")
	}
	if run.Finish("foreign", true, "second") || run.Token != "first" {
		t.Fatal("foreign reply advanced queue")
	}
	if !run.Finish("first", true, "second") || run.Index != 2 || run.Status(1) != Completed {
		t.Fatal("did not advance")
	}
	if run.Finish("first", true, "duplicate") || run.Finish("second", true, "third") || run.Token != "" || run.Status(3) != Ready {
		t.Fatal("ran outside range")
	}
	if !run.Begin(4, 3, 4, "selected") || run.Finish("selected", true, "next") || run.Status(3) != Completed {
		t.Fatal("selected")
	}
}

func TestFailOrStopSkipsAllLaterSteps(t *testing.T) {
	for _, stop := range []bool{false, true} {
		var run Sequence
		run.Begin(3, 0, 3, "one")
		want := Failed
		if stop {
			run.Stop()
			if run.Token != "one" || run.Status(0) != Executing || run.Status(1) != Skipped {
				t.Fatal("interrupted running code")
			}
			want = Completed
		}
		if run.Finish("one", stop, "two") || run.Status(0) != want || run.Status(1) != Skipped || run.Status(2) != Skipped || run.Token != "" {
			t.Fatalf("continued after failure or stop: %+v", run)
		}
	}
}
