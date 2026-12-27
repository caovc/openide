package workbench

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/pluginlsp"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const consoleArkPrefix = "openide-r-console-"

var consoleArkSequence atomic.Uint64

func scienceConsoleArkURI(uri string) bool {
	return strings.HasPrefix(uri, "untitled:"+consoleArkPrefix)
}

// Register the operation before submission. Core may deliver a completion
// before RequestLanguageSession returns. Each request owns its own document,
// so delayed closes and diagnostics can never touch newer input.
// draft, caret and inputGen are the prompt this request asked about. A
// response whose prompt, draft, or caret has moved on is dropped.
type scienceConsoleArk struct {
	server   *pluginServer
	id, uri  string
	cancel   context.CancelFunc
	reply    chan core.BackendEvent
	draft    string
	caret    int
	inputGen uint64
	// manual is an explicit request. Return accepts that list; an automatic
	// list leaves Return to run the draft.
	manual bool
}

func (m *scienceConsoleSuggestions) bindArkRequest(r *scienceConsoleArk, draft string, caret int) {
	m.inputGen++
	r.inputGen = m.inputGen
	r.draft = draft
	r.caret = caret
}

func (r *scienceConsoleArk) matchesInput(editor *text.Editor, prompt string) bool {
	return editor != nil && !editor.CompositionActive() &&
		editor.Selection().Start == editor.Selection().End &&
		editor.Caret() == r.caret && editor.String() == r.draft && prompt == r.draft
}

func (r *scienceConsoleArk) fresh(m *scienceConsoleSuggestions, editor *text.Editor, prompt string) bool {
	return m != nil && m.inCurrentFrame() && m.inputGen == r.inputGen && r.matchesInput(editor, prompt)
}

func (a *App) receiveScienceConsoleArk(server *pluginServer, event core.BackendEvent) bool {
	if !strings.HasPrefix(event.OperationID, consoleArkPrefix) && !scienceConsoleArkURI(event.URI) {
		return false
	}
	if a.project != nil {
		m := &a.project.science.panels.suggestions
		deliverConsoleArk(m.ark, server, event, pluginMethodCompletion)
		deliverConsoleArk(m.signature.pending, server, event, pluginMethodSignatureHelp)
		if d := a.selectedEditorDocument(); d != nil && d.rNotebook != nil {
			cell := &d.rNotebook.language.suggestions
			deliverConsoleArk(cell.ark, server, event, pluginMethodCompletion)
			deliverConsoleArk(cell.signature.pending, server, event, pluginMethodSignatureHelp)
		}
	}
	return true
}

func deliverConsoleArk(r *scienceConsoleArk, server *pluginServer, event core.BackendEvent, method string) {
	if r == nil || r.server != server || event.OperationID != r.id || event.Method != method {
		return
	}
	if event.URI != "" && event.URI != r.uri {
		return
	}
	select {
	case r.reply <- event:
	default:
	}
}

func (a *App) scienceConsoleArkServer(p *project) *pluginServer {
	if !a.chrome.isOpen(catalogIndex[itemScience]) {
		return nil
	}
	return a.scienceRFieldServer(p)
}

func (a *App) scienceRFieldServer(p *project) *pluginServer {
	if p == nil || p != a.project || p.remote != nil || p.standalone || a.closingProject ||
		a.plugins == nil || !p.trust.allowed() || p.science.active() != &integrations.R ||
		p.scienceProfile() != &integrations.R {
		return nil
	}
	server, id := a.languageSyncServer("r")
	if id != scienceArkID || server == nil || server.project != p || server.session.PluginID != scienceArkID ||
		server.session.LanguageID != "r" || !server.isReady() {
		return nil
	}
	return server
}

