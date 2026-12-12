package workbench

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/pluginbackend"
	"github.com/caovc/openide/desktop/internal/pluginlsp"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The function comes only from the unsent draft. A local or indexed
// completion cannot make the real Ark smoke test pass.
func assertScienceConsoleArk(t *testing.T, h *harness) {
	t.Helper()
	assertScienceArkAnswer(t, h, "estimate_rate <- function(x) mean(x)\nestimate_ra", "estimate_rate()")
}

func assertScienceArkAnswer(t *testing.T, h *harness, draft, want string) {
	t.Helper()
	pt := center(h.pageHit(h.shared("desktop.science.panels.input")).Bounds)
	if err := h.driver.Click(pt.X, pt.Y); err != nil {
		t.Fatal(err)
	}
	h.app.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	s := &h.app.project.science
	v := &s.panels
	client, history := s.client, len(v.history)
	v.prompt.SetText(draft)
	v.editor.MoveTo(utf8.RuneCountInString(draft), false)
	h.app.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	m := &v.suggestions
	awaitStateWithin(t, h, 12*time.Second, "Ark console completion", func() bool { return m.ark == nil })
	if !m.current(v.editor) || !slices.ContainsFunc(m.edits.Items, func(item integrations.ConsoleSuggestion) bool {
		return item.Source == "Ark" && item.Insert == want && item.InsideCall == strings.HasSuffix(want, "()")
	}) || v.prompt.Text() != draft || s.client != client || len(v.history) != history {
		t.Fatalf("missing Ark-only answer or submitted draft: ready=%v open=%v completions=%d", h.app.scienceConsoleArkServer(h.app.project) != nil, m.open, len(m.edits.Items))
	}
	h.popupHit(want)
}

type consoleArkKernel struct {
	*testKernel
	requests  chan core.PluginSemanticRequest
	cancelled chan string
}

