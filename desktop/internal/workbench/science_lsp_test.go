package workbench

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/caovc/openide/desktop/internal/plugindiag"
	"github.com/caovc/openide/desktop/internal/pluginmanager"
	"github.com/caovc/openide/desktop/internal/pluginpkg"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/desktop/internal/settingswindow"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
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
	s.launcher = rSessionStubLauncher(p, "a")
	s.consoleIndex = integrations.ConsoleIndex{Members: []integrations.ConsoleMember{{Name: "demo"}}}
	if !a.addScienceRSession(p, rSessionStubLauncher(p, "b")) {
		t.Fatal("second session was rejected")
	}
	s.client = clientB
	s.rStarted = true
	s.launcher = rSessionStubLauncher(p, "b")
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
		s.rSessions[1].away.consoleIndex.Members[0].Name != "other" || s.launcher != rSessionStubLauncher(p, "a") {
		t.Fatal("switching attached the editor without keeping the other console index")
	}

	if !a.switchScienceRSession(p, 1) {
		t.Fatal("could not show the second session")
	}
	if got := askedEditorArkDirectory(t, a); got != dirB {
		t.Fatalf("editor attach directory = %q, want %q", got, dirB)
	}
	if s.client != clientB || s.consoleIndex.Members[0].Name != "other" || s.rSessions[0].away == nil ||
		s.rSessions[0].away.consoleIndex.Members[0].Name != "demo" || s.launcher != rSessionStubLauncher(p, "b") {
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

// TestScienceEditorHoverShowsLanguageServiceContents proves a pointer rest on
// an R script asks that document's language service for textDocument/hover and
// shows the normalised contents. The same answer arriving after the pointer
// has left does not open the popup. The service is a stand-in; the host does
// not read a concrete language-server package.
func TestScienceEditorHoverShowsLanguageServiceContents(t *testing.T) {
	const script = "mean(c(1, 2))\n"
	const signature = "mean(x, na.rm = FALSE)"
	kernel := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	f := openSemanticFixtureLanguage(t, newHarness(t, kernel), kernel, script, "r")
	f.server.session.LanguageID = "r"
	if f.d.languageID != "r" || f.d.sync.uri == "" || scienceConsoleArkURI(f.d.sync.uri) {
		t.Fatalf("script language %q uri %q", f.d.languageID, f.d.sync.uri)
	}
	f.h.app.semantics.hoverDelay = -1
	if !f.d.view.GoToNavigation(0, 2, false) {
		t.Fatal("could not place the caret on mean")
	}
	f.h.settle()
	rect, ok := f.d.view.CaretRect()
	if !ok {
		t.Fatal("the view has no caret rect")
	}
	if err := f.h.driver.Move(rect.X+2, rect.Y+2); err != nil {
		t.Fatal(err)
	}
	f.waitForRequests(t, 1)
	req := f.kernel.request(0)
	if req.Operation != string(pluginSemanticHover) || semanticKind(req.Operation).method() != pluginMethodHover {
		t.Fatalf("hover request = %+v", req)
	}
	if req.URI != f.d.sync.uri {
		t.Fatalf("hover URI = %q, script URI = %q", req.URI, f.d.sync.uri)
	}
	if req.Position == nil || req.Position.Line != 0 || req.Position.UTF16Column < 0 || req.Position.UTF16Column > 4 {
		t.Fatalf("hover position = %+v, want a column inside mean", req.Position)
	}
	f.deliver(t, "op-1", pluginMethodHover, hoverResult(t, signature))
	hover := f.h.app.semantics.hover
	if !hover.open || hover.contents != signature || hover.start != 0 || hover.end != 4 {
		t.Fatalf("hover = %+v", hover)
	}
	if !f.h.shows(signature) {
		t.Fatalf("hover contents are not painted: %v", f.h.driver.Snapshot().Labels)
	}

	// Rest on the following argument, then leave before that answer arrives.
	if !f.d.view.GoToNavigation(0, 5, false) {
		t.Fatal("could not place the caret on the argument")
	}
	f.h.settle()
	argument, ok := f.d.view.CaretRect()
	if !ok {
		t.Fatal("the argument has no caret rect")
	}
	if err := f.h.driver.Move(argument.X+2, argument.Y+2); err != nil {
		t.Fatal(err)
	}
	f.waitForRequests(t, 2)
	if got := f.kernel.request(1); got.Operation != string(pluginSemanticHover) || got.Position == nil || got.Position.UTF16Column <= 4 {
		t.Fatalf("second hover = %+v", got)
	}
	if err := f.h.driver.Leave(); err != nil {
		t.Fatal(err)
	}
	f.h.settle()
	f.deliver(t, "op-2", pluginMethodHover, hoverResult(t, "sum(x)"))
	if f.h.app.semantics.hover.open || strings.Contains(f.h.app.semantics.hover.contents, "sum") {
		t.Fatalf("a hover that arrived after the pointer left opened: %+v", f.h.app.semantics.hover)
	}
}

// TestScienceEditorSignatureShowsLanguageServiceUsage proves typing "(" in an
// R script asks that document's language service for textDocument/signatureHelp
// and paints the usage with the active parameter highlighted. Escape drops the
// answer still in flight, so a late sum(x) does not reopen the popup. The
// service is a stand-in; the host does not read a concrete language-server package.
func TestScienceEditorSignatureShowsLanguageServiceUsage(t *testing.T) {
	const script = "mean\n"
	const usage = "mean(x, na.rm = FALSE)"
	const activeParam = "x"
	kernel := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	f := openSemanticFixtureLanguage(t, newHarness(t, kernel), kernel, script, "r")
	f.server.session.LanguageID = "r"
	if f.d.languageID != "r" || f.d.sync.uri == "" || scienceConsoleArkURI(f.d.sync.uri) {
		t.Fatalf("script language %q uri %q", f.d.languageID, f.d.sync.uri)
	}
	f.h.app.applyServerFeatures(f.server, core.BackendEvent{
		Type:         pluginFeaturesChanged,
		Capabilities: []string{featureSignatureHelp},
		SignatureHelpOptions: &core.SignatureHelpOptions{
			TriggerCharacters: []string{"(", ","},
		},
	})
	if !f.server.features[featureSignatureHelp] || len(f.server.signatureHelpTriggers) != 2 {
		t.Fatal("the stand-in did not offer signature help")
	}
	f.h.app.semantics.sigDelay = -1
	if !f.d.view.GoToNavigation(0, 4, false) {
		t.Fatal("could not place the caret after mean")
	}
	f.h.settle()
	if f.kernel.requestCount() != 0 {
		t.Fatal("the function name alone asked the language service")
	}
	if err := f.h.driver.Type("("); err != nil {
		t.Fatal(err)
	}
	if got := f.d.view.TextSnapshot().String(); got != "mean(\n" {
		t.Fatalf("script = %q", got)
	}
	f.waitForRequests(t, 1)
	if f.kernel.requestCount() != 1 {
		t.Fatalf("signature requests = %d", f.kernel.requestCount())
	}
	req := f.kernel.request(0)
	if req.Operation != string(pluginSemanticSignatureHelp) || semanticKind(req.Operation).method() != pluginMethodSignatureHelp {
		t.Fatalf("signature request = %+v", req)
	}
	if req.URI != f.d.sync.uri || scienceConsoleArkURI(req.URI) {
		t.Fatalf("signature URI = %q, script URI = %q", req.URI, f.d.sync.uri)
	}
	if req.Position == nil || req.Position.Line != 0 || req.Position.UTF16Column != 5 {
		t.Fatalf("signature position = %+v, want column 5 after mean(", req.Position)
	}
	sigContext := string(req.SignatureHelpContext)
	if !strings.Contains(sigContext, `"triggerKind":2`) || !strings.Contains(sigContext, `"triggerCharacter":"("`) ||
		!strings.Contains(sigContext, `"isRetrigger":false`) {
		t.Fatalf("signature context = %s", sigContext)
	}
	// "mean(x, na.rm = FALSE)": x occupies UTF-8 bytes 5..6.
	f.deliver(t, "op-1", pluginMethodSignatureHelp, json.RawMessage(
		`{"signatureHelp":{"signatures":[{"label":"mean(x, na.rm = FALSE)","parameters":[{"label":"x","byteStart":5,"byteEnd":6}],"activeParameter":0}],"activeSignature":0,"activeParameter":0}}`))
	help := f.h.app.semantics.signatureHelp
	if !help.open || help.help == nil || len(help.help.Signatures) != 1 || help.help.Signatures[0].Label != usage {
		t.Fatalf("signature = %+v", help)
	}
	prefix, highlighted, suffix := signatureActiveSpan(usage, signatureActiveIndex(help.help, help.help.Signatures[0]), help.help.Signatures[0].Parameters)
	if prefix != "mean(" || highlighted != activeParam || suffix != ", na.rm = FALSE)" {
		t.Fatalf("active parameter span = %q | %q | %q", prefix, highlighted, suffix)
	}
	assertConsoleSignatureHighlight(t, f.h, usage, "mean(", activeParam)

	if err := f.h.driver.Type(","); err != nil {
		t.Fatal(err)
	}
	if got := f.d.view.TextSnapshot().String(); got != "mean(,\n" {
		t.Fatalf("script = %q", got)
	}
	f.waitForRequests(t, 2)
	if f.kernel.requestCount() != 2 {
		t.Fatalf("signature requests = %d", f.kernel.requestCount())
	}
	retrigger := f.kernel.request(1)
	if retrigger.Operation != string(pluginSemanticSignatureHelp) || retrigger.URI != f.d.sync.uri ||
		retrigger.Position == nil || retrigger.Position.Line != 0 || retrigger.Position.UTF16Column != 6 {
		t.Fatalf("retrigger = %+v", retrigger)
	}
	retriggerContext := string(retrigger.SignatureHelpContext)
	if !strings.Contains(retriggerContext, `"triggerKind":2`) || !strings.Contains(retriggerContext, `"triggerCharacter":","`) ||
		!strings.Contains(retriggerContext, `"isRetrigger":true`) {
		t.Fatalf("retrigger context = %s", retriggerContext)
	}
	if !f.h.app.semantics.signatureHelp.open || f.h.app.semantics.signatureHelp.help == nil ||
		f.h.app.semantics.signatureHelp.help.Signatures[0].Label != usage {
		t.Fatalf("comma replaced the open signature before its answer: %+v", f.h.app.semantics.signatureHelp)
	}
	if err := f.h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if f.h.app.semantics.signatureHelp.open {
		t.Fatal("Escape left the script signature open")
	}
	f.deliver(t, "op-2", pluginMethodSignatureHelp, json.RawMessage(`{"signatureHelp":{"signatures":[{"label":"sum(x)"}],"activeSignature":0}}`))
	if f.h.app.semantics.signatureHelp.open {
		t.Fatalf("a signature that arrived after Escape reopened: %+v", f.h.app.semantics.signatureHelp)
	}
	for _, label := range f.h.driver.Snapshot().Labels {
		if strings.Contains(label.Value, "sum") {
			t.Fatalf("a late sum(x) was painted: %q", label.Value)
		}
	}
}

// TestScienceEditorDefinitionOpensLanguageServiceLocation proves F12 on the
// call mean(c(1, 2)) in an R script asks that document's language service for
// textDocument/definition and moves the caret to the returned place. The same
// answer arriving after the caret has moved does not jump. The service is a
// stand-in; the host does not read a concrete language-server package.
func TestScienceEditorDefinitionOpensLanguageServiceLocation(t *testing.T) {
	const script = "mean <- function(x, na.rm = FALSE) x\nsum <- function(x) x\nmean(c(1, 2))\n"
	kernel := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	f := openSemanticFixtureLanguage(t, newHarness(t, kernel), kernel, script, "r")
	f.server.session.LanguageID = "r"
	if f.d.languageID != "r" || f.d.sync.uri == "" || scienceConsoleArkURI(f.d.sync.uri) {
		t.Fatalf("script language %q uri %q", f.d.languageID, f.d.sync.uri)
	}
	if !f.d.view.GoToNavigation(2, 2, false) {
		t.Fatal("could not place the caret on mean")
	}
	f.h.settle()
	if f.kernel.requestCount() != 0 {
		t.Fatal("placing the caret asked the language service")
	}
	if err := f.h.driver.Key(gfx.KeyF12, 0); err != nil {
		t.Fatal(err)
	}
	f.waitForRequests(t, 1)
	req := f.kernel.request(0)
	if req.Operation != string(pluginSemanticDefinition) || semanticKind(req.Operation).method() != pluginMethodDefinition {
		t.Fatalf("definition request = %+v", req)
	}
	if req.URI != f.d.sync.uri || scienceConsoleArkURI(req.URI) {
		t.Fatalf("definition URI = %q, script URI = %q", req.URI, f.d.sync.uri)
	}
	if req.Position == nil || req.Position.Line != 2 || req.Position.UTF16Column != 2 {
		t.Fatalf("definition position = %+v, want line 2 column 2 inside mean", req.Position)
	}
	f.deliver(t, "op-1", pluginMethodDefinition, locationsResult(t, locationAt(f.d.path, 0, 0)))
	if f.kernel.requestCount() != 1 {
		t.Fatalf("the call's definition asked for something else: %+v", f.kernel.request(1))
	}
	if line, column := f.d.view.CaretUTF16(); line != 0 || column != 0 {
		t.Fatalf("caret = %d:%d, want 0:0 on mean <- function", line, column)
	}
	if f.h.app.semantics.definition.open {
		t.Fatal("a single definition opened a list")
	}
	if got := f.d.view.TextSnapshot().String(); got != script {
		t.Fatalf("script = %q", got)
	}

	// Ask again from the call, then move off that column before sum arrives.
	if !f.d.view.GoToNavigation(2, 2, false) {
		t.Fatal("could not return the caret to the call")
	}
	f.h.settle()
	if err := f.h.driver.Key(gfx.KeyF12, 0); err != nil {
		t.Fatal(err)
	}
	f.waitForRequests(t, 2)
	again := f.kernel.request(1)
	if again.Operation != string(pluginSemanticDefinition) || again.URI != f.d.sync.uri ||
		again.Position == nil || again.Position.Line != 2 || again.Position.UTF16Column != 2 {
		t.Fatalf("second definition = %+v", again)
	}
	if err := f.h.driver.Key(gfx.KeyRight, 0); err != nil {
		t.Fatal(err)
	}
	if len(f.h.app.semantics.pending) != 0 {
		t.Fatalf("stale definition stayed pending: %+v", f.h.app.semantics.pending)
	}
	if line, column := f.d.view.CaretUTF16(); line != 2 || column != 3 {
		t.Fatalf("caret after moving = %d:%d, want 2:3", line, column)
	}
	f.deliver(t, "op-2", pluginMethodDefinition, locationsResult(t, locationAt(f.d.path, 1, 0)))
	if line, column := f.d.view.CaretUTF16(); line != 2 || column != 3 {
		t.Fatalf("a definition that arrived after the caret moved jumped to %d:%d", line, column)
	}
	if f.h.app.semantics.definition.open {
		t.Fatal("a late definition opened a list")
	}
}

// TestScienceEditorSyntaxErrorRecovers proves an R script shows a syntax error
// the language service publishes for `x <- )`, then drops that error when a
// newer version publishes none. The same error arriving for the older version
// does not return after `)` has been replaced by `1`. The service is a
// stand-in; the host does not read a concrete language-server package.
func TestScienceEditorSyntaxErrorRecovers(t *testing.T) {
	const broken = "x <- )\n"
	const recovered = "x <- 1\n"
	const syntaxError = "unexpected ')'"
	kernel := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	f := openSemanticFixtureLanguage(t, newHarness(t, kernel), kernel, broken, "r")
	f.server.session.LanguageID = "r"
	if f.d.languageID != "r" || f.d.sync.uri == "" || scienceConsoleArkURI(f.d.sync.uri) {
		t.Fatalf("script language %q uri %q", f.d.languageID, f.d.sync.uri)
	}
	if got := f.d.view.TextSnapshot().String(); got != broken {
		t.Fatalf("script = %q", got)
	}

	f.publishScriptDiagnostics(t, 1, syntaxDiagnostic(syntaxError))
	assertScriptSyntaxError(t, f, syntaxError)

	if !f.d.view.SetSelection(5, 6) {
		t.Fatal("could not select )")
	}
	if err := f.h.driver.Type("1"); err != nil {
		t.Fatal(err)
	}
	if got := f.d.view.TextSnapshot().String(); got != recovered {
		t.Fatalf("script = %q", got)
	}
	f.h.settle()

	f.publishScriptDiagnostics(t, 2, nil)
	if markers := f.h.app.documentMarkers(f.d.path); len(markers) != 0 {
		t.Fatalf("recovered script kept markers: %+v", markers)
	}
	if records := scriptDiagnostics(f); len(records) != 0 {
		t.Fatalf("recovered script kept diagnostics: %+v", records)
	}

	f.publishScriptDiagnostics(t, 1, syntaxDiagnostic(syntaxError))
	if markers := f.h.app.documentMarkers(f.d.path); len(markers) != 0 {
		t.Fatalf("a syntax error from the older version returned: %+v", markers)
	}
	for _, record := range scriptDiagnostics(f) {
		if strings.Contains(record.Message, syntaxError) || strings.Contains(record.Message, ")") {
			t.Fatalf("a late syntax error was stored: %+v", record)
		}
	}
	if got := f.d.view.TextSnapshot().String(); got != recovered {
		t.Fatalf("script = %q", got)
	}
}

// TestScienceClosingProjectDiagnosticsLeavesTheOther proves closing the current
// project's diagnostics does not clear or replace another project's diagnostics.
// alpha and beta are open together. Each analysis.R is served by a language-service
// stand-in; the host does not start a real language server.
func TestScienceClosingProjectDiagnosticsLeavesTheOther(t *testing.T) {
	const (
		pluginID = "dev.lithe.test.r-diagnostics"
		script   = "analysis.R"
		alphaErr = "unexpected ')'"
		betaErr  = "object 'y' not found"
	)
	kernel := &semanticTestKernel{testKernel: &testKernel{Client: core.NewClient()}}
	h := newHarness(t, kernel)
	t.Cleanup(func() { h.disposeTabs() })
	// The stand-in publishes diagnostics itself. Neither project may launch an interpreter.
	h.app.settings.Science.DisableRAutoStart = true
	h.app.settings.ProjectOpenDestination = settingswindow.ProjectOpenThisWindow
	h.app.arkAdapter = nil
	root := t.TempDir()
	alphaRoot := filepath.Join(root, "alpha")
	betaRoot := filepath.Join(root, "beta")
	for _, dir := range []string{alphaRoot, betaRoot} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	h.open(alphaRoot)
	alpha := h.app
	alphaDoc, alphaServer := openProjectLanguageScript(t, h, kernel, alpha, script, "x <- )\n", pluginID)
	publishProjectDiagnostics(t, alpha, alphaServer, alphaDoc, 1, syntaxDiagnostic(alphaErr))
	assertProjectDiagnostic(t, alpha, pluginID, alphaDoc, alphaErr, 5, 6)

	alpha.openProject(betaRoot)
	beta := alpha.sessions.active
	if beta == nil || beta == alpha {
		t.Fatalf("shown project = %q, want beta", h.shownRoot())
	}
	beta.settings.Science.DisableRAutoStart = true
	beta.arkAdapter = nil
	h.settleTabs()
	if beta.project == nil || !sameProjectRoot(betaRoot, beta.project.root) {
		t.Fatalf("shown project = %q, want beta", h.shownRoot())
	}
	betaDoc, betaServer := openProjectLanguageScript(t, h, kernel, beta, script, "y\n", pluginID)
	if alphaDoc.path == betaDoc.path {
		t.Fatalf("both projects opened %s", alphaDoc.path)
	}
	publishProjectDiagnostics(t, beta, betaServer, betaDoc, 1, syntaxDiagnosticAt(betaErr, 0, 1))
	assertProjectDiagnostic(t, beta, pluginID, betaDoc, betaErr, 0, 1)
	if alpha.pluginDiagnostics[pluginID] == beta.pluginDiagnostics[pluginID] {
		t.Fatal("alpha and beta share one diagnostic set")
	}
	// Publishing beta's diagnostic must not replace alpha's, even though both
	// scripts are named analysis.R and both servers use the same plugin ID.
	assertProjectDiagnostic(t, alpha, pluginID, alphaDoc, alphaErr, 5, 6)

	// The current project is beta. An empty publish closes its diagnostics.
	publishProjectDiagnostics(t, beta, betaServer, betaDoc, 2, nil)
	if markers := beta.documentMarkers(betaDoc.path); len(markers) != 0 {
		t.Fatalf("beta kept markers after its diagnostics closed: %+v", markers)
	}
	if records := projectFileDiagnostics(beta, pluginID, betaDoc.path); len(records) != 0 {
		t.Fatalf("beta kept diagnostics after they closed: %+v", records)
	}
	assertProjectDiagnostic(t, alpha, pluginID, alphaDoc, alphaErr, 5, 6)

	// A late publish from beta's language service, including one that names
	// alpha's script, must not clear or replace alpha.
	publishProjectDiagnostics(t, alpha, betaServer, alphaDoc, 3, nil)
	publishProjectDiagnostics(t, alpha, betaServer, alphaDoc, 4, syntaxDiagnosticAt(betaErr, 0, 1))
	assertProjectDiagnostic(t, alpha, pluginID, alphaDoc, alphaErr, 5, 6)

	beta.closeProject()
	h.await("beta to close", func() bool {
		return beta.project == nil && len(alpha.sessions.list) == 1 && alpha.sessions.active == alpha
	})
	if beta.pluginDiagnostics != nil {
		t.Fatalf("closed project kept diagnostics: %v", beta.pluginDiagnostics)
	}
	assertProjectDiagnostic(t, alpha, pluginID, alphaDoc, alphaErr, 5, 6)
	if got := alphaDoc.view.TextSnapshot().String(); got != "x <- )\n" {
		t.Fatalf("alpha script = %q", got)
	}
}

func openProjectLanguageScript(t *testing.T, h *harness, kernel pluginservice.Kernel, a *App, name, text, pluginID string) (*document, *pluginServer) {
	t.Helper()
	if a.project == nil {
		t.Fatal("no project")
	}
	path := filepath.Join(a.project.root, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	a.openFileAt(a.project, path, 1)
	h.await(name+" in "+filepath.Base(a.project.root), func() bool {
		return a.project != nil && a.project.docs.byPath(path) != nil
	})
	d := a.project.docs.byPath(path)
	d.languageID = "r"
	if a.plugins == nil {
		service, err := pluginservice.Open(kernel, h.store, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		a.plugins = service
	}
	uri := "file://" + filepath.ToSlash(d.path)
	server := &pluginServer{
		session: &pluginservice.LanguageSession{PluginID: pluginID, LanguageID: "r"},
		project: a.project,
		cancel:  func() {},
		done:    make(chan struct{}),
	}
	a.pluginServerMu.Lock()
	a.pluginServers = map[string]*pluginServer{pluginID: server}
	a.pluginServerLanguages = map[string]string{"r": pluginID}
	a.pluginServerMu.Unlock()
	d.sync.opened, d.sync.pluginID, d.sync.uri = true, pluginID, uri
	d.sync.running, d.sync.full, d.sync.pending = false, false, nil
	return d, server
}

func publishProjectDiagnostics(t *testing.T, a *App, server *pluginServer, d *document, version int64, diagnostics []core.PluginDiagnostic) {
	t.Helper()
	a.applyServerDiagnostics(server, core.PluginDiagnosticsEvent{
		URI:         d.sync.uri,
		Version:     &version,
		Diagnostics: diagnostics,
	})
}

func syntaxDiagnosticAt(message string, start, end int) []core.PluginDiagnostic {
	severity := 1
	return []core.PluginDiagnostic{{
		Range: core.PluginDiagnosticRange{
			Start: core.PluginDiagnosticPosition{Line: 0, UTF16Column: start},
			End:   core.PluginDiagnosticPosition{Line: 0, UTF16Column: end},
		},
		Severity: &severity,
		Message:  message,
	}}
}

func assertProjectDiagnostic(t *testing.T, a *App, pluginID string, d *document, message string, start, end int) {
	t.Helper()
	markers := a.documentMarkers(d.path)
	if len(markers) != 1 || markers[0].Line != 0 || markers[0].Start != start || markers[0].End != end || markers[0].Severity != editorview.MarkerError {
		t.Fatalf("%s marker = %+v, want %q at 0:%d..%d", filepath.Base(a.project.root), markers, message, start, end)
	}
	records := projectFileDiagnostics(a, pluginID, d.path)
	if len(records) != 1 || records[0].Line != 0 || records[0].Column != start || records[0].EndColumn != end ||
		records[0].Severity != plugindiag.SeverityError || records[0].Message != message {
		t.Fatalf("%s diagnostic = %+v, want %q at 0:%d..%d", filepath.Base(a.project.root), records, message, start, end)
	}
}

func projectFileDiagnostics(a *App, pluginID, path string) []plugindiag.Diagnostic {
	set := a.pluginDiagnostics[pluginID]
	if set == nil {
		return nil
	}
	var got []plugindiag.Diagnostic
	for _, record := range set.All() {
		if record.FileKey == path {
			got = append(got, record)
		}
	}
	return got
}

func (f *semanticFixture) publishScriptDiagnostics(t *testing.T, version int64, diagnostics []core.PluginDiagnostic) {
	t.Helper()
	f.h.app.applyServerDiagnostics(f.server, core.PluginDiagnosticsEvent{
		URI:         f.d.sync.uri,
		Version:     &version,
		Diagnostics: diagnostics,
	})
}

func syntaxDiagnostic(message string) []core.PluginDiagnostic {
	severity := 1
	return []core.PluginDiagnostic{{
		Range: core.PluginDiagnosticRange{
			Start: core.PluginDiagnosticPosition{Line: 0, UTF16Column: 5},
			End:   core.PluginDiagnosticPosition{Line: 0, UTF16Column: 6},
		},
		Severity: &severity,
		Message:  message,
	}}
}

func assertScriptSyntaxError(t *testing.T, f *semanticFixture, message string) {
	t.Helper()
	markers := f.h.app.documentMarkers(f.d.path)
	if len(markers) != 1 || markers[0].Line != 0 || markers[0].Start != 5 || markers[0].End != 6 || markers[0].Severity != editorview.MarkerError {
		t.Fatalf("syntax marker = %+v", markers)
	}
	records := scriptDiagnostics(f)
	if len(records) != 1 || records[0].Line != 0 || records[0].Column != 5 || records[0].EndColumn != 6 ||
		records[0].Severity != plugindiag.SeverityError || records[0].Message != message {
		t.Fatalf("syntax diagnostic = %+v", records)
	}
}

func scriptDiagnostics(f *semanticFixture) []plugindiag.Diagnostic {
	set := f.h.app.pluginDiagnostics[f.server.session.PluginID]
	if set == nil {
		return nil
	}
	var got []plugindiag.Diagnostic
	for _, record := range set.All() {
		if record.FileKey == f.d.path {
			got = append(got, record)
		}
	}
	return got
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