// consoleArkService is the language server attached to the running console
// kernel. The editor asks that same server for textDocument/completion.
// Until the kernel is running, the console keeps its local snapshot.
func (a *App) consoleArkService(p *project) *pluginServer {
	if p == nil || !p.science.rStarted || p.science.client == nil || p.science.client.ArkDebugFailed() {
		return nil
	}
	if p.science.debugging != nil && (!a.consoleDebugFrame(p) || p.debug.vars.frame != 0) {
		return nil
	}
	// Each console keeps its own completion index. The shown console uses the
	// language service only while the editor is attached to this kernel.
	if len(p.science.rSessions) > 1 && p.science.arkClient != p.science.client {
		return nil
	}
	return a.scienceConsoleArkServer(p)
}

// Prefer the attached server outside debugging and in the top frame.
// A selected caller uses its own DAP snapshot instead of merging scopes.
func (a *App) refreshScienceSuggestions(s *scienceState, explicit bool) {
	if s == nil {
		return
	}
	p := a.project
	if p != nil && s == &p.science {
		if server := a.consoleArkService(p); server != nil {
			a.requestConsoleArk(s, p, server, explicit)
			a.bindConsoleDebugFrame(p)
			return
		}
		if s.debugging != nil {
			a.suggestDebugConsole(p, explicit)
			return
		}
	}
	s.suggest(explicit)
}

func (a *App) manualScienceSuggestions(s *scienceState) {
	a.refreshScienceSuggestions(s, true)
}

const (
	consoleLSPFunction = 3
	consoleLSPField    = 5
	consoleLSPModule   = 9
)

// applyConsoleArkItems keeps the ordinary identifiers and pkg::name values Ark
// returned. A debug-frame local and a current-namespace binding are not
// dropped for being absent from the global object list. A second statement is
// rejected by AppendArkCandidate, and an item that carries additional text
// edits is skipped here.
func applyConsoleArkItems(edits *integrations.ConsoleSuggestions, code string, caret int, items []core.PluginSemanticCompletionItem) {
	appendCandidate := edits.ArkAppender(code, caret)
	for _, item := range items {
		if len(item.AdditionalTextEdits) > 0 {
			continue
		}
		insert := item.InsertText
		if item.TextEdit != nil && item.TextEdit.NewText != "" {
			insert = item.TextEdit.NewText
		}
		kind := 0
		if item.Kind != nil {
			kind = *item.Kind
		}
		appendCandidate(integrations.ConsoleArkCandidate{
			Label: item.Label, Insert: insert, Detail: item.Detail, Documentation: item.Documentation,
			Function: kind == consoleLSPFunction, Package: kind == consoleLSPModule, Column: kind == consoleLSPField,
		})
	}
}

func (a *App) requestConsoleArk(s *scienceState, p *project, server *pluginServer, explicit bool) {
	m, editor := &s.panels.suggestions, s.panels.editor
	a.requestRFieldCompletion(p, server, m, editor, explicit, func() bool {
		return a.consoleArkService(p) == server && !s.panels.search.open && s.panels.editor == editor && s.panels.prompt.Text() == editor.String()
	}, func() { a.requestSelectedCandidateSignature(s) })
}

// Both console drafts and notebook cells are temporary R documents. A
// response is applied only to the exact input and attached Ark that asked.
func (a *App) requestRFieldCompletion(p *project, server *pluginServer, m *scienceConsoleSuggestions, editor *text.Editor, explicit bool, current func() bool, selected func()) {
	m.close()
	if editor == nil || editor.CompositionActive() || editor.Selection().Start != editor.Selection().End {
		return
	}
	draft := editor.String()
	runeCaret := editor.Caret()
	caret := editor.ByteOffset(runeCaret)
	if len(draft) > 16<<10 || !utf8.ValidString(draft) || strings.ContainsAny(draft, "\r\x00") {
		return
	}
	start, end, ok := integrations.ConsoleArkRange(draft, caret)
	if !ok {
		return
	}
	id := consoleArkPrefix + strconv.FormatUint(consoleArkSequence.Add(1), 10)
	r := &scienceConsoleArk{
		server: server, id: id, uri: "untitled:" + id + ".R", manual: explicit,
		reply: make(chan core.BackendEvent, 1),
	}
	m.bindArkRequest(r, draft, runeCaret)
	m.ark, m.draft, m.caret = r, draft, runeCaret
	edits := integrations.ConsoleSuggestions{Start: start, End: end}
	plugins, trust := a.plugins, p.trust.revision
	r.cancel = a.background(p, 7*time.Second, func(ctx context.Context) func(*App) {
		items := r.complete(ctx, plugins, draft, caret, func() bool {
			return p.trust.allowed() && a.isCurrentPluginServer(scienceArkID, server) && server.isReady()
		})
		applyConsoleArkItems(&edits, draft, caret, items)
		return func(a *App) {
			if m.ark != r {
				return
			}
			m.ark = nil
			if len(edits.Items) == 0 || p.trust.revision != trust || !current() || !r.fresh(m, editor, editor.String()) {
				return
			}
			m.draft, m.caret = r.draft, r.caret
			m.pendingRow = 0
			m.list.Select(0)
			m.list.ScrollTo(0, ui.ListStart)
			m.open, m.acceptEnter, m.edits = true, explicit, edits
			if selected != nil {
				selected()
			}
		}
	})
}