func (k *consoleArkKernel) RequestPluginSemantics(ctx context.Context, req core.PluginSemanticRequest) (string, error) {
	select {
	case k.requests <- req:
		return req.OperationID, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (k *consoleArkKernel) CancelPluginOperation(ctx context.Context, session, operation string) error {
	select {
	case k.cancelled <- operation:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func fakeConsoleArk(t *testing.T) (*harness, *consoleArkKernel, *pluginServer) {
	t.Helper()
	h, s := scienceConsoleHarness(t)
	a, p, v := h.app, h.app.project, &s.panels
	k := &consoleArkKernel{testKernel: &testKernel{Client: core.NewClient()}, requests: make(chan core.PluginSemanticRequest, 2), cancelled: make(chan string, 2)}
	service, err := pluginservice.Open(k, h.store, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := a.plugins
	a.plugins = service
	docs := pluginlsp.New(&closeRecordKernel{}, "console-test")
	server := &pluginServer{project: p, buildReady: true, session: &pluginservice.LanguageSession{
		PluginID: scienceArkID, LanguageID: "r", Documents: docs, Session: pluginbackend.Session{ID: "console-test"},
	}}
	a.pluginServerMu.Lock()
	servers, languages := a.pluginServers, a.pluginServerLanguages
	a.pluginServers = map[string]*pluginServer{scienceArkID: server}
	a.pluginServerLanguages = map[string]string{"r": scienceArkID}
	a.pluginServerMu.Unlock()
	t.Cleanup(func() {
		v.suggestions.close()
		a.pluginServerMu.Lock()
		a.pluginServers, a.pluginServerLanguages = servers, languages
		a.pluginServerMu.Unlock()
		a.plugins = old
	})
	return h, k, server
}

func TestScienceConsoleArkRequest(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s, docs := h.app, &h.app.project.science, server.session.Documents
	v := &s.panels
	const draft = "value <- 1\n'📊'; mea"
	v.prompt.SetText(draft)
	v.editor.MoveTo(utf8.RuneCountInString(draft), false)
	h.redraw()
	trigger := func() core.PluginSemanticRequest {
		t.Helper()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		if !v.suggestions.open || v.suggestions.ark == nil || v.suggestions.edits.Items[0].Insert != "mean()" {
			t.Fatal("Ark must not delay the local list")
		}
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("no Ark request")
			return core.PluginSemanticRequest{}
		}
	}
	r := trigger()
	if !scienceConsoleArkURI(r.URI) || r.Position == nil || r.Position.Line != 1 || r.Position.UTF16Column != 9 || r.Operation != pluginSemanticCompletion || !docs.IsOpen(r.URI) {
		t.Fatalf("wrong virtual completion request: %+v", r)
	}
	event := core.BackendEvent{URI: r.URI, Method: pluginMethodCompletion, OperationID: r.OperationID, Result: completionResult(t,
		core.PluginSemanticCompletionItem{Label: "mean", InsertText: "mean($0)"},
		core.PluginSemanticCompletionItem{Label: "mean.custom", InsertText: "mean.custom($0)"},
		core.PluginSemanticCompletionItem{Label: "mean.unsafe", InsertText: "mean.unsafe; quit()"},
		core.PluginSemanticCompletionItem{Label: "mean.foreign", AdditionalTextEdits: []core.PluginTextEdit{{NewText: "quit()"}}},
	)}
	a.applyPluginSemanticEvent(server, event)
	h.await("Ark merge", func() bool { return v.suggestions.ark == nil })
	items := v.suggestions.edits.Items
	if len(items) != 2 || items[1].Insert != "mean.custom()" || items[1].Source != "Ark" || docs.IsOpen(r.URI) {
		t.Fatalf("unexpected list or leaked document: %+v", items)
	}
	h.key(gfx.KeyEscape)
	next := trigger()
	a.applyPluginSemanticEvent(server, event)
	if err := h.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if next.URI == r.URI || docs.IsOpen(next.URI) || v.suggestions.open || len(k.cancelled) != 1 || v.prompt.Text() != draft {
		t.Fatal("dismissed request leaked a document or accepted late results")
	}
	server.session.PluginID = "unrelated"
	a.manualScienceSuggestions(s)
	if v.suggestions.ark != nil || !v.suggestions.open {
		t.Fatal("shared console text with a non-Ark server or lost local completions")
	}
}

func TestScienceConsoleArkPendingEnter(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	s := &h.app.project.science
	v := &s.panels
	// An incomplete expression would receive a continuation if Return
	// leaked into submission. No real interpreter is required even on failure.
	const draft = "list(unknown_ark"
	trigger := func(code string) core.PluginSemanticRequest {
		t.Helper()
		v.prompt.SetText(code)
		v.editor.MoveTo(utf8.RuneCountInString(code), false)
		h.redraw()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("Ark request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	req := trigger(draft)
	if v.suggestions.open || v.suggestions.ark == nil {
		t.Fatal("expected pending manual completion without a local item")
	}
	h.key(gfx.KeyEnter)
	input := h.app.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
	if input.OnEvent == nil {
		t.Fatal("no native input handler")
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextCommandEvent, Command: app.TextInsertNewline}); err != nil {
		t.Fatal(err)
	}
	if v.prompt.Text() != draft || v.suggestions.ark == nil || len(v.history) != 0 || s.client != nil {
		t.Fatal("ordinary Return submitted a draft while waiting for Ark")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.suggestions.ark != nil || server.session.Documents.IsOpen(req.URI) || len(k.cancelled) != 1 || <-k.cancelled != req.OperationID {
		t.Fatal("Escape did not cancel the pending request")
	}
	trigger(draft)
	result := h.app.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Key: gfx.KeyEnter, Modifiers: ui.Primary})
	h.settleChain()
	if !result.Handled || !strings.HasPrefix(v.prompt.Text(), draft+"\n") || v.suggestions.ark != nil {
		t.Fatal("explicit submission must still continue an incomplete draft")
	}
	trigger("list(mea")
	h.key(gfx.KeyEnter)
	h.settleChain()
	if v.prompt.Text() != "list(mean()" || v.suggestions.ark != nil || s.client != nil {
		t.Fatal("a local suggestion must be accepted immediately")
	}
}
