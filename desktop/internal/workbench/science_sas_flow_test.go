package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func showSASFlow(t *testing.T, steps []sasflow.Step) *harness {
	t.Helper()
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	a.ensureScienceLayout(p)
	a.replaceSASFlow(p, "sample.json", steps)
	p.scienceLayout.expanded = itemScienceHelp
	a.openToolWindow(itemScienceHelp)
	a.invalidator.Invalidate()
	h.settleChain()
	return h
}

func TestSASFlowDiagramSelectionAndReorder(t *testing.T) {
	original := []sasflow.Step{
		{Title: "Prepare", Code: "%put load;"},
		{Title: "Prepare", Code: "%put sort;"},
		{Title: "Report", Code: "%put report;"},
	}
	h := showSASFlow(t, slices.Clone(original))
	p := h.app.project
	v := &p.science.sasFlowView
	row := func(index string, step sasflow.Step) gfx.Rect {
		t.Helper()
		return h.pageHit(h.format("desktop.sasFlow.stepLabel", map[string]string{
			"index": index, "name": step.Title, "status": h.shared("desktop.sasFlow.ready"),
		})).Bounds
	}
	h.click(center(row("2", original[1])))
	if v.selected != 1 || v.preview.source != original[1].Code || v.editor != nil || v.dirty {
		t.Fatalf("selection changed the document or showed another step: %d / %q", v.selected, v.preview.source)
	}
	h.clickNamed(h.shared("desktop.sasFlow.list"))
	h.settleChain()
	if !v.listView || v.list.Selected() != 1 || v.dirty || v.locked() {
		t.Fatal("switching to the list lost the selection or changed the flow")
	}
	h.click(center(row("2", original[1])))
	if err := h.driver.Key(gfx.KeyDown, gfx.ModifierAlt); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if v.selected != 2 || v.steps[2] != original[1] || !v.dirty {
		t.Fatalf("Alt+Down lost the selected step: %v, %d", v.steps, v.selected)
	}
	h.clickNamed(h.shared("desktop.sasFlow.diagram"))
	h.settleChain()
	from, to := center(row("3", original[1])), center(row("1", original[0]))
	to.Y -= 6
	h.drag(from, to)
	h.settleChain()
	want := []sasflow.Step{original[1], original[0], original[2]}
	if v.listView || v.selected != 0 || !slices.Equal(v.steps, want) {
		t.Fatalf("drag must preserve the order of the other steps: %v, %d", v.steps, v.selected)
	}
	h.clickNamed(h.shared("desktop.sasFlow.edit"))
	if v.editor == nil || v.editor.code.Text() != original[1].Code || p.science.client != nil {
		t.Fatal("editing a moved node targeted another program or started a session")
	}
}

func TestSASFlowDiagramScrollAndTrust(t *testing.T) {
	steps := make([]sasflow.Step, sasflow.MaxSteps)
	for i := range steps {
		steps[i] = sasflow.Step{Title: "Duplicate", Code: "%put sample;"}
	}
	steps[len(steps)-1].Code = strings.Repeat("样本", 2200)
	h := showSASFlow(t, steps)
	a, p := h.app, h.app.project
	v := &p.science.sasFlowView
	a.applyProjectTrust(p, false)
	checkVisible := func(index int) {
		t.Helper()
		// The virtualized list requests more paints to measure new row
		// heights after switching views. Pump alone leaves its clock still.
		h.frames()
		first, last := v.list.Visible()
		if first <= 0 || index < first || index > last || v.list.Selected() != index {
			t.Fatalf("list mode %t: visible %d..%d, selected %d, want %d", v.listView, first, last, v.list.Selected(), index)
		}
		if h.shows(h.shared("desktop.sasFlow.previewLimit")) != (index == len(steps)-1) {
			t.Fatalf("list mode %t: preview does not match step %d", v.listView, index)
		}
	}
	// Exercise both centering a near-end selection and pinning the final row.
	for _, index := range []int{len(steps) - 2, len(steps) - 1} {
		v.selectStep(index)
		a.invalidator.Invalidate()
		h.settleChain()
		checkVisible(index)
		for _, mode := range []string{"desktop.sasFlow.list", "desktop.sasFlow.diagram"} {
			h.clickNamed(h.shared(mode))
			h.settleChain()
			checkVisible(index)
		}
	}
	for _, action := range []string{"desktop.sasFlow.run", "desktop.sasFlow.from", "desktop.sasFlow.all"} {
		h.clickNamed(h.shared(action))
		if len(a.prompts.queue) != 1 || !p.trust.asking || v.run.Token != "" || p.science.client != nil {
			t.Fatalf("%s bypassed the trust decision", action)
		}
		a.answerPrompt(nil)
		a.invalidator.Invalidate()
		h.settleChain()
	}
	if v.dirty || v.locked() || p.science.busy || p.science.client != nil || p.trust.allowed() {
		t.Fatal("cancelling a run changed the flow or the project trust")
	}
}

