package workbench

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

const consoleSignatureLimit = 500

type consoleSignatureDetails struct {
	label, documentation        string
	parameterDoc                string
	prefix, highlighted, suffix string
}

// A candidate has no highlighted usage line. Keep the argument name with
// its help so it cannot be mistaken for a description of the function.
func (d consoleSignatureDetails) candidateHelp() string {
	if d.documentation != "" || d.highlighted == "" || d.parameterDoc == "" {
		return d.documentation
	}
	return withConsoleNote(d.highlighted, d.parameterDoc)
}

// Ark can document individual parameters without supplying a function
// description. Follow its active index, including named arguments, and
// retain its qualified function name without resolving the draft in R.
func consoleSignatureText(help *core.PluginSemanticSignatureHelp) (consoleSignatureDetails, bool) {
	var d consoleSignatureDetails
	if help == nil || len(help.Signatures) == 0 {
		return d, false
	}
	sig := help.Signatures[min(max(help.ActiveSignature, 0), len(help.Signatures)-1)]
	active := signatureActiveIndex(help, sig)
	d.setUsage(sig, active)
	if d.label == "" {
		return d, false
	}
	if sig.Documentation != nil {
		d.documentation = truncateDisplayText(*sig.Documentation, 200)
	}
	if active != nil && *active >= 0 && *active < len(sig.Parameters) {
		if doc := sig.Parameters[*active].Documentation; doc != nil {
			d.parameterDoc = truncateDisplayText(*doc, 180)
		}
	}
	return d, true
}

// Ark's offsets refer to the original bytes. Split first, then collapse line
// breaks and share the remaining space between the surrounding arguments.
func (d *consoleSignatureDetails) setUsage(sig core.PluginSemanticSignatureInfo, active *int) {
	prefix, parameter, suffix := signatureActiveSpan(sig.Label, active, sig.Parameters)
	if strings.TrimSpace(parameter) == "" || !utf8.ValidString(prefix) || !utf8.ValidString(parameter) || !utf8.ValidString(suffix) {
		d.label = truncateDisplayText(sig.Label, consoleSignatureLimit)
		return
	}
	line := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", " "), "\n", " ")
	}
	prefix = strings.TrimLeftFunc(line(prefix), unicode.IsSpace)
	suffix = strings.TrimRightFunc(line(suffix), unicode.IsSpace)
	parameter = line(parameter)
	before, after := utf8.RuneCountInString(prefix), utf8.RuneCountInString(suffix)
	if before+utf8.RuneCountInString(parameter)+after > consoleSignatureLimit {
		// Even a very long default leaves room for the function and a suffix.
		parameter = truncateDisplayText(parameter, consoleSignatureLimit-min(before, 64)-min(after, 2))
		room := consoleSignatureLimit - utf8.RuneCountInString(parameter)
		left := min(before, max(room/2, room-after))
		if before > left {
			prefix = truncateDisplayText(prefix, left)
		}
		if after > room-left {
			suffix = truncateDisplayText(suffix, room-left)
		}
	}
	d.prefix, d.highlighted, d.suffix = prefix, parameter, suffix
	d.label = prefix + parameter + suffix
}

func scienceConsoleSignatureHint(lang i18n.Language) string {
	keys := "Ctrl+P"
	if primaryModifier() == gfx.ModifierMeta {
		keys = "⌘P"
	}
	return i18n.SharedFormat(lang, "desktop.science.console.signature.hint", map[string]string{"keys": keys})
}
