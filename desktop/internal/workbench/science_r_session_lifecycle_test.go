package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestScienceRSessionMenuStartsSelectedInstallation(t *testing.T) {
	home := t.TempDir()
	launcher := filepath.Join(home, "bin", "Rscript")
	if runtime.GOOS == "windows" {
		launcher += ".exe"
	}
	description := filepath.Join(home, "library", "base", "DESCRIPTION")
	for path, content := range map[string]string{launcher: "fixture", description: "Package: base\nVersion: 4.99.123\n"} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("R_HOME", home)
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	// Discovery can read DESCRIPTION without an adapter. Starting the chosen
	// session must still go through Ark, here deliberately unavailable.
	a.arkAdapter = nil
	a.settings.Science.Rscript = filepath.Join(t.TempDir(), "other Rscript")
	s.panels.prompt.SetText("draft")
	p.scienceLayout.expanded = itemScience
	a.selectScienceTool(p, itemScience)
	h.redraw()
	h.clickNamed(h.shared("desktop.science.panelOptions"))
	h.popupClick(h.shared("desktop.science.session.new"))
	h.settleChain()
	if len(s.rSessions) != 0 || s.client != nil || s.panels.prompt.Text() != "draft" {
		t.Fatal("looking at installed R versions changed the current session")
	}
	h.popupClick("R 4.99.123")
	h.settleChain()
	if len(s.rSessions) != 2 || s.rActive != 1 || s.launcher != launcher || s.rSessions[1].failure == "" ||
		s.client != nil || s.rDiscovery != nil || s.panels.prompt.Text() != "" {
		t.Fatal("the menu did not start the selected R through Ark or release the discovery menu")
	}
	if !a.switchScienceRSession(p, 0) || s.panels.prompt.Text() != "draft" || s.launcher != a.settings.Science.Rscript {
		t.Fatal("selecting a different installation damaged the original console")
	}
}

func TestScienceRSessionRejectedTrustDoesNotAllocate(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	p.trust.codeAllowed.Store(false)
	s.panels.prompt.SetText("unsent")
	a.startScienceRSession(p, filepath.Join(t.TempDir(), "Rscript"))
	if !p.trust.asking || len(a.prompts.queue) != 1 {
		t.Fatal("missing trust decision before creating a session")
	}
	staySafe := 0
	a.answerPrompt(&staySafe)
	if len(s.rSessions) != 0 || s.client != nil || s.panels.prompt.Text() != "unsent" || p.trust.asking {
		t.Fatal("declining trust allocated an R session or changed the draft")
	}
}

func TestScienceRSessionSwitchInvalidatesApproval(t *testing.T) {
	h, target := scienceAgentWindow(t)
	a, p := h.app, h.app.project
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not create two idle sessions")
	}
	result := invokeScienceTool(t.Context(), target, "r_objects", "{}")
	prompt := scienceToolPrompt(h)
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not switch to the original console")
	}
	if answer := awaitValueWithin(t, h, 8*time.Second, result, "cancelled R approval"); answer.err == nil ||
		len(a.prompts.queue) != 0 || p.scienceAgent.pending != nil {
		t.Fatal("switching between two idle consoles retained the first console's request")
	}
	allow := 0
	prompt.onAnswer(&allow)
	if p.science.client != nil || p.science.busy {
		t.Fatal("approval for the previous console started the new one")
	}
}

func TestScienceRSessionHiddenInputAndInterrupt(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	old := &scienceRInput{sending: true}
	next := &scienceRInput{request: &datasession.InputRequest{Password: true}}
	next.field.SetText("private")
	execution := &scienceRExecution{input: next}
	handle := &datasession.Interrupt{}
	s.busy, s.live, s.interrupt, s.interrupting = true, execution, handle, true
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park an interactive execution")
	}
	visible := &scienceRInput{}
	s.live = &scienceRExecution{input: visible}
	s.busy, s.interrupting = true, true
	a.finishRInput(p, execution, old, nil)
	if execution.input != next || next.field.Text() != "private" {
		t.Fatal("late completion of the first prompt wiped the next prompt")
	}
	a.finishRInput(p, execution, next, errors.New("private"))
	a.failedScienceInterrupt(p, handle, errors.New("unavailable"))
	if s.live.input != visible || !s.interrupting || s.console != "" || next.field.Text() != "" {
		t.Fatal("a hidden response leaked input or affected the visible console")
	}
	if !a.switchScienceRSession(p, 0) || s.interrupting || s.live.input != nil ||
		strings.Contains(s.console, "private") || !strings.Contains(s.console, h.shared("desktop.science.input.failed")) ||
		!strings.Contains(s.console, h.shared("desktop.science.interruptFailed")) {
		t.Fatal("a hidden console kept an outstanding prompt, leaked its value or could not retry an interrupt")
	}
}

