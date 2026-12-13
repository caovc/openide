package workbench

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/pluginmanager"
	"github.com/caovc/openide/desktop/internal/pluginpkg"
	"github.com/caovc/openide/desktop/internal/settingswindow"
	"github.com/caovc/openide/integrations"
)

func TestScienceArkConsoleLifecycle(t *testing.T) {
	h := sciencePluginHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	a.scienceRStarted(p)
	s.client = datasession.New(p.ctx, &integrations.R, p.root)
	s.provider = &integrations.SAS
	a.scienceRStarted(p)
	s.provider = &integrations.R
	p.trust.codeAllowed.Store(false)
	a.scienceRStarted(p)
	if s.rStarted || a.languageServerStarting("r") || p.lspStatusLanguage() != "" {
		t.Fatal("a missing, untrusted or SAS client requested an R language server")
	}
	p.trust.codeAllowed.Store(true)
	a.scienceRStarted(p)
	if !a.languageServerStarting("r") || a.lspStatusPreparation() == nil || a.lspStatusText() != h.shared("desktop.status.lspStarting") {
		t.Fatal("the console did not own the pending language service")
	}
	h.settleChain()
	if a.scienceArkStatus() != arkMissing {
		t.Fatalf("missing provider in a console-only project: %s", a.lspStatusText())
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true}})
	if a.scienceArkStatus() != arkDisabled {
		t.Fatal("a disabled plugin must remain disabled")
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true, Enabled: true}})
	a.stopPluginServer(scienceArkID)
	a.scienceRStarted(p)
	if a.languageServerStarting("r") || a.scienceArkStatus() != arkStopped {
		t.Fatal("a subsequent command restarted the stopped server")
	}
	p.scienceLayout.profile = &integrations.SAS
	if p.lspStatusLanguage() != "" {
		t.Fatal("an inactive R console took over the SAS layout")
	}
	p.scienceLayout.profile = &integrations.R
	a.closeScience(p)
	if p.lspStatusLanguage() != "" || a.scienceArkStatus() != arkUnknown {
		t.Fatal("a stopped console retained its language status")
	}
}

func TestScienceArkStopDuringHandshake(t *testing.T) {
	h, calls := scienceAutoStartHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	p.scienceLayout.rStartAttempted = true
	p.science.provider = &integrations.R
	p.science.client = datasession.New(p.ctx, &integrations.R, p.root)
	p.science.busy = true
	openAgentContextFile(t, h, "analysis.R", "mean(iris$Sepal.Length)\n")
	if !p.scienceLayout.rLanguageWaiting || a.languageServerStarting("r") {
		t.Fatal("the editor did not defer its request until the initial handshake")
	}
	a.changeScience(p, &integrations.R, nil)
	yes := 1
	a.answerPrompt(&yes)
	if p.science.client != nil || p.scienceLayout.rLanguageWaiting || !a.languageServerStarting("r") {
		t.Fatal("stopping the pending console did not release the editor request")
	}
	h.settleChain()
	if calls.Load() != 0 || p.science.client != nil {
		t.Fatal("an editor request restarted the stopped console")
	}
}

func TestScienceArkStatus(t *testing.T) {
	h := sciencePluginHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.settings.Science.DisableRAutoStart = true
	d := openAgentContextFile(t, h, "analysis.R", "mea\n")
	h.settleChain()
	if d.languageID != "r" || a.editor.lsp.ark != arkMissing || a.lspStatusText() != h.shared("desktop.science.lsp.missing") {
		t.Fatalf("missing plugin not diagnosed: language %q, state %d, status %q", d.languageID, a.editor.lsp.ark, a.lspStatusText())
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true}})
	if a.lspStatusText() != h.shared("desktop.science.lsp.disabled") {
		t.Fatal("disabled plugin was mistaken for a missing server")
	}
	a.pluginState.Store(&map[string]settingswindow.PluginState{scienceArkID: {Installed: true, Enabled: true}})
	if a.lspStatusText() != h.shared("desktop.science.lsp.stopped") {
		t.Fatal("enabled but stopped server was not identified")
	}
	p.trust.codeAllowed.Store(false)
	if a.lspStatusText() != h.shared("desktop.status.lspSafeMode") {
		t.Fatal("stopped state masked project trust")
	}
	h.redraw()
	h.click(center(h.button(itemLSP)))
	h.settle()
	h.clickShared("desktop.science.lsp.start")
	h.settle()
	if !p.trust.asking || a.languageServerStarting("r") {
		t.Fatal("an explicit start must wait for project trust")
	}
	h.clickShared("desktop.trust.stayInSafeMode")
	h.settle()
	openAgentContextFile(t, h, "notes.txt", "other text")
	h.settleChain()
	if a.scienceArkStatus() != arkUnknown {
		t.Fatal("unrelated file reported an R plugin status")
	}
}

