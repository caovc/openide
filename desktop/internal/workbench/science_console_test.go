package workbench

import (
	"fmt"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func scienceConsoleHarness(t *testing.T) (*harness, *scienceState) {
	t.Helper()
	h := newHarness(t, &testKernel{Client: core.NewClient()})
	h.open(t.TempDir())
	h.app.openToolWindow(itemScience)
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.input"))
	return h, &h.app.project.science
}

func scienceConsoleChord(t *testing.T, h *harness, modifiers gfx.Modifiers, key rune) {
	t.Helper()
	if ok, err := h.driver.ShortcutChord(modifiers, key); !ok || err != nil {
		t.Fatalf("chord %q handled=%v err=%v", key, ok, err)
	}
	h.settleChain()
}

func TestScienceConsoleKeyboardAndNativeUndo(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	s.objects = []datasession.Object{{Name: "flowers"}, {Name: "flowRate"}}
	h.typeText("结果 <- flo")
	h.popupHit("flowers")
	h.key(gfx.KeyDown)
	h.key(gfx.KeyTab)
	if got := v.prompt.Text(); got != "结果 <- flowRate" || v.suggestions.open {
		t.Fatalf("inserted %q, popup=%v", got, v.suggestions.open)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if v.prompt.Text() != "结果 <- flo" || v.suggestions.open {
		t.Fatal("undo must restore just the typed prefix")
	}
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	h.popupHit("flowers")
	h.key(gfx.KeyEscape)
	h.redraw()
	if v.suggestions.open || v.prompt.Text() != "结果 <- flo" {
		t.Fatal("dismissal changed the draft or reopened")
	}
	h.typeText(" + mea")
	if err := h.driver.Key(gfx.KeySpace, gfx.ModifierControl); err != nil {
		t.Fatal(err)
	}
	h.popupHit("mean()")
	h.key(gfx.KeyEnter)
	h.typeText("x")
	if got := v.prompt.Text(); got != "结果 <- flo + mean(x)" || len(v.history) != 0 || s.client != nil {
		t.Fatalf("function acceptance executed or misplaced the cursor: %q", got)
	}
}

func TestScienceConsoleColumnsAndMouse(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	s.tables.open = map[string]*scienceTableTab{
		"flowers": {member: "flowers", page: &datasession.Table{Name: "flowers", Columns: []datasession.Column{
			{Name: "Sepal.Length", Type: "numeric"}, {Name: "Species name", Type: "factor"},
		}}},
		"iris":    {member: "iris", page: &datasession.Table{Name: "iris", Columns: []datasession.Column{{Name: "Species"}}}},
		"preview": {member: "preview", page: &datasession.Table{Name: "other", PreviewID: "42", Columns: []datasession.Column{{Name: "preview"}}}},
	}
	s.tables.recent = s.tables.open["preview"]
	v := &s.panels
	h.typeText("head(flowers$")
	h.settleChain()
	h.click(center(h.popupHit("Species name")))
	h.settleChain()
	h.typeText(")")
	if v.prompt.Text() != "head(flowers$`Species name`)" || s.client != nil {
		t.Fatalf("click did not insert a single quoted name into the draft: %q", v.prompt.Text())
	}
	h.typeText(" + other$")
	if v.suggestions.open {
		t.Fatal("columns from an unrelated table")
	}
	h.typeText("x + iris$")
	h.popupHit("Species")
}

func TestScienceConsoleHistorySearchRecallAndInsert(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	v.remember("mean(iris$Sepal.Width)")
	for i := range 30 {
		v.remember(fmt.Sprintf("print(%d)", i))
	}
	v.remember("print(iris)")
	h.typeText("plot(x)")
	if err := h.driver.SelectText(5, 6); err != nil {
		t.Fatal(err)
	}
	scienceConsoleChord(t, h, gfx.ModifierControl, 'r')
	h.typeText("IRIS")
	h.popupHit("mean(iris$Sepal.Width)")
	h.key(gfx.KeyDown)
	h.key(gfx.KeyTab)
	h.settleChain()
	if got := v.prompt.Text(); got != "plot(mean(iris$Sepal.Width))" || v.search.open {
		t.Fatalf("insert into selection: %q", got)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if got := v.prompt.Text(); got != "plot(x)" {
		t.Fatalf("undo history insert: %q", got)
	}
	h.clickLabeled(h.shared("desktop.science.panels.history"))
	h.settleChain()
	h.typeText("iris")
	h.key(gfx.KeyEnter)
	h.settleChain()
	if got := v.prompt.Text(); got != "print(iris)" || v.search.open || s.client != nil {
		t.Fatalf("recall should only replace draft: %q", got)
	}
	h.key(gfx.KeyDown)
	if got := v.prompt.Text(); got != "plot(x)" {
		t.Fatalf("lost draft: %q", got)
	}
	scienceConsoleChord(t, h, gfx.ModifierControl, 'r')
	h.typeText("missing")
	h.key(gfx.KeyEnter)
	if !v.search.open || v.prompt.Text() != "plot(x)" {
		t.Fatal("Enter on an empty result must leave the search and draft intact")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	h.typeText("y")
	if v.search.open || !strings.Contains(v.prompt.Text(), "y") {
		t.Fatal("Escape did not return focus to the console")
	}
}

func TestScienceConsoleIMEAndScope(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	s.objects = []datasession.Object{{Name: "数字向量"}}
	h.typeText("me")
	h.popupHit("mean()")
	if result := h.app.scienceConsoleKey(gfx.KeyEvent{Target: v.suggestions.list.RowID(0), Key: gfx.KeyTab}); result.Handled {
		t.Fatal("console consumed a key outside its input")
	}
	if err := h.driver.Compose("数"); err != nil {
		t.Fatal(err)
	}
	h.redraw()
	if v.suggestions.open || !v.editor.CompositionActive() {
		t.Fatal("completion must yield to the input method")
	}
	for _, key := range []gfx.Key{gfx.KeyEnter, gfx.KeyTab, gfx.KeyUp, gfx.KeyEscape} {
		if result := h.app.scienceConsoleKey(gfx.KeyEvent{Target: v.fieldID, Key: key}); result.Handled {
			t.Fatalf("console intercepted key %v during composition", key)
		}
	}
	h.key(gfx.KeyEnter)
	if v.prompt.Text() != "me数" || s.client != nil {
		t.Fatal("composition commit triggered a submission")
	}
	h.typeText(" + 数字")
	h.popupHit("数字向量")
	h.key(gfx.KeyTab)
	if v.prompt.Text() != "me数 + 数字向量" {
		t.Fatalf("committed identifier: %q", v.prompt.Text())
	}
}

func TestScienceConsoleTranscriptUpdates(t *testing.T) {
	var out scienceTranscript
	out.sync("one\r\n\n", "")
	out.view.Selection.SelectAll(out.lines)
	rev := out.revision
	out.sync("one\r\n\n", "")
	if out.revision != rev {
		t.Fatal("repaint reindexed an unchanged transcript")
	}
	out.sync("one\r\n\n列\tok\n", "")
	if got := out.view.Selection.Text(out.lines); got != "one\n" {
		t.Fatalf("append moved selection: %q", got)
	}
	if out.widest != 6 || strings.Join(out.lines, "|") != "one||列\tok" {
		t.Fatalf("incorrect delta width or line endings: %q (%d)", out.lines, out.widest)
	}
	out.sync(out.source, "ok")
	if out.view.Selection.Has(out.lines) || len(out.lines) != 1 {
		t.Fatal("a filter change must clear the old selection")
	}
	out.sync(out.source+"ignored\nOK!\n", "ok")
	if strings.Join(out.lines, "|") != "列\tok|OK!" {
		t.Fatalf("a filtered append lost or duplicated a row: %q", out.lines)
	}
	out.sync("x", "")
	out.sync("xy\nz", "")
	if out.widest != 2 || strings.Join(out.lines, "|") != "xy|z" {
		t.Fatalf("partial final line was not rejoined: %q", out.lines)
	}
	out.sync("", "")
	if out.widest != 0 || out.lines != nil || out.source != "" {
		t.Fatal("cleared output retained text or horizontal extent")
	}
}
