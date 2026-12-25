package editorview

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestIndentPreferenceRestoresReloadedFile(t *testing.T) {
	v := newTestView(t, "if (TRUE) {\n\tx\n}\n")
	check := func(width int, spaces bool) {
		t.Helper()
		if n, insert := v.IndentSettings(); n != width || insert != spaces || v.Dirty() {
			t.Fatalf("indent = %d spaces %v dirty %v, expected %d %v", n, insert, v.Dirty(), width, spaces)
		}
	}
	check(tabSize, false)
	start := v.Revision()
	v.SetIndentPreference("  ")
	v.SetIndentPreference(" * ")
	check(2, true)
	v.SetIndentPreference("")
	check(tabSize, false)
	if v.Revision() != start {
		t.Fatal("setting an indent edited the document")
	}
	v.SetIndentPreference("   ")
	if !v.Reload(Prepare([]byte("if (TRUE) {\n    x\n}\n"))) {
		t.Fatal("reload rejected")
	}
	check(3, true)
	v.SetIndentPreference("")
	check(tabSize, true)
	v.SetIndentPreference("\t")
	v.ShowContent(Prepare([]byte("y\n")))
	check(tabSize, false)
	v.SetIndentPreference("")
	check(tabSize, true)
}

func TestIndentPreferenceEditing(t *testing.T) {
	for _, width := range []int{1, 2, 3, 8, 64} {
		unit := strings.Repeat(" ", width)
		v := newTestView(t, "x\n"+unit+"y\n")
		v.SetIndentPreference(unit)
		v.press(gfx.KeyTab, 0)
		if v.contents() != unit+"x\n"+unit+"y\n" {
			t.Errorf("Tab did not honor width %d", width)
		}
		v.press(gfx.KeyBackspace, 0)
		if v.contents() != "x\n"+unit+"y\n" {
			t.Errorf("Backspace did not undo width %d", width)
		}
		v.SetSelection(1, 1)
		v.press(gfx.KeyTab, 0)
		if got := v.contents(); got != "x"+strings.Repeat(" ", width-1%width)+"\n"+unit+"y\n" {
			t.Errorf("wrong next tab stop at width %d: %q", width, got)
		}
		before := v.contents()
		v.SelectAll()
		v.press(gfx.KeyTab, 0)
		v.press(gfx.KeyTab, gfx.ModifierShift)
		if v.contents() != before {
			t.Errorf("Shift-Tab removed the wrong number of spaces at width %d", width)
		}
		v.vimShift('>', 0, 1)
		v.vimShift('<', 0, 1)
		if v.contents() != before {
			t.Errorf("Vim << removed the wrong number of spaces at width %d", width)
		}
	}
}
