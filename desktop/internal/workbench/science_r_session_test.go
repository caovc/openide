package workbench

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// Use the temporary project's volume so the fixture is absolute on Windows too.
func rSessionStubLauncher(p *project, name string) string {
	return filepath.Join(p.root, name, "bin", "Rscript.exe")
}

func TestScienceRSessionText(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	// Console text can come from arbitrary R code, including a fake greeting.
	s.console = "R version 9.9.9\n\n[1] 120\n"
	rec := s.activeRRecord()
	title, _, output := rec.menuText(h.app.language(), s)
	if strings.Contains(title, "9.9.9") || output != "[1] 120" {
		t.Fatalf("unexpected session title or last output: %q %q", title, output)
	}
	rec.version = "4.5.0"
	title, _, output = rec.menuText(h.app.language(), s)
	if !strings.Contains(title, "4.5.0") || strings.Contains(title, "9.9.9") || output != "[1] 120" {
		t.Fatalf("console output replaced the runtime version: %q %q", title, output)
	}
}

func TestScienceRSessionIsolation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	clientA := datasession.New(p.ctx, &integrations.R, p.root)
	clientB := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(clientA.Close)
	t.Cleanup(clientB.Close)
	s.client = clientA
	s.launcher = rSessionStubLauncher(p, "a")
	s.busy = true
	s.console = "R version 4.5.0\n[1] 120\n"
	s.activeRRecord().version = "4.5.0"
	s.objects = []datasession.Object{{Name: "demo", Summary: "120"}}
	s.consoleIndex = integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "demo"}}}
	s.panels.history = []string{"demo <- 120"}
	s.panels.prompt.SetText("draft-a")
	if !h.app.addScienceRSession(p, rSessionStubLauncher(p, "b")) {
		t.Fatal("second session was rejected")
	}
	if s.busy || s.client != nil || s.launcher != rSessionStubLauncher(p, "b") || s.panels.prompt.Text() != "" ||
		len(s.objects) != 0 || len(s.panels.history) != 0 || len(s.consoleIndex.Members) != 0 {
		t.Fatalf("new session inherited the first: busy=%v client=%v launcher=%s draft=%q", s.busy, s.client != nil, s.launcher, s.panels.prompt.Text())
	}
	if editor := s.panels.prompt.GetEditor(); editor != nil && editor.Undo() {
		t.Fatal("undo restored the other session")
	}
	s.client = clientB
	s.console = "R version 4.4.0\n[1] 7\n"
	s.activeRRecord().version = "4.4.0"
	s.objects = []datasession.Object{{Name: "demo", Summary: "7"}}
	s.consoleIndex = integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "other"}}}
	s.panels.history = []string{"demo <- 7"}
	s.panels.prompt.SetText("draft-b")
	if !h.app.switchScienceRSession(p, 0) {
		t.Fatal("could not return to the first session")
	}
	if s.client != clientA || !s.busy || s.panels.prompt.Text() != "draft-a" || !slices.Equal(s.panels.history, []string{"demo <- 120"}) ||
		len(s.objects) != 1 || s.objects[0].Summary != "120" || len(s.consoleIndex.Members) != 1 || s.consoleIndex.Members[0].Name != "demo" ||
		s.launcher != rSessionStubLauncher(p, "a") || s.activeRRecord().version != "4.5.0" {
		t.Fatalf("first session was not restored: draft=%q objects=%v", s.panels.prompt.Text(), s.objects)
	}
	if !h.app.switchScienceRSession(p, 1) {
		t.Fatal("could not return to the second session")
	}
	if s.client != clientB || s.busy || s.panels.prompt.Text() != "draft-b" || s.objects[0].Summary != "7" ||
		s.consoleIndex.Members[0].Name != "other" || s.activeRRecord().version != "4.4.0" {
		t.Fatal("second session changed while it was hidden")
	}
	reply := datasession.Response{
		OK: true, Output: "[1] 121\n",
		Objects:      []datasession.Object{{Name: "demo", Summary: "121"}},
		ConsoleIndex: &integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "demo"}}},
	}
	h.app.deliverScienceResult(p, clientA, datasession.Request{Op: "execute"}, reply, nil, nil)
	if s.client != clientB || s.panels.prompt.Text() != "draft-b" || s.objects[0].Summary != "7" {
		t.Fatal("a hidden session's reply changed the shown console")
	}
	if !h.app.switchScienceRSession(p, 0) {
		t.Fatal("could not show the finished calculation")
	}
	if s.busy || s.client != clientA || s.objects[0].Summary != "121" || !strings.Contains(s.console, "[1] 121") ||
		s.consoleIndex.Members[0].Name != "demo" {
		t.Fatalf("hidden reply was dropped: busy=%v summary=%v console=%q", s.busy, s.objects, s.console)
	}
	h.redraw()
}