// requestConsoleSignature asks the attached language service for
// textDocument/signatureHelp on the same temporary document completion uses.
// The console shows the usage line and short help from that answer, and
// highlights the parameter the answer marks active. It does not compute
// parameters, and it shows nothing when the service is absent.
func (a *App) requestConsoleSignature(s *scienceState, trigger string) {
	// An explicit Parameter Info shortcut uses the existing caret, even
	// inside an earlier argument of an unsent multiline draft.
	if s == nil {
		return
	}
	p := a.project
	if p == nil || s != &p.science {
		return
	}
	server := a.consoleArkService(p)
	m, editor := &s.panels.suggestions, s.panels.editor
	a.requestRFieldSignature(p, server, m, editor, trigger, func() bool {
		return a.consoleArkService(p) == server && !s.panels.search.open && s.panels.editor == editor && s.panels.prompt.Text() == editor.String()
	})
	a.bindConsoleDebugFrame(p)
}

func (a *App) requestRFieldSignature(p *project, server *pluginServer, m *scienceConsoleSuggestions, editor *text.Editor, trigger string, current func() bool) {
	kind := 1 // Invoked
	switch trigger {
	case "":
	case "(", ",":
		kind = 2 // TriggerCharacter
	case " ":
		kind = 3 // ContentChange
	default:
		return
	}
	m.close()
	if server == nil || editor == nil || editor.CompositionActive() || editor.Selection().Start != editor.Selection().End {
		return
	}
	draft := editor.String()
	runeCaret := editor.Caret()
	caret := editor.ByteOffset(runeCaret)
	if len(draft) > 16<<10 || caret < 0 || caret > len(draft) || !utf8.ValidString(draft) || strings.ContainsAny(draft, "\r\x00") ||
		(caret < len(draft) && !utf8.RuneStart(draft[caret])) {
		return
	}
	id := consoleArkPrefix + strconv.FormatUint(consoleArkSequence.Add(1), 10)
	r := &scienceConsoleArk{
		server: server, id: id, uri: "untitled:" + id + ".R",
		reply: make(chan core.BackendEvent, 1),
	}
	m.bindArkRequest(r, draft, runeCaret)
	m.signature.pending = r
	sigCtx := a.buildSignatureHelpContext(kind, trigger, kind == 3, nil)
	plugins, trust := a.plugins, p.trust.revision
	r.cancel = a.background(p, 7*time.Second, func(ctx context.Context) func(*App) {
		help := r.signature(ctx, plugins, draft, caret, sigCtx, func() bool {
			return p.trust.allowed() && a.isCurrentPluginServer(scienceArkID, server) && server.isReady()
		})
		details, ok := consoleSignatureText(help)
		return func(a *App) {
			if m.signature.pending != r {
				return
			}
			m.signature.pending = nil
			if !ok || p.trust.revision != trust || !current() || !r.fresh(m, editor, editor.String()) {
				return
			}
			m.signature.shown = true
			m.signature.consoleSignatureDetails = details
			m.signature.draft = r.draft
			m.signature.caret = r.caret
		}
	})
}

