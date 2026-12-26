package workbench

import (
	"context"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
)

func TestScienceRSetupConfirmation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	if m := a.setupMirror(); m != scienceprefs.DefaultCRAN {
		t.Fatal(m)
	}
	mirror := "https://mirror.example/cran"
	a.settings.Science.CRANMirror = mirror
	a.settings.Science.RRepositories = "https://extra.example"
	target := new(datasession.JSONLiteTarget)
	s.activeRRecord().dependency = target
	for _, entry := range []struct {
		name   string
		change func()
	}{
		{"cancel", func() {}},
		{"mirror", func() { a.settings.Science.CRANMirror = "https://changed.example" }},
		{"trust", func() { p.trust.revision++ }},
		{"session", func() { s.rGeneration++ }},
		{"rscript", func() { a.settings.Science.Rscript = "different" }},
		{"target", func() { s.activeRRecord().dependency = new(datasession.JSONLiteTarget) }},
		{"runtime", func() { s.provider = &integrations.SAS }},
		{"busy", func() { s.busy = true }},
	} {
		a.settings.Science.CRANMirror, a.settings.Science.Rscript = mirror, ""
		s.activeRRecord().dependency = target
		s.provider, s.busy = &integrations.R, false
		a.confirmRSetup(p, target)
		if len(a.prompts.queue) != 1 {
			t.Fatalf("%s missing confirmation", entry.name)
		}
		q := a.prompts.queue[0]
		if !strings.Contains(q.text, mirror) || strings.Contains(q.text, "extra.example") || len(q.actions) != 2 || q.actions[1] != h.shared("ui.cancel") {
			t.Fatalf("%s unexpected prompt: %s", entry.name, q.text)
		}
		entry.change()
		choice := 0
		if entry.name == "cancel" {
			choice = 1
		}
		a.answerPrompt(&choice)
		if s.setup != nil || s.client != nil || len(a.prompts.queue) != 0 {
			t.Fatalf("%s allowed setup from stale confirmation", entry.name)
		}
	}
}

func TestScienceRSetupCancel(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	target := new(datasession.JSONLiteTarget)
	s.activeRRecord().dependency = target
	a.arkAdapter = func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() }
	a.confirmRSetup(p, target)
	choice := 0
	a.answerPrompt(&choice)
	if s.setup == nil || !s.busy || s.client != nil || !s.rSessionDialogOpen() {
		t.Fatal("setup not owned by failed console")
	}
	a.sendScience(p, datasession.Request{Op: "start"})
	if s.client != nil {
		t.Fatal("opened a live kernel during setup")
	}
	s.setup.stop()
	h.settleChain()
	if s.setup != nil || s.busy || s.client != nil || s.activeRRecord().dependency != target {
		t.Fatal("cancellation lost the retry or started a console")
	}
}

func TestScienceRSetupAfterPublication(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		target := new(datasession.JSONLiteTarget)
		run := &scienceRSetup{stopping: cancel}
		s := scienceState{setup: run, busy: true, rSingle: rSessionRecord{failure: "missing", dependency: target}}
		apply, valid := s.finishSetup(run, target, nil, func() bool {
			if s.setup != nil || s.busy || s.rSingle.dependency != target {
				t.Fatal("lost the current target before validation")
			}
			return false
		})
		if apply == cancel || valid || s.rSingle.dependency != nil || s.rSingle.failure != "" || s.client != nil {
			t.Fatal("published package still requires setup or caused a restart")
		}
		other := new(datasession.JSONLiteTarget)
		s.rSingle.dependency = other
		s.finishSetup(run, target, nil, func() bool { t.Fatal("applied stale setup"); return true })
		if s.rSingle.dependency != other {
			t.Fatal("cleared another console")
		}
	}
}
