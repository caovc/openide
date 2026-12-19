package workbench

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/integrations/rcode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceOperatorKey(event gfx.KeyEvent) string {
	var operator string
	var char byte
	switch {
	case event.Modifiers == gfx.ModifierAlt && event.Text == "-":
		operator, char = "<-", '-'
	case event.Modifiers == ui.Primary|ui.Shift && strings.EqualFold(event.Text, "m"):
		operator, char = a.sciencePipeOperator(), 'm'
	default:
		return ""
	}
	if _, bound := a.settings.Keymap.Owner(keymap.Chord{Modifiers: event.Modifiers, Char: char}, ""); bound {
		return ""
	}
	return operator
}

func insertRFieldOperator(editor *text.Editor, operator string) bool {
	if operator == "" || editor == nil || editor.CompositionActive() {
		return false
	}
	selection, source := editor.Selection(), editor.String()
	start, end := editor.ByteOffset(selection.Start), editor.ByteOffset(selection.End)
	if !rcode.CanInsertOperator(source, start, end) {
		return false
	}
	editor.ReplaceRange(selection, scienceOperatorText(operator, start, end, len(source), func(i int) byte { return source[i] }))
	return true
}

// Paste one line per caret through the editor's usual multi-selection
// transaction. If any endpoint belongs to non-code text, leave every
// selection and the entire shortcut untouched.
func scienceOperatorPaste(code rope.Rope, points []int, operator string, report bool) (string, bool) {
	if len(points) == 0 || len(points)%2 != 0 || points[0] < 0 || points[len(points)-1] > code.Len() || !slices.IsSorted(points) {
		return "", false
	}
	if report {
		if !scienceReportOperator(code, points) {
			return "", false
		}
	} else if !scienceOperatorPositions(code, 0, points) {
		return "", false
	}
	var paste strings.Builder
	for i := 0; i < len(points); i += 2 {
		if i > 0 {
			paste.WriteByte('\n')
		}
		paste.WriteString(scienceOperatorText(operator, points[i], points[i+1], code.Len(), code.ByteAt))
	}
	return paste.String(), true
}

func scienceOperatorPositions(code rope.Rope, from int, points []int) bool {
	guard := rcode.NewOperatorGuard(from, points...)
	return walkRLines(context.Background(), code, from, points[len(points)-1], guard.Line) && guard.Allowed()
}

// Apply the same closed R fence checks as the document outline. Scan code
// blocks independently so a quote in one cell cannot affect the next.
func scienceReportOperator(code rope.Rope, points []int) bool {
	if code.Len() > scienceRChunkDocumentLimit {
		return false
	}
	fences := scienceRChunkFences(code.String(), nil)
	for _, open := range slices.Sorted(maps.Keys(fences)) {
		from, to := code.LineStart(open), code.LineStart(fences[open]-1)
		if points[0] >= to {
			continue
		}
		if points[0] < from {
			return false
		}
		end, _ := slices.BinarySearch(points, to)
		if end%2 != 0 {
			return false
		} // the selection includes the closing fence
		if _, _, ok := scienceRChunkBody(code, open, fences[open]); !ok || !scienceOperatorPositions(code, from, points[:end]) {
			return false
		}
		points = points[end:]
		if len(points) == 0 {
			return true
		}
	}
	return false
}
