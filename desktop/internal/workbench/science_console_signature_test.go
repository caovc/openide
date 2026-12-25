package workbench

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestScienceConsoleSignatureDocument(t *testing.T) {
	for _, draft := range []string{"stats::median(x, ", "stats::rnorm(n = 12, sd = ", "f( ", "f(\n  净额 =  "} {
		if got := consoleSignatureDocument(draft, len(draft)); got != draft+")" {
			t.Fatalf("unexpected temporary document %q", got)
		}
		if got := consoleSignatureDocument(draft, len(draft)-1); got != draft {
			t.Fatal("appended to a draft beyond the caret")
		}
	}
	for _, draft := range []string{
		"f(x, )", "f(x,", "f(x,)", "x = ", "if ( ", "m[i, ", "f(x] , ", "f(x, # y = ",
		"f('a, ", "f(`a, ", "f(r\"(a, ", "f(outer(x, ", "f(" + strings.Repeat(" ", 16<<10),
	} {
		if got := consoleSignatureDocument(draft, len(draft)); got != draft {
			t.Fatalf("changed a literal, comment or unrelated draft: %q", draft)
		}
	}
}

func TestScienceConsoleSignatureParameterDocs(t *testing.T) {
	first, second := 0, 1
	const usage = "f(数据, y)"
	start := strings.Index(usage, "y")
	end := start + 1
	firstDoc, secondDoc := "Input", "\n\nSecond\nargument.\n"
	function := "Function help."
	help := &core.PluginSemanticSignatureHelp{
		ActiveParameter: &first,
		Signatures: []core.PluginSemanticSignatureInfo{{
			Label: usage, Documentation: &function, ActiveParameter: &second,
			Parameters: []core.PluginSemanticParameterInfo{
				{Documentation: &firstDoc},
				{Documentation: &secondDoc, ByteStart: &start, ByteEnd: &end},
			},
		}},
	}
	d, ok := consoleSignatureText(help)
	if !ok || d.parameterDoc != "Second argument." || d.highlighted != "y" || d.candidateHelp() != function {
		t.Fatalf("wrong parameter or help: %+v", d)
	}
	d.documentation = ""
	if d.candidateHelp() != "y · Second argument." {
		t.Fatal("a completion preview lost the parameter name or its help")
	}
	// Do not split a multibyte identifier if the server sends a bad range.
	start, end = 3, 4
	d, _ = consoleSignatureText(help)
	if d.highlighted != "" || d.label != help.Signatures[0].Label {
		t.Fatal("invalid byte range damaged the signature")
	}
	help.Signatures[0].ActiveParameter = nil
	d, _ = consoleSignatureText(help)
	if d.parameterDoc != firstDoc || d.highlighted != "" {
		t.Fatal("response-level documentation was lost without a label span")
	}
	help.ActiveParameter = nil
	d, _ = consoleSignatureText(help)
	if d.parameterDoc != "" || d.highlighted != "" || d.documentation != function {
		t.Fatal("missing active parameter must not imply the first one")
	}
}

func TestScienceConsoleSignatureKeepsActiveArgument(t *testing.T) {
	const target = "目标值 = FALSE"
	long := strings.Repeat("测量, ", 160)
	for _, tc := range []struct {
		name, prefix, parameter, suffix, label string
	}{
		{"multiline", "  demo::f(数据,\r\n", "目标值 =\nFALSE", ",\n...)\n", "demo::f(数据, 目标值 = FALSE, ...)"},
		{"early", "demo::f(", target, ", " + long + "...)", ""},
		{"middle", "demo::f(" + long, target, ", " + long + "...)", ""},
		{"late", "demo::f(" + long, target, ")", ""},
		{"large default", "demo::f(", "目标值 = " + strings.Repeat("列", 600), ")", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			active, start, end := 0, len(tc.prefix), len(tc.prefix)+len(tc.parameter)
			doc := "Definition of the active argument."
			sig := core.PluginSemanticSignatureInfo{
				Label:      tc.prefix + tc.parameter + tc.suffix,
				Parameters: []core.PluginSemanticParameterInfo{{ByteStart: &start, ByteEnd: &end, Documentation: &doc}},
			}
			help := &core.PluginSemanticSignatureHelp{ActiveParameter: &active, Signatures: []core.PluginSemanticSignatureInfo{sig}}
			d, ok := consoleSignatureText(help)
			if !ok || !utf8.ValidString(d.label) || utf8.RuneCountInString(d.label) > consoleSignatureLimit ||
				!strings.HasPrefix(d.prefix, "demo::f(") || d.prefix+d.highlighted+d.suffix != d.label ||
				d.candidateHelp() != d.highlighted+" · "+doc || d.parameterDoc != doc {
				t.Fatalf("invalid display or missing parameter help: %+v", d)
			}
			if tc.label != "" && d.label != tc.label || tc.label == "" && !strings.Contains(d.label, "…") {
				t.Fatalf("wrong normalization or truncation: %q", d.label)
			}
			if tc.name == "large default" {
				if !strings.HasPrefix(d.highlighted, "目标值 = 列") || !strings.HasSuffix(d.highlighted, "…") || d.suffix != ")" {
					t.Fatalf("lost argument name or closing paren: %q", d.label)
				}
			} else if d.highlighted != target {
				t.Fatalf("active argument = %q, want %q", d.highlighted, target)
			}
			help.ActiveParameter = nil
			d, _ = consoleSignatureText(help)
			if d.highlighted != "" || d.parameterDoc != "" || d.label != truncateDisplayText(sig.Label, consoleSignatureLimit) {
				t.Fatal("usage without a selected parameter must retain the ordinary leading preview")
			}
		})
	}
}

