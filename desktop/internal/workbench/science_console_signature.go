package workbench

import (
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
)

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
	d.label = truncateDisplayText(sig.Label, 500)
	if d.label == "" {
		return d, false
	}
	if sig.Documentation != nil {
		d.documentation = truncateDisplayText(*sig.Documentation, 200)
	}
	active := signatureActiveIndex(help, sig)
	if active != nil && *active >= 0 && *active < len(sig.Parameters) {
		if doc := sig.Parameters[*active].Documentation; doc != nil {
			d.parameterDoc = truncateDisplayText(*doc, 180)
		}
	}
	prefix, highlighted, suffix := signatureActiveSpan(sig.Label, active, sig.Parameters)
	if highlighted != "" && sig.Label == d.label && utf8.ValidString(prefix) && utf8.ValidString(highlighted) {
		d.prefix, d.highlighted, d.suffix = prefix, highlighted, suffix
	}
	return d, true
}

func scienceConsoleSignatureHint(lang i18n.Language) string {
	keys := "Ctrl+P"
	if primaryModifier() == gfx.ModifierMeta {
		keys = "⌘P"
	}
	return i18n.SharedFormat(lang, "desktop.science.console.signature.hint", map[string]string{"keys": keys})
}
