package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/rcode"
)

const debugArkClosingBrace = "Can't break on closing `}` brace"

// Ark can attach the closing brace of a single-line block to the next
// executable line. Only explain a real refusal in the unchanged document.
// Never edit the script, move the requested point or re-run user code.
func (a *App) explainRBreakpointRejection(p *project, s *debugSession, report *core.DebugBreakpoint) {
	if s.adapterID != integrations.R.DebugAdapterID || strings.TrimSpace(report.Message) != debugArkClosingBrace {
		return
	}
	path, line := report.SourcePath, *report.RequestedLine
	doc := p.docs.byPath(path)
	if scienceSource(p, doc) != &integrations.R || doc.scratch || doc.large || doc.dirty() || doc.saving || doc.conflicted || doc.conflictMissing || doc.checkFailed {
		return
	}
	if !debugInlineBlockBefore(doc.view.TextSnapshot(), line) {
		return
	}
	if s.bindings.inlineBrace == nil {
		s.bindings.inlineBrace = make(map[string]map[int64]bool)
	}
	if s.bindings.inlineBrace[path] == nil {
		s.bindings.inlineBrace[path] = make(map[int64]bool)
	}
	if _, shown := s.bindings.inlineBrace[path][line]; !shown {
		p.debug.addOutput(i18n.Shared(a.language(), "desktop.science.debug.inlineBrace"))
	}
	s.bindings.inlineBrace[path][line] = true
}

// Check the prefix for multiline strings. Bound the cost on the UI
// thread and skip ambiguous cases, including braces in comments.
func debugInlineBlockBefore(text rope.Rope, requested int64) bool {
	if requested < 2 || requested > int64(text.LineCount()) {
		return false
	}
	target := int(requested) - 1
	from, to := text.LineSpan(target - 1)
	end := text.LineEnd(target)
	if end > 128<<10 || to-from > 4096 || end-to > 4097 {
		return false
	}
	statement := strings.TrimLeft(text.Line(target), " \t\f\r")
	if statement == "" || strings.ContainsAny(statement[:1], "#{}") {
		return false
	}
	var points []int
	depth := 0
	for i, c := range text.Line(target - 1) {
		switch c {
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		default:
			continue
		}
		points = append(points, from+i)
	}
	if depth != 0 || len(points) == 0 {
		return false
	}
	points = append(points, end-len(statement))
	guard := rcode.NewOperatorGuard(0, points...)
	prefix, _ := text.Substring(0, end)
	for part := range strings.SplitSeq(prefix, "\n") {
		guard.Line(part)
	}
	return guard.Allowed()
}