func TestScienceArkRevokeDuringPreparation(t *testing.T) {
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	ctx, cancel := context.WithCancel(p.ctx)
	t.Cleanup(cancel)
	pending := &pluginServerPreparation{project: p, cancel: cancel, pluginID: scienceArkID}
	a.pluginServerPreparations = map[string]*pluginServerPreparation{"r": pending}
	a.pluginServerStarting = map[string]bool{"r": true}
	a.applyProjectTrust(p, false)
	if ctx.Err() != context.Canceled || a.languageServerStarting("r") || a.pluginServerPreparations["r"] != nil {
		t.Fatal("a trusted start survived revocation")
	}
	a.finishPluginServerPreparation(pending, "r", scienceArkID, "", nil, context.Canceled)
	if a.pluginServerFailed["r"] != nil || a.languageServerStarting("r") {
		t.Fatal("late startup affected the untrusted workspace")
	}
}

func TestScienceArkNoFallback(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.arkAdapter = func(context.Context) (string, error) { return "", nil }
	a.sendScience(p, datasession.Request{Op: "execute", Code: "stop('no approved console')"})
	h.settleChain()
	if s.client != nil || s.rStarted || !strings.Contains(s.console, h.shared("desktop.science.arkSessionUnavailable")) {
		t.Fatalf("missing Ark must report the plugin requirement without running Rscript: %q", s.console)
	}
}

func TestScienceEditorArkFollowsActiveSession(t *testing.T) {
	h := sciencePluginHarness(t)
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	s := &p.science
	s.provider = &integrations.R
	clientA := datasession.New(p.ctx, &integrations.R, p.root)
	clientB := datasession.New(p.ctx, &integrations.R, p.root)
	t.Cleanup(clientA.Close)
	t.Cleanup(clientB.Close)
	dirA := filepath.Join(t.TempDir(), "ark-a")
	dirB := filepath.Join(t.TempDir(), "ark-b")
	s.client = clientA
	s.rStarted = true
	s.launcher = "/opt/a/Rscript"
	s.consoleIndex = integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "demo"}}}
	if !a.addScienceRSession(p, "/opt/b/Rscript") {
		t.Fatal("second session was rejected")
	}
	s.client = clientB
	s.rStarted = true
	s.launcher = "/opt/b/Rscript"
	s.consoleIndex = integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "other"}}}
	s.rSessions[0].arkDirectory = dirA
	s.rSessions[1].arkDirectory = dirB

	if !a.switchScienceRSession(p, 0) {
		t.Fatal("could not show the first session")
	}
	if got := askedEditorArkDirectory(t, a); got != dirA {
		t.Fatalf("editor attach directory = %q, want %q", got, dirA)
	}
	if s.client != clientA || s.consoleIndex.Members[0].Name != "demo" || s.rSessions[1].away == nil ||
		s.rSessions[1].away.consoleIndex.Members[0].Name != "other" || s.launcher != "/opt/a/Rscript" {
		t.Fatal("switching attached the editor without keeping the other console index")
	}

	if !a.switchScienceRSession(p, 1) {
		t.Fatal("could not show the second session")
	}
	if got := askedEditorArkDirectory(t, a); got != dirB {
		t.Fatalf("editor attach directory = %q, want %q", got, dirB)
	}
	if s.client != clientB || s.consoleIndex.Members[0].Name != "other" || s.rSessions[0].away == nil ||
		s.rSessions[0].away.consoleIndex.Members[0].Name != "demo" || s.launcher != "/opt/b/Rscript" {
		t.Fatal("the second switch reused the first console index or launcher")
	}
	if clientA.ArtifactContext().Err() != nil || clientB.ArtifactContext().Err() != nil || len(s.rSessions) != 2 {
		t.Fatal("switching restarted an R session")
	}
}

func askedEditorArkDirectory(t *testing.T, a *App) string {
	t.Helper()
	a.pluginServerMu.Lock()
	defer a.pluginServerMu.Unlock()
	pending := a.pluginServerPreparations["r"]
	if pending == nil {
		t.Fatal("the editor language service was not asked to attach")
	}
	return pending.arkDirectory
}

func TestScienceArkInstallation(t *testing.T) {
	entries := []pluginmanager.Entry{{Installed: pluginpkg.Installed{ID: "another.plugin"}, Enabled: true}}
	if scienceArkInstallation(entries) != arkMissing {
		t.Fatal("an unrelated server was mistaken for Ark")
	}
	entries = append(entries, pluginmanager.Entry{Installed: pluginpkg.Installed{ID: scienceArkID}})
	if scienceArkInstallation(entries) != arkDisabled {
		t.Fatal("disabled installation was treated as available")
	}
	entries[1].Enabled = true
	if scienceArkInstallation(entries) != arkStopped {
		t.Fatal("an installed, enabled plugin can be started")
	}
}