func TestScienceRSessionRecall(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	s.console = "A output\n"
	s.panels.prompt.SetText("keep-a")
	if !h.app.addScienceRSession(p, rSessionStubLauncher(p, "b")) {
		t.Fatal("second session was rejected")
	}
	s.console = "B output\n"
	s.panels.prompt.SetText("keep-b")
	if !h.app.switchScienceRSession(p, 0) {
		t.Fatal("could not return to the first session")
	}
	if !strings.Contains(s.console, "A output") || s.panels.prompt.Text() != "keep-a" {
		t.Fatalf("first console was not restored: %q draft=%q", s.console, s.panels.prompt.Text())
	}
	s.panels.console.failure = &scienceConsoleFailure{code: "bad_a()", preview: "bad_a()"}
	if !h.app.switchScienceRSession(p, 1) {
		t.Fatal("could not return to the second session")
	}
	if s.panels.console.failure != nil || !strings.Contains(s.console, "B output") || s.panels.prompt.Text() != "keep-b" {
		t.Fatalf("second session kept a recall: %v draft=%q console=%q", s.panels.console.failure, s.panels.prompt.Text(), s.console)
	}
	h.app.recoverScienceCommand(p, s.panels.console.failure)
	if s.panels.prompt.Text() != "keep-b" {
		t.Fatalf("recall wrote another session's command: %q", s.panels.prompt.Text())
	}
	if !h.app.switchScienceRSession(p, 0) {
		t.Fatal("could not show the first recall again")
	}
	if s.panels.console.failure == nil || s.panels.console.failure.code != "bad_a()" {
		t.Fatal("first session lost its recall")
	}
	h.app.recoverScienceCommand(p, s.panels.console.failure)
	if s.panels.prompt.Text() != "bad_a()" || s.panels.console.failure != nil {
		t.Fatalf("recall did not restore the failed command: %q bar=%v", s.panels.prompt.Text(), s.panels.console.failure != nil)
	}
}

func TestScienceRSessionStop(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	clientA := datasession.New(p.ctx, &integrations.R, p.root)
	clientB := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(clientA.Close)
	t.Cleanup(clientB.Close)
	s.client = clientA
	s.launcher = rSessionStubLauncher(p, "a")
	s.panels.prompt.SetText("draft-a")
	if !a.addScienceRSession(p, rSessionStubLauncher(p, "b")) {
		t.Fatal("second session was rejected")
	}
	s.client = clientB
	s.panels.prompt.SetText("draft-b")
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not select the session to stop")
	}
	a.changeScience(p, &integrations.R, nil)
	if len(a.prompts.queue) != 1 {
		t.Fatalf("stop confirmation = %d", len(a.prompts.queue))
	}
	cancel := 0
	a.prompts.queue[0].onAnswer(&cancel)
	if clientA.ArtifactContext().Err() != nil || clientB.ArtifactContext().Err() != nil || s.client != clientA {
		t.Fatal("cancel stopped a session")
	}
	a.changeScience(p, &integrations.R, nil)
	confirm := 1
	a.prompts.queue[len(a.prompts.queue)-1].onAnswer(&confirm)
	if clientA.ArtifactContext().Err() == nil || clientB.ArtifactContext().Err() != nil || s.client != clientB ||
		s.panels.prompt.Text() != "draft-b" || len(s.rSessions) != 0 {
		t.Fatalf("stop closed the wrong process: shown=%v draft=%q sessions=%d", s.client == clientB, s.panels.prompt.Text(), len(s.rSessions))
	}
}

func TestScienceRSessionGuards(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	if a.addScienceRSession(p, "relative/Rscript") || len(s.rSessions) != 0 {
		t.Fatal("accepted a relative launcher")
	}
	s.tables.open = map[string]*scienceTableTab{"science:table:1": {member: "science:table:1"}}
	if a.addScienceRSession(p, rSessionStubLauncher(p, "b")) || len(s.rSessions) != 0 {
		t.Fatal("opened a session with an incomplete data table")
	}
	s.tables.open = nil
	if err := h.driver.Compose("中"); err != nil {
		t.Fatal(err)
	}
	if a.addScienceRSession(p, rSessionStubLauncher(p, "b")) || len(s.rSessions) != 0 {
		t.Fatal("opened a session during composition")
	}
	h.key(gfx.KeyEnter)
	paths := []string{rSessionStubLauncher(p, "b"), rSessionStubLauncher(p, "c"), rSessionStubLauncher(p, "d")}
	for _, path := range paths {
		if !a.addScienceRSession(p, path) {
			t.Fatalf("rejected %s", path)
		}
	}
	if len(s.rSessions) != rSessionLimit || a.addScienceRSession(p, rSessionStubLauncher(p, "e")) {
		t.Fatalf("limit: sessions=%d", len(s.rSessions))
	}
	s.provider = &integrations.SAS
	if a.switchScienceRSession(p, 0) {
		t.Fatal("switched an R session into SAS")
	}
}
