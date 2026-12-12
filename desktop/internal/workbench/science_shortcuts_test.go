package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/editor/rope"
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

func TestScienceHelpEditorTarget(t *testing.T) {
	cases := []struct {
		src        string
		caret      int
		pkg, topic string
		ok         bool
	}{
		{"stats::median", 0, "stats", "median", true},
		{"stats::median", 5, "stats", "median", true},
		{"stats::median", 7, "stats", "median", true},
		{"stats::median", len("stats::median"), "stats", "median", true},
		{"stats:::median", 5, "stats", "median", true},
		{"stats:::median", 8, "stats", "median", true},
		{"filter(x)", 0, "", "filter", true},
		{"median(", len("median"), "", "median", true},
		{"x <- filter", len("x <- "), "", "filter", true},
		{"a + b", 2, "", "+", true},
		{"a + b", 1, "", "a", true},
		{"predict.lm", 0, "", "predict.lm", true},
		{"`median<-`", 1, "", "median<-", true},
		{"stats::`names<-`", 8, "stats", "names<-", true},
		{"x %in% y", 3, "", "%in%", true},
		{"x %% y", 2, "", "%%", true},
		{"names<-", 0, "", "names", true},
		{"names<-", 5, "", "names<-", true},
		{"base::names<-", 0, "base", "names<-", true},
		{"base::names<-", 6, "base", "names", true},
		{"base::names<-", 11, "base", "names<-", true},
		{"base::::", 4, "base", "::", true},
		{"df$median", 2, "", "$", true},
		{"df$median", 3, "", "median", true},
		{".Machine", 0, "", ".Machine", true},
		{"# median", 2, "", "median", true},
		{"均值", 0, "", "均值", true},
		{"", 0, "", "", false},
		{"   ", 1, "", "", false},
		{"123", 0, "", "", false},
		{".2", 0, "", "", false},
	}
	for _, tc := range cases {
		req, ok := scienceHelpEditorRequest(rope.New([]byte(tc.src)), tc.caret)
		if ok != tc.ok || ok && (req.Op != "help" || req.Name != tc.pkg || req.Query != tc.topic || req.Code != "") {
			t.Fatalf("%q at %d: ok=%v request=%+v", tc.src, tc.caret, ok, req)
		}
	}
	long := strings.Repeat("a", 600) + "median"
	if _, ok := scienceHelpEditorRequest(rope.New([]byte(long)), 600); ok {
		t.Fatal("a name cut by the caret window was treated as a help topic")
	}
	spaced := strings.Repeat(" ", 400) + "stats::median"
	req, ok := scienceHelpEditorRequest(rope.New([]byte(spaced)), strings.LastIndex(spaced, "median"))
	if !ok || req.Name != "stats" || req.Query != "median" || req.Code != "" {
		t.Fatalf("qualified name on a long line: %+v %v", req, ok)
	}
	two := "keep\nstats::sd"
	req, ok = scienceHelpEditorRequest(rope.New([]byte(two)), strings.Index(two, "sd"))
	if !ok || req.Name != "stats" || req.Query != "sd" {
		t.Fatalf("second line: %+v %v", req, ok)
	}
}

func TestScienceHelpEditorF1(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	const file = "值  <- stats::median(x)\nstats:::median(y)\nfilter(x)\n"
	d := openAgentContextFile(t, h, "analysis.R", file)
	a := h.app
	a.focusDocument(d.id)
	h.settleChain()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	const draft = "结果 <- iris"
	s.panels.prompt.SetText(draft)
	s.console = "untouched\n"
	p := a.project
	p.trust.codeAllowed.Store(false)
	move := func(at int) {
		t.Helper()
		if !d.view.SetSelection(at, at) {
			t.Fatal("could not place the caret")
		}
	}
	unchanged := func() {
		t.Helper()
		if documentText(d) != file || s.panels.prompt.Text() != draft || s.console != "untouched\n" ||
			len(s.panels.history) != 0 || s.client != nil {
			t.Fatal("F1 executed an example or changed the script, draft or console")
		}
	}
	// Reject paths run before the lookup, so a trust prompt cannot take the keyboard.
	move(strings.Index(file, " <-"))
	h.key(gfx.KeyF1)
	h.settle()
	unchanged()
	if s.panels.topic != "" || p.trust.asking {
		t.Fatalf("F1 on a space requested %q, asking=%v", s.panels.topic, p.trust.asking)
	}
	s.busy = true
	move(strings.Index(file, "median"))
	h.key(gfx.KeyF1)
	h.settle()
	unchanged()
	if s.panels.topic != "" || p.trust.asking {
		t.Fatal("a busy session still requested help")
	}
	s.busy = false
	py := openAgentContextFile(t, h, "analysis.py", "print(123)\n")
	a.focusDocument(py.id)
	h.settle()
	awaitDocumentState(t, h, func() bool { return py.view.Owns(h.driver.Snapshot().Focused) })
	h.key(gfx.KeyF1)
	h.settle()
	if s.panels.topic != "" || documentText(py) != "print(123)\n" || s.client != nil || p.trust.asking {
		t.Fatal("F1 in another language requested R help or edited the file")
	}
	// focusDocument only names the keyboard target. The R file is behind the
	// Python tab until it is shown again, so the binding has nothing to focus.
	a.selectDocument(p, d.id)
	h.redraw()
	awaitDocumentState(t, h, func() bool { return d.view.Owns(h.driver.Snapshot().Focused) })
	s.provider = &integrations.SAS
	move(strings.Index(file, "median"))
	h.key(gfx.KeyF1)
	h.settle()
	unchanged()
	if s.panels.topic != "" || p.trust.asking {
		t.Fatal("F1 sent R help to another session")
	}
	s.provider = nil
	d.view.SetReadOnly(true)
	move(strings.Index(file, "stats::median"))
	h.key(gfx.KeyF1)
	h.settle()
	if documentText(d) != file || s.panels.prompt.Text() != draft || s.console != "untouched\n" ||
		len(s.panels.history) != 0 || s.client != nil || s.panels.topic != "stats::median" ||
		!p.trust.asking || !a.chrome.isOpen(catalogIndex[itemScienceHelp]) {
		t.Fatalf("read-only F1 topic=%q asking=%v help=%v", s.panels.topic, p.trust.asking, a.chrome.isOpen(catalogIndex[itemScienceHelp]))
	}
}
