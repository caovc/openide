package workbench

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestDebugROutputPreview(t *testing.T) {
	const marked = "  1\t\x1b[31m中\a  \r"
	if got := debugROutputText(marked, 0); got != "  1\t\\x1b[31m中\\a  " {
		t.Fatalf("unsafe or changed output %q", got)
	}
	prefix := strings.Repeat("深", debugRLinePreview)
	line := prefix + strings.Repeat("1", 1<<20)
	if got := debugROutputText(line, debugRLinePreview); got != prefix+"…" || debugROutputText(line, 0) != line {
		t.Fatal("truncated the clipboard line instead of just its preview")
	}
}

func TestDebugROutputCopyLimit(t *testing.T) {
	lines := []string{"a\t\r", "中\x1b\a\r", "\u2066"}
	want := len("a\t\n中\\x1b\\a\n\\u2066")
	if !debugROutputFits(lines, want) || debugROutputFits(lines, want-1) {
		t.Fatal("clipboard preflight missed controls, separators or visible bytes")
	}
	h, p, _ := deferredDebugInspections(t)
	d := &p.debug
	d.section = debugSectionConsole
	d.rOutputBase = scienceRowKeys(debugOutputLines)
	d.addOutput("keep\n" + strings.Repeat("X", debugROutputCopyLimit+1))
	saved, copied := treeCopyText, "unchanged"
	treeCopyText = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { treeCopyText = saved })
	h.app.copyDebugROutput(p, -1)()
	h.app.copyDebugROutput(p, 1)()
	if copied != "unchanged" {
		t.Fatal("a partial copy overwrote the clipboard")
	}
	h.app.copyDebugROutput(p, 0)()
	if copied != "keep" {
		t.Fatal("oversized history prevented copying a short row")
	}
}

func TestDebugROutputCopy(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	d.section = debugSectionConsole
	d.rOutputBase = scienceRowKeys(debugOutputLines)
	long := strings.Repeat("测", 2*debugRLinePreview)
	d.addOutput("first\n" + long + "\n")
	saved, copied := treeCopyText, ""
	treeCopyText = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { treeCopyText = saved })
	h.redraw()
	h.settle()
	first := h.pageHit("first")
	h.click(center(first.Bounds))
	if handled, err := h.driver.ShortcutChord(ui.Primary, 'c'); err != nil || !handled {
		t.Fatalf("copy shortcut handled=%v, err=%v", handled, err)
	}
	h.settle()
	if copied != "first" {
		t.Fatal("did not copy the focused line")
	}
	h.key(gfx.KeyDown)
	if err := h.driver.Key(gfx.KeyF10, ui.Shift); err != nil {
		t.Fatal(err)
	}
	h.settle()
	copyLine := h.shared("logs.window.copyLine")
	h.popupClick(copyLine)
	if copied != long {
		t.Fatal("keyboard menu did not copy the complete line")
	}
	all := h.shared("desktop.science.debug.copyOutput")
	h.rightClickAt(first.Bounds)
	h.popupClick(all)
	if copied != "first\n"+long {
		t.Fatal("did not copy the retained rows")
	}
	copied = ""
	h.rightClickAt(first.Bounds)
	at := center(h.popupHit(all))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.addOutput("unseen")
	h.redraw()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	if copied != "" {
		t.Fatal("a held copy included unseen output")
	}
	h.key(gfx.KeyEscape)
	h.rightClickAt(first.Bounds)
	at = center(h.popupHit(copyLine))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	delayed := a.copyDebugROutput(p, 0)
	d.addOutput(strings.Repeat("replacement\n", debugOutputLines))
	h.redraw()
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settle()
	delayed()
	if copied != "" {
		t.Fatal("a discarded line copied its replacement")
	}
	delayed = a.copyDebugROutput(p, 0)
	d.rOutputBase = scienceRowKeys(debugOutputLines)
	delayed()
	if copied != "" {
		t.Fatal("a new R session reused a copy action")
	}
}

func TestDebugROutputLeavesOtherAdaptersAlone(t *testing.T) {
	h, p, _ := deferredDebugInspections(t)
	d := &p.debug
	d.section = debugSectionConsole
	d.addOutput("generic output")
	h.redraw()
	h.rightClickAt(h.pageHit("generic output").Bounds)
	if h.showsControl(h.shared("desktop.science.debug.copyOutput")) || h.showsControl(h.shared("logs.window.copyLine")) {
		t.Fatal("exposed R copy commands over another adapter")
	}
}