func TestScienceRSessionSelectedLauncherSurvivesFailureAndRetry(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	// Two missing files make a fallback observable without launching a child.
	global := filepath.Join(t.TempDir(), "default Rscript.exe")
	chosen := filepath.Join(t.TempDir(), "other Rscript.exe")
	a.settings.Science.Rscript = global
	a.arkAdapter = func(context.Context) (string, error) { return os.Executable() }
	if !a.addScienceRSession(p, chosen) {
		t.Fatal("adding the selected installation failed")
	}
	for _, op := range []string{"start", "execute"} {
		a.sendScience(p, datasession.Request{Op: op, Code: "x <- 2"})
		h.settleChain()
		if s.launcher != chosen || s.client != nil || !strings.Contains(s.console, chosen) || strings.Contains(s.console, global) {
			t.Fatalf("%s replaced the selected launcher: %q %q", op, s.launcher, s.console)
		}
		if !a.switchScienceRSession(p, 0) || s.launcher != global || !a.switchScienceRSession(p, 1) {
			t.Fatal("the idle primary and failed secondary lost their respective launchers")
		}
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("returning to idle primary failed")
	}
	a.changeScience(p, &integrations.R, nil)
	a.sendScience(p, datasession.Request{Op: "start"})
	h.settleChain()
	if s.launcher != chosen || a.settings.Science.Rscript != global {
		t.Fatal("closing the original console changed the surviving console's launcher or global settings")
	}
	for _, restart := range []bool{false, true} {
		message, named := a.rSessionChangeMessage(a.language(), s, &integrations.R, restart)
		if !named || !strings.Contains(message, s.rSingle.name) || !strings.Contains(message, chosen) {
			t.Fatal("the surviving console lost its name or launcher in a destructive action")
		}
	}
	a.changeScience(p, &integrations.R, nil)
	if s.rSingle.id != "" || s.launcher != "" {
		t.Fatal("closing the last failed console left an implicit launcher override")
	}
}

func TestScienceRSessionParkedArtifactsAndJob(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.busy = client, true
	s.panels.objects.environments = []string{"package:stats"}
	s.panels.objects.builtins = []datasession.Object{{Name: "first"}}
	s.panels.tablesOnly = true
	s.jobs.current = &datasession.ScienceJob{ID: 18, State: "running"}
	s.jobs.script.SetText("first.R")
	tab := &scienceTableTab{member: "science:table:1", page: &datasession.Table{Name: "first"}}
	s.tables.recent = tab
	s.receiveHelp(datasession.Request{Op: "help", Query: "first"}, datasession.Response{Help: "first help"})
	a.addSciencePlots(p, []string{"first.png"})
	a.setScienceWidget(p, "first.html")
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park a busy console")
	}
	if len(s.plotPaths) != 0 || s.widgetPreview != nil || s.tables.recent != nil || s.panels.docs.scienceHelpPage != nil ||
		s.jobs.current != nil || s.jobs.script.Text() != "" || len(s.panels.objects.builtins) != 0 ||
		len(s.panels.objects.environments) != 0 || s.panels.tablesOnly {
		t.Fatal("new console inherited artifacts, job, package data or help")
	}
	a.addSciencePlots(p, []string{"other.png"})
	a.setScienceWidget(p, "other.html")
	a.deliverScienceResult(p, client, datasession.Request{Op: "execute", Code: "broken()"}, datasession.Response{
		Error: "failure", Plots: []string{"result.png"}, Widget: "result.html",
		VectorPlots:  map[string][]string{"result.png": {"svg"}},
		Environments: []string{"package:tools"}, BuiltinObjects: []datasession.Object{{Name: "latest"}}, Objects: []datasession.Object{},
	}, nil, nil)
	if len(s.plotPaths) != 1 || s.plotPaths[0] != "other.png" || s.widgetPreview.path != "other.html" || s.panels.console.failure != nil {
		t.Fatal("parked results reached the wrong console")
	}
	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not restore parked console")
	}
	if !slices.Equal(s.plotPaths, []string{"first.png", "result.png"}) || s.plotIndex != 1 ||
		!slices.Equal(s.vectorPlots["result.png"], []string{"svg"}) ||
		!slices.Equal(s.widgetPaths, []string{"first.html", "result.html"}) || s.widgetPreview == nil || s.widgetPreview.path != "result.html" ||
		s.panels.console.failure == nil || s.panels.console.failure.code != "broken()" || s.tables.recent != tab ||
		s.jobs.current == nil || s.jobs.current.ID != 18 || s.jobs.script.Text() != "first.R" ||
		s.panels.docs.scienceHelpPage == nil || s.panels.docs.text != "first help" ||
		!slices.Equal(s.panels.objects.environments, []string{"package:tools"}) || len(s.panels.objects.builtins) != 1 || s.panels.objects.builtins[0].Name != "latest" {
		t.Fatal("original console lost its own state or the results received while hidden")
	}
	if !a.switchScienceRSession(p, 1) || s.widgetPreview.path != "other.html" || s.plotPaths[0] != "other.png" {
		t.Fatal("restoring the original console overwrote the second console")
	}
}

