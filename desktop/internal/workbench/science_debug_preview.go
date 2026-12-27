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
	if item.Kind != integrations.ConsoleVariable || item.ReplaceSpan || len(item.Label) > 72 || !debugLocalName(item.Label) || strings.HasPrefix(item.Label, ".") {
		return empty
	}
	name := strings.ToLower(item.Label)
	for _, private := range []string{"password", "passwd", "passcode", "secret", "token", "credential", "key", "auth", "pwd", "pin", "密码", "密钥", "口令", "令牌"} {
		if strings.Contains(name, private) {
			return empty
		}
	}
	for _, scope := range p.debug.vars.scopes {
		if scope.locals && (!scope.expanded || scope.expensive) {
			return empty
		}
	}
	n := p.debug.debugHoverBinding(item.Label)
	if n == nil || len(n.value) > 32 || n.expensive || n.resultOf != nil {
		return empty
	}
	switch debugRTypeName(n.typeName) {
	case "integer", "double", "numeric":
		if _, err := strconv.ParseFloat(strings.TrimSuffix(n.value, "L"), 64); err != nil {
			return empty
		}
	case "logical":
		if n.value != "TRUE" && n.value != "FALSE" && n.value != "NA" {
			return empty
		}
	default:
		return empty
	}
	return consoleSnapshotPreview{value: n.name + " = " + n.value}
}