// requestSelectedCandidateSignature asks the attached service for the
// signature of the selected function candidate. Completion notes stay as the
// service sent them. A missing answer does not fall back to the static
// formals table, and the question is not repeated for that candidate.
func (a *App) requestSelectedCandidateSignature(s *scienceState) {
	if s == nil || a.project == nil || s != &a.project.science || a.consoleArkService(a.project) == nil {
		return
	}
	m := &s.panels.suggestions
	if !m.open {
		return
	}
	index := m.selectedSuggestion()
	if index >= len(m.edits.Items) {
		return
	}
	name, ok := consoleCandidateFunction(m.edits.Items[index])
	if !ok {
		if m.signature.shown || m.signature.pending != nil {
			m.clearSignature()
		}
		return
	}
	if m.signature.miss == name {
		return
	}
	if m.signature.candidate == name && (m.signature.shown || m.signature.pending != nil) {
		return
	}
	a.requestCandidateSignature(s, name)
}

// requestCandidateSignature reads signatureHelp for name+"(" without closing
// the completion list or changing the draft. The usage and short help come
// only from that answer.
func (a *App) requestCandidateSignature(s *scienceState, name string) {
	p := a.project
	if p == nil || s != &p.science || name == "" {
		return
	}
	server := a.consoleArkService(p)
	m, editor := &s.panels.suggestions, s.panels.editor
	if server == nil || editor == nil || !m.open || !m.matches(editor) {
		return
	}
	call := name + "("
	if len(call) > 16<<10 || strings.ContainsAny(call, "\r\x00") {
		return
	}
	m.clearSignature()
	draft := editor.String()
	runeCaret := editor.Caret()
	id := consoleArkPrefix + strconv.FormatUint(consoleArkSequence.Add(1), 10)
	r := &scienceConsoleArk{
		server: server, id: id, uri: "untitled:" + id + ".R",
		reply: make(chan core.BackendEvent, 1),
	}
	m.bindArkRequest(r, draft, runeCaret)
	m.signature.pending = r
	m.signature.candidate = name
	sigCtx := a.buildSignatureHelpContext(1, "", false, nil)
	plugins, trust := a.plugins, p.trust.revision
	r.cancel = a.background(p, 7*time.Second, func(ctx context.Context) func(*App) {
		help := r.signature(ctx, plugins, call, len(call), sigCtx, func() bool {
			return p.trust.allowed() && a.isCurrentPluginServer(scienceArkID, server) && server.isReady()
		})
		details, ok := consoleSignatureText(help)
		return func(a *App) {
			if m.signature.pending != r {
				return
			}
			m.signature.pending = nil
			editor := s.panels.editor
			fresh := r.fresh(m, editor, s.panels.prompt.Text())
			selected, _ := selectedCandidateFunction(m)
			stale := !fresh || !ok || selected != name || p.trust.revision != trust || a.consoleArkService(p) != server ||
				s.panels.search.open || !m.open || !m.matches(editor)
			if stale {
				if fresh && !ok && selected == name && m.open && m.matches(editor) {
					m.signature.miss = name
				}
				m.signature.candidate = ""
				return
			}
			m.signature.shown = true
			m.signature.consoleSignatureDetails = details
			m.signature.candidate = name
			m.signature.draft = r.draft
			m.signature.caret = r.caret
		}
	})
}

func selectedCandidateFunction(m *scienceConsoleSuggestions) (string, bool) {
	if m == nil || !m.open {
		return "", false
	}
	index := m.selectedSuggestion()
	if index >= len(m.edits.Items) {
		return "", false
	}
	return consoleCandidateFunction(m.edits.Items[index])
}