func TestScienceConsoleSignatureShortcut(t *testing.T) {
	h, k, server := fakeConsoleArk(t)
	a, s := h.app, &h.app.project.science
	v := &s.panels
	const prefix = "result <- stats::median(\n  c('🙂', NA), na.rm = "
	const draft = prefix + "TRUE)"
	v.prompt.SetText(draft)
	h.redraw()
	caret := utf8.RuneCountInString(prefix)
	if err := h.driver.SelectText(caret, caret); err != nil {
		t.Fatal(err)
	}
	console := s.console
	invoke := func() {
		t.Helper()
		ok, err := h.driver.ShortcutChord(primaryModifier(), 'p')
		if err != nil || !ok || v.suggestions.signature.pending == nil {
			t.Fatalf("parameter info shortcut: handled=%t, err=%v", ok, err)
		}
	}
	invoke()
	const result = `{"signatureHelp":{"signatures":[{"label":"stats::median(x, na.rm = FALSE, ...)","activeParameter":1,"parameters":[{"documentation":"First argument"},{"byteStart":17,"byteEnd":30,"documentation":"Remove missing values."}]}]}}`
	req := answerCandidateSignature(t, h, k, server, json.RawMessage(result))
	if req.Position == nil || req.Position.Line != 1 || req.Position.UTF16Column != utf16Length("  c('🙂', NA), na.rm = ") ||
		!strings.Contains(string(req.SignatureHelpContext), `"triggerKind":1`) ||
		strings.Contains(string(req.SignatureHelpContext), "triggerCharacter") || server.session.Documents.IsOpen(req.URI) {
		t.Fatalf("shortcut used the wrong document, trigger or caret: %+v", req)
	}
	sig := &v.suggestions.signature
	if !sig.shown || sig.highlighted != "na.rm = FALSE" || !h.shows("Remove missing values.") ||
		!h.shows(h.shared("desktop.science.console.signature.help")) || h.shows("First argument") ||
		v.prompt.Text() != draft || s.console != console || len(v.history) != 0 {
		t.Fatal("the active argument or source was lost, or the draft was submitted")
	}
	h.key(gfx.KeyEscape)
	if sig.shown || sig.parameterDoc != "" || v.prompt.Text() != draft {
		t.Fatal("Escape must dismiss parameter info alone")
	}
	invoke()
	var late core.PluginSemanticRequest
	select {
	case late = <-k.requests:
	case <-time.After(3 * time.Second):
		t.Fatal("the second explicit request did not reach Ark")
	}
	v.editor.MoveTo(0, false)
	a.applyPluginSemanticEvent(server, core.BackendEvent{
		URI: late.URI, Method: pluginMethodSignatureHelp, OperationID: late.OperationID, Result: json.RawMessage(result),
	})
	h.await("ignoring signature for the old caret", func() bool { return sig.pending == nil })
	if sig.shown || sig.parameterDoc != "" || h.shows("Remove missing values.") {
		t.Fatal("a late answer replaced the help for the current caret")
	}
	chord := gfx.KeyEvent{Target: v.fieldID, Modifiers: primaryModifier(), Text: "p"}
	if err := h.driver.SelectText(0, 1); err != nil {
		t.Fatal(err)
	}
	if a.scienceConsoleKey(chord).Handled || sig.pending != nil {
		t.Fatal("a selected draft was sent for parameter info")
	}
	if err := h.driver.SelectText(0, 0); err != nil {
		t.Fatal(err)
	}
	s.rStarted = false
	if a.scienceConsoleKey(chord).Handled || sig.pending != nil {
		t.Fatal("a detached console captured the shortcut")
	}
}
