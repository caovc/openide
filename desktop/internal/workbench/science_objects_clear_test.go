package workbench

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func TestScienceObjectsClearGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	blocked := func(reason string) {
		t.Helper()
		busy := s.busy
		a.confirmScienceObjectClear(p)
		if a.canClearScienceObjects(p) || len(a.prompts.queue) != 0 || s.busy != busy {
			t.Fatalf("clear was available with %s", reason)
		}
	}
	s.objects = []datasession.Object{{Name: "keep"}}
	blocked("no session")
	client := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(client.Close)
	s.client = client
	if !a.canClearScienceObjects(p) {
		t.Fatal("clear unavailable for a trusted, idle R session")
	}
	s.panels.objects.environment = "package:stats"
	blocked("read-only package")
	s.panels.objects.environment = ""
	p.scienceLayout.profile = &integrations.SAS
	blocked("SAS layout")
	p.scienceLayout.profile = nil
	s.provider = &integrations.SAS
	blocked("SAS interpreter")
	s.provider = &integrations.R
	p.scienceAgent.pending = &scienceAgentCall{}
	blocked("agent approval pending")
	p.scienceAgent.pending = nil
	p.trust.codeAllowed.Store(false)
	blocked("trust revoked")
	p.trust.codeAllowed.Store(true)
	s.busy = true
	blocked("running request")
	s.busy = false
	s.objects = nil
	s.panels.objects.builtins = []datasession.Object{{Name: ".Last.value", Builtin: true}}
	blocked("no user objects")
	s.objects = []datasession.Object{{Name: "keep"}}
	client.Close()
	blocked("exited process")
}

func TestScienceObjectsClearStale(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	client := datasession.NewWithExecutable(p.ctx, &integrations.R, p.root, t.TempDir())
	replacement := datasession.NewWithExecutable(p.ctx, &integrations.R, p.root, t.TempDir())
	t.Cleanup(client.Close)
	t.Cleanup(replacement.Close)
	for _, tc := range []struct {
		name   string
		change func()
	}{
		{"project", func() { a.project = &project{} }},
		{"session", func() { s.client = replacement }},
		{"new snapshot with identical names", func() { s.objects = slices.Clone(s.objects) }},
		{"in-place change", func() { s.objects[0].Summary = "reassigned" }},
		{"objects gone", func() { s.objects = nil }},
		{"trust", func() { p.trust.codeAllowed.Store(false) }},
		{"agent", func() { p.scienceAgent.pending = &scienceAgentCall{} }},
		{"package", func() { s.panels.objects.environment = "package:stats" }},
	} {
		s.client, s.objects = client, []datasession.Object{{Name: "keep"}}
		a.confirmScienceObjectClear(p)
		if len(a.prompts.queue) != 1 {
			t.Fatalf("%s: missing confirmation", tc.name)
		}
		tc.change()
		confirm := 0
		a.answerPrompt(&confirm)
		a.project, s.panels.objects.environment, p.scienceAgent.pending = p, "", nil
		p.trust.codeAllowed.Store(true)
		if s.busy || len(a.prompts.queue) != 0 {
			t.Fatalf("%s: obsolete confirmation started a request", tc.name)
		}
	}
}

func prepareScienceObjectsClear(t *testing.T, h *harness) {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	t.Cleanup(func() { a.closeScience(p) })
	const code = "iris_sample <- head(iris, 4)\nscore <- 42\n.secret <- TRUE\nassign('weight (kg)', 2.0)\nset.seed(123)\ninvisible('kept')"
	a.sendScience(p, datasession.Request{Op: "execute", Code: code})
	h.awaitWithin(20*time.Second, "R global environment", func() bool { return !s.busy })
	h.settleChain()
	if len(s.objects) != 4 || s.client == nil || len(s.panels.history) == 0 {
		t.Fatalf("expected four user bindings and console history: %s %s", s.console, s.log)
	}
	a.openToolWindow(itemScienceVariables)
	v := &s.panels.objects
	v.query.SetText("iris")
	s.panels.tablesOnly = true
	s.panels.prompt.SetText("draft <- 42")
	h.redraw()
	h.settleChain()
	if len(v.indices) != 1 || v.visible(0).item.Name != "iris_sample" {
		t.Fatalf("expected one visible table, got %d rows", len(v.indices))
	}
}

func openScienceObjectsClearPrompt(t *testing.T, h *harness) {
	t.Helper()
	h.clickLabeled(h.shared("desktop.science.objects.clearGlobal"))
	h.settleChain()
	notice := h.format("desktop.science.objects.clearNotice", map[string]string{"count": "4"})
	if len(h.app.prompts.queue) != 1 || h.app.prompts.queue[0].text != notice || h.focusedName() != h.shared("ui.cancel") {
		t.Fatalf("expected confirmation for all four bindings with Cancel focused, got focus %q", h.focusedName())
	}
}

func TestScienceObjectsClearSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs a local R session")
	}
	h, s := scienceConsoleHarness(t)
	prepareScienceObjectsClear(t, h)
	a, p := h.app, h.app.project
	client, history := s.client, slices.Clone(s.panels.history)
	for _, key := range []gfx.Key{gfx.KeyEscape, gfx.KeyEnter} {
		openScienceObjectsClearPrompt(t, h)
		h.key(key)
		h.settleChain()
		if len(a.prompts.queue) != 0 || s.busy || s.client != client || len(s.objects) != 4 {
			t.Fatalf("cancelling with %v did not leave the session untouched", key)
		}
	}
	openScienceObjectsClearPrompt(t, h)
	h.clickLabeled(h.shared("ui.cancel"))
	if len(a.prompts.queue) != 0 || s.client != client || len(s.objects) != 4 {
		t.Fatal("clicking Cancel changed the session or left a prompt open")
	}
	openScienceObjectsClearPrompt(t, h)
	h.clickLabeled(h.shared("desktop.science.objects.clearConfirm"))
	h.settleChain()
	if s.client != client || len(s.objects) != 0 || len(s.panels.objects.indices) != 0 || a.canClearScienceObjects(p) {
		t.Fatalf("clear did not empty the original user environment: %s %s", s.console, s.log)
	}
	if !slices.Equal(s.panels.history, history) || s.panels.prompt.Text() != "draft <- 42" {
		t.Fatal("clear modified console history or the current draft")
	}
	// Check R itself before the next expression overwrites .Last.value.
	const verify = "stopifnot(identical(.Last.value, 'kept'), identical(sort(ls(envir = .GlobalEnv, all.names = TRUE)), sort(c('.Last.value', '.Random.seed'))))\nprint(3367L)"
	a.sendScience(p, datasession.Request{Op: "execute", Code: verify})
	h.settleChain()
	if s.client != client || !strings.Contains(s.console, "[1] 3367") {
		t.Fatalf("R did not retain exactly its built-ins: %s %s", s.console, s.log)
	}
}
