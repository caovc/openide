package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editorview"
	"github.com/vivaui/viva/gfx"
)

func TestDebugRWatchSelectionUsesAnExactLocalLookup(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	const source = "localA + 1\nlocalA + 2\n"
	doc := openAgentContextFile(t, h, "watch.R", source)
	h.settleUntil("the initial script check", func() bool { return !doc.checking && !doc.checkPending })
	debugLocalFixture(d)
	d.frames[0].SourcePath, d.frames[0].Line = doc.path, 1
	d.activeSession().captureDebugScripts(p)
	local := d.vars.scopes[0].container.nodes[0]
	local.value, local.evaluateName = "41", "dangerous()"
	other := &debugWatchEntry{expression: "other()", value: "keep"}
	d.watch.entries = []*debugWatchEntry{other}
	d.watch.input = "unsent"
	openDebugRSelectionMenu(t, h, doc, 0, len("localA"), 0)
	shown, _ := a.selectedDebugCode(p)
	item := h.popupHit(h.shared("desktop.science.debug.watchSelection"))
	h.click(center(item))
	request := k.request(t, h, "evaluate")
	if request.Context != "watch" || request.Expression != debugRLocalWatch(a.language(), "localA") ||
		request.FrameID == nil || *request.FrameID != d.frames[0].ID || len(d.watch.entries) != 2 ||
		d.watch.entries[1].label != "localA" || d.section != debugSectionThreads {
		t.Fatal("the editor did not add one guarded watch in the paused frame")
	}
	deliverInspection(h, p, request, core.DebugOperationResult{Kind: "evaluate", Variable: &core.DebugVariable{Value: "41"}})
	a.watchScienceDebugSelection(p, scienceDebugMenuSelection{code: shown, local: local})
	h.settle()
	if d.watch.input != "unsent" || d.watch.evaluated != nil || d.watch.entries[0] != other ||
		other.value != "keep" || d.watch.entries[1].value != "41" || len(d.watch.entries) != 2 ||
		doc.view.SelectedText() != "localA" || len(k.inspections) != 0 {
		t.Fatal("the watch changed the draft or selection, reevaluated another watch or added a duplicate")
	}
}

func TestDebugRWatchSelectionRejectsUncertainBindings(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	const source = "localA + 1\nlocalA\nobj$localA\nlocalA()\n`净 额`\n"
	doc := openAgentContextFile(t, h, "watch.R", source)
	h.settleUntil("the initial script check", func() bool { return !doc.checking && !doc.checkPending })
	debugLocalFixture(d)
	d.activeSession().captureDebugScripts(p)
	d.frames[0].SourcePath = doc.path
	scope := d.vars.scopes[0].container
	local := scope.nodes[0]
	local.value = "41"
	target := func(line int64, offset, length int) scienceDebugMenuSelection {
		t.Helper()
		d.frames[0].Line = line
		doc.view.SetSelection(offset, offset+length)
		code, ok := a.selectedDebugCode(p)
		if !ok {
			t.Fatal("the test lost the R selection")
		}
		return scienceDebugMenuSelection{code: code, local: a.scienceDebugWatchTarget(p, code)}
	}
	for _, shown := range []scienceDebugMenuSelection{
		target(1, 0, len("localA + 1")), target(1, 0, 5), target(1, 0, len("localA + 1\nlocalA")),
		target(2, 0, 6), target(3, strings.Index(source, "$")+1, 6), target(4, strings.Index(source, "localA()"), 6),
	} {
		if shown.local != nil {
			t.Fatal("an expression, partial selection or nonlocal name was watchable")
		}
	}
	chinese := scope.nodes[2]
	chinese.typeName, chinese.value = "<double>", "42"
	if target(5, strings.Index(source, "`"), len("`净 额`")).local != chinese {
		t.Fatal("a direct backtick name was lost")
	}
	shown := target(1, 0, 6)
	if shown.local != local {
		t.Fatal("missing initial local")
	}
	for _, typ := range []string{"promise", "<active binding>", "<call>", "<symbol>", "<closure>"} {
		local.typeName = typ
		a.watchScienceDebugSelection(p, shown)
	}
	local.typeName = "<double>"
	scope.nodes = append(scope.nodes, local)
	a.watchScienceDebugSelection(p, shown)
	scope.nodes = scope.nodes[:len(scope.nodes)-1]
	replaced := *local
	scope.nodes[0] = &replaced
	a.watchScienceDebugSelection(p, shown)
	scope.nodes[0] = local
	p.trust.revision++
	a.watchScienceDebugSelection(p, shown)
	h.settle()
	if len(d.watch.entries) != 0 || len(k.inspections) != 0 {
		t.Fatal("a stale or unsafe editor menu submitted a watch")
	}
}

