package workbench

import (
	"strings"

	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (out *scienceTranscript) clear(value *string) {
	*value = ""
	out.sync("", "")
	out.view.Selection.Clear()
}

// Bind the transcript's own control so selecting output also permits clearing
// it. On macOS the console accepts either Control-L or Command-L.
func scienceClearShortcut(box ui.Box) bool {
	clear := box.Shortcut(gfx.ModifierControl, "l")
	if ui.Primary != gfx.ModifierControl && box.Shortcut(ui.Primary, "l") {
		clear = true
	}
	return clear
}

// Handle only these exact chords before the window and editor keymaps. The
// editor keeps Command-L for Go to Line on macOS.
func (a *App) scienceRShortcut(event gfx.KeyEvent) bool {
	p := a.project
	if event.Release || event.Target.IsZero() || p == nil || event.Text == "" {
		return false
	}
	operator := ""
	switch {
	case event.Modifiers == gfx.ModifierAlt && event.Text == "-":
		operator = "<-"
	case event.Modifiers == ui.Primary|ui.Shift && strings.EqualFold(event.Text, "m"):
		operator = a.sciencePipeOperator()
	case (event.Modifiers == gfx.ModifierControl || event.Modifiers == ui.Primary) && strings.EqualFold(event.Text, "l"):
	default:
		return false
	}
	s := &p.science
	v := &s.panels
	if event.Target == v.fieldID && a.chrome.isOpen(catalogIndex[itemScience]) {
		editor := v.editor
		if p.scienceProfile() != s.active() || s.active() != &integrations.R || editor == nil || editor.CompositionActive() {
			return false
		}
		if operator == "" {
			v.console.clear(&s.console)
			return true
		}
		r := editor.Selection()
		code := editor.String()
		insert := scienceOperatorText(operator, editor.ByteOffset(r.Start), editor.ByteOffset(r.End), len(code), func(i int) byte { return code[i] })
		editor.ReplaceRange(r, insert)
		v.suggestions.close()
		v.depth, v.draft = 0, ""
		return true
	}
	d := a.selectedEditorDocument()
	if scienceSource(p, d) != &integrations.R || !d.view.Owns(event.Target) || d.view.IsComposing() {
		return false
	}
	if operator == "" {
		if event.Modifiers != gfx.ModifierControl || p.scienceProfile() != s.active() || s.active() != &integrations.R {
			return false
		}
		v.console.clear(&s.console)
		return true
	}
	if d.view.ReadOnly() {
		return false
	}
	input := d.view.TextInput(app.TextInputContext{ID: event.Target})
	if input == nil {
		return false
	}
	// Use the normal editor input path for selection replacement, extra
	// carets, change notifications and a single independent undo step.
	start, end := d.view.Selection()
	code := d.view.TextSnapshot()
	insert := scienceOperatorText(operator, start, end, code.Len(), code.ByteAt)
	_, err := input.OnEvent(app.TextEvent{Kind: app.TextPaste, Text: insert})
	return err == nil
}

// Use byte offsets for both the editor rope and the console draft. Only the
// adjacent ASCII spaces matter, so even a large document stays on its rope.
func scienceOperatorText(operator string, start, end, length int, at func(int) byte) string {
	if start > 0 {
		switch at(start - 1) {
		case ' ', '\t', '\r', '\n':
		default:
			operator = " " + operator
		}
	}
	if end == length || at(end) != ' ' && at(end) != '\t' {
		operator += " "
	}
	return operator
}