func TestSASFlowDiagramFailureOpensMatchingLog(t *testing.T) {
	step := sasflow.Step{Title: "Prepare", Code: "%put sample;"}
	h := showSASFlow(t, []sasflow.Step{step, step, step})
	a, p := h.app, h.app.project
	s := &p.science
	v := &s.sasFlowView
	s.client = &datasession.Client{}
	defer func() { s.client = nil }()
	v.client, v.trustRevision = s.client, p.trust.revision
	v.run.Begin(3, 1, 3, "failed")
	v.selectStep(2)
	a.receiveScience(p, datasession.Request{Op: "execute", FlowStep: "failed", Code: step.Code},
		datasession.Response{Log: "ERROR: missing table", Output: "partial listing"}, nil)
	if v.selected != 1 || v.run.Status(1) != sasflow.Failed || v.run.Status(2) != sasflow.Skipped || s.busy {
		t.Fatal("failure did not return to the failed node and stop dispatching")
	}
	s.sasResults.record(datasession.Request{Code: step.Code}, datasession.Response{OK: true, Output: "newer result"})
	v.selectStep(0)
	a.invalidator.Invalidate()
	h.settleChain()
	h.clickNamed(h.format("desktop.sasFlow.locateFailure", map[string]string{"index": "2"}))
	if v.selected != 1 {
		t.Fatal("could not navigate to the failure after browsing another step")
	}
	h.clickNamed(h.shared("desktop.sasFlow.showLog"))
	h.settleChain()
	if !a.chrome.isOpen(catalogIndex[itemScienceViewer]) || s.sasResults.selected != 1 || s.sasResults.tab != sasLog ||
		!h.shows("ERROR: missing table") || s.busy || v.run.Token != "" {
		t.Fatal("opening a step log replayed a program or opened a different submission")
	}
	for range 30 {
		s.sasResults.record(datasession.Request{Code: step.Code}, datasession.Response{OK: true})
	}
	if s.sasStepResult(1) != -1 {
		t.Fatal("an evicted submission must not resolve to a newer one")
	}
}

func TestSASFlowExitWithoutInterpreter(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	a.addSASFlowStep(p, "Keep me", "%put check;")
	a.changeScience(p, &integrations.SAS, nil)
	v := &p.science.sasFlowView
	v.name = "monthly.json"
	cancelled := 0
	closeProject := func() {
		a.requestCloseProjectWithCancel(nil, func() { cancelled++ })
		h.await("unsaved flow question", func() bool { return len(a.prompts.queue) == 1 })
		prompt := a.prompts.queue[0]
		if len(prompt.actions) != 3 || !strings.Contains(prompt.text, v.name) || a.project != p {
			t.Fatalf("missing save, discard and cancel actions: %+v", prompt)
		}
	}
	closeProject()
	a.answerPrompt(nil)
	if cancelled != 1 || !v.dirty || v.locked() || a.project != p {
		t.Fatal("dismissing the question lost the stopped flow")
	}
	a.changeScience(p, &integrations.R, nil)
	closeProject()
	cancel := 0
	a.answerPrompt(&cancel)
	if cancelled != 2 || !v.dirty || v.locked() || a.project != p || p.science.client != nil {
		t.Fatal("cancelling the close affected the project or interpreter")
	}
	closeProject()
	discard := 1
	a.answerPrompt(&discard)
	h.await("discarding the flow closes the project", func() bool { return a.project == nil })
}