func TestDebugRHoverRecognizesOnlyDirectReferences(t *testing.T) {
	for _, tc := range []struct{ before, word, after, want string }{
		{"answer <- ", "value", " + 1", "value"},
		{"score(\"😀\", ", "净额", ")", "净额"},
		{"x <- ", "`净 额`", " * 3", "净 额"},
		{"x <- ", "TRUE", "", ""},
		{"x <- ", "`TRUE`", "", "TRUE"},
		{"x <- ", "NA", "", ""},
		{"x <- ", "`NA`", "", "NA"},
		{"x <- ", "NA_character_", "", ""},
		{"x <- ", "`NA_character_`", "", "NA_character_"},
		{"x <- ", "NULL", "", ""},
		{"x <- ", "`NULL`", "", "NULL"},
		{"x <- ", "break", "", ""},
		{"x <- ", "`break`", "", "break"},
		{"x <- ", "T", "", "T"},
		{"# ", "value", "", ""},
		{"x <- \"", "value", "\"", ""},
		{"x <- \"text\n", "value", "\"", ""},
		{"x <- r\"(\n", "value", ")\"", ""},
		{"x %", "value", "% y", ""},
		{"df $ ", "value", "", ""},
		{"df $ # detail\n ", "value", "", ""},
		{"obj@", "value", "", ""},
		{"stats::", "value", "", ""},
		{"", "value", "::test", ""},
		{"f(", "value", " = 1)", ""},
		{"", "value", "()", ""},
		{"quote(", "value", ")", ""},
		{"function(", "value", ") value", ""},
		{"a(); ", "value", "", ""},
		{strings.Repeat(" ", 4097), "value", "", ""},
		{"#" + strings.Repeat("x", 128<<10) + "\n", "value", "", ""},
	} {
		text := rope.FromString(tc.before + tc.word + tc.after)
		line := strings.Count(tc.before, "\n")
		start := utf16Length(tc.before[strings.LastIndexByte(tc.before, '\n')+1:])
		end := start + utf16Length(tc.word)
		name, lo, hi := scienceDebugHoverName(text, line, min(start+1, end-1))
		if name != tc.want || name != "" && (lo != start || hi != end) {
			t.Errorf("after %.32q on %q: got %q at %d..%d, want %q", tc.before, tc.word, name, lo, hi, tc.want)
		}
	}
}

func TestDebugRHoverReadsOnlyTheCurrentPausedLine(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	doc := openAgentContextFile(t, h, "hover.R", "localA + 2\nlocalA + 3\n")
	h.settleUntil("the initial script check", func() bool { return !doc.checking && !doc.checkPending })
	debugLocalFixture(d)
	d.vars.frame = 0
	d.frames[0].SourcePath, d.frames[0].Line = doc.path, 2
	d.activeSession().captureDebugScripts(p)
	scope := d.vars.scopes[0].container
	local := scope.nodes[0]
	local.value = "41\n[test](https://example.invalid)"
	show := func() bool { return a.showScienceDebugHover(p, doc, 1, 2, gfx.Rect{}, true) }
	if a.showScienceDebugHover(p, doc, 0, 2, gfx.Rect{}, true) {
		t.Fatal("a matching name on another line claimed the paused value")
	}
	for _, typ := range []string{"promise", "<active binding>", "<call>", "<symbol>", "<closure>"} {
		local.typeName = typ
		if show() {
			t.Fatalf("displayed %s as a loaded value", typ)
		}
	}
	local.typeName = "<double>"
	scope.nodes = append(scope.nodes, local)
	if show() {
		t.Fatal("ambiguous binding was shown")
	}
	scope.nodes = scope.nodes[:len(scope.nodes)-1]
	scope.complete = false
	if show() {
		t.Fatal("incomplete scope was shown")
	}
	scope.complete = true
	for _, change := range []string{"frame", "resume", "refresh", "trust", "edited"} {
		h.settleUntil("the current script check", func() bool { return !doc.checking && !doc.checkPending })
		if !show() {
			name, _, _ := scienceDebugHoverName(doc.view.TextSnapshot(), 1, 2)
			t.Fatalf("missing local hover before %s: document=%t frame=%t line=%d eligible=%t name=%q binding=%t",
				change, a.selectedEditorDocument() == doc, d.hasLocalFrame(), debugExecutionLine(d, doc.path),
				a.debugHoverAt(p, doc, 1), name, d.debugHoverBinding(name) != nil)
		}
		hover := &a.semantics.hover
		// ApplyEdit can synchronously clear the live hover. Keep the
		// displayed page to verify that its original guard also expires.
		page := hover.page
		if !strings.Contains(hover.contents, "inner()") || !strings.Contains(hover.contents, "localA = 41\\n") ||
			hover.start != 0 || hover.end != len("localA") || page == nil || page.debugCurrent == nil || !page.debugCurrent() {
			t.Fatal("lost the frame, plain value or source range")
		}
		switch change {
		case "frame":
			d.vars.frame = 1
		case "resume":
			d.resumeID = "continue"
		case "refresh":
			d.vars.version++
		case "trust":
			p.trust.revision++
		case "edited":
			if !doc.view.ApplyEdit(editorview.Edit{Text: "#"}, true) {
				t.Fatal("edit refused")
			}
		}
		if page.debugCurrent() {
			t.Fatalf("a local hover survived %s", change)
		}
		a.invalidator.Invalidate()
		h.settle()
		if hover.open || len(k.inspections) != 0 {
			t.Fatalf("a stale hover lingered or queried the adapter on %s", change)
		}
		d.vars.frame, d.resumeID = 0, ""
	}
}
