package workbench

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/pluginlsp"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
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
type scienceConsoleArk struct {
	server  *pluginServer
	id, uri string
	cancel  context.CancelFunc
	reply   chan core.BackendEvent
}

func (a *App) receiveScienceConsoleArk(server *pluginServer, event core.BackendEvent) bool {
	if !strings.HasPrefix(event.OperationID, consoleArkPrefix) && !scienceConsoleArkURI(event.URI) {
		return false
	}
	if a.project != nil {
		r := a.project.science.panels.suggestions.ark
		if r != nil && r.server == server && event.OperationID == r.id && event.Method == pluginMethodCompletion &&
			(event.URI == "" || event.URI == r.uri) {
			select {
			case r.reply <- event:
			default:
			}
		}
	}
	return true
}

func (a *App) scienceConsoleArkServer(p *project) *pluginServer {
	if p == nil || p != a.project || p.remote != nil || p.standalone || a.closingProject ||
		a.plugins == nil || !p.trust.allowed() || p.science.active() != &integrations.R ||
		p.scienceProfile() != &integrations.R || !a.chrome.isOpen(catalogIndex[itemScience]) {
		return nil
	}
	server, id := a.languageSyncServer("r")
	if id != scienceArkID || server == nil || server.project != p || server.session.PluginID != scienceArkID ||
		server.session.LanguageID != "r" || !server.isReady() {
		return nil
	}
	return server
}

// The local list is immediately usable. Only the explicit shortcut or button
// shares a draft with Ark. Ordinary typing and Tab stay local.
func (a *App) manualScienceSuggestions(s *scienceState) {
	s.suggest(true)
	m, p := &s.panels.suggestions, a.project
	if p == nil || s != &p.science || m.edits.End == 0 || len(m.draft) > 16<<10 ||
		!m.matches(s.panels.editor) || !utf8.ValidString(m.draft) || strings.ContainsAny(m.draft, "\r\x00") {
		return
	}
	server := a.scienceConsoleArkServer(p)
	if server == nil {
		return
	}
	draft, caret := m.draft, s.panels.editor.ByteOffset(m.caret)
	id := consoleArkPrefix + strconv.FormatUint(consoleArkSequence.Add(1), 10)
	r := &scienceConsoleArk{server: server, id: id, uri: "untitled:" + id + ".R", reply: make(chan core.BackendEvent, 1)}
	m.ark = r
	edits := m.edits
	edits.Items = slices.Clone(edits.Items)
	plugins, trust := a.plugins, p.trust.revision
	r.cancel = a.background(p, 7*time.Second, func(ctx context.Context) func(*App) {
		items := r.complete(ctx, plugins, draft, caret, func() bool {
			return p.trust.allowed() && a.isCurrentPluginServer(scienceArkID, server) && server.isReady()
		})
		before := len(edits.Items)
		for _, item := range items {
			if item.TextEdit != nil || len(item.AdditionalTextEdits) > 0 {
				continue
			}
			edits.AppendArk(draft, caret, item.Label, item.InsertText, item.Kind != nil && *item.Kind == 3)
		}
		return func(a *App) {
			if m.ark != r {
				return
			}
			m.ark = nil
			if len(edits.Items) == before || p.trust.revision != trust || a.scienceConsoleArkServer(p) != server ||
				s.panels.search.open || !m.matches(s.panels.editor) {
				return
			}
			if !m.open {
				m.list.Select(0)
				m.list.ScrollTo(0, ui.ListStart)
			}
			m.open, m.acceptEnter, m.edits = true, true, edits
		}
	})
}

func (r *scienceConsoleArk) complete(ctx context.Context, plugins *pluginservice.Service, draft string, caret int, allowed func() bool) []core.PluginSemanticCompletionItem {
	if ctx.Err() != nil || !allowed() {
		return nil
	}
	session := r.server.session
	docs := session.Documents
	// Even when the user types during didOpen, collect its identity so
	// the corresponding didClose is sent. Never save the buffer.
	openCtx, finish := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	uri, err := docs.Open(openCtx, pluginlsp.Document{URI: r.uri, LanguageID: "r", Text: draft})
	finish()
	if err != nil {
		return nil
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		// log-exempt: 会话可能已终止。控制台临时文档关闭失败时不记录输入内容。
		_ = docs.Close(closeCtx, uri)
	}()
	if uri != r.uri || ctx.Err() != nil || !allowed() {
		return nil
	}
	before := draft[:caret]
	position := core.PluginDocumentPosition{Line: strings.Count(before, "\n"), UTF16Column: utf16Length(before[strings.LastIndexByte(before, '\n')+1:])}
	op, err := plugins.RequestLanguageSession(ctx, session, core.PluginSemanticRequest{
		Operation: pluginSemanticCompletion, OperationID: r.id, URI: uri, Position: &position, CompletionContext: completionTriggerContext(),
	})
	if err != nil || op != r.id {
		return nil
	}
	select {
	case event := <-r.reply:
		if ctx.Err() != nil || len(event.Result) > 8<<20 || len(event.Error) != 0 && string(event.Error) != "null" {
			return nil
		}
		items, _, err := core.PluginSemanticCompletions(event)
		if err != nil {
			return nil
		}
		return items[:min(len(items), 8192)]
	case <-ctx.Done():
		cancelCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		// log-exempt: 过期请求已从控制台移除，会话退出时无须再报告取消失败。
		_ = plugins.CancelLanguageOperation(cancelCtx, session, op)
		return nil
	}
}
