package workbench

import (
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestDebugRConsoleSuggestions(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, p := h.app, h.app.project
	d, s := &p.debug, &p.science
	v, m := &s.panels, &s.panels.suggestions
	session := pausedConsoleDebugger(t, h)
	debugLocalFixture(d)
	if a.consoleArkService(p) != server {
		t.Fatal("the independent debugger captured the ordinary console")
	}
	s.debugging, s.busy = session, true
	session.console = &scienceDebugConsole{client: s.client, generation: s.rGeneration, trust: p.trust.revision}
	t.Cleanup(func() { s.debugging, s.busy = nil, false })
	s.objects = []datasession.Object{{Name: "localA", Summary: "stale global"}, {Name: "localGlobal"}}
	scope := d.vars.scopes[0]
	scope.expanded = true
	scope.container.nodes = append(scope.container.nodes, &debugVarNode{name: "sales", typeName: "<data.frame>", depth: 1, parentRef: scope.ref, ref: 18, expanded: true,
		container: &debugVarContainer{ref: 18, complete: true, nodes: []*debugVarNode{
			{name: "gross", typeName: "<double>", depth: 2, parentRef: 18},
			{name: "grossActive", typeName: "<active binding>", depth: 2, parentRef: 18},
		}},
	})
	suggest := func(code string) {
		t.Helper()
		v.prompt.SetText(code)
		a.manualScienceSuggestions(s)
		if m.ark != nil || m.signature.pending != nil || a.consoleArkService(p) != nil || len(k.requests) != 0 {
			t.Fatal("a caller requested the top frame's completions or signature")
		}
	}
	suggest("local")
	items := m.edits.Items
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.session.frameButton", map[string]string{"number": "2"})
	if !m.current(v.editor) || len(items) != 2 || items[0].Label != "localA" || items[1].Label != "localB" || items[0].Source != label || items[1].Insert != "localB" {
		t.Fatalf("wrong scope or generated a call: %+v", items)
	}
	if got := consoleSnapshotPreviewFor(a.language(), s, items, 0); got.value != "" {
		t.Fatalf("a global of the same name supplied the local preview: %+v", got)
	}
	suggest("sales$gr")
	if !m.current(v.editor) || len(m.edits.Items) != 1 || m.edits.Items[0].Label != "gross" || !strings.HasPrefix(m.edits.Items[0].Source, label) {
		t.Fatalf("wrong field suggestions: %+v", m.edits.Items)
	}
	d.vars.version++
	a.pickConsoleSuggestion(s, 0)
	if v.prompt.Text() != "sales$gr" {
		t.Fatal("a late click inserted a field from the previous tree")
	}
	suggest("mea")
	if !m.current(v.editor) || m.edits.Items[0].Label != "mean()" {
		t.Fatalf("missing static function: %+v", m.edits.Items)
	}
	d.vars.frame = 0
	a.pickConsoleSuggestion(s, 0)
	if v.prompt.Text() != "mea" {
		t.Fatal("a late click survived the change of frame")
	}
	request := func() core.PluginSemanticRequest {
		t.Helper()
		select {
		case req := <-k.requests:
			return req
		case <-time.After(3 * time.Second):
			t.Fatal("missing request in top frame")
		}
		return core.PluginSemanticRequest{}
	}
	a.manualScienceSuggestions(s)
	req := request()
	d.vars.selection++
	a.applyPluginSemanticEvent(server, core.BackendEvent{URI: req.URI, Method: pluginMethodCompletion, OperationID: req.OperationID, Result: completionResult(t, core.PluginSemanticCompletionItem{Label: "measure"})})
	h.await("dismiss the old completion", func() bool { return m.ark == nil })
	if m.open || len(m.edits.Items) > 0 {
		t.Fatal("a stale completion survived reselection")
	}
	v.prompt.SetText("mean(")
	a.requestConsoleSignature(s, "(")
	req = request()
	d.vars.selection++
	a.applyPluginSemanticEvent(server, core.BackendEvent{URI: req.URI, Method: pluginMethodSignatureHelp, OperationID: req.OperationID, Result: []byte("{\"signatureHelp\":{\"signatures\":[{\"label\":\"mean(old)\"}]}}")})
	h.await("dismiss the old signature", func() bool { return m.signature.pending == nil })
	if m.signature.shown {
		t.Fatal("a stale signature survived reselection")
	}
	d.state = "running"
	suggest("local")
	if m.open {
		t.Fatal("the running script exposed a pre-debug snapshot")
	}
}
