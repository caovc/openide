package workbench

import (
	"reflect"
	"testing"

	"github.com/caovc/openide/integrations"
)

func TestDebugRCompletionPreview(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	scope := d.vars.scopes[0]
	scope.expanded = true
	node := scope.container.nodes[0]
	choices := &scienceConsoleSuggestions{open: true}
	choices.edits.Items = []integrations.ConsoleSuggestion{{Kind: integrations.ConsoleVariable}}
	item := &choices.edits.Items[0]
	for _, tc := range []struct{ name, kind, value, want string }{
		{"average", "<double>", "37.5", "average = 37.5"},
		{"计数", "<integer>", "-2L", "计数 = -2L"},
		{"valid", "<logical>", "FALSE", "valid = FALSE"},
		{"missing", "<logical>", "NA", "missing = NA"},
		{"api_token", "<integer>", "123L", ""},
		{"password", "<double>", "771", ""},
		{".hidden", "<integer>", "2L", ""},
		{"user", "<character>", "private text", ""},
		{"value", "<double>", "private text", ""},
		{"value", "<double>", "1, 2", ""},
		{"field", "<active binding>", "2", ""},
		{"field", "<promise>", "2", ""},
		{"field", "<call>", "2", ""},
		{"group", "<data.frame>", "<data.frame>", ""},
	} {
		node.name, node.typeName, node.value = tc.name, tc.kind, tc.value
		item.Label, item.Type, item.Source = tc.name, tc.kind, "Frame 2"
		if got := a.debugCompletionPreview(p, choices); got.value != tc.want {
			t.Errorf("wrong preview for %s/%s", tc.name, tc.kind)
		}
		row := a.debugCompletionRow(*item)
		icon, color := a.debugRTypeIcon(tc.kind)
		if !reflect.DeepEqual(row.icon, icon) || row.color != color || row.detail != "Frame 2 · "+debugRTypeName(tc.kind) {
			t.Errorf("completion drifted from the variable type for %s", tc.kind)
		}
	}
	node.name, node.typeName, node.value = "localA", "<double>", "12"
	item.Label, item.Type = node.name, node.typeName
	hide := func() {
		t.Helper()
		if got := a.debugCompletionPreview(p, choices); got != (consoleSnapshotPreview{}) {
			t.Fatal("an unavailable or stale value appeared")
		}
	}
	for _, flag := range []*bool{&scope.expanded, &scope.expensive, &scope.container.omittedDuplicate, &scope.container.complete, &scope.container.loading, &d.vars.loading, &p.trust.asking, &item.ReplaceSpan} {
		*flag = !*flag
		hide()
		*flag = !*flag
	}
	scope.container.nodes = append(scope.container.nodes, node)
	hide()
	scope.container.nodes = scope.container.nodes[:len(scope.container.nodes)-1]
	item.Kind = integrations.ConsoleColumn
	hide()
	item.Kind = integrations.ConsoleVariable
	choices.frameCurrent = func() bool { return false }
	hide()
	if len(k.inspections) != 0 {
		t.Fatal("a preview asked the debugger to evaluate a binding")
	}
}
