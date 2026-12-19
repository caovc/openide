package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
)

// A visual cell has its own coordinates. Exposing JSON offsets in Go to
// Line could send a jump to a hidden editor or even into encoded output.
func (d *document) visibleNotebook(p *project) *scienceNotebook {
	if v := d.rNotebook; v != nil && v.selected() && v.current(p, d) {
		return v
	}
	return nil
}

type notebookPosition struct {
	source              string
	caret, line, column int
}

func (d *document) visibleCaret(p *project) (int, int) {
	v := d.visibleNotebook(p)
	if v == nil {
		return d.view.CaretUTF16()
	}
	editor := v.editor.GetEditor()
	source, caret := editor.String(), editor.Caret()
	// The status bar can repaint many times between keystrokes. A cell
	// can be 256 KiB, so scan at most once for a given draft and caret.
	pos := &v.position
	if pos.caret != caret || pos.source != source {
		before := source[:editor.ByteOffset(caret)]
		*pos = notebookPosition{source: source, caret: caret, line: strings.Count(before, "\n"), column: utf16Length(before[strings.LastIndexByte(before, '\n')+1:])}
	}
	return pos.line, pos.column
}

// Match editorview.GoToNavigation, including clamping out-of-bounds
// targets and snapping before a split UTF-16 surrogate pair.
func (v *scienceNotebook) goTo(target *core.NavigationTarget) {
	editor := v.editor.GetEditor()
	source := editor.String()
	start := 0
	for i := 0; i < target.Line; i++ {
		n := strings.IndexByte(source[start:], '\n')
		if n < 0 {
			break
		}
		start += n + 1
	}
	line, _, _ := strings.Cut(source[start:], "\n")
	line = strings.TrimSuffix(line, "\r")
	if target.SelectsWholeLine {
		editor.MoveTo(editor.RuneIndex(start), false)
		editor.MoveTo(editor.RuneIndex(start+len(line)), true)
	} else {
		column := target.Column
		pos := editor.RuneIndex(start)
		for _, r := range line {
			column -= utf16Units(r)
			if column < 0 {
				break
			}
			pos++
		}
		editor.MoveTo(pos, false)
	}
	v.focus = true
}
