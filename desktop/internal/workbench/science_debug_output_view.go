package workbench

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

// A long print() or log point must not require shaping the whole line on
// each paint. The explicit copy command can still recover the entire line.
const debugRLinePreview = 512
const debugROutputCopyLimit = 4 << 20

// Reject an oversized request before allocating the clipboard text.
// Include line separators and the expansion of every escaped control.
// Check raw sizes first so a single huge line fails without scanning it.
func debugROutputFits(lines []string, budget int) bool {
	for i, line := range lines {
		if i > 0 {
			budget--
		}
		n := len(strings.TrimSuffix(line, "\r"))
		if n > budget {
			return false
		}
		budget -= n
	}
	var scratch [16]byte
	for _, line := range lines {
		for _, r := range strings.TrimSuffix(line, "\r") {
			if r == '\t' || unicode.IsPrint(r) {
				continue
			}
			budget -= len(strconv.AppendQuoteRune(scratch[:0], r)) - 2 - utf8.RuneLen(r)
			if budget < 0 {
				return false
			}
		}
	}
	return true
}

// Work only from the bounded, displayed transcript. Do not fetch original
// DAP packets, private OSC link targets or the console's input history.
// Keep tabs and spaces. Make terminal controls visible on screen and when
// pasted, including malformed escapes outside recognized Ark log records.
func debugROutputText(line string, limit int) string {
	line = strings.TrimSuffix(line, "\r")
	var escaped strings.Builder
	var scratch [16]byte
	start, count := 0, 0
	for pos, r := range line {
		if limit > 0 && count >= limit {
			escaped.WriteString(line[start:pos])
			escaped.WriteRune('…')
			return escaped.String()
		}
		count++
		if r == '\t' || unicode.IsPrint(r) {
			continue
		}
		escaped.WriteString(line[start:pos])
		quote := strconv.AppendQuoteRune(scratch[:0], r)
		escaped.Write(quote[1 : len(quote)-1])
		start = pos + utf8.RuneLen(r)
	}
	if start == 0 {
		return line
	}
	escaped.WriteString(line[start:])
	return escaped.String()
}

func (a *App) copyDebugROutput(p *project, row int) func() {
	d := &p.debug
	current := a.debugViewActionGuard(p)
	base, revision, trust := d.rOutputBase, d.outputCount, p.trust.revision
	return func() {
		if base == 0 || !current() || row < -1 || p.trust.revision != trust || d.section != debugSectionConsole ||
			d.rOutputBase != base || d.outputCount != revision || row >= len(d.output) || len(d.output) == 0 {
			return
		}
		lines := d.output
		if row >= 0 {
			lines = lines[row : row+1]
		}
		if !debugROutputFits(lines, debugROutputCopyLimit) {
			a.notify(i18n.Shared(a.language(), "desktop.science.debug.outputTooLarge"))
			return
		}
		if len(lines) == 1 {
			a.copyMenuText(debugROutputText(lines[0], 0))
			return
		}
		var text strings.Builder
		for i, line := range lines {
			if i > 0 {
				text.WriteByte('\n')
			}
			text.WriteString(debugROutputText(line, 0))
		}
		a.copyMenuText(text.String())
	}
}

func (a *App) debugROutputRow(row ui.ListRow, p *project, text string) {
	c, index := row.C, row.Index
	if row.Selected() {
		row.Element.Background(a.colors.Selection)
	} else {
		row.Element.Hover(ui.Look{}.Background(a.colors.Hover))
	}
	ui.Text(c, text).FontSize(12.5).Color(a.colors.Text).Mono().MinWidth(0).Shrink(1).Ellipsis().EllipsisTooltip(true)
	if row.Element.Shortcut(ui.Primary, "c") {
		c.After(a.copyDebugROutput(p, index))
	}
	// ContextMenu supports secondary click and Shift+F10. Pin the revision
	// for Copy output so unseen lines arriving during a click are not added.
	state := ui.State[int](c, "r-output-menu")
	prior := *state
	*state = 0
	ui.ContextMenu(c, row.Element, func(menu *ui.MenuItems) {
		lang := a.language()
		if prior == 0 {
			prior = p.debug.outputCount
		}
		*state = prior
		if menu.Item(i18n.Shared(lang, "logs.window.copyLine")).Icon(icons.Copy).Keys(primaryModifier(), "c").Clicked() {
			c.After(a.copyDebugROutput(p, index))
		}
		if menu.Item(i18n.Shared(lang, "desktop.science.debug.copyOutput")).Description(i18n.Shared(lang, "desktop.science.debug.outputSensitive")).Disabled(prior != p.debug.outputCount).Clicked() && prior == p.debug.outputCount {
			c.After(a.copyDebugROutput(p, -1))
		}
	})
}