func TestScienceRSessionRestartKeepsOnlyChosenLauncher(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	first := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = first
	s.panels.prompt.SetText("first draft")
	chosen := filepath.Join(t.TempDir(), "selected Rscript")
	if !a.addScienceRSession(p, chosen) {
		t.Fatal("could not create the second console")
	}
	second := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = second
	s.panels.prompt.SetText("second draft")
	s.jobs.current = &datasession.ScienceJob{ID: 1}
	a.addSciencePlots(p, []string{"plot.png"})
	a.settings.Science.Rscript = filepath.Join(t.TempDir(), "unrelated Rscript")
	var restartedWith string
	a.changeScience(p, &integrations.R, func() { restartedWith = a.rSessionLauncher(s) })
	if len(a.prompts.queue) != 1 || !strings.Contains(a.prompts.queue[0].text, chosen) ||
		!strings.Contains(a.prompts.queue[0].text, s.activeRRecord().name) {
		t.Fatal("restart did not identify its target")
	}
	yes := 1
	a.answerPrompt(&yes)
	if restartedWith != chosen || second.ArtifactContext().Err() == nil || first.ArtifactContext().Err() != nil ||
		s.client != nil || s.panels.prompt.Text() != "" || len(s.plotPaths) != 0 || s.jobs.current != nil {
		t.Fatal("restart changed launchers, ended the wrong kernel or retained old process state")
	}
	if !a.switchScienceRSession(p, 0) || s.client != first || s.panels.prompt.Text() != "first draft" {
		t.Fatal("the unaffected console lost its client or draft")
	}
}

func TestScienceRSessionParkedJobReplyAndShutdown(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.busy = client, true
	s.jobs.current = &datasession.ScienceJob{ID: 1, State: "running"}
	req, ok := s.jobStatusRequest()
	if !ok || !a.addScienceRSession(p, "") {
		t.Fatal("could not park a job status request")
	}
	s.jobs.current = &datasession.ScienceJob{ID: 1, State: "running"}
	a.deliverScienceResult(p, client, req, datasession.Response{OK: true,
		Job: &datasession.ScienceJob{ID: 1, State: "finished"}, Objects: []datasession.Object{{Name: "unexpected"}},
	}, nil, nil)
	if s.jobs.current.State != "running" || !a.switchScienceRSession(p, 0) ||
		s.jobs.current.State != "finished" || len(s.objects) != 0 {
		t.Fatal("job status was applied to the wrong console or replaced its objects")
	}
	a.setScienceWidget(p, "first.html")
	site, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	s.widgetBrowsers = map[string]*scienceBrowserSite{"first.html": {url: "test", cancel: cancel}}
	if !a.switchScienceRSession(p, 1) || site.Err() != nil {
		t.Fatal("an active browser was closed by a console switch")
	}
	a.deliverScienceResult(p, client, datasession.Request{Op: "objects"}, datasession.Response{}, errors.New("lost session"), nil)
	if site.Err() == nil || client.ArtifactContext().Err() == nil || s.jobs.current == nil {
		t.Fatal("failed console retained its process or browser or damaged its neighbour")
	}
	if !a.switchScienceRSession(p, 0) || s.jobs.current != nil || s.widgetPreview != nil {
		t.Fatal("a failed console retained process-bound jobs or widgets")
	}
}

func TestScienceRSessionIdleExitClearsOnlyOwner(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	first := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.rStarted = first, true
	s.jobs.current = &datasession.ScienceJob{ID: 1}
	a.watchRSessionExit(p, first)
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the idle console")
	}
	second := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.rStarted = second, true
	s.objects = []datasession.Object{{Name: "second"}}
	a.watchRSessionExit(p, second)
	// An out-of-band exit ends the client lifetime without a pending
	// request. The watch must not publish its diagnostics in the foreground.
	first.Close()
	h.await("parked kernel shutdown", func() bool { return s.rSessions[0].away.client == nil })
	if s.rSessions[0].away.jobs.current != nil || s.rSessions[0].failure == "" ||
		s.client != second || !s.rStarted || s.console != "" || len(s.objects) != 1 {
		t.Fatal("idle exit retained the dead kernel's jobs or cleared the running console")
	}
	second.Close()
	h.await("displayed kernel shutdown", func() bool { return s.client == nil })
	if s.rStarted || len(s.objects) != 0 || s.activeRRecord().failure == "" {
		t.Fatal("the active console retained a dead kernel's state")
	}
}

