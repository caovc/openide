package workbench

import (
	"testing"

	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/textview"
)

func TestScienceRShortcutsConsole(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	v.remember("summary(iris)")
	h.typeText("结果")
	scienceConsoleChord(t, h, gfx.ModifierAlt, '-')
	h.typeText("iris ")
	scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'm')
	if got := v.prompt.Text(); got != "结果 <- iris |> " {
		t.Fatalf("assignment or pipe spacing: %q", got)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if got := v.prompt.Text(); got != "结果 <- iris " {
		t.Fatalf("undo did not isolate the pipe: %q", got)
	}
	h.app.settings.UseMagrittrPipe = true
	scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'm')
	const draft = "结果 <- iris %>% "
	s.console, s.log = "> 1 + 1\n[1] 2\n", "startup"
	v.console.sync(s.console, "")
	v.console.code = &scienceCodeIndex{}
	v.console.view.Selection.SelectAll(v.console.lines)
	scienceConsoleChord(t, h, gfx.ModifierControl, 'l')
	if s.console != "" || v.console.source != "" || v.console.lines != nil || v.console.code != nil {
		t.Fatal("cleared console kept output or syntax spans")
	}
	if got := v.prompt.Text(); got != draft || s.log != "" || len(v.history) != 1 || s.client != nil {
		t.Fatalf("clear retained diagnostics or changed the draft, history or interpreter: %q", got)
	}
	s.console = "second result\n"
	h.redraw()
	point, ok := v.console.view.PointOf(textview.Point{Line: 0, Byte: 1})
	if !ok {
		t.Fatal("console text was not visible")
	}
	h.click(point)
	scienceConsoleChord(t, h, ui.Primary, 'l')
	if s.console != "" || v.prompt.Text() != draft {
		t.Fatal("clear with output focused changed the draft or left the transcript")
	}
}

func TestScienceRShortcutsEditor(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a := h.app
	const file = "结果 = 数据\n"
	d := openAgentContextFile(t, h, "analysis.R", file)
	a.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	if !d.view.SetSelection(len("结果 ="), len("结果 ")) {
		t.Fatal("failed to select an operator after a UTF-8 identifier")
	}
	scienceConsoleChord(t, h, gfx.ModifierAlt, '-')
	if got := documentText(d); got != "结果 <- 数据\n" {
		t.Fatalf("assignment did not replace selection: %q", got)
	}
	scienceConsoleChord(t, h, ui.Primary, 'z')
	if got := documentText(d); got != file {
		t.Fatalf("undo lost the original operator: %q", got)
	}
	d.view.SetSelection(len(file)-1, len(file)-1)
	a.settings.UseMagrittrPipe = true
	scienceConsoleChord(t, h, ui.Primary|ui.Shift, 'm')
	const want = "结果 = 数据 %>% \n"
	if got := documentText(d); got != want {
		t.Fatalf("configured pipe inserted as %q", got)
	}
	s.console = "last result\n"
	scienceConsoleChord(t, h, gfx.ModifierControl, 'l')
	if s.console != "" || documentText(d) != want || !d.view.Owns(h.driver.Snapshot().Focused) || s.client != nil {
		t.Fatal("editor clear changed the script, started a session or moved focus")
	}
	d.view.SetReadOnly(true)
	if a.scienceKey(gfx.KeyEvent{Target: h.driver.Snapshot().Focused, Modifiers: gfx.ModifierAlt, Text: "-"}).Handled || documentText(d) != want {
		t.Fatal("edited a read-only script")
	}
}

func TestScienceRShortcutsScope(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := &s.panels
	s.console = "untouched"
	check := func(target gfx.ID) {
		t.Helper()
		for _, event := range []gfx.KeyEvent{
			{Target: target, Modifiers: gfx.ModifierControl, Text: "l"},
			{Target: target, Modifiers: gfx.ModifierAlt, Text: "-"},
			{Target: target, Modifiers: ui.Primary | ui.Shift, Text: "M"},
		} {
			if h.app.scienceKey(event).Handled {
				t.Fatalf("R shortcut handled outside its scope: %+v", event)
			}
		}
	}
	v.remember("summary(iris)")
	scienceConsoleChord(t, h, gfx.ModifierControl, 'r')
	if !v.search.open || v.search.id.IsZero() {
		t.Fatal("console history search did not open")
	}
	check(v.search.id)
	h.key(gfx.KeyEscape)
	h.settleChain()
	s.provider = &integrations.SAS
	check(v.fieldID)
	s.provider = &integrations.R
	if err := h.driver.Compose("中文"); err != nil {
		t.Fatal(err)
	}
	check(v.fieldID)
	h.key(gfx.KeyEnter)
	d := openAgentContextFile(t, h, "analysis.py", "print(123)")
	h.app.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	check(h.driver.Snapshot().Focused)
	if s.console != "untouched" || v.prompt.Text() != "中文" || documentText(d) != "print(123)" {
		t.Fatal("the shortcuts modified a different language or an IME composition")
	}
}