func TestSASFlowExitWaitsForSaveAfterSwitchingToR(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	a.addSASFlowStep(p, "Prepare", "%put sample;")
	a.changeScience(p, &integrations.R, nil)
	v := &p.science.sasFlowView
	steps := slices.Clone(v.steps)
	path := filepath.Join(t.TempDir(), "exit.json")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	quit, cancelled := false, 0
	save, replace, cancel := 2, 1, 0
	ask := func() {
		a.requestCloseProjectWithCancel(func() { quit = true }, func() { cancelled++ })
		h.await("save flow before quitting", func() bool { return len(a.prompts.queue) == 1 })
		a.answerPrompt(&save)
	}
	v.chooseSavePath = func(app.SaveFileOptions) (string, error) { return "", app.ErrCanceled }
	ask()
	h.await("dismiss save dialog", func() bool { return cancelled == 1 })
	v.chooseSavePath = func(app.SaveFileOptions) (string, error) { return path, nil }
	ask()
	h.await("replace existing file", func() bool { return len(a.prompts.queue) == 1 })
	a.answerPrompt(&cancel)
	if cancelled != 2 || quit || !v.dirty || v.locked() {
		t.Fatal("declining replacement must abort shutdown and keep the dirty state")
	}
	ask()
	h.await("replace before a conflicting edit", func() bool { return len(a.prompts.queue) == 1 })
	if err := os.WriteFile(path, []byte("conflict"), 0600); err != nil {
		t.Fatal(err)
	}
	a.answerPrompt(&replace)
	h.await("failed save cancels shutdown", func() bool { return cancelled == 3 })
	if quit || a.project != p || !v.dirty || v.locked() || !slices.Equal(v.steps, steps) || p.science.client != nil {
		t.Fatal("a failed save closed the project or lost changes")
	}
	ask()
	h.await("approve the current replacement", func() bool { return len(a.prompts.queue) == 1 })
	a.answerPrompt(&replace)
	h.await("save completes before shutdown", func() bool { return quit && a.project == nil })
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sasflow.Decode(data)
	if err != nil || !slices.Equal(got, steps) {
		t.Fatalf("saved flow = %v, err = %v", got, err)
	}
}

func TestSASFlowExitAfterProcessApproval(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	a.addSASFlowStep(p, "Keep me", "%put check;")
	p.science.client = &datasession.Client{}
	defer func() { p.science.client = nil }()
	quit, cancelled := false, false
	a.confirmProcessExitWithCancel(p, exitContextQuit, func() { quit = true }, func() { cancelled = true })
	h.await("running SAS process question", func() bool { return len(a.prompts.queue) == 1 })
	if len(a.prompts.queue[0].actions) != 2 {
		t.Fatal("expected process confirmation first")
	}
	stop, cancel := 1, 0
	a.answerPrompt(&stop)
	if quit || len(a.prompts.queue) != 1 || len(a.prompts.queue[0].actions) != 3 {
		t.Fatal("approving process shutdown bypassed the dirty flow question")
	}
	a.answerPrompt(&cancel)
	if quit || !cancelled || !p.science.sasFlowView.dirty {
		t.Fatal("cancelling after process approval lost unsaved work")
	}
}

func TestSASFlowImportEditAndDiscard(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	a.addSASFlowStep(p, "Prepare", "data work.test; x=1; run;")
	a.addSASFlowStep(p, "Print", "proc print data=work.test; run;")
	v := &p.science.sasFlowView
	if len(v.steps) != 2 || !v.dirty || !a.chrome.isOpen(catalogIndex[itemScienceHelp]) {
		t.Fatal("flow was not opened")
	}
	v.move(1, -1)
	if v.selected != 0 || v.steps[0].Title != "Print" {
		t.Fatal("reorder lost selection")
	}
	v.edit(0)
	if v.editor == nil || v.editor.code.Text() != v.steps[0].Code {
		t.Fatal("editor lost source")
	}
	v.editor = nil
	if !v.put(0, sasflow.Step{Title: "Sample", Code: "proc print data=work.test(obs=5); run;"}) {
		t.Fatal("edit refused")
	}
	steps := []sasflow.Step{{Title: "Imported", Code: "%put test;"}}
	a.replaceSASFlow(p, "incoming.json", steps)
	if len(a.prompts.queue) != 1 {
		t.Fatal("dirty flow was discarded without approval")
	}
	cancel := 0
	a.answerPrompt(&cancel)
	if v.steps[0].Title != "Sample" || v.locked() {
		t.Fatal("cancel discarded changes or locked the flow")
	}
	a.replaceSASFlow(p, "incoming.json", steps)
	replace := 1
	a.answerPrompt(&replace)
	if !slices.Equal(v.steps, steps) || v.dirty || v.run.Token != "" || p.science.client != nil || p.science.busy {
		t.Fatal("import changed session or ran code")
	}
}

