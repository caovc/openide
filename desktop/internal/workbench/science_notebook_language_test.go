package workbench

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func openNotebookForCompletion(t *testing.T, h *harness) (*document, *scienceNotebook) {
	t.Helper()
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	d := openAgentContextFile(t, h, "language.ipynb", notebookExample)
	awaitStateWithin(t, h, 10*time.Second, "selectable notebook", func() bool { return d.rNotebook != nil && d.rNotebook.selected() })
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("notebook did not open")
	}
	a.notebookPick(p, d, v, 1)
	a.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	return d, v
}

func notebookDraft(t *testing.T, h *harness, d *document, text string) {
	t.Helper()
	v := d.rNotebook
	v.editor.SetText(text)
	v.editor.GetEditor().MoveTo(utf8.RuneCountInString(text), false)
	v.focus = true
	h.app.invalidator.Invalidate()
	if err := h.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	awaitStateWithin(t, h, 5*time.Second, "cell draft to reach JSON", func() bool { return v.book.Cells[v.index].Source == text })
}

func TestScienceNotebookLanguageIsolation(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, p := h.app, h.app.project
	s := &p.science
	d, v := openNotebookForCompletion(t, h)
	s.panels.prompt.SetText("unsent <- 2")
	s.objects = []datasession.Object{{Name: "only_in_parent_801", Type: "integer"}}
	ctrlSpace := func() {
		t.Helper()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
	}
	m := &v.language.suggestions
	notebookDraft(t, h, d, "only_in_parent_80")
	ctrlSpace()
	if m.open || m.ark != nil || len(k.requests) != 0 || s.busy {
		t.Fatal("unpaired cell borrowed the parent console")
	}
	d.rSessionMode = rDocumentUseCurrent
	notebookDraft(t, h, d, "mean")
	v.run = &notebookExecution{book: v.book, client: s.client, document: d, all: true}
	h.key(gfx.KeyF1)
	if s.busy || s.panels.topic != "" || v.run == nil {
		t.Fatal("help interrupted Run All between cells")
	}
	v.run = nil
	const draft = "x <- '猫'\n'📊'; mea"
	notebookDraft(t, h, d, draft)
	receive := func() core.PluginSemanticRequest {
		t.Helper()
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("no cell language request")
		}
		return core.PluginSemanticRequest{}
	}
	trigger := func() core.PluginSemanticRequest {
		t.Helper()
		ctrlSpace()
		if m.ark == nil || !m.ark.manual {
			t.Fatal("cell did not ask Ark")
		}
		return receive()
	}
	reply := func(req core.PluginSemanticRequest) {
		a.applyPluginSemanticEvent(server, core.BackendEvent{URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID, Result: completionResult(t,
			core.PluginSemanticCompletionItem{Label: "mean", InsertText: "mean($0)"},
			core.PluginSemanticCompletionItem{Label: "mean.extra", InsertText: "mean.extra($0)"},
			core.PluginSemanticCompletionItem{Label: "mean.invalid", InsertText: "mean.invalid; quit()"},
		)})
	}
	req := trigger()
	if req.Position == nil || req.Position.Line != 1 || req.Position.UTF16Column != 9 || !scienceConsoleArkURI(req.URI) {
		t.Fatalf("wrong position: %+v", req)
	}
	reply(req)
	h.await("cell completion", func() bool { return m.ark == nil })
	if !m.open || len(m.edits.Items) != 2 || s.panels.suggestions.open || server.session.Documents.IsOpen(req.URI) {
		t.Fatalf("unexpected completions: %+v", m.edits)
	}
	h.key(gfx.KeyDown)
	h.key(gfx.KeyTab)
	if !strings.HasSuffix(v.editor.Text(), "mean.extra()") || v.editor.GetEditor().Caret() != utf8.RuneCountInString(v.editor.Text())-1 || v.book.Cells[1].Source != v.editor.Text() || m.open {
		t.Fatalf("cell did not apply second candidate at the caret: %q", v.editor.Text())
	}
	req = receive()
	if req.Position == nil || req.Position.Line != 1 || req.Position.UTF16Column != utf16Length("'📊'; mean.extra(") ||
		req.Operation != string(pluginSemanticSignatureHelp) || !strings.Contains(string(req.SignatureHelpContext), `"triggerCharacter":"("`) {
		t.Fatalf("wrong cell signature request: %+v", req)
	}
	answer := func(req core.PluginSemanticRequest) {
		t.Helper()
		a.applyPluginSemanticEvent(server, core.BackendEvent{URI: req.URI, Method: pluginMethodSignatureHelp, OperationID: req.OperationID,
			Result: json.RawMessage(`{"signatureHelp":{"signatures":[{"label":"mean.extra(x)"}]}}`)})
		h.await("cell signature", func() bool { return m.signature.pending == nil })
	}
	answer(req)
	if !m.signature.shown || !m.signature.current(v.editor.GetEditor()) || m.signature.label != "mean.extra(x)" ||
		s.panels.suggestions.signature.shown || server.session.Documents.IsOpen(req.URI) {
		t.Fatal("accepted function lost its hint or affected the console")
	}
	h.key(gfx.KeyEscape)
	a.settings.Science.DisableRConsoleSuggestions = true
	notebookDraft(t, h, d, draft)
	reply(trigger())
	h.await("manual cell completion", func() bool { return m.ark == nil })
	h.key(gfx.KeyDown)
	h.key(gfx.KeyEnter)
	if !strings.HasSuffix(v.editor.Text(), "mean.extra()") || v.language.active() {
		t.Fatal("manual completion with automatic hints off did not leave a plain call")
	}
	if ok, err := h.driver.ShortcutChord(primaryModifier(), 'p'); err != nil || !ok || m.signature.pending == nil {
		t.Fatalf("manual cell parameter help handled=%t, err=%v", ok, err)
	}
	req = receive()
	if !strings.Contains(string(req.SignatureHelpContext), `"triggerKind":1`) {
		t.Fatal("automatic signature request survived the setting")
	}
	s.rGeneration++
	answer(req)
	if m.signature.shown || server.session.Documents.IsOpen(req.URI) {
		t.Fatal("answer for a replaced kernel reached the cell")
	}
	a.settings.Science.DisableRConsoleSuggestions = false
	notebookDraft(t, h, d, draft)
	req = trigger()
	s.rGeneration++
	reply(req)
	h.settleChain()
	if m.open || m.ark != nil || v.editor.Text() != draft {
		t.Fatal("reply survived a change of kernel")
	}
	req = trigger()
	v.showCell(a.language(), 3, true)
	reply(req)
	h.settleChain()
	if m.open || m.ark != nil || v.book.Cells[1].Source != draft || v.editor.Text() != v.book.Cells[3].Source || server.session.Documents.IsOpen(req.URI) {
		t.Fatal("cell change leaked virtual document or stale response")
	}
	if s.panels.prompt.Text() != "unsent <- 2" || s.busy {
		t.Fatal("notebook edited or ran the console")
	}
}

