package workbench

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (g *scienceGrid) showGridWhitespace(on bool) {
	if g.markWhitespace == on {
		return
	}
	g.markWhitespace = on
	clear(g.previews)
	g.measured = false
}

func (g *scienceGrid) markedGridCell(column int, raw string) string {
	if len(g.digitFormats) > 0 {
		if _, ok := g.columnDigitFormat(column); ok {
			return g.displayCell(column, raw)
		}
	}
	return gridMarkedText(raw, g.missing)
}

// Quote the literal missing placeholder and escape the marker characters
// themselves. A literal middle dot must not be mistaken for a space. Limit
// the input before scanning so even a very long run of blanks stays cheap.
func gridMarkedText(raw, missing string) string {
	if raw == "" {
		return "\"\""
	}
	if raw == missing {
		return strconv.Quote(raw)
	}
	text := gridTextPrefix(raw)
	var b strings.Builder
	var scratch [12]byte
	start := 0
	for i, r := range text {
		var mark string
		var escaped []byte
		switch r {
		case ' ':
			mark = "·"
		case '\t':
			mark = "⇥"
		case '\r':
			mark = "↵"
		case '\n':
			if i == 0 || text[i-1] != '\r' {
				mark = "↵"
			}
		case '·', '↵', '⇥', '\\', '"':
			mark = "\\" + string(r)
		default:
			if !unicode.IsSpace(r) && r != '\u200b' && r != '\ufeff' {
				continue
			}
			escaped = strconv.AppendQuoteRuneToASCII(scratch[:0], r)
		}
		if start == 0 {
			b.Grow(len(text) + min(len(text), 8))
		}
		b.WriteString(text[start:i])
		if escaped != nil {
			b.Write(escaped[1 : len(escaped)-1])
		} else {
			b.WriteString(mark)
		}
		start = i + utf8.RuneLen(r)
	}
	if start == 0 {
		return text
	}
	b.WriteString(text[start:])
	return b.String()
}

func (a *App) gridWhitespaceLegend(c ui.C, g *scienceGrid) {
	preview := g.slice.on || g.transpose.on
	if !g.markWhitespace || g.listDrill.on || !preview && g.inspecting && g.viewport < 580 {
		return
	}
	lang := g.language
	full := i18n.Shared(lang, "desktop.science.grid.whitespace.legend")
	help := i18n.Shared(lang, "desktop.science.grid.whitespace.help")
	shown := full
	if g.viewport < 440 {
		shown = i18n.Shared(lang, "desktop.science.grid.whitespace.short")
	}
	ui.Row(c).FillWidth().Height(26).Shrink(0).Items(ui.Center).PadX(8).Gap(5).Clip().Children(func() {
		ui.Text(c, shown).FontSize(a.theme.Metrics.FontSizeS).MinWidth(0).Grow(1).Shrink(1).Ellipsis().
			HitWith(ui.ID(c.Part("legend")), full, gfx.HitOptions{Role: gfx.RoleStatus, Description: help, SkipFocus: true}).Tooltip(full + "\n" + help)
		// A preview has its own active cell and copy command. The inspector
		// describes the original selection, which may be outside the slice.
		if !preview && !g.inspecting {
			raw := i18n.Shared(lang, "desktop.science.grid.whitespace.raw")
			_, selected := g.currentCell()
			button := ui.Button(c.Part("raw"), raw).Small().Ghost().Icon(icons.Eye).Shrink(0).Disabled(!selected).Tooltip(help)
			if g.viewport < 600 {
				button.IconOnly().Size(shellHideSize, shellHideSize).Tooltip(raw + "\n" + help)
			}
			if button.Clicked() {
				g.showDetail()
			}
		}
		if _, clicked := a.toolIconButton(c.Part("hide"), i18n.Shared(lang, "desktop.science.grid.whitespace.hide"), icons.X, false, false); clicked {
			g.showGridWhitespace(false)
		}
	})
}