func TestSASFlowFileReplacementRequiresApprovalAndBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.json")
	steps := []sasflow.Step{{Title: "Initial", Code: "%put initial;"}}
	create, err := prepareSASFlowSave(path, steps, nil)
	if err != nil || create.exists {
		t.Fatalf("prepare create: %v", err)
	}
	if err := create.write(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if err := create.write(t.Context(), true); err == nil {
		t.Fatal("creation overwrote a new file")
	}
	steps[0].Title = "Replacement"
	save, err := prepareSASFlowSave(path, steps, nil)
	if err != nil || !save.exists {
		t.Fatalf("prepare replace: %v", err)
	}
	if err := save.write(t.Context(), false); !errors.Is(err, context.Canceled) {
		t.Fatalf("unguarded replacement: %v", err)
	}
	if err := os.WriteFile(path, []byte("external edit"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := save.write(t.Context(), true); err == nil {
		t.Fatal("overwrote an external edit")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "external edit" {
		t.Fatalf("partially wrote %q: %v", data, err)
	}
	save, err = prepareSASFlowSave(path, steps, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = save.write(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sasflow.Decode(data)
	if err != nil || !slices.Equal(got, steps) {
		t.Fatalf("saved %v, %v", got, err)
	}
}

func TestSASFlowRunCannotCrossSessionOrTrustBoundary(t *testing.T) {
	for _, test := range []string{"project", "revoked", "retrusted", "restart", "provider", "failure", "stop", "stale"} {
		t.Run(test, func(t *testing.T) {
			p := &project{ctx: t.Context()}
			a := &App{project: p}
			p.trust.codeAllowed.Store(true)
			p.science.provider = &integrations.SAS
			client := &datasession.Client{}
			p.science.client = client
			v := &p.science.sasFlowView
			v.steps = []sasflow.Step{{Title: "First", Code: "%put 1;"}, {Title: "Next", Code: "%put 2;"}}
			v.client = client
			v.run.Begin(2, 0, 2, "token")
			v.move(0, 1)
			if v.steps[0].Title != "First" {
				t.Fatal("changed a running flow")
			}
			req := datasession.Request{Op: "execute", FlowStep: "token"}
			reply := datasession.Response{OK: true}
			switch test {
			case "project":
				a.project = &project{}
			case "revoked":
				p.trust.codeAllowed.Store(false)
			case "retrusted":
				p.trust.revision++
			case "restart":
				p.science.client = &datasession.Client{}
			case "provider":
				p.science.provider = &integrations.R
			case "failure":
				reply.OK = false
			case "stop":
				v.run.Stop()
			case "stale":
				req.FlowStep = "old"
			}
			a.sasFlowFinished(p, req, reply, nil)
			if test == "stale" {
				if v.run.Token != "token" {
					t.Fatal("stale response disturbed current run")
				}
				*v = v.stopped()
			}
			if v.run.Token != "" || p.science.busy || len(v.steps) != 2 {
				t.Fatal("flow crossed execution boundary or discarded source")
			}
			if test == "failure" && v.run.Status(0) != sasflow.Failed || test == "stop" && v.run.Status(1) != sasflow.Skipped {
				t.Fatal("missing run outcome")
			}
		})
	}
}

func TestSASFlowRunOrder(t *testing.T) {
	steps := []sasflow.Step{
		{Title: "Input", Code: "%put input;"},
		{Title: "Left", Code: "%put left;"},
		{Title: "Right", Code: "%put right;"},
	}
	// Right is a prerequisite of Left. The schedule is input, right, left.
	links := []sasflow.Link{{From: 2, To: 1}}
	schedule, err := sasflow.NewSchedule(len(steps), links)
	if err != nil {
		t.Fatal(err)
	}
	fileOrder := []string{steps[0].Code, steps[1].Code, steps[2].Code}
	wantSchedule := make([]string, len(schedule.Order()))
	for i, index := range schedule.Order() {
		wantSchedule[i] = steps[index].Code
	}
	if slices.Equal(wantSchedule, fileOrder) {
		t.Fatal("fixture schedule matches file order")
	}

	t.Run("file order", func(t *testing.T) {
		a, p := sasFlowRunApp(t, steps, nil)
		got := sasFlowSubmitted(t, a, p, func(int) bool { return true })
		if !slices.Equal(got, fileOrder) || p.science.client != nil || p.science.busy {
			t.Fatalf("file order %v", got)
		}
		a, p = sasFlowRunApp(t, steps, nil)
		got = sasFlowSubmitted(t, a, p, func(index int) bool { return index != 0 })
		v := &p.science.sasFlowView
		if !slices.Equal(got, fileOrder[:1]) || v.run.Token != "" || v.run.Status(0) != sasflow.Failed ||
			v.run.Status(1) != sasflow.Skipped || v.run.Status(2) != sasflow.Skipped {
			t.Fatalf("file-order failure ran %v", got)
		}
	})

	t.Run("schedule order", func(t *testing.T) {
		a, p := sasFlowRunApp(t, steps, links)
		got := sasFlowSubmitted(t, a, p, func(int) bool { return true })
		if !slices.Equal(got, wantSchedule) || p.science.client != nil || p.science.busy {
			t.Fatalf("schedule order %v, want %v", got, wantSchedule)
		}
		// Input has no dependents, so its failure still runs the later pair.
		a, p = sasFlowRunApp(t, steps, links)
		got = sasFlowSubmitted(t, a, p, func(index int) bool { return index != 0 })
		v := &p.science.sasFlowView
		if !slices.Equal(got, wantSchedule) || v.run.Token != "" || v.run.Status(0) != sasflow.Failed ||
			v.run.Status(2) != sasflow.Completed || v.run.Status(1) != sasflow.Completed {
			t.Fatalf("independent steps after a failed input: %v", got)
		}
	})

	t.Run("rejected", func(t *testing.T) {
		for _, test := range []struct {
			name  string
			links []sasflow.Link
			want  error
		}{
			{name: "cycle", links: []sasflow.Link{{From: 0, To: 1}, {From: 1, To: 0}}, want: sasflow.ErrCycle},
			{name: "dangling", links: []sasflow.Link{{From: 0, To: 3}}, want: sasflow.ErrDangling},
		} {
			t.Run(test.name, func(t *testing.T) {
				a, p := sasFlowRunApp(t, steps, test.links)
				v := &p.science.sasFlowView
				a.runSASFlow(p, 0, len(v.steps))
				if v.run.Token != "" || p.science.busy || p.science.client != nil || !slices.Equal(v.steps, steps) {
					t.Fatal("rejected schedule started a run")
				}
				if len(a.notifications.list) != 1 || a.notifications.list[0].text != test.want.Error() {
					t.Fatalf("notice = %v, want %s", noticeText(a), test.want)
				}
			})
		}
	})
}

func TestSASFlowRunFromHereContinuesIndependentSteps(t *testing.T) {
	steps := []sasflow.Step{
		{Title: "Input", Code: "%put input;"},
		{Title: "TaskA", Code: "%put task-a;"},
		{Title: "TaskB", Code: "%put task-b;"},
		{Title: "Output", Code: "%put output;"},
	}
	// Input feeds both tasks. Only TaskA writes Output.
	links := []sasflow.Link{{From: 0, To: 1}, {From: 0, To: 2}, {From: 1, To: 3}}
	a, p := sasFlowRunApp(t, steps, links)
	v := &p.science.sasFlowView
	// From TaskA through the end is not Affected(TaskA): that closure also
	// includes Input and leaves TaskB out.
	if !a.startSASFlow(p, 1, len(steps)) {
		t.Fatal("run from here did not start")
	}
	if v.run.Index != 1 || v.run.Status(0) != sasflow.Ready {
		t.Fatalf("run from here started at %d with input %v", v.run.Index, v.run.Status(0))
	}
	var got []string
	for v.run.Token != "" {
		index := v.run.Index
		got = append(got, v.steps[index].Code)
		if !v.run.Finish(v.run.Token, index != 1, "next") {
			break
		}
	}
	want := []string{steps[1].Code, steps[2].Code}
	if !slices.Equal(got, want) || v.run.Token != "" || p.science.client != nil ||
		v.run.Status(0) != sasflow.Ready || v.run.Status(1) != sasflow.Failed ||
		v.run.Status(2) != sasflow.Completed || v.run.Status(3) != sasflow.Skipped {
		t.Fatalf("after TaskA failed, ran %v status input %v taskA %v taskB %v output %v",
			got, v.run.Status(0), v.run.Status(1), v.run.Status(2), v.run.Status(3))
	}
}

func noticeText(a *App) []string {
	out := make([]string, len(a.notifications.list))
	for i, entry := range a.notifications.list {
		if entry != nil {
			out[i] = entry.text
		}
	}
	return out
}

func sasFlowRunApp(t *testing.T, steps []sasflow.Step, links []sasflow.Link) (*App, *project) {
	t.Helper()
	p := &project{ctx: t.Context()}
	a := &App{project: p, now: func() time.Time { return time.Unix(0, 0) }}
	p.trust.codeAllowed.Store(true)
	p.science.provider = &integrations.SAS
	v := &p.science.sasFlowView
	v.steps = slices.Clone(steps)
	v.links = slices.Clone(links)
	return a, p
}

// sasFlowSubmitted records each step code as the run advances. Dispatch submits
// that same index; Finish is what a successful or failed session reply calls.
func sasFlowSubmitted(t *testing.T, a *App, p *project, succeed func(index int) bool) []string {
	t.Helper()
	v := &p.science.sasFlowView
	if !a.startSASFlow(p, 0, len(v.steps)) {
		t.Fatal("run did not start")
	}
	var got []string
	for v.run.Token != "" {
		index := v.run.Index
		got = append(got, v.steps[index].Code)
		if !v.run.Finish(v.run.Token, succeed(index), "next") {
			break
		}
	}
	return got
}

func TestSASFlowStepDraftSurvivesTrustRevocation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.science.provider = &integrations.SAS
	p.trust.codeAllowed.Store(true)
	v := &p.science.sasFlowView
	v.edit(0)
	old := v.editor
	old.name = "Draft step"
	old.code.SetText("proc freq data=sashelp.class;")
	a.applyProjectTrust(p, false)
	if v.editor != old || v.editor.name != "Draft step" || p.science.active() != &integrations.SAS {
		t.Fatal("revoking trust lost the editor draft")
	}
	a.changeScience(p, &integrations.R, nil)
	if p.science.active() != &integrations.SAS || v.editor != old {
		t.Fatal("switching hid the editor draft")
	}
}

func TestSASFlowPredecessorPersistsAndRejectsCycle(t *testing.T) {
	steps := []sasflow.Step{
		{Title: "Input", Code: "%put input;"},
		{Title: "Left", Code: "%put left;"},
		{Title: "Right", Code: "%put right;"},
	}
	h := showSASFlow(t, steps)
	a, p := h.app, h.app.project
	v := &p.science.sasFlowView
	// Right finishes before Left, so run all is Input, Right, Left.
	h.click(center(h.pageHit(h.sasFlowStepName(1, "Left")).Bounds))
	h.chooseSASFlowPredecessor(h.sasFlowStepName(2, "Right"))
	want := []sasflow.Link{{From: 2, To: 1}}
	if !slices.Equal(v.links, want) || !v.dirty || v.selected != 1 {
		t.Fatalf("predecessor = %v selected %d dirty %v", v.links, v.selected, v.dirty)
	}

	path := filepath.Join(t.TempDir(), "order.json")
	v.chooseSavePath = func(app.SaveFileOptions) (string, error) { return path, nil }
	h.clickNamed(h.shared("desktop.sasFlow.save"))
	h.await("saved flow", func() bool { return !v.dirty && v.name == "order.json" && v.pending == "" })
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	savedSteps, savedLinks, err := sasflow.DecodeFlow(data)
	if err != nil || !slices.Equal(savedSteps, steps) || !slices.Equal(savedLinks, want) {
		t.Fatalf("saved flow steps %v links %v err %v", savedSteps, savedLinks, err)
	}
	// Drop the in-memory link so a skipped open cannot look like a round trip.
	v.links = nil
	v.dirty = false
	if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
		t.Fatal(err)
	}
	h.clickNamed(h.shared("desktop.sasFlow.open"))
	h.await("opened flow", func() bool {
		return slices.Equal(v.links, want) && slices.Equal(v.steps, steps) && !v.dirty && v.pending == ""
	})

	h.click(center(h.pageHit(h.sasFlowStepName(2, "Right")).Bounds))
	h.chooseSASFlowPredecessor(h.sasFlowStepName(1, "Left"))
	if !slices.Equal(v.links, want) || !slices.Contains(noticeText(a), sasflow.ErrCycle.Error()) {
		t.Fatalf("cycle links %v notices %v", v.links, noticeText(a))
	}
	if a.setSASFlowPredecessor(p, 1, len(v.steps)) || !slices.Equal(v.links, want) ||
		!slices.Contains(noticeText(a), sasflow.ErrDangling.Error()) {
		t.Fatalf("dangling links %v notices %v", v.links, noticeText(a))
	}

	if err := v.beginRun(0, len(v.steps), "order"); err != nil {
		t.Fatal(err)
	}
	var got []int
	for v.run.Token != "" {
		got = append(got, v.run.Index)
		if !v.run.Finish(v.run.Token, true, "next") {
			break
		}
	}
	if !slices.Equal(got, []int{0, 2, 1}) || v.run.Token != "" {
		t.Fatalf("run all order %v", got)
	}
}

func TestSASFlowLinkWhenWritesFailedAndClearOmitsIt(t *testing.T) {
	steps := []sasflow.Step{
		{Title: "Input", Code: "%put input;"},
		{Title: "Other", Code: "%put other;"},
		{Title: "Recover", Code: "%put recover;"},
	}
	h := showSASFlow(t, steps)
	a, p := h.app, h.app.project
	v := &p.science.sasFlowView
	h.click(center(h.pageHit(h.sasFlowStepName(2, "Recover")).Bounds))
	if hit := h.sasFlowHit(sasFlowLinkWhenID); !hit.Disabled {
		t.Fatal("run-after enabled with no predecessor")
	}
	if a.setSASFlowLinkWhen(p, 2, sasflow.WhenFailed) || len(v.links) != 0 {
		t.Fatalf("failure without a predecessor wrote %v", v.links)
	}

	h.chooseSASFlowPredecessor(h.sasFlowStepName(0, "Input"))
	success := []sasflow.Link{{From: 0, To: 2}}
	if !slices.Equal(v.links, success) || v.linkWhen(2) != sasflow.WhenCompleted {
		t.Fatalf("predecessor link = %v", v.links)
	}
	if hit := h.sasFlowHit(sasFlowLinkWhenID); hit.Disabled {
		t.Fatal("run-after stayed disabled after a predecessor was chosen")
	}

	h.chooseSASFlowSelect(sasFlowLinkWhenID, h.shared("desktop.sasFlow.linkWhenFailure"))
	failed := []sasflow.Link{{From: 0, To: 2, When: sasflow.WhenFailed}}
	if !slices.Equal(v.links, failed) || !v.dirty {
		t.Fatalf("failure choice = %v dirty %v", v.links, v.dirty)
	}
	h.chooseSASFlowPredecessor(h.sasFlowStepName(1, "Other"))
	failed = []sasflow.Link{{From: 1, To: 2, When: sasflow.WhenFailed}}
	if !slices.Equal(v.links, failed) {
		t.Fatalf("changing predecessor dropped when: %v", v.links)
	}

	dir := t.TempDir()
	failedPath := filepath.Join(dir, "failed.json")
	data := h.saveSASFlow(v, failedPath)
	if !strings.Contains(string(data), `"version": 1`) || !strings.Contains(string(data), `"when": "failed"`) {
		t.Fatalf("saved failure link:\n%s", data)
	}
	savedSteps, savedLinks, err := sasflow.DecodeFlow(data)
	if err != nil || !slices.Equal(savedSteps, steps) || !slices.Equal(savedLinks, failed) {
		t.Fatalf("decoded failure steps %v links %v err %v", savedSteps, savedLinks, err)
	}
	h.openSASFlowFile(v, failedPath, failed)

	h.click(center(h.pageHit(h.sasFlowStepName(2, "Recover")).Bounds))
	h.chooseSASFlowSelect(sasFlowLinkWhenID, h.shared("desktop.sasFlow.linkWhenSuccess"))
	cleared := []sasflow.Link{{From: 1, To: 2}}
	if !slices.Equal(v.links, cleared) || v.linkWhen(2) != sasflow.WhenCompleted {
		t.Fatalf("cleared when = %v", v.links)
	}
	h.chooseSASFlowPredecessor(h.sasFlowStepName(0, "Input"))
	cleared = []sasflow.Link{{From: 0, To: 2}}
	if !slices.Equal(v.links, cleared) {
		t.Fatalf("changing predecessor invented when: %v", v.links)
	}
	clearPath := filepath.Join(dir, "clear.json")
	data = h.saveSASFlow(v, clearPath)
	if strings.Contains(string(data), `"when"`) || !strings.Contains(string(data), `"version": 1`) {
		t.Fatalf("cleared link still has when:\n%s", data)
	}
	savedSteps, savedLinks, err = sasflow.DecodeFlow(data)
	if err != nil || !slices.Equal(savedSteps, steps) || !slices.Equal(savedLinks, cleared) {
		t.Fatalf("decoded clear steps %v links %v err %v", savedSteps, savedLinks, err)
	}

	legacy, err := sasflow.Encode(steps)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(legacy), `"when"`) || strings.Contains(string(legacy), `"links"`) {
		t.Fatalf("version 1 encode:\n%s", legacy)
	}
	legacyPath := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacyPath, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	h.openSASFlowFile(v, legacyPath, nil)
	if !slices.Equal(v.steps, steps) || len(v.links) != 0 || a.setSASFlowLinkWhen(p, 2, sasflow.WhenFailed) {
		t.Fatalf("version 1 open steps %v links %v", v.steps, v.links)
	}
}

func (h *harness) sasFlowStepName(index int, name string) string {
	h.t.Helper()
	return h.format("desktop.sasFlow.stepLabel", map[string]string{
		"index": strconv.Itoa(index + 1), "name": name, "status": h.shared("desktop.sasFlow.ready"),
	})
}

func (h *harness) chooseSASFlowPredecessor(label string) {
	h.t.Helper()
	h.chooseSASFlowSelect(sasFlowPredecessorID, label)
}

func (h *harness) sasFlowHit(id gfx.ID) gfx.Hit {
	h.t.Helper()
	var found gfx.Hit
	area := float32(0)
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.ID != id || hit.Bounds.Width <= 0 || hit.Bounds.Height <= 0 {
			continue
		}
		size := hit.Bounds.Width * hit.Bounds.Height
		if area == 0 || size < area {
			found = hit
			area = size
		}
	}
	if area == 0 {
		h.t.Fatalf("hit %v is not shown", id)
	}
	return found
}

func (h *harness) saveSASFlow(v *sasFlowView, path string) []byte {
	h.t.Helper()
	v.chooseSavePath = func(app.SaveFileOptions) (string, error) { return path, nil }
	h.clickNamed(h.shared("desktop.sasFlow.save"))
	h.await("saved flow", func() bool { return !v.dirty && v.name == filepath.Base(path) && v.pending == "" })
	data, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatal(err)
	}
	return data
}

func (h *harness) openSASFlowFile(v *sasFlowView, path string, want []sasflow.Link) {
	h.t.Helper()
	// Drop the in-memory link so a skipped open cannot look like a round trip.
	v.links = nil
	v.dirty = false
	if err := h.driver.QueueOpenFiles([]string{path}, nil); err != nil {
		h.t.Fatal(err)
	}
	h.clickNamed(h.shared("desktop.sasFlow.open"))
	h.await("opened flow", func() bool {
		return slices.Equal(v.links, want) && !v.dirty && v.pending == ""
	})
}

func (h *harness) chooseSASFlowSelect(id gfx.ID, label string) {
	h.t.Helper()
	h.click(center(h.topHit(id)))
	var option gfx.Rect
	var seen []string
	// List rows use the same name. The open menu paints its option in front.
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Role != gfx.RoleOption {
			continue
		}
		seen = append(seen, hit.Label)
		if hit.Label == label && hit.Bounds.Width > 0 {
			option = hit.Bounds
		}
	}
	if option.Width == 0 {
		h.t.Fatalf("select list has no %q in %q", label, seen)
	}
	h.click(center(option))
}
