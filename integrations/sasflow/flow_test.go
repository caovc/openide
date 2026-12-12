package sasflow

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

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
