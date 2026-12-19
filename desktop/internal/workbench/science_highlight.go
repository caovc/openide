package workbench

import (
	"context"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
)

func scienceCodeLanguage(provider *integrations.Provider) string {
	switch provider {
	case &integrations.R:
		return "r"
	case &integrations.SAS:
		return "sas"
	default:
		return ""
	}
}

// Keep the editor's full multiline grammar off the UI thread. Identical lines
// in the same submission can have different styles inside and outside strings.
func scienceCodeTokens(ctx context.Context, registry *syntax.Registry, language, code string) [][]syntax.Token {
	if ctx.Err() != nil || code == "" || len(code) > 64<<10 || strings.Count(code, "\n") >= 2048 {
		return nil
	}
	grammar := registry.Syntax(language)
	if grammar == nil {
		return nil
	}
	src := rope.FromString(code)
	// Interactive editor painting budgets only 20 ms per line. Here a cold
	// grammar may be descheduled while compiling its first rules, and the
	// completed snapshot will not be re-tokenized on the next frame. Allow
	// more time per line within the caller's cancellable two-second job.
	h := syntax.NewHighlighter(grammar, src, syntax.HighlighterOptions{LineLimit: 250 * time.Millisecond})
	defer h.Close()
	lines := make([][]syntax.Token, src.LineCount())
	for i := range lines {
		if i%256 == 0 {
			h.Prepare(i, min(i+255, len(lines)-1))
			if h.Wait(ctx) != nil {
				// log-exempt: 用户取消：交互区或项目已关闭，不再发布颜色。
				return nil
			}
		}
		lines[i] = h.Line(nil, i)
	}
	return lines
}

func (a *App) scienceCodeColor(name syntax.Name) gfx.Color {
	palette := a.hoverPalette()
	color := palette.theme.Style(name).Foreground
	if color == palette.plain {
		return a.colors.Text
	}
	return rgbColor(uint8(color>>16), uint8(color>>8), uint8(color))
}

// A generation belongs to one uninterrupted transcript. Clearing, truncating
// or replacing the text invalidates both the index and its pending callbacks.
type scienceCodeIndex struct {
	cancel context.CancelFunc
	prefix int
	lines  map[int][]syntax.Token
}

// Echo prompts and code into a single bounded allocation. The transcript
// can contain only a suffix of a very large script. Account for every
// continuation prompt before copying text, including a final blank line.
func scienceAppendEcho(dst *string, code, omitted string) {
	if len(code) > scienceTranscriptBytes {
		code = code[len(code)-scienceTranscriptBytes:]
	}
	size := len(*dst) + len(code) + 3 + 2*strings.Count(code, "\n")
	var b strings.Builder
	skip := size - scienceTranscriptBytes
	if skip > 0 {
		b.Grow(scienceTranscriptBytes + len(omitted) + 1)
		b.WriteString(omitted)
		b.WriteByte('\n')
	} else {
		b.Grow(size)
	}
	write := func(s string) {
		if skip > 0 {
			if skip >= len(s) {
				skip -= len(s)
				return
			}
			s = scienceUTF8Tail(s, skip)
			skip = 0
		}
		b.WriteString(s)
	}
	write(*dst)
	prompt := "> "
	for line := range strings.SplitSeq(code, "\n") {
		write(prompt)
		write(line)
		write("\n")
		prompt = "+ "
	}
	*dst = b.String()
}

func (a *App) echoScienceCode(p *project, code, omitted string) {
	s := &p.science
	scienceAppendEcho(&s.console, code, omitted)
	out := &s.panels.console
	out.sync(s.console, "")
	if len(code) <= 64<<10 {
		first := len(out.lines) - 1 - strings.Count(code, "\n")
		a.colorScienceCode(p, out, code, first, 2)
	}
}

func (a *App) colorScienceCode(p *project, out *scienceTranscript, code string, first, prefix int) {
	if code == "" || first < 0 || len(code) > 64<<10 {
		return
	}
	if out.code == nil {
		out.code = &scienceCodeIndex{prefix: prefix, lines: make(map[int][]syntax.Token)}
	}
	index, language, registry := out.code, scienceCodeLanguage(p.science.active()), a.syntaxRegistry()
	cancel := a.background(p, 2*time.Second, func(ctx context.Context) func(*App) {
		lines := scienceCodeTokens(ctx, registry, language, code)
		if len(lines) == 0 || ctx.Err() != nil {
			return nil
		}
		return func(a *App) {
			if out.code != index {
				return
			}
			for i, tokens := range lines {
				if first+i >= len(out.lines) {
					break
				}
				index.lines[first+i] = tokens
			}
			if len(index.lines) > 4096 {
				for row := range index.lines {
					if row < len(out.lines)-4096 {
						delete(index.lines, row)
					}
				}
			}
			out.revision++
		}
	})
	if prefix == 0 {
		index.cancel = cancel
	}
}

func (a *App) scienceCodeSpans(index *scienceCodeIndex, row int, line string, dst []textview.Span) []textview.Span {
	tokens, ok := index.lines[row]
	if !ok {
		return a.scienceOutputSpans(row, line, dst)
	}
	if index.prefix > 0 && len(line) >= index.prefix {
		dst = append(dst, textview.Span{From: 0, To: index.prefix, Color: a.colors.Accent})
	}
	for i, token := range tokens {
		start, end := index.prefix+int(token.Start), len(line)
		if i+1 < len(tokens) {
			end = min(end, index.prefix+int(tokens[i+1].Start))
		}
		if start < index.prefix || start >= end {
			continue
		}
		if color := a.scienceCodeColor(token.Name); color != a.colors.Text {
			dst = append(dst, textview.Span{From: start, To: end, Color: color})
		}
	}
	return dst
}
