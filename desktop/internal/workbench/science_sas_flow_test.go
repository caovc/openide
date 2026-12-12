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
)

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
