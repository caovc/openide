package workbench

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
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
	client := datasession.New(context.Background(), &integrations.R, t.TempDir())
	s.client, s.rStarted = client, true
	a.pluginServerMu.Lock()
	servers, languages := a.pluginServers, a.pluginServerLanguages
	starting := a.pluginServerStarting
	a.pluginServerStarting = make(map[string]bool)
	a.pluginServers = map[string]*pluginServer{scienceArkID: server}
	a.pluginServerLanguages = map[string]string{"r": scienceArkID}
	a.pluginServerMu.Unlock()
	t.Cleanup(func() {
		v.suggestions.close()
		client.Close()
		s.client, s.rStarted = nil, false
		a.pluginServerMu.Lock()
		a.pluginServers, a.pluginServerLanguages = servers, languages
		a.pluginServerStarting = starting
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
		if v.suggestions.open || v.suggestions.ark == nil || !v.suggestions.ark.manual {
			t.Fatal("attached console must ask Ark without the local snapshot")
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
	if len(items) != 2 || items[0].Insert != "mean()" || items[0].Source != "Ark" || items[1].Insert != "mean.custom()" || items[1].Source != "Ark" || docs.IsOpen(r.URI) {
		t.Fatalf("unexpected list or leaked document: %+v", items)
	}
	answerCandidateSignature(t, h, k, server, json.RawMessage(`{"signatureHelp":{"signatures":[]}}`))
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
	client := s.client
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
	if v.prompt.Text() != draft || v.suggestions.ark == nil || len(v.history) != 0 || s.client != client || s.busy {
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
	// Do not settle the in-flight request. settle waits until its deadline,
	// and that timeout clears a still-pending manual completion.
	if v.prompt.Text() != "list(mea" || v.suggestions.ark == nil || v.suggestions.acceptEnter || s.busy || s.client != client {
		t.Fatalf("manual Return must wait for Ark instead of inserting the local snapshot: text=%q ark=%v", v.prompt.Text(), v.suggestions.ark != nil)
	}
}

func TestScienceConsoleArkAutomaticEnterRunsTheDraft(t *testing.T) {
	a := &App{project: &project{}}
	s := &a.project.science
	v := &s.panels
	v.suggestions.ark = &scienceConsoleArk{}
	if s.suggestionEnter(a) {
		t.Fatal("an automatic Ark request must leave Enter to run the draft")
	}
	v.suggestions.acceptEnter = false
	v.suggestions.open = true
	v.suggestions.ark = nil
	if s.suggestionEnter(a) {
		t.Fatal("an automatic list must leave Enter to run the draft")
	}
}

func TestScienceConsoleArkKeepsLanguageServiceItems(t *testing.T) {
	kind := func(v int) *int {
		p := v
		return &p
	}
	code := "s"
	edits := integrations.ConsoleSuggestions{Start: 0, End: len(code)}
	applyConsoleArkItems(&edits, code, len(code), []core.PluginSemanticCompletionItem{
		{Label: "stats: The R Stats Package", InsertText: "stats", Kind: kind(consoleLSPModule), Detail: "package", Documentation: "Base statistical functions"},
		{Label: "stats:::sd", InsertText: "stats:::sd", Detail: "function", Documentation: "Standard deviation"},
		{Label: "stats::sd", InsertText: "stats::sd"},
		{Label: "size", InsertText: "size = ", Documentation: "Sample size"},
		{Label: "sleep", InsertText: "sleep", Detail: "data.frame", Documentation: "Student's sleep data"},
		{Label: "sqrt", TextEdit: &core.PluginTextEdit{NewText: "sqrt"}, Detail: "function", Documentation: "Square root"},
		{Label: "stop", InsertText: "stop(); quit()"},
		{Label: "leak", InsertText: "leak", AdditionalTextEdits: []core.PluginTextEdit{{NewText: "quit()"}}},
	})
	if len(edits.Items) != 6 {
		t.Fatalf("kept %d items: %+v", len(edits.Items), edits.Items)
	}
	want := []integrations.ConsoleSuggestion{
		{Kind: integrations.ConsolePackageName, Label: "stats", Insert: "stats", Source: "Ark", Detail: "package", Documentation: "Base statistical functions"},
		{Kind: integrations.ConsoleExport, Label: "stats:::sd", Insert: "stats:::sd", Source: "Ark", Detail: "function", Documentation: "Standard deviation"},
		{Kind: integrations.ConsoleExport, Label: "stats::sd", Insert: "stats::sd", Source: "Ark"},
		{Kind: integrations.ConsoleArgument, Label: "size =", Insert: "size = ", Source: "Ark", Documentation: "Sample size"},
		{Kind: integrations.ConsoleExport, Label: "sleep", Insert: "sleep", Source: "Ark", Detail: "data.frame", Documentation: "Student's sleep data"},
		{Kind: integrations.ConsoleExport, Label: "sqrt", Insert: "sqrt", Source: "Ark", Detail: "function", Documentation: "Square root"},
	}
	for i, item := range want {
		got := edits.Items[i]
		if got.Kind != item.Kind || got.Label != item.Label || got.Insert != item.Insert || got.Source != item.Source ||
			got.Detail != item.Detail || got.Documentation != item.Documentation {
			t.Fatalf("item %d = %+v, want %+v", i, got, item)
		}
	}
	column := `df[["se`
	start := strings.Index(column, "se")
	columns := integrations.ConsoleSuggestions{Start: start, End: len(column)}
	applyConsoleArkItems(&columns, column, len(column), []core.PluginSemanticCompletionItem{
		{Label: "sepal width", InsertText: `"sepal width"`, Kind: kind(consoleLSPField), Detail: "numeric", Documentation: "Sepal width"},
	})
	if len(columns.Items) != 1 {
		t.Fatalf("column items: %+v", columns.Items)
	}
	col := columns.Items[0]
	from, to := columns.Start, columns.End
	if col.ReplaceSpan {
		from, to = col.ReplaceFrom, col.ReplaceTo
	}
	if got := column[:from] + col.Insert + column[to:]; got != `df[["sepal width"` || col.Kind != integrations.ConsoleColumn ||
		col.Detail != "numeric" || col.Documentation != "Sepal width" {
		t.Fatalf("column = %+v, text %q", col, column[:from]+col.Insert+column[to:])
	}
	if note := withConsoleNote("Ark · data.frame", "Student's sleep data"); note != "Ark · data.frame · Student's sleep data" {
		t.Fatalf("row note = %q", note)
	}
	if note := withConsoleNote("Ark", ""); note != "Ark" {
		t.Fatalf("empty note changed the row: %q", note)
	}
	if got := completionFootnote([2]string{}, "Square root"); got != [2]string{"", "Square root"} {
		t.Fatalf("footnote = %#v", got)
	}
	if got := completionFootnote([2]string{"label", "detail"}, "docs"); got[1] != "detail\ndocs" {
		t.Fatalf("clipped footnote = %#v", got)
	}
	if got := completionFootnote([2]string{"label", "detail"}, "  "); got != [2]string{"label", "detail"} {
		t.Fatalf("blank documentation changed the footnote: %#v", got)
	}
}

func assertConsoleSignatureHighlight(t *testing.T, h *harness, usage, first, active string) {
	t.Helper()
	bounds := h.hitLabeled(h.shared("desktop.semantics.signatureHelp"))
	var line []app.Label
	for _, label := range h.driver.Snapshot().Labels {
		if label.FontSize != 12 || label.Value == "" || !strings.Contains(usage, label.Value) {
			continue
		}
		mid := center(label.Bounds)
		if mid.X < bounds.X || mid.X >= bounds.Right() || mid.Y < bounds.Y || mid.Y >= bounds.Bottom() {
			continue
		}
		line = append(line, label)
	}
	slices.SortFunc(line, func(a, b app.Label) int {
		if a.Bounds.X < b.Bounds.X {
			return -1
		}
		if a.Bounds.X > b.Bounds.X {
			return 1
		}
		return 0
	})
	var text string
	var bold []string
	sawFirst := false
	for _, label := range line {
		text += label.Value
		if label.Weight == gfx.WeightBold {
			bold = append(bold, label.Value)
			if label.Value == first {
				t.Fatalf("the first parameter %q is the highlighted usage run", first)
			}
		} else if strings.Contains(label.Value, first) && label.Value != active {
			sawFirst = true
		}
	}
	if text != usage {
		t.Fatalf("usage line %q, want %q", text, usage)
	}
	if active == "" {
		if len(bold) != 0 {
			t.Fatalf("no active parameter highlighted %q", bold)
		}
		return
	}
	if len(bold) != 1 || bold[0] != active {
		t.Fatalf("highlighted %q, want only %q", bold, active)
	}
	if !sawFirst {
		t.Fatalf("the first parameter %q is missing from the unhighlighted usage", first)
	}
	marked := line[0]
	for _, label := range line {
		if label.Value == active && label.Weight == gfx.WeightBold {
			marked = label
			break
		}
	}
	if marked.Color != h.app.colors.Text || !signatureActiveFill(h, marked) {
		t.Fatalf("active parameter %q is not drawn on the highlight fill", active)
	}
}

func answerCandidateSignature(t *testing.T, h *harness, k *consoleArkKernel, server *pluginServer, result json.RawMessage) core.PluginSemanticRequest {
	t.Helper()
	var req core.PluginSemanticRequest
	select {
	case req = <-k.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("selected function did not ask for signatureHelp")
	}
	if req.Operation != string(pluginSemanticSignatureHelp) || !scienceConsoleArkURI(req.URI) {
		t.Fatalf("signature request = %+v", req)
	}
	h.app.applyPluginSemanticEvent(server, core.BackendEvent{
		URI: req.URI, Method: pluginMethodSignatureHelp, OperationID: req.OperationID, Result: result,
	})
	h.await("candidate signature", func() bool {
		return h.app.project.science.panels.suggestions.signature.pending == nil
	})
	return req
}

func signatureActiveFill(h *harness, label app.Label) bool {
	for _, primitive := range h.driver.Snapshot().Primitives {
		if primitive.Kind != app.RectanglePrimitive || primitive.Radius <= 0 || primitive.Color != h.app.colors.Active {
			continue
		}
		b := primitive.Bounds
		if b.X < label.Bounds.Right() && label.Bounds.X < b.X+b.Width &&
			b.Y < label.Bounds.Bottom() && label.Bounds.Y < b.Y+b.Height {
			return true
		}
	}
	return false
}

func TestScienceConsoleSignatureHelp(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v := &s.panels
	docs := server.session.Documents
	const usage = "median(x, na.rm = FALSE)"
	const helpText = "Sample median of a numeric vector."
	const firstParam = "x"
	const secondParam = "na.rm = FALSE"
	firstAt := strings.Index(usage, firstParam)
	secondAt := strings.Index(usage, secondParam)
	if firstAt < 0 || secondAt <= firstAt {
		t.Fatalf("usage %q does not place %q before %q", usage, firstParam, secondParam)
	}
	firstEnd := firstAt + len(firstParam)
	secondEnd := secondAt + len(secondParam)
	parameters := []core.PluginSemanticParameterInfo{
		{Label: firstParam, ByteStart: &firstAt, ByteEnd: &firstEnd},
		{Label: secondParam, ByteStart: &secondAt, ByteEnd: &secondEnd},
	}
	payload := func(active *int) json.RawMessage {
		t.Helper()
		doc := helpText
		raw, err := json.Marshal(struct {
			SignatureHelp core.PluginSemanticSignatureHelp `json:"signatureHelp"`
		}{core.PluginSemanticSignatureHelp{
			ActiveSignature: 0,
			ActiveParameter: active,
			Signatures: []core.PluginSemanticSignatureInfo{{
				Label: usage, Documentation: &doc, ActiveParameter: active, Parameters: parameters,
			}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	second := 1
	plain := payload(nil)
	activeSecond := payload(&second)

	insert := func(prefix, text string) {
		t.Helper()
		v.prompt.SetText(prefix)
		if v.editor == nil {
			v.editor = v.prompt.GetEditor()
		}
		v.editor.MoveTo(utf8.RuneCountInString(prefix), false)
		h.redraw()
		v.editor.MoveTo(utf8.RuneCountInString(prefix), false)
		input := a.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
		if input == nil || input.OnEvent == nil {
			t.Fatal("no console input handler")
		}
		if _, err := input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	recv := func() core.PluginSemanticRequest {
		t.Helper()
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("language service request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	show := func(prefix, text string, line, column int, result json.RawMessage, active string) {
		t.Helper()
		if text != "(" && text != "," {
			t.Fatalf("signature trigger %q", text)
		}
		insert(prefix, text)
		draft := prefix + text
		if v.prompt.Text() != draft || v.suggestions.ark != nil || v.suggestions.signature.pending == nil {
			t.Fatalf("typing %q did not ask for signature help on %q (ark=%v pending=%v)", text, v.prompt.Text(), v.suggestions.ark != nil, v.suggestions.signature.pending != nil)
		}
		req := recv()
		if req.Operation != string(pluginSemanticSignatureHelp) || !scienceConsoleArkURI(req.URI) || !docs.IsOpen(req.URI) ||
			req.Position == nil || req.Position.Line != line || req.Position.UTF16Column != column ||
			!strings.Contains(string(req.SignatureHelpContext), `"triggerKind":2`) ||
			!strings.Contains(string(req.SignatureHelpContext), `"triggerCharacter":"`+text+`"`) {
			t.Fatalf("signatureHelp request = %+v context=%s", req, req.SignatureHelpContext)
		}
		a.applyPluginSemanticEvent(server, core.BackendEvent{
			URI: req.URI, Method: pluginMethodSignatureHelp, OperationID: req.OperationID, Result: result,
		})
		h.await("console signature", func() bool {
			sig := v.suggestions.signature
			return sig.pending == nil && sig.shown && sig.label == usage && sig.documentation == helpText && sig.draft == draft
		})
		if !h.shows(helpText) {
			t.Fatalf("console hid the short help for %q", draft)
		}
		sig := v.suggestions.signature
		if active == "" {
			if !h.shows(usage) || sig.highlighted != "" || sig.prefix != "" || sig.suffix != "" {
				t.Fatalf("missing active parameter stored a highlight %q %q %q or hid %q", sig.prefix, sig.highlighted, sig.suffix, usage)
			}
		} else if sig.highlighted != active || !strings.Contains(sig.prefix, firstParam) || sig.highlighted == firstParam || sig.prefix+sig.highlighted+sig.suffix != usage {
			t.Fatalf("active parameter span = %q | %q | %q, want %q highlighted and %q left plain", sig.prefix, sig.highlighted, sig.suffix, active, firstParam)
		}
		assertConsoleSignatureHighlight(t, h, usage, firstParam, active)
		if s.suggestionEnter(a) || a.semantics.signatureHelp.open || docs.IsOpen(req.URI) || len(v.history) != 0 {
			t.Fatal("signature help took Enter, opened the editor popup, leaked the temporary document, or submitted the draft")
		}
	}

	v.prompt.SetText("stats::median")
	h.redraw()
	if v.suggestions.signature.shown || v.suggestions.signature.pending != nil || v.prompt.Text() != "stats::median" {
		t.Fatal("the function name alone opened a signature")
	}
	show("stats::median", "(", 0, utf16Length("stats::median("), plain, "")
	show("stats::median(x", ",", 0, utf16Length("stats::median(x,"), plain, "")
	show("stats::median(x", ",", 0, utf16Length("stats::median(x,"), activeSecond, secondParam)

	insert("mea", "n")
	completion := recv()
	if completion.Operation != string(pluginSemanticCompletion) || !scienceConsoleArkURI(completion.URI) || v.prompt.Text() != "mean" {
		t.Fatalf("ordinary typing requested %+v for %q", completion, v.prompt.Text())
	}
	a.applyPluginSemanticEvent(server, core.BackendEvent{
		URI: completion.URI, Method: pluginMethodCompletion, OperationID: completion.OperationID, Result: json.RawMessage(`{"items":[]}`),
	})
	h.await("typed completion", func() bool { return v.suggestions.ark == nil })

	s.rStarted = false
	insert("stats::median", "(")
	if v.suggestions.signature.pending != nil || v.suggestions.signature.shown || v.suggestions.signature.label != "" || v.prompt.Text() != "stats::median(" {
		t.Fatal("a detached console invented a signature")
	}
	select {
	case req := <-k.requests:
		t.Fatalf("detached console requested %s", req.Operation)
	default:
	}
}

func TestScienceConsoleArkRuntimeSignature(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v := &s.panels
	const staticFormals = "formula, family, data, subset, weights, na.action"
	const usage = "glm(formula, family = gaussian)"
	const helpText = "Fit a generalized linear model."
	if len(s.consoleIndex.Members) != 0 || len(s.objects) != 0 {
		t.Fatal("glm already has a session signature")
	}
	visible := func(value string) bool {
		t.Helper()
		return h.shows(value) || h.showsWrapped(value)
	}
	kind := consoleLSPFunction
	v.prompt.SetText("gl")
	if v.editor == nil {
		v.editor = v.prompt.GetEditor()
	}
	v.editor.MoveTo(utf8.RuneCountInString("gl"), false)
	h.redraw()
	v.editor.MoveTo(utf8.RuneCountInString("gl"), false)
	input := a.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
	if input == nil || input.OnEvent == nil {
		t.Fatal("no console input handler")
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "m"}); err != nil {
		t.Fatal(err)
	}
	var completion core.PluginSemanticRequest
	select {
	case completion = <-k.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("completion request did not start")
	}
	if completion.Operation != string(pluginSemanticCompletion) || !scienceConsoleArkURI(completion.URI) || v.prompt.Text() != "glm" {
		t.Fatalf("completion = %+v draft %q", completion, v.prompt.Text())
	}
	a.applyPluginSemanticEvent(server, core.BackendEvent{
		URI: completion.URI, Method: pluginMethodCompletion, OperationID: completion.OperationID,
		Result: completionResult(t, core.PluginSemanticCompletionItem{Label: "glm", InsertText: "glm", Kind: &kind}),
	})
	h.await("glm completion", func() bool {
		m := &v.suggestions
		return m.ark == nil && m.open && len(m.edits.Items) == 1 && m.edits.Items[0].Label == "glm()" && m.edits.Items[0].Detail == ""
	})
	if visible(staticFormals) {
		t.Fatal("attached console showed the static formals before signatureHelp")
	}
	doc := helpText
	raw, err := json.Marshal(struct {
		SignatureHelp core.PluginSemanticSignatureHelp `json:"signatureHelp"`
	}{core.PluginSemanticSignatureHelp{
		Signatures: []core.PluginSemanticSignatureInfo{{Label: usage, Documentation: &doc}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	req := answerCandidateSignature(t, h, k, server, raw)
	if req.Position == nil || req.Position.Line != 0 || req.Position.UTF16Column != len("glm(") ||
		!strings.Contains(string(req.SignatureHelpContext), `"triggerKind":1`) ||
		strings.Contains(string(req.SignatureHelpContext), `"triggerCharacter"`) {
		t.Fatalf("signature request = %+v context=%s", req, req.SignatureHelpContext)
	}
	h.redraw()
	sig := v.suggestions.signature
	if !sig.shown || sig.label != usage || sig.documentation != helpText || sig.candidate != "glm" {
		t.Fatalf("signature = %+v", sig)
	}
	if !visible(usage) || !visible(helpText) {
		t.Fatal("attached console hid the signatureHelp usage")
	}
	if visible(staticFormals) {
		t.Fatal("attached console showed the static formals string")
	}
	if s.suggestionEnter(a) || v.prompt.Text() != "glm" || len(v.history) != 0 || s.client == nil {
		t.Fatal("the signature changed completion or submitted the draft")
	}

	v.suggestions.close()
	s.rStarted = false
	v.prompt.SetText("")
	if editor := v.prompt.GetEditor(); editor != nil {
		v.editor = editor
		editor.MoveTo(0, false)
	}
	h.redraw()
	if visible(usage) || visible(helpText) {
		t.Fatal("detached console kept the runtime signature")
	}
	h.typeText("glm")
	if v.prompt.Text() != "glm" || !v.suggestions.open {
		t.Fatalf("detached completion = %q open=%v", v.prompt.Text(), v.suggestions.open)
	}
	if !visible(staticFormals) {
		t.Fatal("detached console hid the static formals")
	}
	if visible(usage) || visible(helpText) || v.suggestions.signature.shown || v.suggestions.signature.pending != nil {
		t.Fatal("detached console invented a runtime signature")
	}
}

func TestScienceConsolePreview(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v := &s.panels
	const (
		frameType     = "data.frame"
		frameShape    = "150 \u00d7 5"
		vectorPreview = "1, 2, 3, 4 \u2026 [10]"
	)
	s.objects = []datasession.Object{
		{Name: "flowers", Type: frameType, Summary: frameShape, Table: true, Rows: 150, Columns: 5},
		{Name: "counts", Type: "integer", Summary: vectorPreview},
	}
	s.tables.open = map[string]*scienceTableTab{
		"flowers": {member: "flowers", page: &datasession.Table{
			Name: "flowers", Columns: []datasession.Column{{Name: "NotFromArk", Type: "numeric"}},
		}},
	}
	colliding := consoleSnapshotPreviewFor(h.app.language(), s, []integrations.ConsoleSuggestion{{
		Kind: integrations.ConsoleColumn, Label: "flowers",
	}}, 0)
	if colliding.typeName != "" || colliding.value != "" {
		t.Fatal("a column after $ or [[ must keep Ark's name instead of an object preview")
	}

	ask := func(draft string) core.PluginSemanticRequest {
		t.Helper()
		v.prompt.SetText(draft)
		if v.editor == nil {
			v.editor = v.prompt.GetEditor()
		}
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
		h.redraw()
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		if v.suggestions.ark == nil || !v.suggestions.ark.manual {
			t.Fatal("completion did not ask the language service")
		}
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("completion request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	reply := func(req core.PluginSemanticRequest, items ...core.PluginSemanticCompletionItem) {
		t.Helper()
		a.applyPluginSemanticEvent(server, core.BackendEvent{
			URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID, Result: completionResult(t, items...),
		})
	}
	visible := func(what, value string) {
		t.Helper()
		if h.shows(value) {
			return
		}
		shown := make([]string, 0, len(h.driver.Snapshot().Labels))
		for _, label := range h.driver.Snapshot().Labels {
			if strings.TrimSpace(label.Value) != "" {
				shown = append(shown, label.Value)
			}
		}
		t.Fatalf("%s: console hid %q\nvisible: %q", what, value, shown)
	}

	req := ask("")
	reply(req,
		core.PluginSemanticCompletionItem{Label: "flowers", InsertText: "flowers"},
		core.PluginSemanticCompletionItem{Label: "counts", InsertText: "counts"},
	)
	h.await("object completions", func() bool {
		m := &v.suggestions
		items := m.edits.Items
		return m.ark == nil && m.open && m.list.Selected() == 0 && len(items) == 2 &&
			items[0].Label == "flowers" && items[1].Label == "counts" && v.prompt.Text() == ""
	})
	h.popupHit("flowers")
	visible("selected data frame", frameType)
	visible("selected data frame", frameShape)
	if h.shows(vectorPreview) {
		t.Fatal("the unselected vector preview was shown")
	}
	if len(v.history) != 0 {
		t.Fatal("showing a preview submitted the draft")
	}
	select {
	case extra := <-k.requests:
		t.Fatalf("selecting a candidate requested %s", extra.Operation)
	default:
	}

	h.key(gfx.KeyDown)
	if v.suggestions.list.Selected() != 1 || v.prompt.Text() != "" {
		t.Fatalf("vector selection changed the draft or landed on %d", v.suggestions.list.Selected())
	}
	h.popupHit("counts")
	visible("selected vector", vectorPreview)
	if h.shows(frameShape) || h.shows(frameType) {
		t.Fatal("the data frame preview stayed after selecting the vector")
	}

	field := consoleLSPField
	req = ask("flowers$")
	reply(req, core.PluginSemanticCompletionItem{
		Label: "Sepal.Width", InsertText: "Sepal.Width", Kind: &field, Detail: "numeric",
	})
	h.await("column completion", func() bool {
		m := &v.suggestions
		items := m.edits.Items
		return m.ark == nil && m.open && len(items) == 1 && items[0].Kind == integrations.ConsoleColumn &&
			items[0].Label == "Sepal.Width" && v.prompt.Text() == "flowers$"
	})
	h.popupHit("Sepal.Width")
	visible("Ark column", "Sepal.Width")
	if h.shows("NotFromArk") || h.shows(frameShape) {
		t.Fatal("column completion built a column list or reused the data frame preview")
	}
}

func TestScienceConsoleArkKeepsRuntimeNames(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v := &s.panels
	// The snapshot can complete this global name. It must not become a second
	// list that replaces, or hides, names Ark returned from elsewhere.
	s.objects = []datasession.Object{{Name: "runtime_global", Type: "numeric"}}
	const (
		frame     = "runtime_frame"
		namespace = "runtime::ns_only"
		prefix    = "ru"
	)
	ask := func() core.PluginSemanticRequest {
		t.Helper()
		v.prompt.SetText(prefix)
		if v.editor == nil {
			v.editor = v.prompt.GetEditor()
		}
		v.editor.MoveTo(utf8.RuneCountInString(prefix), false)
		h.redraw()
		v.editor.MoveTo(utf8.RuneCountInString(prefix), false)
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		if v.suggestions.ark == nil || !v.suggestions.ark.manual {
			t.Fatal("completion did not ask the attached language service")
		}
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("completion request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	reply := func(req core.PluginSemanticRequest, items ...core.PluginSemanticCompletionItem) {
		t.Helper()
		a.applyPluginSemanticEvent(server, core.BackendEvent{
			URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID, Result: completionResult(t, items...),
		})
	}
	kept := func() bool {
		items := v.suggestions.edits.Items
		if len(items) != 2 {
			return false
		}
		return items[0].Label == frame && items[0].Insert == frame && items[0].Detail == "Active binding" && items[0].Source == "Ark" &&
			items[1].Label == namespace && items[1].Insert == namespace && items[1].Source == "Ark"
	}

	req := ask()
	if req.Operation != string(pluginSemanticCompletion) || !scienceConsoleArkURI(req.URI) || v.prompt.Text() != prefix {
		t.Fatalf("completion = %+v draft %q", req, v.prompt.Text())
	}
	reply(req,
		core.PluginSemanticCompletionItem{Label: frame, InsertText: frame, Detail: "Active binding"},
		core.PluginSemanticCompletionItem{Label: namespace, InsertText: namespace},
		core.PluginSemanticCompletionItem{Label: "runtime_quit", InsertText: "runtime_quit(); quit()"},
		core.PluginSemanticCompletionItem{Label: "runtime_leak", InsertText: "runtime_leak", AdditionalTextEdits: []core.PluginTextEdit{{NewText: "quit()"}}},
	)
	h.await("runtime names", func() bool {
		m := &v.suggestions
		return m.ark == nil && m.open && kept() && v.prompt.Text() == prefix
	})
	for _, item := range v.suggestions.edits.Items {
		if item.Label == "runtime_global" || item.Label == "runtime_quit" || item.Label == "runtime_leak" {
			t.Fatalf("kept a snapshot name or a rejected item: %+v", v.suggestions.edits.Items)
		}
	}
	h.popupHit(frame)
	h.popupHit(namespace)
	if !h.shows("Active binding") {
		t.Fatal("the debug-frame binding was kept but its Ark detail was not shown")
	}
	if h.shows("runtime_global") || h.shows("runtime_quit") || h.shows("runtime_leak") {
		t.Fatal("the console showed the global snapshot, a second statement, or an additional edit")
	}

	req = ask()
	reply(req)
	h.await("empty Ark answer", func() bool { return v.suggestions.ark == nil && !v.suggestions.open })
	h.redraw()
	if h.shows(frame) || h.shows(namespace) || len(v.suggestions.edits.Items) != 0 {
		t.Fatal("an empty Ark answer invented a debug-frame or namespace name")
	}

	s.rStarted = false
	req = core.PluginSemanticRequest{}
	v.prompt.SetText(prefix)
	v.editor.MoveTo(utf8.RuneCountInString(prefix), false)
	h.redraw()
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	select {
	case req = <-k.requests:
		t.Fatalf("detached console requested %s", req.Operation)
	default:
	}
	if v.suggestions.ark != nil || !v.suggestions.open {
		t.Fatal("detached console did not use the local snapshot")
	}
	for _, item := range v.suggestions.edits.Items {
		if item.Label == frame || item.Label == namespace || item.Insert == frame || item.Insert == namespace {
			t.Fatalf("detached console invented %+v", item)
		}
	}
	if !slices.ContainsFunc(v.suggestions.edits.Items, func(item integrations.ConsoleSuggestion) bool {
		return item.Label == "runtime_global"
	}) {
		t.Fatalf("detached console lost the global name: %+v", v.suggestions.edits.Items)
	}
	h.redraw()
	if h.shows(frame) || h.shows(namespace) {
		t.Fatal("detached console showed a debug-frame or namespace name")
	}
}

// queueBoundConsoleArk hands event to the request that was bound, then waits
// until that request has posted its apply callback. The callback stays queued:
// nothing here drains or paints, so a later draft change still precedes it.
func queueBoundConsoleArk(t *testing.T, a *App, bound *scienceConsoleArk, event core.BackendEvent) {
	t.Helper()
	if bound == nil || bound.id == "" || bound.id != event.OperationID {
		t.Fatalf("reply is not for the bound request: bound=%v event=%s", bound, event.OperationID)
	}
	deliverConsoleArk(bound, bound.server, event, event.Method)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := a.tasks.running.WaitContext(ctx); err != nil {
		t.Fatalf("bound request did not queue its reply: %v", err)
	}
	a.tasks.mu.Lock()
	queued := len(a.tasks.pending)
	a.tasks.mu.Unlock()
	if queued == 0 {
		t.Fatal("bound request finished without an apply callback")
	}
}

func TestScienceConsoleArkLateResponse(t *testing.T) {
	h, k, _ := fakeConsoleArk(t)
	a, v := h.app, &h.app.project.science.panels
	prepare := func(draft string) {
		t.Helper()
		v.suggestions.close()
		v.prompt.SetText(draft)
		v.editor = v.prompt.GetEditor()
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
		h.redraw()
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
	}
	recv := func() core.PluginSemanticRequest {
		t.Helper()
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("completion request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	ask := func() (*scienceConsoleArk, core.PluginSemanticRequest) {
		t.Helper()
		if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
			t.Fatal(err)
		}
		req := recv()
		bound := v.suggestions.ark
		if req.Operation != string(pluginSemanticCompletion) || !scienceConsoleArkURI(req.URI) || bound == nil || bound.id != req.OperationID {
			t.Fatalf("completion request = %+v bound=%v", req, bound)
		}
		return bound, req
	}
	event := func(req core.PluginSemanticRequest, label string) core.BackendEvent {
		t.Helper()
		return core.BackendEvent{
			URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID,
			Result: completionResult(t, core.PluginSemanticCompletionItem{Label: label, InsertText: label}),
		}
	}
	has := func(label string) bool {
		return slices.ContainsFunc(v.suggestions.edits.Items, func(item integrations.ConsoleSuggestion) bool {
			return item.Label == label || item.Insert == label
		})
	}
	// drain runs the queued callback and does not paint. A following draw would
	// close a list whose draft no longer matches, hiding an apply that did happen.
	applyQueued := func() {
		t.Helper()
		a.drain()
	}
	assertNotApplied := func(prompt string, caret int) {
		t.Helper()
		m := &v.suggestions
		if v.prompt.Text() != prompt || v.editor.Caret() != caret || m.open || m.acceptEnter || len(m.edits.Items) != 0 || has("alpha_kept") {
			t.Fatalf("stale completion was applied: prompt=%q caret=%d open=%v accept=%v items=%+v", v.prompt.Text(), v.editor.Caret(), m.open, m.acceptEnter, m.edits.Items)
		}
	}
	input := func() *app.TextInput {
		t.Helper()
		in := a.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
		if in == nil || in.OnEvent == nil {
			t.Fatal("no console input handler")
		}
		return in
	}

	prepare("alpha")
	bound, first := ask()
	queueBoundConsoleArk(t, a, bound, event(first, "alpha_kept"))
	v.prompt.SetText("beta")
	v.editor.MoveTo(utf8.RuneCountInString("beta"), false)
	applyQueued()
	assertNotApplied("beta", utf8.RuneCountInString("beta"))

	prepare("alpha")
	bound, moved := ask()
	queueBoundConsoleArk(t, a, bound, event(moved, "alpha_kept"))
	v.editor.MoveTo(0, false)
	applyQueued()
	assertNotApplied("alpha", 0)

	h.app.project.science.panels.history = []string{"gamma"}
	prepare("alpha")
	bound, recalled := ask()
	queueBoundConsoleArk(t, a, bound, event(recalled, "alpha_kept"))
	v.recall(1)
	applyQueued()
	assertNotApplied("gamma", utf8.RuneCountInString("gamma"))

	prepare("alpha")
	bound, req1 := ask()
	queueBoundConsoleArk(t, a, bound, event(req1, "alpha_kept"))
	v.prompt.SetText("bet")
	v.editor.MoveTo(utf8.RuneCountInString("bet"), false)
	if _, err := input().OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "a"}); err != nil {
		t.Fatal(err)
	}
	req2 := recv()
	newer := v.suggestions.ark
	if v.prompt.Text() != "beta" || req2.OperationID == req1.OperationID || req2.Operation != string(pluginSemanticCompletion) || newer == nil || newer.id != req2.OperationID || newer == bound {
		t.Fatalf("newer completion = %+v bound=%v ark=%v draft=%q", req2, bound, newer, v.prompt.Text())
	}
	applyQueued()
	assertNotApplied("beta", utf8.RuneCountInString("beta"))
	if v.suggestions.ark != newer {
		t.Fatal("the stale completion callback replaced the newer request")
	}
	queueBoundConsoleArk(t, a, newer, event(req2, "beta_kept"))
	applyQueued()
	if v.prompt.Text() != "beta" || !v.suggestions.open || !has("beta_kept") || has("alpha_kept") {
		t.Fatalf("newer completion missing: prompt=%q open=%v items=%+v", v.prompt.Text(), v.suggestions.open, v.suggestions.edits.Items)
	}
}

func TestScienceConsoleSignatureLateResponse(t *testing.T) {
	h, k, _ := fakeConsoleArk(t)
	a, s, v := h.app, &h.app.project.science, &h.app.project.science.panels
	prepare := func(draft string) {
		t.Helper()
		v.suggestions.close()
		v.prompt.SetText(draft)
		v.editor = v.prompt.GetEditor()
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
		h.redraw()
		v.editor.MoveTo(utf8.RuneCountInString(draft), false)
	}
	recv := func() core.PluginSemanticRequest {
		t.Helper()
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("signatureHelp request did not start")
			return core.PluginSemanticRequest{}
		}
	}
	insert := func(text string) {
		t.Helper()
		in := a.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
		if in == nil || in.OnEvent == nil {
			t.Fatal("no console input handler")
		}
		if _, err := in.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	result := func(label, doc string) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(struct {
			SignatureHelp core.PluginSemanticSignatureHelp `json:"signatureHelp"`
		}{core.PluginSemanticSignatureHelp{
			Signatures: []core.PluginSemanticSignatureInfo{{Label: label, Documentation: &doc}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	ask := func(prefix string) core.PluginSemanticRequest {
		t.Helper()
		prepare(prefix)
		insert("(")
		draft := prefix + "("
		if v.prompt.Text() != draft || v.suggestions.signature.pending == nil {
			t.Fatalf("typing ( on %q did not ask for signature help (%q pending=%v)", prefix, v.prompt.Text(), v.suggestions.signature.pending != nil)
		}
		req := recv()
		if req.Operation != string(pluginSemanticSignatureHelp) || !scienceConsoleArkURI(req.URI) {
			t.Fatalf("signatureHelp request = %+v", req)
		}
		return req
	}

	askBound := func(prefix string) (*scienceConsoleArk, core.PluginSemanticRequest) {
		t.Helper()
		req := ask(prefix)
		bound := v.suggestions.signature.pending
		if bound == nil || bound.id != req.OperationID {
			t.Fatalf("signature request %s is not the bound pending request", req.OperationID)
		}
		return bound, req
	}
	replyEvent := func(req core.PluginSemanticRequest, label, doc string) core.BackendEvent {
		t.Helper()
		return core.BackendEvent{
			URI: req.URI, Method: pluginMethodSignatureHelp, OperationID: req.OperationID, Result: result(label, doc),
		}
	}
	applyQueued := func() {
		t.Helper()
		a.drain()
	}
	assertNotApplied := func(prompt string, caret int) {
		t.Helper()
		sig := v.suggestions.signature
		if v.prompt.Text() != prompt || v.editor.Caret() != caret || sig.shown || sig.label != "" || sig.documentation != "" ||
			sig.prefix != "" || sig.highlighted != "" || sig.suffix != "" {
			t.Fatalf("stale signature was applied: prompt=%q caret=%d %+v", v.prompt.Text(), v.editor.Caret(), sig)
		}
	}

	bound, first := askBound("median")
	queueBoundConsoleArk(t, a, bound, replyEvent(first, "MEDIAN_USAGE", "median help"))
	v.prompt.SetText("other")
	v.editor.MoveTo(utf8.RuneCountInString("other"), false)
	applyQueued()
	assertNotApplied("other", utf8.RuneCountInString("other"))

	bound, moved := askBound("median")
	queueBoundConsoleArk(t, a, bound, replyEvent(moved, "MEDIAN_USAGE", "median help"))
	v.editor.MoveTo(0, false)
	applyQueued()
	assertNotApplied("median(", 0)

	s.panels.history = []string{"gamma"}
	bound, recalled := askBound("median")
	queueBoundConsoleArk(t, a, bound, replyEvent(recalled, "MEDIAN_USAGE", "median help"))
	v.recall(1)
	applyQueued()
	assertNotApplied("gamma", utf8.RuneCountInString("gamma"))

	bound, req1 := askBound("median")
	queueBoundConsoleArk(t, a, bound, replyEvent(req1, "MEDIAN_USAGE", "median help"))
	v.prompt.SetText("mean")
	v.editor.MoveTo(utf8.RuneCountInString("mean"), false)
	insert("(")
	req2 := recv()
	newer := v.suggestions.signature.pending
	if v.prompt.Text() != "mean(" || req2.OperationID == req1.OperationID || req2.Operation != string(pluginSemanticSignatureHelp) ||
		newer == nil || newer.id != req2.OperationID || newer == bound {
		t.Fatalf("newer signature = %+v pending=%v draft=%q", req2, newer, v.prompt.Text())
	}
	applyQueued()
	assertNotApplied("mean(", utf8.RuneCountInString("mean("))
	if v.suggestions.signature.pending != newer {
		t.Fatal("the stale signature callback replaced the newer request")
	}
	queueBoundConsoleArk(t, a, newer, replyEvent(req2, "MEAN_USAGE", "mean help"))
	applyQueued()
	sig := v.suggestions.signature
	if v.prompt.Text() != "mean(" || sig.pending != nil || !sig.shown || sig.label != "MEAN_USAGE" || sig.documentation != "mean help" {
		t.Fatalf("newer signature missing: prompt=%q %+v", v.prompt.Text(), sig)
	}

	// A fast typist can reach the space before the UI sees the answer to
	// the comma. Only the newer request owns this draft.
	prepare("stats::median(x")
	insert(",")
	comma := recv()
	queueBoundConsoleArk(t, a, v.suggestions.signature.pending, replyEvent(comma, "COMMA", "old"))
	insert(" ")
	space := recv()
	applyQueued()
	assertNotApplied("stats::median(x, ", len("stats::median(x, "))
	ctx := string(space.SignatureHelpContext)
	if space.Operation != string(pluginSemanticSignatureHelp) || space.OperationID == comma.OperationID ||
		!strings.Contains(ctx, `"triggerKind":3`) || !strings.Contains(ctx, `"isRetrigger":true`) || strings.Contains(ctx, "triggerCharacter") {
		t.Fatalf("space did not refresh the active call: %+v context=%s", space, ctx)
	}
	queueBoundConsoleArk(t, a, v.suggestions.signature.pending, replyEvent(space, "AFTER_SPACE", "new"))
	applyQueued()
	if v.suggestions.signature.label != "AFTER_SPACE" || !v.suggestions.signature.current(v.editor) {
		t.Fatal("spacing after a comma lost the parameter hint")
	}
	v.editor.MoveTo(0, false)
	insert(" ")
	if req := recv(); req.Operation != string(pluginSemanticCompletion) || v.suggestions.signature.pending != nil {
		t.Fatal("a stale call captured an unrelated edit")
	}
	v.suggestions.close()
}

func TestScienceConsoleArkDeletedObjectPreview(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s, v := h.app, &h.app.project.science, &h.app.project.science.panels
	const (
		shape    = "150 \u00d7 5"
		typeName = "data.frame"
	)
	s.objects = []datasession.Object{{
		Name: "flowers", Type: typeName, Summary: shape, Table: true, Rows: 150, Columns: 5,
	}}
	v.prompt.SetText("")
	v.editor = v.prompt.GetEditor()
	v.editor.MoveTo(0, false)
	h.redraw()
	v.editor.MoveTo(0, false)
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	var req core.PluginSemanticRequest
	select {
	case req = <-k.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("completion request did not start")
	}
	s.objects = nil
	s.panels.objects.builtins = nil
	s.panels.objects.combined = nil
	a.applyPluginSemanticEvent(server, core.BackendEvent{
		URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID,
		Result: completionResult(t, core.PluginSemanticCompletionItem{Label: "flowers", InsertText: "flowers"}),
	})
	h.await("deleted object completion", func() bool {
		m := &v.suggestions
		return m.ark == nil && m.open && len(m.edits.Items) == 1 && m.edits.Items[0].Label == "flowers" && v.prompt.Text() == ""
	})
	h.popupHit("flowers")
	if h.shows(shape) || h.shows(typeName) {
		t.Fatal("a deleted snapshot entry still showed its preview")
	}
	if preview := consoleSnapshotPreviewFor(h.app.language(), s, v.suggestions.edits.Items, 0); preview.typeName != "" || preview.value != "" {
		t.Fatalf("preview of a removed object = %+v", preview)
	}
}

func TestScienceConsoleArkSignatureAfterAccept(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v, m := &s.panels, &s.panels.suggestions
	const before = "values <- 1:3\n'📊'; stats::medi"
	const after = "values <- 1:3\n'📊'; stats::median()"
	const usage = "stats::median(x, na.rm = FALSE)"
	result := json.RawMessage(`{"signatureHelp":{"signatures":[{"label":"` + usage + `"}]}}`)
	prepare := func(suffix string) {
		t.Helper()
		m.close()
		v.prompt.SetText(before + suffix)
		caret := utf8.RuneCountInString(before)
		h.redraw()
		v.editor.MoveTo(caret, false)
		m.edits = integrations.ConsoleSuggestions{Start: len(before) - len("medi"), End: len(before)}
		if !m.edits.AppendArk(v.editor.String(), len(before), "median", "median($0)", true) {
			t.Fatal("no function completion")
		}
		m.open, m.acceptEnter, m.draft, m.caret = true, true, v.editor.String(), caret
		m.list.Select(0)
	}
	check := func(manual bool) {
		t.Helper()
		req := answerCandidateSignature(t, h, k, server, result)
		context := string(req.SignatureHelpContext)
		if req.Position == nil || req.Position.Line != 1 || req.Position.UTF16Column != utf16Length("'📊'; stats::median(") ||
			manual != strings.Contains(context, `"triggerKind":1`) ||
			!manual && (!strings.Contains(context, `"triggerKind":2`) || !strings.Contains(context, `"triggerCharacter":"("`)) ||
			server.session.Documents.IsOpen(req.URI) || !m.signature.shown || m.signature.candidate != "" ||
			m.signature.label != usage || m.signature.draft != after || !m.signature.current(v.editor) ||
			v.prompt.Text() != after || m.open || s.busy || len(v.history) != 0 {
			t.Fatalf("wrong accepted call or parameter hint: request=%+v context=%s draft=%q signature=%+v", req, context, v.prompt.Text(), m.signature)
		}
	}
	for _, key := range []gfx.Key{gfx.KeyEnter, gfx.KeyTab} {
		prepare("")
		if !a.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Key: key}).Handled {
			t.Fatal("candidate key not handled")
		}
		check(false)
	}
	for _, command := range []app.TextCommand{app.TextInsertTab, app.TextInsertNewline} {
		prepare("")
		input := a.scienceConsoleInput(v.fieldID, &app.TextInput{Editor: v.editor})
		if _, err := input.OnEvent(app.TextEvent{Kind: app.TextCommandEvent, Command: command}); err != nil {
			t.Fatal(err)
		}
		check(false)
	}

	prepare("(values)")
	if !s.suggestionEnter(a) || v.prompt.Text() != strings.TrimSuffix(after, ")")+"values)" || m.signature.pending != nil {
		t.Fatal("existing argument list gained another pair of parentheses or opened a hint outside the call")
	}
	prepare("")
	a.settings.Science.DisableRConsoleSuggestions = true
	if !s.suggestionEnter(a) || m.signature.pending != nil || v.prompt.Text() != after {
		t.Fatal("disabled automatic hints must still allow manual completion")
	}
	if !a.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Modifiers: primaryModifier(), Text: "p"}).Handled {
		t.Fatal("manual Parameter Info must remain available")
	}
	check(true)

	a.settings.Science.DisableRConsoleSuggestions = false
	prepare("")
	if err := h.driver.Compose("数"); err != nil {
		t.Fatal(err)
	}
	a.pickConsoleSuggestion(s, 0)
	if !v.editor.CompositionActive() || s.suggestionEnter(a) || s.consoleTab(a) || m.signature.pending != nil || len(k.requests) != 0 {
		t.Fatal("an old completion interfered with composition")
	}
}

func TestScienceConsoleNavigatesSuggestionsBeforeFirstPaint(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v, m := &s.panels, &s.panels.suggestions
	s.objects = []datasession.Object{{Name: "flowA"}, {Name: "flowB"}, {Name: "flowC"}}
	key := func(key gfx.Key) {
		t.Helper()
		if !h.app.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Key: key}).Handled {
			t.Fatalf("key %v was not handled", key)
		}
	}
	offer := func() {
		t.Helper()
		v.prompt.SetText("flo")
		v.editor.MoveTo(3, false)
		s.suggest(true)
		if !m.open || len(m.edits.Items) != 3 || m.selectedSuggestion() != 0 {
			t.Fatalf("wrong initial row: %+v", m.edits.Items)
		}
	}
	// No layout between receiving candidates, navigating and accepting.
	offer()
	key(gfx.KeyDown)
	key(gfx.KeyEnter)
	if v.prompt.Text() != "flowB" || m.open || len(v.history) != 0 {
		t.Fatalf("Down and Enter accepted %q", v.prompt.Text())
	}
	offer()
	key(gfx.KeyUp)
	key(gfx.KeyTab)
	if v.prompt.Text() != "flowC" {
		t.Fatalf("Up and Tab accepted %q", v.prompt.Text())
	}
	offer()
	key(gfx.KeyDown)
	key(gfx.KeyDown)
	key(gfx.KeyEscape)
	offer()
	key(gfx.KeyPageDown)
	h.redraw()
	if m.pendingRow != 0 || m.list.Selected() != 1 {
		t.Fatalf("first layout lost the requested row: %d, pending %d", m.list.Selected(), m.pendingRow)
	}
	key(gfx.KeyEnter)
	if v.prompt.Text() != "flowB" {
		t.Fatal("the highlighted row and accepted row disagreed")
	}
}
