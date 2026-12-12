package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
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
	create, err := prepareSASFlowSave(path, steps)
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
	save, err := prepareSASFlowSave(path, steps)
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
	save, err = prepareSASFlowSave(path, steps)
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