func TestScienceRSessionHiddenTableBecomesReopenable(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.busy = client, true
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not switch while waiting for View")
	}
	first := &datasession.Table{Name: "data", PreviewID: "preview"}
	second := &datasession.Table{Name: "data"}
	if !a.showScienceTable(p, nil, second, datasession.Request{Op: "table"}) {
		t.Fatal("could not open the second session's grid")
	}
	visible := s.tables.recent
	a.deliverScienceResult(p, client, datasession.Request{Op: "execute", Code: "View(data)"}, datasession.Response{OK: true, Table: first}, nil, nil)
	if s.tables.recent != visible || visible.page != second || len(s.tables.open) != 1 {
		t.Fatal("background View took over an open table")
	}
	// A new package binding must not replace the accepted preview with
	// another package's identically named data set.
	s.rSessions[0].away.busy = true
	a.deliverScienceResult(p, client, datasession.Request{Op: "table", Environment: "package:stats"},
		datasession.Response{OK: true, Environment: "package:tools", Table: second}, nil, nil)
	if !a.switchScienceRSession(p, 0) || s.editorTable(visible.member) != visible {
		t.Fatal("could not return with the other session's grid still open")
	}
	hidden := s.tables.recent
	a.closeScienceTable(p, visible)
	if s.tables.recent != hidden || s.editorTable(visible.member) != nil || s.rSessions[1].away.recent != visible {
		t.Fatal("closing a parked grid affected the shown session")
	}
	if hidden == nil || hidden.page != first || hidden.request.PreviewID != first.PreviewID ||
		hidden.request.Op != "table" || hidden.request.Code != "" || hidden.member == visible.member || len(s.tables.open) != 0 {
		t.Fatal("View was lost or left the wrong reopen target")
	}
	a.openScienceTable(p)
	if len(s.tables.open) != 1 || s.tables.open[hidden.member] != hidden {
		t.Fatal("a background View result could not be reopened")
	}
}

func TestScienceRSessionTableIDsSurviveAnotherKernelExit(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	open := func(name string) *scienceTableTab {
		t.Helper()
		if !a.showScienceTable(p, nil, &datasession.Table{Name: name}, datasession.Request{Op: "table", Name: name}) {
			t.Fatal("could not present", name)
		}
		return s.tables.recent
	}
	first := open("samples")
	a.closeScienceTable(p, first)
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park a recent table")
	}
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client, s.rStarted = client, true
	failed := open("samples")
	a.deliverScienceResult(p, client, datasession.Request{Silent: true}, datasession.Response{}, errScienceRExited, nil)
	if s.client != nil || len(s.tables.open) != 0 || s.tables.recent != nil || !a.switchScienceRSession(p, 0) {
		t.Fatal("a failed kernel left a table or prevented returning to the original console")
	}
	a.openScienceTable(p)
	added := open("second")
	if len(s.tables.open) != 2 || s.tables.open[first.member] != first || s.tables.open[added.member] != added ||
		added.member == failed.member || p.selectedScienceTable(p.docs.group) != added {
		t.Fatal("the next table reused a parked or retired editor identity")
	}
}

func TestScienceRSessionLeavingWithParkedKernelRequiresConfirmation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	client := datasession.New(p.ctx, &integrations.R, p.root)
	s.client = client
	s.panels.prompt.SetText("keep")
	if !a.addScienceRSession(p, "") {
		t.Fatal("could not park the first console")
	}
	if s.unused() {
		t.Fatal("an empty active console permitted a profile change to relabel the parked R kernel")
	}
	a.changeScience(p, &integrations.SAS, func() {})
	if len(a.prompts.queue) != 1 || client.ArtifactContext().Err() != nil {
		t.Fatal("an empty active console let an interpreter switch stop a hidden R kernel without consent")
	}
	cancel := 0
	a.answerPrompt(&cancel)
	if s.active() != &integrations.R || !a.switchScienceRSession(p, 0) || s.client != client || s.panels.prompt.Text() != "keep" {
		t.Fatal("cancelling the switch did not preserve the hidden console")
	}
}
