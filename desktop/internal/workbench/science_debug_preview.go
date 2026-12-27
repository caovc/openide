package workbench

import (
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

type scienceSuggestionRow struct {
	icon         gfx.Icon
	color        gfx.Color
	name, detail string
}

// Keep the same type glyphs as the Variables tree. A field still describes
// a column, not a binding from the surrounding frame.
func (a *App) debugCompletionRow(item integrations.ConsoleSuggestion) scienceSuggestionRow {
	if item.Kind == integrations.ConsoleColumn {
		item.Type = debugRTypeName(item.Type)
		icon, label, detail := consoleSuggestionChoice(a.language(), item, item.Source)
		return scienceSuggestionRow{icon, a.colors.Subtle, label, detail}
	}
	icon, color := icons.Variable, a.colors.Subtle
	kind := debugRTypeName(item.Type)
	if kind != "" {
		icon, color = a.debugRTypeIcon(item.Type)
	}
	detail := item.Source
	if detail != "" && kind != "" {
		detail += " · "
	}
	return scienceSuggestionRow{icon, color, item.Label, detail + kind}
}

// The adapter's summaries may include arbitrary strings. Preview only a
// short numeric or logical literal already loaded in this exact frame.
// Never request a value, unwrap a promise or look up a parent binding.
func (a *App) debugCompletionPreview(p *project, choices *scienceConsoleSuggestions) consoleSnapshotPreview {
	var empty consoleSnapshotPreview
	if p == nil || a.project != p || a.closingProject || !p.trust.allowed() || p.trust.asking || !p.debug.hasLocalFrame() || !choices.open || !choices.inCurrentFrame() {
		return empty
	}
	i := choices.selectedSuggestion()
	if i < 0 || i >= len(choices.edits.Items) {
		return empty
	}
	item := choices.edits.Items[i]
	if item.Kind != integrations.ConsoleVariable || item.ReplaceSpan {
		return empty
	}
	n := p.debug.previewDebugScalar(item.Label)
	if n == nil {
		return empty
	}
	return consoleSnapshotPreview{value: n.name + " = " + n.value}
}

func (d *debugState) previewDebugScalar(label string) *debugVarNode {
	if len(label) > 72 || !debugLocalName(label) || strings.HasPrefix(label, ".") {
		return nil
	}
	name := strings.ToLower(label)
	for _, private := range []string{"password", "passwd", "passcode", "secret", "token", "credential", "key", "auth", "pwd", "pin", "密码", "密钥", "口令", "令牌"} {
		if strings.Contains(name, private) {
			return nil
		}
	}
	for _, scope := range d.vars.scopes {
		if scope.locals && (!scope.expanded || scope.expensive) {
			return nil
		}
	}
	n := d.debugHoverBinding(label)
	if n == nil || n.expensive || n.resultOf != nil || !debugScalarLiteral(n.typeName, n.value) {
		return nil
	}
	return n
}

func debugScalarLiteral(kind, value string) bool {
	if len(value) > 32 {
		return false
	}
	switch debugRTypeName(kind) {
	case "integer", "double", "numeric":
		_, err := strconv.ParseFloat(strings.TrimSuffix(value, "L"), 64)
		return err == nil
	case "logical":
		return value == "TRUE" || value == "FALSE" || value == "NA"
	default:
		return false
	}
}