func TestScienceNotebookLanguageDraft(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	d, v := openNotebookForCompletion(t, h)
	notebookDraft(t, h, d, "me")
	h.typeText("a")
	m := &v.language.suggestions
	if !m.open || m.acceptEnter || v.book.Cells[1].Source != "mea" {
		t.Fatalf("no local R suggestions for %q", v.editor.Text())
	}
	h.key(gfx.KeyEnter)
	if v.editor.Text() != "mea\n" || m.open || s.client != nil {
		t.Fatalf("automatic completion intercepted newline: %q", v.editor.Text())
	}
	notebookDraft(t, h, d, "mea")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	if !m.open || !m.acceptEnter {
		t.Fatal("no manual suggestions")
	}
	h.key(gfx.KeyEnter)
	if !strings.HasPrefix(v.editor.Text(), "mean") || m.open || s.client != nil {
		t.Fatalf("manual completion failed: %q", v.editor.Text())
	}
	v.showCell(h.app.language(), 0, true)
	notebookDraft(t, h, d, "me")
	h.typeText("a")
	if v.language.active() || s.client != nil {
		t.Fatal("Markdown started completion or R")
	}
}

func TestScienceNotebookLanguageNavigatesBeforeFirstPaint(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d, v := openNotebookForCompletion(t, h)
	notebookDraft(t, h, d, "me")
	m := &v.language.suggestions
	key := func(key gfx.Key, mods gfx.Modifiers) {
		t.Helper()
		if !a.notebookLanguageKey(p, d, v, gfx.KeyEvent{Target: v.fieldID, Key: key, Modifiers: mods}) {
			t.Fatalf("unhandled notebook key %v", key)
		}
	}
	key(gfx.KeySpace, gfx.ModifierControl)
	if !m.open || len(m.edits.Items) < 2 || m.edits.Items[0].Insert != "mean()" || m.edits.Items[1].Insert != "median()" {
		t.Fatalf("missing initial suggestions: %+v", m.edits.Items)
	}
	key(gfx.KeyDown, 0)
	key(gfx.KeyEnter, 0)
	if v.editor.Text() != "median()" || v.book.Cells[v.index].Source != "median()" || m.open || s.client != nil {
		t.Fatalf("wrong cell completion before layout: %q", v.editor.Text())
	}
}