func (r *scienceConsoleArk) complete(ctx context.Context, plugins *pluginservice.Service, draft string, caret int, allowed func() bool) []core.PluginSemanticCompletionItem {
	document, point := integrations.ConsoleArkCompletionDocument(draft, caret)
	event, ok := r.exchange(ctx, plugins, document, point, allowed, pluginSemanticCompletion, completionTriggerContext(), nil)
	if !ok {
		return nil
	}
	items, _, err := core.PluginSemanticCompletions(event)
	if err != nil {
		return nil
	}
	return items[:min(len(items), 8192)]
}

// Ark 0.1.252 loses the active call at trailing whitespace in an unfinished
// argument list. Close just that call in the temporary document, after the
// caret. The editor and the request's freshness check keep the exact draft.
func consoleSignatureDocument(draft string, caret int) string {
	if caret != len(draft) || len(draft) >= 16<<10 || !strings.HasSuffix(draft, " ") {
		return draft
	}
	last := strings.TrimRight(draft, " \t")
	if !strings.HasSuffix(last, "(") && !strings.HasSuffix(last, ",") && !strings.HasSuffix(last, "=") {
		return draft
	}
	var scanner rcode.Scanner
	for line := range strings.SplitSeq(draft, "\n") {
		scanner.Scan(line)
	}
	if scanner.TopLevel() || scanner.InLiteral() || scanner.Comment() >= 0 || scanner.Invalid() {
		return draft
	}
	scanner.Scan(")")
	if scanner.Invalid() || scanner.Incomplete() {
		return draft
	}
	return draft + ")"
}

func (r *scienceConsoleArk) signature(ctx context.Context, plugins *pluginservice.Service, draft string, caret int, sigCtx json.RawMessage, allowed func() bool) *core.PluginSemanticSignatureHelp {
	document := consoleSignatureDocument(draft, caret)
	event, ok := r.exchange(ctx, plugins, document, caret, allowed, string(pluginSemanticSignatureHelp), nil, sigCtx)
	if !ok {
		return nil
	}
	help, err := core.PluginSemanticSignatureHelpFromEvent(event)
	// An unreadable answer is not a signature. The console does not invent one.
	if err != nil || help == nil || len(help.Signatures) == 0 {
		return nil
	}
	return help
}

func (r *scienceConsoleArk) exchange(ctx context.Context, plugins *pluginservice.Service, draft string, caret int, allowed func() bool, operation string, completion, signature json.RawMessage) (core.BackendEvent, bool) {
	if ctx.Err() != nil || !allowed() {
		return core.BackendEvent{}, false
	}
	session := r.server.session
	docs := session.Documents
	// Even when the user types during didOpen, collect its identity so
	// the corresponding didClose is sent. Never save the buffer.
	openCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	uri, err := docs.Open(openCtx, pluginlsp.Document{URI: r.uri, LanguageID: "r", Text: draft})
	finish()
	if err != nil {
		return core.BackendEvent{}, false
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		// log-exempt: 会话可能已终止。控制台临时文档关闭失败时不记录输入内容。
		_ = docs.Close(closeCtx, uri)
	}()
	if uri != r.uri || ctx.Err() != nil || !allowed() {
		return core.BackendEvent{}, false
	}
	before := draft[:caret]
	position := core.PluginDocumentPosition{Line: strings.Count(before, "\n"), UTF16Column: utf16Length(before[strings.LastIndexByte(before, '\n')+1:])}
	op, err := plugins.RequestLanguageSession(ctx, session, core.PluginSemanticRequest{
		Operation: operation, OperationID: r.id, URI: uri, Position: &position,
		CompletionContext: completion, SignatureHelpContext: signature,
	})
	if err != nil || op != r.id {
		return core.BackendEvent{}, false
	}
	select {
	case event := <-r.reply:
		if ctx.Err() != nil || len(event.Result) > 8<<20 || len(event.Error) != 0 && string(event.Error) != "null" {
			return core.BackendEvent{}, false
		}
		return event, true
	case <-ctx.Done():
		cancelCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		// log-exempt: 过期请求已从控制台移除，会话退出时无须再报告取消失败。
		_ = plugins.CancelLanguageOperation(cancelCtx, session, op)
		return core.BackendEvent{}, false
	}
}
