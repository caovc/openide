package sasflow

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestVersion1FlowStaysReadableWithoutLinks(t *testing.T) {
	steps := []Step{{Title: "输入", Code: "data work.a;\n  a=1;\nrun;"}, {Title: "Print", Code: "proc print data=work.a; run;"}}
	body, err := Encode(steps)
	if err != nil {
		t.Fatal(err)
	}
	linked, err := EncodeFlow(steps, nil)
	if err != nil || !bytes.Equal(body, linked) {
		t.Fatalf("link-free encode changed a version-1 file: %q %v", linked, err)
	}
	if bytes.Contains(body, []byte(`"links"`)) {
		t.Fatal("version-1 file contains links")
	}
	gotSteps, gotLinks, err := DecodeFlow(body)
	if err != nil || gotLinks != nil || !slices.Equal(steps, gotSteps) {
		t.Fatalf("decoded %v links %v err %v", gotSteps, gotLinks, err)
	}
	plain, err := Decode(body)
	if err != nil || !slices.Equal(steps, plain) {
		t.Fatalf("Decode %v %v", plain, err)
	}

	withLinks, err := EncodeFlow(steps, []Link{{From: 0, To: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(withLinks); !errors.Is(err, ErrInvalid) {
		t.Fatalf("step-only reader accepted links: %v", err)
	}
}

func TestScheduleSerialOrderAndAffectedNodes(t *testing.T) {
	// Input feeds two tasks. Task A also writes an output. Task B does not.
	links := []Link{{From: 0, To: 2}, {From: 0, To: 1}, {From: 1, To: 3}}
	reversed := []Link{{From: 1, To: 3}, {From: 0, To: 1}, {From: 0, To: 2}}
	schedule := mustSchedule(t, 4, links)
	again := mustSchedule(t, 4, reversed)
	wantOrder := []int{0, 1, 2, 3}
	if !slices.Equal(schedule.Order(), wantOrder) || !slices.Equal(again.Order(), wantOrder) {
		t.Fatalf("order %v and %v, want %v", schedule.Order(), again.Order(), wantOrder)
	}
	order := schedule.Order()
	order[0] = 99
	if schedule.Order()[0] == 99 {
		t.Fatal("order slice aliases the schedule")
	}

	cases := []struct {
		start int
		want  []int
	}{
		{0, []int{0, 1, 2, 3}},
		{1, []int{0, 1, 3}},
		{2, []int{0, 2}},
		{3, []int{0, 1, 3}},
	}
	for _, test := range cases {
		got, err := schedule.Affected(test.start)
		if err != nil || !slices.Equal(got, test.want) {
			t.Fatalf("affected %d = %v, %v; want %v", test.start, got, err, test.want)
		}
	}
	if _, err := schedule.Affected(4); !errors.Is(err, ErrDangling) {
		t.Fatalf("dangling start: %v", err)
	}

	// A shared output pulls both of its prerequisites into the run.
	diamond := mustSchedule(t, 4, []Link{{From: 0, To: 1}, {From: 0, To: 2}, {From: 1, To: 3}, {From: 2, To: 3}})
	got, err := diamond.Affected(1)
	if err != nil || !slices.Equal(got, []int{0, 1, 2, 3}) {
		t.Fatalf("shared output affected %v, %v", got, err)
	}

	// An isolated step stays in index order and is not a prerequisite.
	isolated := mustSchedule(t, 3, []Link{{From: 2, To: 1}})
	if !slices.Equal(isolated.Order(), []int{0, 2, 1}) {
		t.Fatalf("isolated order %v", isolated.Order())
	}
	got, err = isolated.Affected(1)
	if err != nil || !slices.Equal(got, []int{2, 1}) {
		t.Fatalf("prerequisite closure %v, %v", got, err)
	}
}

func TestScheduleRejectsCyclesAndDanglingLinks(t *testing.T) {
	cases := []struct {
		name  string
		count int
		links []Link
		want  error
	}{
		{name: "cycle", count: 2, links: []Link{{From: 0, To: 1}, {From: 1, To: 0}}, want: ErrCycle},
		{name: "self", count: 1, links: []Link{{From: 0, To: 0}}, want: ErrCycle},
		{name: "dangling", count: 2, links: []Link{{From: 0, To: 2}}, want: ErrDangling},
		{name: "negative", count: 2, links: []Link{{From: -1, To: 0}}, want: ErrDangling},
		{name: "duplicate", count: 2, links: []Link{{From: 0, To: 1}, {From: 0, To: 1}}, want: ErrInvalid},
		{name: "too many steps", count: MaxSteps + 1, want: ErrLimit},
		{name: "negative count", count: -1, want: ErrInvalid},
	}
	for _, test := range cases {
		schedule, err := NewSchedule(test.count, test.links)
		if !errors.Is(err, test.want) || schedule.Order() != nil {
			t.Fatalf("%s: schedule %v err %v", test.name, schedule.Order(), err)
		}
	}
	if _, err := NewSchedule(MaxSteps, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSchedule(1, make([]Link, maxLinks+1)); !errors.Is(err, ErrLimit) {
		t.Fatalf("link cap: %v", err)
	}
	if _, ok := mustSchedule(t, 1, nil).BeginAll(""); ok {
		t.Fatal("started a run without a token")
	}
	if _, ok := mustSchedule(t, 0, nil).BeginAll("token"); ok {
		t.Fatal("started an empty schedule")
	}
	if _, ok := mustSchedule(t, 2, nil).Begin(2, "token"); ok {
		t.Fatal("started a dangling step")
	}
}

func TestPrerequisiteFailureBlocksOnlyDependents(t *testing.T) {
	// 0 input, 1 task A, 2 task B, 3 output of A.
	schedule := mustSchedule(t, 4, []Link{{From: 0, To: 1}, {From: 0, To: 2}, {From: 1, To: 3}})
	run, ok := schedule.BeginAll("t0")
	if !ok || run.Status(0) != Executing || run.Status(1) != Queued || run.Status(2) != Queued || run.Status(3) != Queued {
		t.Fatalf("begin all %+v", run)
	}
	if run.Finish("other", false, "next") || run.Token != "t0" || run.Status(0) != Executing {
		t.Fatal("foreign reply changed the run")
	}
	if run.Finish("t0", false, "t1") || run.Token != "" || run.Status(0) != Failed {
		t.Fatal("failure dispatched another step")
	}
	for _, step := range []int{1, 2, 3} {
		reason, cause := run.Reason(step)
		if run.Status(step) != Skipped || reason != BlockPrerequisiteFailed || cause != 0 {
			t.Fatalf("step %d status %v reason %v cause %d", step, run.Status(step), reason, cause)
		}
	}
	if run.Finish("t0", true, "again") {
		t.Fatal("replayed a finished failure")
	}

	run, ok = schedule.BeginAll("t0")
	if !ok || !run.Finish("t0", true, "t1") || run.Index != 1 || run.Status(0) != Completed {
		t.Fatal("did not advance to task A")
	}
	if !run.Finish("t1", false, "t2") || run.Index != 2 || run.Status(2) != Executing || run.Status(1) != Failed {
		t.Fatalf("sibling did not run after task A failed: %+v", run)
	}
	reason, cause := run.Reason(3)
	if run.Status(3) != Skipped || reason != BlockPrerequisiteFailed || cause != 1 {
		t.Fatalf("output block status %v reason %v cause %d", run.Status(3), reason, cause)
	}
	reason, cause = run.Reason(2)
	if reason != BlockNone || cause != -1 {
		t.Fatalf("sibling was blocked: %v %d", reason, cause)
	}
	if run.Finish("t2", true, "t3") || run.Token != "" || run.Status(2) != Completed || run.Status(3) != Skipped {
		t.Fatal("ran the blocked output")
	}

	// Running task B lists the input and task B, not task A.
	affected, err := schedule.Affected(2)
	if err != nil || !slices.Equal(affected, []int{0, 2}) {
		t.Fatalf("affected before run %v %v", affected, err)
	}
	run, ok = schedule.Begin(2, "a")
	if !ok || run.Status(0) != Executing || run.Status(2) != Queued || run.Status(1) != Ready || run.Status(3) != Ready {
		t.Fatalf("partial run %+v", run)
	}
	if run.Finish("a", false, "b") || run.Status(2) != Skipped {
		t.Fatal("dispatched task B after its input failed")
	}
	reason, cause = run.Reason(2)
	if reason != BlockPrerequisiteFailed || cause != 0 || run.Status(1) != Ready {
		t.Fatalf("partial block reason %v cause %d task A %v", reason, cause, run.Status(1))
	}

	// No links: a failure is not a prerequisite, so the next step still runs.
	linear := mustSchedule(t, 2, nil)
	run, ok = linear.BeginAll("a")
	if !ok || !slices.Equal(linear.Order(), []int{0, 1}) || !run.Finish("a", false, "b") || run.Status(1) != Executing {
		t.Fatal("index order was treated as a dependency")
	}
	reason, cause = run.Reason(1)
	if reason != BlockNone || cause != -1 {
		t.Fatalf("unrelated step blocked: %v %d", reason, cause)
	}

	run, ok = schedule.BeginAll("t0")
	if !ok {
		t.Fatal("restart")
	}
	run.Stop()
	reason, cause = run.Reason(1)
	if run.Token == "" || run.Status(0) != Executing || run.Status(1) != Skipped || reason != BlockNone || cause != -1 {
		t.Fatalf("stop interrupted the running step or invented a prerequisite failure: %+v reason %v", run, reason)
	}
	if run.Finish("t0", false, "t1") || run.Status(0) != Failed || run.Status(1) != Skipped || run.Token != "" {
		t.Fatal("stop did not end the run when the current step failed")
	}
	reason, _ = run.Reason(1)
	if reason != BlockNone {
		t.Fatal("stop was relabeled as a prerequisite failure")
	}
}

func TestLinkedFlowRoundTrip(t *testing.T) {
	steps := []Step{
		{Title: "Input", Code: "data work.demo; run;"},
		{Title: "Task A", Code: "proc means data=work.demo; run;"},
		{Title: "Task B", Code: "proc freq data=work.demo; run;"},
	}
	links := []Link{{From: 0, To: 1}, {From: 0, To: 2}}
	body, err := EncodeFlow(steps, links)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte(`{
  "version": 1,
  "steps": [
    {
      "title": "Input",
      "code": "data work.demo; run;"
    },
    {
      "title": "Task A",
      "code": "proc means data=work.demo; run;"
    },
    {
      "title": "Task B",
      "code": "proc freq data=work.demo; run;"
    }
  ],
  "links": [
    {
      "from": 0,
      "to": 1
    },
    {
      "from": 0,
      "to": 2
    }
  ]
}
`)
	if !bytes.Equal(body, want) {
		t.Fatalf("encoded\n%s", body)
	}
	gotSteps, gotLinks, err := DecodeFlow(body)
	if err != nil || !slices.Equal(steps, gotSteps) || !slices.Equal(links, gotLinks) {
		t.Fatalf("round trip %v %v %v", gotSteps, gotLinks, err)
	}
	schedule := mustSchedule(t, len(gotSteps), gotLinks)
	if !slices.Equal(schedule.Order(), []int{0, 1, 2}) {
		t.Fatalf("reloaded order %v", schedule.Order())
	}

	for _, file := range []string{
		`{"version":2,"steps":[],"links":[]}`,
		`{"version":1,"steps":[{"title":"A","code":"run;"}],"links":[{"from":0}]}`,
		`{"version":1,"steps":[{"title":"A","code":"run;"}],"links":[{"from":null,"to":0}]}`,
		`{"version":1,"steps":[{"title":"A","code":"run;"}],"links":[{"from":0,"to":1,"note":"x"}]}`,
		`{"version":1,"steps":[{"title":"a\nb","code":"x"}],"links":[{"from":0,"to":1}]}`,
	} {
		steps, links, err := DecodeFlow([]byte(file))
		if steps != nil || links != nil || !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted %q: %v %v %v", file, steps, links, err)
		}
	}
	cycle := []byte(`{"version":1,"steps":[{"title":"A","code":"run;"},{"title":"B","code":"run;"}],"links":[{"from":0,"to":1},{"from":1,"to":0}]}`)
	if steps, links, err := DecodeFlow(cycle); steps != nil || links != nil || !errors.Is(err, ErrCycle) {
		t.Fatalf("cycle returned steps %v links %v err %v", steps, links, err)
	}
	dangling := []byte(`{"version":1,"steps":[{"title":"A","code":"run;"}],"links":[{"from":0,"to":1}]}`)
	if steps, links, err := DecodeFlow(dangling); steps != nil || links != nil || !errors.Is(err, ErrDangling) {
		t.Fatalf("dangling returned steps %v links %v err %v", steps, links, err)
	}
	if _, err := EncodeFlow([]Step{{Title: "A", Code: "run;"}}, []Link{{From: 0, To: 0}}); !errors.Is(err, ErrCycle) {
		t.Fatalf("encode cycle: %v", err)
	}

	// Links count toward the same file ceiling as a version-1 step list.
	sized := []Step{{Title: "A", Code: "x"}, {Title: "B", Code: "x"}}
	edge := []Link{{From: 0, To: 1}}
	encoded, err := EncodeFlow(sized, edge)
	if err != nil {
		t.Fatal(err)
	}
	// An ampersand occupies six bytes once encoding/json escapes it, so the
	// source stays within the per-step limit while the file reaches the ceiling.
	gap := MaxFileBytes - len(encoded)
	sized[0].Code += strings.Repeat("&", gap/6) + strings.Repeat("x", gap%6)
	encoded, err = EncodeFlow(sized, edge)
	if err != nil || len(encoded) != MaxFileBytes {
		t.Fatalf("encoded size = %d, error = %v", len(encoded), err)
	}
	if _, _, err := DecodeFlow(encoded); err != nil {
		t.Fatal(err)
	}
	sized[0].Code += "x"
	if _, err := EncodeFlow(sized, edge); !errors.Is(err, ErrLimit) {
		t.Fatalf("accepted a linked file over the limit: %v", err)
	}
}

func mustSchedule(t *testing.T, count int, links []Link) Schedule {
	t.Helper()
	schedule, err := NewSchedule(count, links)
	if err != nil {
		t.Fatalf("schedule: %v", err)
	}
	return schedule
}
