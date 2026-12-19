package workbench

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

func TestScienceOperatorContext(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, v := h.app, &s.panels
	before := a.settings.Keymap
	for _, key := range []keymap.Chord{{Modifiers: gfx.ModifierAlt, Char: '-'}, {Modifiers: ui.Primary | ui.Shift, Char: 'm'}} {
		event := gfx.KeyEvent{Target: v.fieldID, Modifiers: key.Modifiers, Text: string(key.Char)}
		for _, draft := range []string{"'# 结果", "x # text", "r\"---(alpha\nbeta", "x %part"} {
			v.prompt.SetText(draft)
			v.editor.MoveTo(utf8.RuneCountInString(draft), false)
			if a.scienceKey(event).Handled || v.prompt.Text() != draft {
				t.Fatalf("shortcut captured in %q", draft)
			}
		}
		v.prompt.SetText("x")
		v.editor.MoveTo(1, false)
		a.settings.Keymap = before.With("editor.find", []keymap.Chord{key})
		if a.scienceKey(event).Handled || v.prompt.Text() != "x" {
			t.Fatal("R shortcut took an assigned key")
		}
		a.settings.Keymap = before
	}
}

func TestScienceOperatorMultiCaret(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	const src = "甲=x\nb = 乙\n"
	d := openAgentContextFile(t, h, "multiple.R", src)
	h.app.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	selectAll := func() {
		t.Helper()
		at := strings.Index(documentText(d), "=")
		if !d.view.SetSelection(at+1, at) || !d.view.SelectAllOccurrences() || !d.view.HasExtraCarets() {
			t.Fatal("failed to create both selections")
		}
	}
	selectAll()
	scienceConsoleChord(t, h, gfx.ModifierAlt, '-')
	if got := documentText(d); got != "甲 <- x\nb <- 乙\n" || !d.view.HasExtraCarets() {
		t.Fatalf("different caret spacings %q", got)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if got := documentText(d); got != src {
		t.Fatalf("single undo gave %q", got)
	}
	const mixed = "甲 = 1\n# b = 乙\n"
	d = openAgentContextFile(t, h, "mixed.R", mixed)
	h.app.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	selectAll()
	if h.app.scienceKey(gfx.KeyEvent{Target: h.driver.Snapshot().Focused, Modifiers: ui.Primary | ui.Shift, Text: "M"}).Handled || documentText(d) != mixed || !d.view.HasExtraCarets() {
		t.Fatal("applied a partial edit to a mixed set of carets")
	}
}

func TestScienceOperatorMarkdown(t *testing.T) {
	const fence = "\x60\x60\x60"
	src := "---\ntitle: Text\n---\nProse\n" + fence + "{python}\npyvar\n" + fence + "\n" +
		fence + "{r setup}\n数据\n# note\n'open quote\n" + fence + "\n" +
		fence + "{r}\nx = 1\n" + fence + "\n" + fence + "{r, engine='sh'}\nother\n" + fence + "\n" +
		fence + "{r}\n#| child: script.R\nchildvar\n" + fence + "\n" +
		"<!--\n" + fence + "{r}\nhidden\n" + fence + "\n-->\n" + fence + "{r}\nunfinished"
	code := rope.New([]byte(src))
	at := func(key string) int {
		pos := strings.Index(src, key)
		if pos < 0 {
			t.Fatal(key)
		}
		return pos + len(key)
	}
	for _, key := range []string{"Text", "Prose", "pyvar", "setup", "note", "open quote", "other", "childvar", "hidden", "unfinished"} {
		if _, ok := scienceOperatorPaste(code, []int{at(key), at(key)}, "<-", true); ok {
			t.Errorf("accepted %s", key)
		}
	}
	x, y := at("数据"), at("x ")
	if got, ok := scienceOperatorPaste(code, []int{x, x, y, y + 1}, "|>", true); !ok || got != " |> \n|>" {
		t.Fatalf("two R chunks %q, ok %v", got, ok)
	}
	if _, ok := scienceOperatorPaste(code, []int{x, y}, "|>", true); ok {
		t.Fatal("selection crossed R fence")
	}
	raw := "x <- r\"--(" + strings.Repeat("x", 6000) + "\n中文\n)--\""
	if _, ok := scienceOperatorPaste(rope.New([]byte(raw)), []int{5000, 5000}, "<-", false); ok {
		t.Fatal("lost raw literal at a rope leaf")
	}
}

func TestScienceOperatorNotebook(t *testing.T) {
	h, _ := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.settings.DisableAutoSave = true
	_, d := openSyncDocumentText(t, h, p.root, "operators.ipynb", notebookExample)
	h.settleChain()
	v := d.rNotebook
	if v == nil || !v.selected() {
		t.Fatal("missing notebook")
	}
	press := func() bool {
		return a.scienceKey(gfx.KeyEvent{Target: v.fieldID, Modifiers: gfx.ModifierAlt, Text: "-"}).Handled
	}
	v.focus = true
	h.redraw()
	if press() {
		t.Fatal("R operator handled in Markdown")
	}
	v.showCell(a.language(), 1, true)
	h.redraw()
	v.editor.SetText("a # raw")
	v.editor.GetEditor().MoveTo(7, false)
	if press() || v.editor.Text() != "a # raw" {
		t.Fatal("captured key in a notebook comment")
	}
	v.editor.SetText("a")
	v.editor.GetEditor().MoveTo(1, false)
	if !press() || v.editor.Text() != "a <- " {
		t.Fatalf("code cell text %q", v.editor.Text())
	}
}
