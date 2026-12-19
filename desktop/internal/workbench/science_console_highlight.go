package workbench

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Keep typing independent of pasted scripts. These limits affect coloring
// only, never the draft, its undo history, or the code sent to the session.
const (
	sciencePromptColorBytes = 16 << 10
	sciencePromptRowBytes   = 2048
	sciencePromptRowRuns    = 64
)

type scienceConsoleHighlight struct {
	language, code string
	cancel         context.CancelFunc
	tokens         []syntax.Token // byte offsets in the entire draft
	layout         *base.TextareaLayout
	paint          func(*gfx.Canvas, string, gfx.Rect, gfx.TextStyle)
	spans          []gfx.TextSpan
}

// A textarea exposes its own line painter. Keep its editor, shaping, selection,
// wrapping, caret and native composition, including edits made by completion,
// history recall and undo outside the text input callback.
func (a *App) highlightSciencePrompt(p *project, field ui.Box) {
	v := &p.science.panels
	a.highlightScienceField(p, field, scienceCodeLanguage(p.science.active()), &v.prompt, &v.promptColors)
}

func (a *App) highlightScienceField(p *project, field ui.Box, language string, prompt *ui.Field, colors **scienceConsoleHighlight) {
	snapshot := &base.WidgetsOf(field.GetF()).GetTextareas()[field.N().Aux]
	code := snapshot.Value
	composing := prompt.GetEditor().CompositionActive()
	if current := *colors; current != nil {
		if current.language == language && current.code == code && !composing {
			current.layout, snapshot.PaintLine = snapshot.Layout, current.paint
			return
		}
		current.cancel()
		*colors = nil
	}
	if code == "" || language == "" || len(code) > sciencePromptColorBytes || composing {
		return
	}
	next := &scienceConsoleHighlight{language: language, code: code}
	*colors = next
	registry := a.syntaxRegistry()
	next.cancel = a.background(p, 2*time.Second, func(ctx context.Context) func(*App) {
		lines := scienceCodeTokens(ctx, registry, language, code)
		if ctx.Err() != nil {
			return nil
		}
		tokens := sciencePromptTokens(code, lines)
		return func(a *App) {
			if *colors != next || len(tokens) == 0 {
				return
			}
			next.tokens = tokens
			next.paint = func(canvas *gfx.Canvas, line string, bounds gfx.Rect, style gfx.TextStyle) {
				next.paintRow(a, canvas, line, bounds, style)
			}
		}
	})
}

// Viva's visual rows point into the whole draft. Translate physical lines once
// off the UI thread, including an unstyled start for a line without tokens.
func sciencePromptTokens(code string, lines [][]syntax.Token) []syntax.Token {
	var tokens []syntax.Token
	start := 0
	for _, line := range lines {
		if len(line) == 0 || line[0].Start != 0 {
			tokens = append(tokens, syntax.Token{Start: int32(start)})
		}
		for _, token := range line {
			token.Start += int32(start)
			tokens = append(tokens, token)
		}
		n := strings.IndexByte(code[start:], '\n')
		if n < 0 {
			return tokens
		}
		start += n + 1
	}
	// The highlighter may have stopped at its line budget.
	if start < len(code) && len(tokens) != 0 {
		tokens = append(tokens, syntax.Token{Start: int32(start)})
	}
	return tokens
}

func (h *scienceConsoleHighlight) paintRow(a *App, canvas *gfx.Canvas, line string, bounds gfx.Rect, style gfx.TextStyle) {
	layout := h.layout
	// Viva calls this a second time under the selection's clip. Preserve the
	// selected foreground and any disabled or placeholder styling.
	if style.Color != a.theme.Foreground || layout == nil || layout.LineHeight <= 0 || len(line) == 0 || len(line) > sciencePromptRowBytes {
		canvas.Label(line, bounds, style)
		return
	}
	row := int(math.Round(float64((bounds.Y - layout.Content.Y + layout.Scroll) / layout.LineHeight)))
	if row < 0 || row >= len(layout.Rows) {
		canvas.Label(line, bounds, style)
		return
	}
	start := layout.Rows[row].Start
	end := start + len(line)
	tokens := h.tokens
	first := sort.Search(len(tokens), func(i int) bool { return int(tokens[i].Start) > start }) - 1
	last := sort.Search(len(tokens), func(i int) bool { return int(tokens[i].Start) >= end })
	if first < 0 || last-first > sciencePromptRowRuns || end > len(h.code) || h.code[start:end] != line {
		canvas.Label(line, bounds, style)
		return
	}
	origin := canvas.LabelOrigin(line, bounds, style, gfx.AlignStart)
	for i := first; i < last; i++ {
		from, to := max(0, int(tokens[i].Start)-start), len(line)
		ink := style
		ink.Color = a.scienceCodeColor(tokens[i].Name)
		// Adjacent operators, spaces and identifiers often share a color.
		for i+1 < last && a.scienceCodeColor(tokens[i+1].Name) == ink.Color {
			i++
		}
		if i+1 < last {
			to = int(tokens[i+1].Start) - start
		}
		if from == 0 && to == len(line) {
			canvas.Label(line, bounds, ink)
			return
		}
		// Shape the same full row as Viva and clip to its selection geometry.
		// Splitting the text into labels would change kerning and bidi order.
		h.spans = canvas.TextSelectionStyle(h.spans[:0], line, style, from, to)
		for _, span := range h.spans {
			if span.Width > 0 {
				canvas.Clip(gfx.Rect{X: origin + span.X, Y: bounds.Y, Width: span.Width, Height: bounds.Height})
				canvas.Label(line, bounds, ink)
				canvas.Unclip()
			}
		}
	}
}
