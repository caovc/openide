package workbench

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/integrations"
)

const arkLogHeader = "```breakpoint \x1b]8;line="

// A failed script has no remaining stack to inspect. Reveal its existing
// output inside the open debugger without activating another tool window.
// A parked console or another live session owns its own view and scroll.
func (a *App) recordRScriptExit(p *project, session *debugSession, code *int64) {
	d := &p.debug
	if code == nil || *code == 0 || a.project != p || a.closingProject || len(d.sessions) != 1 || d.activeSession() != session ||
		session.stopped.Load() || session.drainOnStop.Load() || !session.adapter.isPackagedArk() ||
		session.console != nil && !session.console.matches(p) {
		return
	}
	d.rExitCode = *code
	if d.section != debugSectionConsole && len(d.output) > 0 && a.chrome.isOpen(catalogIndex[itemDebug]) {
		d.section = debugSectionConsole
		p.panels.consoleSeen = 0
	}
}

// Ark wraps a log point in a Markdown fence with an OSC 8 link. This
// console is plain text. Keep only the visible label and message, never
// follow the link. A single stderr packet can contain several log points.
func (s *debugSession) displayedOutput(event core.DebugEvent) string {
	text := event.Output
	if s.adapterID != integrations.R.DebugAdapterID || event.Category != "stderr" || !strings.Contains(text, arkLogHeader) {
		return text
	}
	var out strings.Builder
	for text != "" {
		header, rest, ok := strings.Cut(text, "\n")
		if !ok {
			out.WriteString(text)
			break
		}
		label := arkLogLabel(strings.TrimSuffix(header, "\r"))
		if label == "" {
			out.WriteString(header)
			out.WriteByte('\n')
			text = rest
			continue
		}
		end := "\n```\n"
		if strings.HasSuffix(header, "\r") {
			end = "\r\n```\r\n"
		}
		message, next, complete := strings.Cut(rest, end)
		if !complete {
			out.WriteString(text)
			break
		}
		out.WriteString(label)
		out.WriteString("  ")
		out.WriteString(message)
		out.WriteByte('\n')
		text = next
	}
	return out.String()
}

func arkLogLabel(header string) string {
	body, ok := strings.CutPrefix(header, arkLogHeader)
	if !ok {
		return ""
	}
	line, link, ok := strings.Cut(body, ";file://")
	if !ok {
		return ""
	}
	if _, err := strconv.ParseUint(line, 10, 64); err != nil {
		return ""
	}
	_, display, _ := strings.Cut(link, "\a")
	label, ok := strings.CutSuffix(display, "\x1b]8;;\a")
	if !ok || !strings.HasSuffix(label, "#"+line) || strings.IndexFunc(label, unicode.IsControl) >= 0 {
		return ""
	}
	if name, err := url.PathUnescape(label); err == nil && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0 {
		return name
	}
	return label
}
